package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type session struct {
	Username  string
	CreatedAt time.Time
	LastSeen  time.Time
}

type attempt struct {
	Count       int
	WindowStart time.Time
	BlockedTill time.Time
}

type server struct {
	username string
	hash     []byte
	cookie   string
	title    string

	cookieSecure     bool
	trustProxyHeader bool
	sessionIdle      time.Duration
	sessionMax       time.Duration
	rateWindow       time.Duration
	blockDuration    time.Duration
	maxAttemptsIP    int
	maxAttemptsUser  int

	mu       sync.Mutex
	sessions map[string]session
	attempts map[string]attempt

	loginTemplate *template.Template
}

const loginPage = `<!doctype html>
<html lang="id">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width,initial-scale=1">
  <title>{{.Title}}</title>
  <style>
    *{box-sizing:border-box}body{margin:0;min-height:100vh;display:grid;place-items:center;background:#f4f6f8;font-family:system-ui,-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;color:#17202a}.card{width:min(92vw,390px);background:#fff;padding:32px;border:1px solid #dde3e8;border-radius:14px;box-shadow:0 14px 36px rgba(0,0,0,.08)}h1{font-size:23px;margin:0 0 8px}.field{margin:14px 0}label{display:block;font-size:14px;font-weight:600;margin-bottom:6px}input{width:100%;padding:12px;border:1px solid #bcc6cf;border-radius:8px;font-size:16px}input:focus{outline:3px solid rgba(30,100,220,.15);border-color:#1e64dc}button{width:100%;border:0;border-radius:8px;padding:12px;margin-top:10px;background:#17202a;color:#fff;font-size:16px;font-weight:700;cursor:pointer}.error{background:#fff0f0;color:#a11717;border:1px solid #f1b9b9;border-radius:8px;padding:10px;margin-bottom:14px}</style>
</head>
<body>
  <main class="card">
    <h1>{{.Title}}</h1>
    {{if .Error}}<div class="error">Username atau password salah.</div>{{end}}
    <form method="post" action="/auth/login" autocomplete="on">
      <input type="hidden" name="csrf" value="{{.CSRF}}">
      <input type="hidden" name="rd" value="{{.Redirect}}">
      <div class="field"><label for="username">Username</label><input id="username" name="username" autocomplete="username" required autofocus></div>
      <div class="field"><label for="password">Password</label><input id="password" type="password" name="password" autocomplete="current-password" required></div>
      <button type="submit">Masuk</button>
    </form>
  </main>
</body>
</html>`

func main() {
	hash := mustEnv("AUTH_PASSWORD_HASH")
	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil {
		log.Fatalf("AUTH_PASSWORD_HASH bukan hash bcrypt yang valid: %v", err)
	}
	minCost := intEnv("BCRYPT_MIN_COST", 12)
	if cost < minCost {
		log.Fatalf("bcrypt cost terlalu rendah: %d; minimum yang diizinkan %d", cost, minCost)
	}

	s := &server{
		username:         mustEnv("AUTH_USERNAME"),
		hash:             []byte(hash),
		cookie:           env("AUTH_COOKIE_NAME", "registry_session"),
		title:            env("AUTH_TITLE", "Docker Registry"),
		cookieSecure:     boolEnv("COOKIE_SECURE", true),
		trustProxyHeader: boolEnv("TRUST_PROXY_HEADERS", false),
		sessionIdle:      durationEnv("SESSION_IDLE", 30*time.Minute),
		sessionMax:       durationEnv("SESSION_MAX", 8*time.Hour),
		rateWindow:       durationEnv("RATE_LIMIT_WINDOW", 10*time.Minute),
		blockDuration:    durationEnv("RATE_LIMIT_BLOCK", 15*time.Minute),
		maxAttemptsIP:    intEnv("RATE_LIMIT_MAX_IP", 10),
		maxAttemptsUser:  intEnv("RATE_LIMIT_MAX_ACCOUNT", 5),
		sessions:         make(map[string]session),
		attempts:         make(map[string]attempt),
		loginTemplate:    template.Must(template.New("login").Parse(loginPage)),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /auth/check", s.check)
	mux.HandleFunc("GET /auth/login", s.loginForm)
	mux.HandleFunc("POST /auth/login", s.login)
	mux.HandleFunc("POST /auth/logout", s.logout)

	handler := securityHeaders(limitBody(mux, 16<<10))
	listenAddr := env("LISTEN_ADDR", ":8080")

	srv := &http.Server{
		Addr:              listenAddr,
		Handler:           handler,
		ReadHeaderTimeout: durationEnv("HTTP_READ_HEADER_TIMEOUT", 5*time.Second),
		ReadTimeout:       durationEnv("HTTP_READ_TIMEOUT", 10*time.Second),
		WriteTimeout:      durationEnv("HTTP_WRITE_TIMEOUT", 15*time.Second),
		IdleTimeout:       durationEnv("HTTP_IDLE_TIMEOUT", 60*time.Second),
		MaxHeaderBytes:    intEnv("HTTP_MAX_HEADER_BYTES", 16<<10),
	}

	go s.cleanup()
	log.Printf("registry-auth listening on %s title=%q cookie_secure=%t trust_proxy_headers=%t bcrypt_cost=%d", srv.Addr, s.title, s.cookieSecure, s.trustProxyHeader, cost)
	log.Fatal(srv.ListenAndServe())
}

func (s *server) health(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) check(w http.ResponseWriter, r *http.Request) {
	username, ok := s.validSession(r)
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	w.Header().Set("X-Auth-User", username)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) loginForm(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.validSession(r); ok {
		http.Redirect(w, r, safeRedirect(r.URL.Query().Get("rd")), http.StatusSeeOther)
		return
	}

	csrf := randomToken(32)
	http.SetCookie(w, &http.Cookie{
		Name:     "registry_csrf",
		Value:    csrf,
		Path:     "/auth/",
		MaxAge:   600,
		Secure:   s.cookieSecure,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	s.renderLogin(w, csrf, safeRedirect(r.URL.Query().Get("rd")), r.URL.Query().Get("error") == "1")
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	csrfCookie, err := r.Cookie("registry_csrf")
	if err != nil || subtle.ConstantTimeCompare([]byte(csrfCookie.Value), []byte(r.FormValue("csrf"))) != 1 {
		log.Printf("event=csrf_rejected ip=%q", s.clientIP(r))
		http.Error(w, "invalid request", http.StatusForbidden)
		return
	}

	username := strings.TrimSpace(r.FormValue("username"))
	ip := s.clientIP(r)
	ipKey := "ip|" + ip
	accountKey := "account|" + strings.ToLower(s.username)

	if s.blocked(ipKey) || s.blocked(accountKey) {
		log.Printf("event=login_blocked ip=%q username=%q", ip, username)
		http.Error(w, "terlalu banyak percobaan login; coba lagi nanti", http.StatusTooManyRequests)
		return
	}

	userOK := subtle.ConstantTimeCompare([]byte(username), []byte(s.username)) == 1
	passOK := bcrypt.CompareHashAndPassword(s.hash, []byte(r.FormValue("password"))) == nil
	if !userOK || !passOK {
		s.failed(ipKey, s.maxAttemptsIP)
		s.failed(accountKey, s.maxAttemptsUser)
		log.Printf("event=login_failed ip=%q username=%q", ip, username)
		target := "/auth/login?error=1&rd=" + url.QueryEscape(safeRedirect(r.FormValue("rd")))
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}

	s.clearAttempt(accountKey)
	token := randomToken(32)
	now := time.Now()
	s.mu.Lock()
	s.sessions[token] = session{Username: username, CreatedAt: now, LastSeen: now}
	s.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     s.cookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(s.sessionMax.Seconds()),
		Secure:   s.cookieSecure,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     "registry_csrf",
		Value:    "",
		Path:     "/auth/",
		MaxAge:   -1,
		Secure:   s.cookieSecure,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	log.Printf("event=login_success ip=%q username=%q", ip, username)
	http.Redirect(w, r, safeRedirect(r.FormValue("rd")), http.StatusSeeOther)
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if !s.validOrigin(r) {
		log.Printf("event=logout_origin_rejected ip=%q origin=%q", s.clientIP(r), r.Header.Get("Origin"))
		http.Error(w, "invalid request", http.StatusForbidden)
		return
	}

	username := "unknown"
	if c, err := r.Cookie(s.cookie); err == nil {
		s.mu.Lock()
		if sess, ok := s.sessions[c.Value]; ok {
			username = sess.Username
		}
		delete(s.sessions, c.Value)
		s.mu.Unlock()
	}

	http.SetCookie(w, &http.Cookie{
		Name:     s.cookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Secure:   s.cookieSecure,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	log.Printf("event=logout ip=%q username=%q", s.clientIP(r), username)
	http.Redirect(w, r, "/auth/login", http.StatusSeeOther)
}

func (s *server) validSession(r *http.Request) (string, bool) {
	c, err := r.Cookie(s.cookie)
	if err != nil || len(c.Value) < 40 {
		return "", false
	}

	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()

	sess, ok := s.sessions[c.Value]
	if !ok || now.Sub(sess.LastSeen) > s.sessionIdle || now.Sub(sess.CreatedAt) > s.sessionMax {
		delete(s.sessions, c.Value)
		return "", false
	}

	sess.LastSeen = now
	s.sessions[c.Value] = sess
	return sess.Username, true
}

func (s *server) blocked(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.attempts[key]
	return time.Now().Before(a.BlockedTill)
}

func (s *server) failed(key string, maxAttempts int) {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()

	a := s.attempts[key]
	if a.WindowStart.IsZero() || now.Sub(a.WindowStart) > s.rateWindow {
		a = attempt{WindowStart: now}
	}

	a.Count++
	if a.Count >= maxAttempts {
		a.BlockedTill = now.Add(s.blockDuration)
	}
	s.attempts[key] = a
}

func (s *server) clearAttempt(key string) {
	s.mu.Lock()
	delete(s.attempts, key)
	s.mu.Unlock()
}

func (s *server) cleanup() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for now := range ticker.C {
		s.mu.Lock()
		for k, sess := range s.sessions {
			if now.Sub(sess.LastSeen) > s.sessionIdle || now.Sub(sess.CreatedAt) > s.sessionMax {
				delete(s.sessions, k)
			}
		}
		for k, a := range s.attempts {
			if now.Sub(a.WindowStart) > s.rateWindow+s.blockDuration && now.After(a.BlockedTill) {
				delete(s.attempts, k)
			}
		}
		s.mu.Unlock()
	}
}

func (s *server) renderLogin(w http.ResponseWriter, csrf, redirect string, showError bool) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := s.loginTemplate.Execute(w, map[string]any{
		"Title":    s.title,
		"CSRF":     csrf,
		"Redirect": redirect,
		"Error":    showError,
	}); err != nil {
		log.Printf("event=template_error error=%q", err)
	}
}

func (s *server) clientIP(r *http.Request) string {
	if s.trustProxyHeader {
		if ip := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); ip != nil {
			return ip.String()
		}
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func (s *server) validOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return false
	}

	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}

	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if s.trustProxyHeader {
		if forwardedProto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")); forwardedProto != "" {
			scheme = forwardedProto
		}
	}

	return strings.EqualFold(u.Scheme, scheme) && strings.EqualFold(u.Host, r.Host)
}

func safeRedirect(v string) string {
	if v == "" || !strings.HasPrefix(v, "/") || strings.HasPrefix(v, "//") {
		return "/"
	}
	return v
}

func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func limitBody(next http.Handler, maxBytes int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
		next.ServeHTTP(w, r)
	})
}

func mustEnv(k string) string {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		log.Fatalf("environment %s wajib diisi", k)
	}
	return v
}

func env(k, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return fallback
}

func durationEnv(k string, fallback time.Duration) time.Duration {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			log.Fatalf("environment %s tidak valid: %v", k, err)
		}
		if d <= 0 {
			log.Fatalf("environment %s harus lebih besar dari 0", k)
		}
		return d
	}
	return fallback
}

func intEnv(k string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			log.Fatalf("environment %s harus berupa integer lebih besar dari 0", k)
		}
		return n
	}
	return fallback
}

func boolEnv(k string, fallback bool) bool {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			log.Fatalf("environment %s harus bernilai true atau false", k)
		}
		return b
	}
	return fallback
}
