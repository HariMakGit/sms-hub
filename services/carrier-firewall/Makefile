.PHONY: tidy vet test build up down logs

SERVICE   = carrier-firewall
IMAGE     = smshub/$(SERVICE):local
COMPOSE   = docker compose -f ../../docker-compose.local.yml
PROFILE   = full-local

tidy:
	docker run --rm -v "$(CURDIR):/workspace" -w /workspace golang:1.23-alpine sh -c "go mod tidy"

vet: tidy
	docker run --rm -v "$(CURDIR):/workspace" -w /workspace golang:1.23-alpine sh -c "go mod tidy && go vet ./..."

test: tidy
	docker run --rm -v "$(CURDIR):/workspace" -w /workspace golang:1.23-alpine sh -c "go mod tidy && go test ./..."

build:
	docker build -t $(IMAGE) .

up: build
	$(COMPOSE) --profile $(PROFILE) up -d --build $(SERVICE)

down:
	$(COMPOSE) down

logs:
	$(COMPOSE) logs -f $(SERVICE)
