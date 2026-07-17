# Registry Auth Gateway

![Go Version](https://img.shields.io/badge/Go-1.25-00ADD8?logo=go)
![Docker](https://img.shields.io/badge/Docker-ready-2496ED?logo=docker)
![License](https://img.shields.io/badge/License-MIT-green)
![GitHub Actions Workflow Status](https://img.shields.io/github/actions/workflow/status/mvrjago/registry-auth-go/go.yml?branch=main)

# Registry Auth Gateway

Simple and secure authentication gateway for protecting **Joxit Docker Registry UI** using **Nginx auth_request**.

The application provides lightweight session-based authentication without requiring a database, LDAP, or external Identity Provider. It is designed for internal Docker Registry deployments where only authorized users should be able to browse images through the Registry UI.

---

## Features

### Authentication

- Username & password authentication
- Password stored as **bcrypt hash**
- Configurable minimum bcrypt cost (default: **12**)
- Generic authentication error message (prevents username enumeration)
- Constant-time credential comparison

### Session Management

- Secure server-side sessions (in-memory)
- Cryptographically secure random session tokens
- Configurable idle session timeout
- Configurable absolute session lifetime
- Automatic expired session cleanup

### Security

- CSRF protection for login requests
- Origin validation for logout requests
- Secure cookie support
- HttpOnly cookies
- SameSite=Strict cookies
- Optional Secure cookies for local development
- Request body size limitation
- HTTP read/write/header timeout protection
- Security response headers:
  - Content Security Policy (CSP)
  - X-Frame-Options
  - X-Content-Type-Options
  - Referrer-Policy
  - Permissions-Policy
  - Cache-Control

### Brute Force Protection

- Rate limiting per IP Address
- Rate limiting per Account
- Configurable:
  - Login attempt window
  - Maximum attempts
  - Block duration
- Automatic cleanup of expired blocks

### Reverse Proxy Support

- Designed for **Nginx auth_request**
- Optional trusted proxy header support
- X-Real-IP support
- X-Forwarded-Proto support

### Logging

Authentication audit logs:

- Login success
- Login failed
- Login blocked
- Logout
- CSRF rejection
- Invalid origin
- Template errors

Passwords, session IDs, and CSRF tokens are never logged.

---

# Architecture

```
                 Browser
                    │
                    ▼
               Nginx HTTPS
                    │
      ┌─────────────┴─────────────┐
      │                           │
      ▼                           ▼
 Registry Auth Gateway      Docker Registry UI
      │
      ▼
 Session Validation
```

The Registry UI remains protected behind Nginx while Docker Registry API authentication continues to use the standard Docker Registry authentication mechanism.

---

# Environment Variables

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| AUTH_USERNAME | Yes | - | Login username |
| AUTH_PASSWORD_HASH | Yes | - | bcrypt password hash |
| AUTH_COOKIE_NAME | No | registry_session | Session cookie name |
| AUTH_TITLE | No | Docker Registry | Login page title |
| SESSION_IDLE | No | 30m | Idle timeout |
| SESSION_MAX | No | 8h | Maximum session lifetime |
| BCRYPT_MIN_COST | No | 12 | Minimum accepted bcrypt cost |
| RATE_LIMIT_WINDOW | No | 10m | Login attempt window |
| RATE_LIMIT_BLOCK | No | 15m | Block duration |
| RATE_LIMIT_MAX_IP | No | 10 | Maximum attempts per IP |
| RATE_LIMIT_MAX_ACCOUNT | No | 5 | Maximum attempts per account |
| COOKIE_SECURE | No | true | Secure cookie |
| TRUST_PROXY_HEADERS | No | false | Trust X-Real-IP and X-Forwarded-Proto |

---

# Generate Password Hash

Example:

```bash
docker run --rm httpd:2.4-alpine \
    htpasswd -nbBC 12 admin 'YourStrongPassword'
```

Example output:

```
admin:$2y$12$XXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX
```

Use only the bcrypt hash:

```
$2y$12$XXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX
```

---

# Running Locally

Development example:

```powershell
$env:AUTH_USERNAME="admin"
$env:AUTH_PASSWORD_HASH="YOUR_BCRYPT_HASH"
$env:AUTH_COOKIE_NAME="registry_dev_session"
$env:AUTH_TITLE="Development Docker Registry"

$env:SESSION_IDLE="30m"
$env:SESSION_MAX="8h"

$env:BCRYPT_MIN_COST="12"

$env:RATE_LIMIT_WINDOW="10m"
$env:RATE_LIMIT_BLOCK="15m"
$env:RATE_LIMIT_MAX_IP="10"
$env:RATE_LIMIT_MAX_ACCOUNT="5"

$env:COOKIE_SECURE="false"
$env:TRUST_PROXY_HEADERS="false"

go run .
```

Open:

```
http://localhost:8080/auth/login
```

---

# Docker

Build

```bash
docker build \
  -t registry-auth-go:1.0.0 .
```

Run

```bash
docker run \
  -p 8080:8080 \
  --env-file .env \
  registry-auth-go:1.0.0
```

---

# Production Deployment

Recommended deployment:

```
Internet
     │
     ▼
Nginx HTTPS
     │
     ├──────── Registry UI
     │
     └──────── Registry Auth Gateway
```

Recommendations:

- Enable HTTPS only
- Keep `COOKIE_SECURE=true`
- Keep `TRUST_PROXY_HEADERS=true`
- Do not expose Registry Auth Gateway directly to the Internet
- Access only through Nginx reverse proxy
- Use bcrypt cost **12** or higher
- Use Docker Secrets or a secure secret manager for password hashes

---

# Authentication Flow

```
User
 │
 ▼
GET /auth/login
 │
 ▼
Login Form
 │
 ▼
POST /auth/login
 │
 ▼
Credential Validation
 │
 ▼
Session Created
 │
 ▼
Secure Cookie
 │
 ▼
Nginx auth_request
 │
 ▼
Registry UI
```

---

# Security Checklist

- Password hashing (bcrypt)
- Constant-time comparison
- Server-side sessions
- CSRF protection
- Session timeout
- Secure cookies
- HttpOnly cookies
- SameSite cookies
- Rate limiting
- Brute force protection
- Security headers
- Origin validation
- Secure random session IDs
- Generic authentication errors
- Request size limitation
- Audit logging

---

# Limitations

Current version intentionally keeps the implementation simple.

Current limitations:

- Single administrator account
- In-memory session storage
- No LDAP integration
- No Active Directory integration
- No OAuth2 / OIDC
- No SAML
- No MFA
- No password reset
- No multi-user support

---

# Future Improvements

- Multi-user support
- Role-Based Access Control (RBAC)
- LDAP / Active Directory
- OAuth2 / OpenID Connect
- MFA (TOTP)
- Redis session backend
- Docker Secrets support
- Prometheus metrics
- JSON structured logging
- Health and readiness endpoints

---

# License

Internal Use Only

---

# Author

**Created by:** MVR