FROM smshub/go-builder:1.23-alpine AS builder
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -mod=vendor -ldflags="-s -w" -o /telegram-gateway ./cmd/telegram-gateway

FROM alpine:3
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /telegram-gateway /telegram-gateway
EXPOSE 8080
ENTRYPOINT ["/telegram-gateway"]