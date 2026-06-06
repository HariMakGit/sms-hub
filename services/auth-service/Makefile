IMAGE := smshub/auth-service

.PHONY: build
build:
	docker build -t $(IMAGE):local .

.PHONY: up
up:
	docker compose -f ../../docker-compose.local.yml --profile portal up -d --build auth-service

.PHONY: down
down:
	docker compose -f ../../docker-compose.local.yml --profile portal down
