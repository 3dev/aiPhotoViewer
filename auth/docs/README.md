# Auth Service

Handles registration, login, password hashing (bcrypt), HS256 JWT access tokens, and rotating opaque refresh tokens stored as SHA-256 hashes in MongoDB (`auth_db`).

## Endpoints
- `POST /api/auth/register`
- `POST /api/auth/login`
- `POST /api/auth/refresh`
- `POST /api/auth/logout`
- `GET /api/auth/me`
- `GET /healthz`
