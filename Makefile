SERVICES := api-gateway auth photo face-scan search
FRONTEND_DIR := UI
COMPOSE_DEV := docker compose -f docker-compose.yml -f docker-compose.dev.yml

.PHONY: init-env up up-prod down build dev-ui test coverage test-detector test-frontend test-all

init-env:
	@if [ -f .env ]; then \
		echo ".env already exists; leaving it untouched."; \
	else \
		python3 -c 'import pathlib, secrets; \
		txt = pathlib.Path(".env.example").read_text(); \
		repl = { \
			"dev-only-super-secret-jwt-key-change-me-at-least-32-bytes": secrets.token_hex(32), \
			"rootpass-dev-change-me": secrets.token_hex(24), \
			"authpass-dev-change-me": secrets.token_hex(24), \
			"photopass-dev-change-me": secrets.token_hex(24), \
			"searchpass-dev-change-me": secrets.token_hex(24), \
		}; \
		[txt := txt.replace(k, v) for k, v in repl.items()]; \
		pathlib.Path(".env").write_text(txt); \
		print("Created .env with randomly generated secrets.")'; \
	fi

up:
	$(COMPOSE_DEV) up --build -d

up-prod:
	docker compose up -d

down:
	$(COMPOSE_DEV) down

build:
	$(COMPOSE_DEV) build

dev-ui:
	cd $(FRONTEND_DIR) && npm run dev

test:
	@for svc in $(SERVICES); do \
		echo "=== Testing $$svc ==="; \
		(cd $$svc && go test -race -cover ./...) || exit 1; \
	done

coverage:
	@for svc in $(SERVICES); do \
		echo "=== Coverage $$svc ==="; \
		(cd $$svc && go test -coverprofile=/tmp/$$svc.cover ./... && go tool cover -func=/tmp/$$svc.cover | tail -n 5) || exit 1; \
	done

test-detector:
	@if command -v pytest >/dev/null 2>&1; then \
		cd face-detector && pytest; \
	else \
		echo "Local pytest not found; running in Docker..."; \
		docker build -t aiphoto-face-detector-test face-detector && \
		docker run --rm -v "$(CURDIR)/face-detector/tests:/app/tests:ro" aiphoto-face-detector-test python -m pytest; \
	fi

test-frontend:
	cd $(FRONTEND_DIR) && npm run build && npm test

test-all: test test-detector test-frontend
