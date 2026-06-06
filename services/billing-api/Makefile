IMAGE := smshub/billing-api

.PHONY: build
build:
	docker build -t $(IMAGE):local .

.PHONY: up
up:
	docker compose -f ../../docker-compose.local.yml --profile billing up -d --build billing-api

.PHONY: down
down:
	docker compose -f ../../docker-compose.local.yml --profile billing down
