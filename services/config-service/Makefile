IMAGE := smshub/config-service

.PHONY: build
build:
	docker build -t $(IMAGE):local .

.PHONY: up
up:
	docker compose -f ../../docker-compose.local.yml --profile core up -d --build config-service

.PHONY: down
down:
	docker compose -f ../../docker-compose.local.yml --profile core down
