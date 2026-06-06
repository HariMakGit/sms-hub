IMAGE := smshub/short-code-manager

.PHONY: build
build:
	docker build -t $(IMAGE):local .

.PHONY: up
up:
	docker compose -f ../../docker-compose.local.yml --profile core up -d --build short-code-manager

.PHONY: down
down:
	docker compose -f ../../docker-compose.local.yml --profile core down

.PHONY: logs
logs:
	docker compose -f ../../docker-compose.local.yml logs -f short-code-manager
