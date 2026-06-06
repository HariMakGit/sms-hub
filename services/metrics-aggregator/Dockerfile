FROM smshub/go-builder:1.23-alpine AS builder
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -mod=vendor -ldflags="-s -w" -o /metrics-aggregator ./cmd/metrics-aggregator

FROM alpine:3
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /metrics-aggregator /metrics-aggregator
EXPOSE 8080
ENTRYPOINT ["/metrics-aggregator"]