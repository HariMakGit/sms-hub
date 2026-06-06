FROM smshub/go-builder:1.23-alpine AS builder
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -mod=vendor -ldflags="-s -w" -o /whatsapp-gateway ./cmd/whatsapp-gateway

FROM alpine:3
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /whatsapp-gateway /whatsapp-gateway
EXPOSE 8080
ENTRYPOINT ["/whatsapp-gateway"]