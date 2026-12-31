# Search Service

Consumes photo & person lifecycle events from NATS JetStream (`photos.tagged`, `photos.deleted`, `photos.person.renamed`, `photos.person.merged`) and maintains idempotent search read-models in MongoDB (`search_db`).

Serves exact-person case-insensitive AND-intersection search (`GET /api/search?q=mary+and+paul`) and prefix autocomplete (`GET /api/search/people?prefix=ma`).
