IMAGE   := smshub/metrics-aggregator
GO_IMG  := golang:1.23-alpine
WORKDIR := /workspace

.PHONY: tidy
tidy:
	docker run --rm \
	  -v "$(shell pwd):$(WORKDIR)" \
	  -w $(WORKDIR) \
	  $(GO_IMG) \
	  sh -c "go mod tidy"

.PHONY: vet
vet:
	docker run --rm \
	  -v "$(shell pwd):$(WORKDIR)" \
	  -w $(WORKDIR) \
	  $(GO_IMG) \
	  sh -c "go mod tidy && go vet ./..."

.PHONY: test
test:
	docker run --rm \
	  -v "$(shell pwd):$(WORKDIR)" \
	  -w $(WORKDIR) \
	  $(GO_IMG) \
	  sh -c "go mod tidy && go test ./..."

.PHONY: build
build:
	docker build -t $(IMAGE):local .

.PHONY: up
up:
	docker compose -f ../../docker-compose.local.yml --profile core up -d --build metrics-aggregator

.PHONY: down
down:
	docker compose -f ../../docker-compose.local.yml --profile core down

.PHONY: logs
logs:
	docker compose -f ../../docker-compose.local.yml logs -f metrics-aggregator
