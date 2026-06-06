IMAGE := smshub/noc-backend
.PHONY: build up down logs
build:
	docker build -t $(IMAGE):local .
up:
	docker compose -f ../../docker-compose.local.yml --profile security up -d --build noc-backend
down:
	docker compose -f ../../docker-compose.local.yml --profile security down
logs:
	docker compose -f ../../docker-compose.local.yml logs -f noc-backend
