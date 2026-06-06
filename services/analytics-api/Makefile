IMAGE := smshub/analytics-api
.PHONY: build up down logs
build:
	docker build -t $(IMAGE):local .
up:
	docker compose -f ../../docker-compose.local.yml --profile billing up -d --build analytics-api
down:
	docker compose -f ../../docker-compose.local.yml --profile billing down
logs:
	docker compose -f ../../docker-compose.local.yml logs -f analytics-api
