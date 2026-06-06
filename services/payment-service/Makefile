IMAGE := smshub/payment-service

.PHONY: build up down logs
build:
	docker build -t $(IMAGE):local .

up:
	docker compose -f ../../docker-compose.local.yml --profile billing up -d --build payment-service

down:
	docker compose -f ../../docker-compose.local.yml --profile billing down

logs:
	docker compose -f ../../docker-compose.local.yml logs -f payment-service
