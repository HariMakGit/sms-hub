FROM smshub/go-builder:1.23-alpine AS builder
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -mod=vendor -ldflags="-s -w" -o /diameter-gateway ./cmd/diameter-gateway

FROM alpine:3
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /diameter-gateway /diameter-gateway
EXPOSE 3868 8080
ENTRYPOINT ["/diameter-gateway"]