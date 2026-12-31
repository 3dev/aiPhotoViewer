# Face Scan Worker

Stateless Go worker consuming `photos.uploaded` from NATS JetStream, reading EXIF-normalized images from the shared `photo_storage` volume (read-only), calling the Python `face-detector` sidecar via Resty, and publishing `photos.scanned`.
