FROM smshub/go-builder:1.23-alpine AS builder
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -mod=vendor -ldflags="-s -w" -o /carrier-firewall ./cmd/carrier-firewall

FROM alpine:3
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /carrier-firewall /carrier-firewall
EXPOSE 8080
ENTRYPOINT ["/carrier-firewall"]