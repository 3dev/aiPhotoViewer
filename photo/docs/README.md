# Photo Service

Manages batch photo uploads (JPEG/PNG/WebP, max 20 MB), original-quality file storage with on-demand EXIF-normalized scan copies, thumbnail generation, local filesystem storage, face bounding boxes, tagging/ignoring, manual face boxes, Qdrant k-NN face-recognition suggestions, People CRUD (rename & merge), private media streaming, SSE scan-update streams, and NATS JetStream event publishing/consuming (`photos.scanned`).
