# API Gateway

Single public Echo v5 entry point for the AI Photo Viewer backend.
- Strips spoofed inbound `X-User-*` headers on every request.
- Validates HttpOnly `access_token` JWT cookies once and injects verified `X-User-ID`, `X-User-Email`, and `X-User-Name` headers.
- Proxies requests to `auth`, `photo`, and `search` via Resty v2.
- Streams binary images (`/thumbnail`, `/original`), multipart uploads, and Server-Sent Events (`/api/photos/events`) without buffering.
