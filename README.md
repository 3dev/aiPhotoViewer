# AI Photo Viewer

A self-hosted, multi-user photo library with automatic face detection, face-recognition suggestions, guided face tagging, people management, and exact multi-person AND-intersection search.

## Features

- **Private multi-user libraries** with email/username signup, login, and HttpOnly JWT + rotating refresh-token cookies.
- **Batch upload & async face scanning** (JPEG/PNG/WebP up to 20 MB each) with EXIF auto-orientation, thumbnails, and live scan updates over Server-Sent Events (SSE).
- **Face detection & recognition suggestions** powered by OpenCV YuNet and SFace running locally on CPU (no external APIs or cloud uploads).
- **Step-by-step tagging wizard & lightbox** with zoomed face crops, autocomplete, manual drag-to-draw boxes, skip/ignore, re-tagging, and deletion.
- **People management** with photo counts, global rename, merge, and delete.
- **Exact multi-person search** (`"mary"`, `"mary and paul"`, `"mary, paul"`, `"mary & paul"`).

## Architecture

| Component | Stack | Role |
|---|---|---|
| `UI/` | React, Vite, TypeScript, Tailwind CSS, Nginx | Web SPA; Nginx proxies `/api/` (and SSE) to `api-gateway` |
| `api-gateway/` | Go (Echo v5, Resty v2) | Single API entry point, JWT cookie validation, unbuffered media/SSE proxy |
| `auth/` | Go (Echo v5, MongoDB) | Users, bcrypt hashing, JWT access & rotating refresh tokens (`auth_db`) |
| `photo/` | Go (Echo v5, MongoDB, Qdrant, NATS) | Uploads, thumbnails, storage, faces, people, SSE hub (`photo_db`) |
| `face-scan/` | Go (Echo v5, NATS, Resty v2) | Consumes `photos.uploaded`, calls `face-detector`, publishes `photos.scanned` |
| `search/` | Go (Echo v5, MongoDB, NATS) | Event-projected read model & AND-intersection search (`search_db`) |
| `face-detector/` | Python (FastAPI, OpenCV YuNet + SFace) | Stateless CPU face detection & embedding extraction |
| `mongo` | MongoDB 7 | Isolated per-service databases initialized by `mongo-init` |
| `qdrant` | Qdrant v1.13 | Vector index (gRPC `:6334`) for k-NN face-recognition suggestions |
| `nats` | NATS JetStream 2.10 | Asynchronous event bus (`PHOTOS` stream) |

---

## Local Development & Testing

```bash
git clone https://github.com/3dev/aiPhotoViewer.git
cd aiPhotoViewer
make init-env   # creates .env with randomly generated secrets if missing
make up         # builds & starts all services (docker-compose.yml + docker-compose.dev.yml)
```

- Full app (containerized UI + backend): `http://localhost:8080`
- Dev loopback ports (only exposed by `docker-compose.dev.yml`, bound to `127.0.0.1`):
  - `api-gateway`: `127.0.0.1:8180`
  - `mongo`: `127.0.0.1:27018`
  - `nats`: `127.0.0.1:4223` (monitor: `127.0.0.1:8223`)
  - `qdrant`: `127.0.0.1:6333` (dashboard/HTTP), `127.0.0.1:6334` (gRPC)
- Hot-reload UI dev server:

  ```bash
  make dev-ui     # serves http://localhost:5180, proxying /api -> http://127.0.0.1:8180
  ```

### Running Tests

```bash
make test           # Go unit tests (-race -cover) across all 5 services
make test-frontend  # TypeScript/Vite build + Vitest
make test-detector  # Python pytest (runs locally or falls back to Docker)
make test-all       # Run all three suites
```

Stop local containers with `make down`.

---

## Home-Lab Deployment (No Source Files Required)

Requires Docker (or Podman) with Compose v2. Images are published to `ghcr.io/3dev/aiphoto-*` for `linux/amd64` and `linux/arm64`.

> **First-time GitHub setup note:** After the `Publish Images` GitHub Actions workflow runs for the first time, open your GitHub account/org **Packages** tab and set each `aiphoto-*` package's visibility to **Public** so `docker compose pull` works without `docker login`.

1. Download only the compose file and example env file (or paste `docker-compose.yml` directly into Portainer / Dockge):

   ```bash
   mkdir aiphoto && cd aiphoto
   curl -O https://raw.githubusercontent.com/3dev/aiPhotoViewer/main/docker-compose.yml
   curl -o .env https://raw.githubusercontent.com/3dev/aiPhotoViewer/main/.env.example
   ```

2. Edit `.env` and replace **all** placeholder secrets (`JWT_SECRET`, `MONGO_ROOT_PASS`, `AUTH_MONGO_PASS`, `PHOTO_MONGO_PASS`, `SEARCH_MONGO_PASS`). You can generate values with:

   ```bash
   openssl rand -hex 32
   ```

3. Start the stack:

   ```bash
   docker compose up -d
   ```

4. Open `http://<server-ip>:8080`. Only the `ui` port (`UI_HOST_PORT`, default `8080`) is exposed; MongoDB, NATS, and all backend microservices stay on the internal Docker network.

### Updating

```bash
docker compose pull && docker compose up -d
```

Pin a specific release by setting `IMAGE_TAG=v1.0.0` (or a commit SHA) in `.env`.

### HTTPS / Reverse Proxy

When running behind Caddy, Traefik, Nginx Proxy Manager, or Cloudflare Tunnel:

1. Set `COOKIE_SECURE=true` in `.env` and recreate the `auth` container (`docker compose up -d auth`).
2. Proxy your domain to `http://<host>:8080`.
3. If your reverse proxy buffers responses, disable buffering on `/api/photos/events` (for live SSE updates) and raise the max upload body size to at least `110M`:
   - **Nginx**: `proxy_buffering off; proxy_read_timeout 3600s;` on `/api/photos/events` and `client_max_body_size 110M;`
   - **Caddy**: works out of the box with `reverse_proxy <host>:8080`

### Storage & Backups

By default, `docker-compose.yml` uses named Docker volumes:

- `photo_storage` — normalized photos and thumbnails
- `mongo_data` — `auth_db`, `photo_db`, and `search_db` (source of truth)
- `qdrant_data` — face embedding vector index (automatically rebuilt from `photo_db` on startup if empty/missing)
- `nats_data` — JetStream state

To store photos or databases on a host/NAS path instead, replace the volume mounts in `docker-compose.yml` (e.g., `/mnt/nas/aiphoto/photos:/data/photos` on both `photo` and `face-scan`, and `/mnt/nas/aiphoto/mongo:/data/db` on `mongo`).

---

## Running Without Docker (Bare Metal / `systemd`)

Docker Compose is recommended, but every component runs natively on Linux:

1. **MongoDB 7**: start `mongod` and initialize the 3 isolated databases/users using [infra/mongo/init-dbs.js](infra/mongo/init-dbs.js) (`AUTH_MONGO_PASS`, `PHOTO_MONGO_PASS`, `SEARCH_MONGO_PASS`).
2. **NATS Server**: run `nats-server -js -sd /var/lib/nats/jetstream`.
3. **Qdrant** *(optional for face suggestions)*: run `qdrant` (default gRPC `:6334`) and set `QDRANT_HOST=127.0.0.1` for `photo`.
4. **Face Detector**: install Python 3.12 + `face-detector/requirements.txt`, download the pinned YuNet & SFace `.onnx` models from `face-detector/Dockerfile`, and run `uvicorn app.main:app --host 127.0.0.1 --port 8085`.
5. **Go services**: build each module independently (`GOWORK=off go build -o <bin> ./main.go`) and run with its `config/config.yaml` and environment variables (`MONGO_URI`, `JWT_SECRET`, `NATS_URL`, `QDRANT_HOST`, `STORAGE_ROOT`, `DETECTOR_URL`, etc.).
6. **UI**: run `cd UI && npm ci && npm run build`, serve `UI/dist/` with Nginx/Caddy using the proxy rules from `UI/nginx.conf`.

## License

MIT — see [LICENSE](LICENSE).
