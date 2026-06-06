IMAGE := smshub/mnp-service

.PHONY: build
build:
	docker build -t $(IMAGE):local .

.PHONY: up
up:
	docker compose -f ../../docker-compose.local.yml --profile billing up -d --build mnp-service

.PHONY: down
down:
	docker compose -f ../../docker-compose.local.yml --profile billing down

.PHONY: logs
logs:
	docker compose -f ../../docker-compose.local.yml logs -f mnp-service
