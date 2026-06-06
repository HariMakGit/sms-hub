FROM smshub/go-builder:1.23-alpine AS builder
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -mod=vendor -ldflags="-s -w" -o /sandbox-service ./cmd/sandbox-service

FROM alpine:3
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /sandbox-service /sandbox-service
EXPOSE 2777 8080
ENTRYPOINT ["/sandbox-service"]