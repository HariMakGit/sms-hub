IMAGE   := smshub/smpp-gateway
GO_IMG  := golang:1.23-alpine
WORKDIR := /workspace

# Run go mod tidy inside a throw-away Go container (no local Go needed).
.PHONY: tidy
tidy:
	docker run --rm \
	  -v "$(shell pwd):$(WORKDIR)" \
	  -w $(WORKDIR) \
	  $(GO_IMG) \
	  sh -c "go mod tidy"

# Run go vet inside a throw-away Go container.
.PHONY: vet
vet:
	docker run --rm \
	  -v "$(shell pwd):$(WORKDIR)" \
	  -w $(WORKDIR) \
	  $(GO_IMG) \
	  sh -c "go mod tidy && go vet ./..."

# Run tests inside a throw-away Go container.
.PHONY: test
test:
	docker run --rm \
	  -v "$(shell pwd):$(WORKDIR)" \
	  -w $(WORKDIR) \
	  $(GO_IMG) \
	  sh -c "go mod tidy && go test ./..."

# Build the Docker image locally.
.PHONY: build
build:
	docker build -t $(IMAGE):local .

# Start core infra + smpp-gateway.
.PHONY: up
up:
	docker compose -f ../../docker-compose.local.yml --profile core up -d --build smpp-gateway

.PHONY: down
down:
	docker compose -f ../../docker-compose.local.yml --profile core down

.PHONY: logs
logs:
	docker compose -f ../../docker-compose.local.yml logs -f smpp-gateway
