# Registry Auth Gateway

<p align="center">
  <strong>Lightweight authentication gateway for protecting Docker Registry UI with Nginx auth_request.</strong>
</p>

<p align="center">
  <a href="https://github.com/mvrjago/registry-auth-go/actions/workflows/go.yml">
    <img src="https://github.com/mvrjago/registry-auth-go/actions/workflows/go.yml/badge.svg" alt="Go CI">
  </a>
  <img src="https://img.shields.io/badge/Go-1.25-00ADD8?logo=go&logoColor=white" alt="Go">
  <img src="https://img.shields.io/badge/Docker-ready-2496ED?logo=docker&logoColor=white" alt="Docker">
  <img src="https://img.shields.io/badge/License-MIT-green" alt="MIT License">
</p>

---

## Overview

**Registry Auth Gateway** is a lightweight Go application that adds browser-based username and password authentication in front of a Docker Registry web interface, such as **Joxit Docker Registry UI**.

The gateway is designed to work with Nginx through the `auth_request` module.

It protects access to the Registry UI without replacing the Docker Registry authentication mechanism used by:

- `docker login`
- `docker pull`
- `docker push`

Docker CLI requests to the Registry API remain independent from the browser session managed by this application.

---

## Screenshot

<p align="center">
  <img
    src="docs/images/login.png"
    width="850"
    alt="Registry Auth Gateway login page"
  >
</p>

The page title can be configured using the `AUTH_TITLE` environment variable.

---

## Features

- Username and password authentication
- bcrypt password verification
- Minimum bcrypt cost enforcement
- Cryptographically secure session tokens
- In-memory session management
- Configurable idle session timeout
- Configurable maximum session lifetime
- `HttpOnly` session cookies
- `SameSite=Strict` cookies
- Configurable `Secure` cookie attribute
- CSRF protection for login requests
- Logout origin validation
- Per-IP login rate limiting
- Per-account login rate limiting
- Configurable blocking duration
- Request body size limitation
- Security response headers
- Audit-oriented application logs
- Trusted reverse proxy support
- Configurable HTTP listen address
- Health check endpoint
- Nginx `auth_request` compatibility
- Multi-stage Docker build
- Non-root container execution
- GitHub Actions continuous integration

---

## Architecture

<p align="center">
  <img
    src="docs/images/architecture-overview.png"
    width="1200"
    alt="Registry Auth Gateway architecture and request flow"
  >
</p>

### Browser access flow

1. A user opens the Docker Registry UI in a web browser.
2. Nginx receives the HTTPS request.
3. Nginx performs an internal request to `/auth/check`.
4. Registry Auth Gateway validates the browser session cookie.
5. A valid session returns `204 No Content`.
6. Nginx allows the request to continue to the Registry UI.
7. An invalid or expired session returns `401 Unauthorized`.
8. Nginx redirects the user to `/auth/login`.
9. After a successful login, the gateway creates a session and sets a secure cookie.

### Docker CLI flow

Docker CLI requests use the Docker Registry API under `/v2/`.

These requests are forwarded to the Registry API and continue to use the Registry's own authentication mechanism.

> Registry Auth Gateway protects browser access to the Registry UI. It does not replace Docker Registry authentication for Docker CLI operations.

---

## Endpoints

| Method | Endpoint | Description |
|---|---|---|
| `GET` | `/healthz` | Container and service health check |
| `GET` | `/auth/check` | Validates the current browser session |
| `GET` | `/auth/login` | Displays the login page |
| `POST` | `/auth/login` | Processes submitted login credentials |
| `POST` | `/auth/logout` | Invalidates the active session |

### Authentication check responses

| Status | Meaning |
|---|---|
| `204 No Content` | Session is valid |
| `401 Unauthorized` | Session is missing, invalid, or expired |

When authentication succeeds, the gateway also returns:

```text
X-Auth-User: <username>
```

---

## Requirements

For local development:

- Go 1.25 or compatible version
- Docker, when building or testing the container image

For production deployment:

- Docker or another OCI-compatible container runtime
- Nginx with the `auth_request` module
- HTTPS termination
- A Docker Registry UI
- A Docker Registry API

---

## Configuration

Configuration is supplied through environment variables.

### Required variables

| Variable | Description |
|---|---|
| `AUTH_USERNAME` | Username accepted by the login form |
| `AUTH_PASSWORD_HASH` | bcrypt hash of the login password |

The application will refuse to start if either required value is missing or invalid.

### Optional variables

| Variable | Default | Description |
|---|---:|---|
| `LISTEN_ADDR` | `:8080` | Address and port used by the HTTP server |
| `AUTH_TITLE` | `Docker Registry` | Browser page and login form title |
| `AUTH_COOKIE_NAME` | `registry_session` | Session cookie name |
| `COOKIE_SECURE` | `true` | Adds the `Secure` attribute to cookies |
| `TRUST_PROXY_HEADERS` | `false` | Trusts proxy-supplied client and protocol headers |
| `SESSION_IDLE` | `30m` | Maximum allowed inactivity period |
| `SESSION_MAX` | `8h` | Maximum total session lifetime |
| `BCRYPT_MIN_COST` | `12` | Minimum accepted bcrypt cost |
| `RATE_LIMIT_WINDOW` | `10m` | Failed-login counting window |
| `RATE_LIMIT_BLOCK` | `15m` | Duration of a login block |
| `RATE_LIMIT_MAX_IP` | `10` | Maximum failed attempts per IP |
| `RATE_LIMIT_MAX_ACCOUNT` | `5` | Maximum failed attempts per account |

Duration values use Go duration syntax, for example:

```text
30s
10m
8h
```

---

## Generate a bcrypt password hash

The following example generates a bcrypt hash with cost `12`:

### Linux or macOS

```bash
docker run --rm httpd:2.4-alpine \
  htpasswd -nbBC 12 admin 'replace-with-a-strong-password'
```

### Windows PowerShell

```powershell
$result = docker run --rm httpd:2.4-alpine `
  htpasswd -nbBC 12 admin 'replace-with-a-strong-password'

$hash = ($result -split ':', 2)[1].Trim()

$hash
```

Expected prefix:

```text
$2y$12$
```

Never store the plaintext password in the repository.

---

## Run locally with Go

Set the required environment variables.

### Windows PowerShell

```powershell
$env:AUTH_USERNAME = "admin"
$env:AUTH_PASSWORD_HASH = '$2y$12$REPLACE_WITH_VALID_BCRYPT_HASH'
$env:AUTH_TITLE = "Development Docker Registry"
$env:AUTH_COOKIE_NAME = "registry_dev_session"
$env:COOKIE_SECURE = "false"
$env:TRUST_PROXY_HEADERS = "false"
$env:LISTEN_ADDR = ":8080"

go run .
```

### Linux or macOS

```bash
export AUTH_USERNAME="admin"
export AUTH_PASSWORD_HASH='$2y$12$REPLACE_WITH_VALID_BCRYPT_HASH'
export AUTH_TITLE="Development Docker Registry"
export AUTH_COOKIE_NAME="registry_dev_session"
export COOKIE_SECURE="false"
export TRUST_PROXY_HEADERS="false"
export LISTEN_ADDR=":8080"

go run .
```

Open:

```text
http://localhost:8080/auth/login
```

For local HTTP testing, `COOKIE_SECURE` must be set to `false`. Production deployments using HTTPS should use `true`.

---

## Docker image

### Build

```bash
docker build -t registry-auth-go:1.0.0 .
```

### Run using Docker

```bash
docker run --rm \
  --name registry-auth-go \
  -p 8080:8080 \
  -e LISTEN_ADDR=:8080 \
  -e AUTH_USERNAME=admin \
  -e AUTH_PASSWORD_HASH='$2y$12$REPLACE_WITH_VALID_BCRYPT_HASH' \
  -e AUTH_TITLE='Development Docker Registry' \
  -e AUTH_COOKIE_NAME=registry_dev_session \
  -e COOKIE_SECURE=false \
  -e TRUST_PROXY_HEADERS=false \
  registry-auth-go:1.0.0
```

PowerShell example:

```powershell
docker run --rm `
  --name registry-auth-go `
  -p 8080:8080 `
  -e LISTEN_ADDR=:8080 `
  -e AUTH_USERNAME=admin `
  -e AUTH_PASSWORD_HASH="$hash" `
  -e AUTH_TITLE='Development Docker Registry' `
  -e AUTH_COOKIE_NAME=registry_dev_session `
  -e COOKIE_SECURE=false `
  -e TRUST_PROXY_HEADERS=false `
  registry-auth-go:1.0.0
```

---

## Push to a private registry

Example private registry image:

```text
registry.example.com/internal/registry-auth-go:1.0.0
```

Tag the local image:

```bash
docker tag \
  registry-auth-go:1.0.0 \
  registry.example.com/internal/registry-auth-go:1.0.0
```

Authenticate:

```bash
docker login registry.example.com
```

Push:

```bash
docker push registry.example.com/internal/registry-auth-go:1.0.0
```

For production, immutable version tags such as `1.0.0` are recommended instead of relying exclusively on tags such as `latest`.

---

## Docker Compose

Create a `.env` file outside version control:

```env
AUTH_USERNAME=admin
AUTH_PASSWORD_HASH=$2y$12$REPLACE_WITH_VALID_BCRYPT_HASH
```

Example `docker-compose.yml`:

```yaml
services:
  registry-auth:
    image: registry.example.com/internal/registry-auth-go:1.0.0
    container_name: registry-auth
    restart: unless-stopped

    expose:
      - "8080"

    environment:
      LISTEN_ADDR: ":8080"

      AUTH_USERNAME: "${AUTH_USERNAME}"
      AUTH_PASSWORD_HASH: "${AUTH_PASSWORD_HASH}"
      AUTH_TITLE: "Production Docker Registry"
      AUTH_COOKIE_NAME: "registry_prod_session"

      COOKIE_SECURE: "true"
      TRUST_PROXY_HEADERS: "true"

      SESSION_IDLE: "30m"
      SESSION_MAX: "8h"

      BCRYPT_MIN_COST: "12"

      RATE_LIMIT_WINDOW: "10m"
      RATE_LIMIT_BLOCK: "15m"
      RATE_LIMIT_MAX_IP: "10"
      RATE_LIMIT_MAX_ACCOUNT: "5"

    networks:
      - registry-network

networks:
  registry-network:
    external: true
```

Do not publish the authentication gateway directly unless it is needed for local testing.

For production, prefer:

```yaml
expose:
  - "8080"
```

instead of:

```yaml
ports:
  - "8080:8080"
```

This keeps the gateway reachable only by services on the Docker network, such as Nginx.

---

## Nginx configuration

The following configuration is an example. Adjust upstream names and ports for your deployment.

### Upstreams

```nginx
upstream registry_auth {
    server registry-auth:8080;
}

upstream registry_ui {
    server registry-ui:80;
}

upstream registry_api {
    server registry:5000;
}
```

### Authentication gateway endpoints

```nginx
location /auth/ {
    proxy_pass http://registry_auth;

    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

### Internal authentication check

```nginx
location = /auth/check {
    internal;

    proxy_pass http://registry_auth/auth/check;

    proxy_pass_request_body off;
    proxy_set_header Content-Length "";

    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header X-Original-URI $request_uri;
}
```

### Protect the Registry UI

```nginx
location / {
    auth_request /auth/check;

    error_page 401 = @login_redirect;

    proxy_pass http://registry_ui;

    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

### Redirect unauthenticated browser requests

```nginx
location @login_redirect {
    return 302 /auth/login?rd=$request_uri;
}
```

### Forward Docker Registry API requests

Place the `/v2/` location before the general `/` UI location:

```nginx
location /v2/ {
    proxy_pass http://registry_api;

    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-Proto $scheme;

    proxy_read_timeout 900;
    client_max_body_size 0;
}
```

The `/v2/` location must not use the browser session check unless that behavior is explicitly desired. Docker CLI authentication should remain handled by the Docker Registry authentication configuration.

---

## Health check

Check service availability:

```bash
curl -i http://localhost:8080/healthz
```

Expected response:

```text
HTTP/1.1 204 No Content
```

Docker Compose health check example:

```yaml
healthcheck:
  test:
    - CMD
    - wget
    - --spider
    - --quiet
    - http://127.0.0.1:8080/healthz
  interval: 30s
  timeout: 5s
  retries: 3
  start_period: 10s
```

The exact command must match the utilities available inside the final Docker image.

---

## Audit logs

The application writes security-relevant events to standard output.

Examples include:

```text
event=login_success
event=login_failed
event=login_blocked
event=logout
event=csrf_rejected
event=logout_origin_rejected
event=template_error
```

Logs do not intentionally include passwords or session token values.

View Docker logs:

```bash
docker logs registry-auth-go
```

Follow logs:

```bash
docker logs -f registry-auth-go
```

---

## Security considerations

Recommended production controls:

- Terminate TLS using Nginx or another trusted reverse proxy.
- Keep `COOKIE_SECURE=true` when using HTTPS.
- Enable `TRUST_PROXY_HEADERS` only when the application is reachable exclusively through a trusted proxy.
- Do not expose the Go service directly to the public network.
- Use a bcrypt cost of at least `12`.
- Use a long and unique password.
- Store credentials in a secret manager, Docker Secret, or protected environment file.
- Restrict access to the Docker network.
- Use immutable image tags.
- Regularly rebuild the image to obtain patched base images.
- Monitor failed and blocked login events.
- Apply security updates to Go, Nginx, Docker, Registry UI, and Docker Registry.
- Do not commit `.env` files or production credentials.

### Current session-storage limitation

Sessions are stored in application memory.

Consequences:

- Sessions are lost when the container restarts.
- Sessions are not shared across multiple gateway replicas.
- Horizontal scaling requires a shared session backend.

For a single gateway instance, this behavior is usually acceptable. A shared store such as Redis would be required for multi-instance deployment.

---

## Continuous integration

The GitHub Actions workflow runs on pushes and pull requests.

Current checks include:

- `gofmt`
- `go vet`
- Go build
- Docker image build

Workflow file:

```text
.github/workflows/go.yml
```

Before pushing changes, the same checks can be run locally:

```bash
gofmt -w .
go vet ./...
go build ./...
docker build -t registry-auth-go:test .
```

---

## Development workflow

Typical contribution workflow:

```bash
git checkout -b feature/example
```

Make and validate changes:

```bash
gofmt -w .
go vet ./...
go build ./...
```

Commit:

```bash
git add .
git commit -m "feat: describe the change"
```

Push:

```bash
git push -u origin feature/example
```

Then open a pull request against `main`.

---

## Roadmap

Completed:

- [x] Username and password authentication
- [x] bcrypt password verification
- [x] Session management
- [x] CSRF protection
- [x] Session expiration
- [x] Per-IP rate limiting
- [x] Per-account rate limiting
- [x] Audit logging
- [x] Security headers
- [x] Configurable listen address
- [x] Docker support
- [x] GitHub Actions CI

Potential future improvements:

- [ ] Automated unit tests
- [ ] Integration tests
- [ ] Multi-user configuration
- [ ] Shared session storage
- [ ] Redis session backend
- [ ] LDAP authentication
- [ ] OpenID Connect
- [ ] Multi-factor authentication
- [ ] Prometheus metrics
- [ ] OpenTelemetry tracing
- [ ] Graceful shutdown handling

---

## License

This project is licensed under the [MIT License](LICENSE).

---

## Author

Created and maintained by **Mario Vicky Rafliana Roostandi**.

GitHub: [@mvrjago](https://github.com/mvrjago)