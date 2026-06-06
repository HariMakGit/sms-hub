FROM smshub/go-builder:1.23-alpine AS builder
WORKDIR /src
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -mod=vendor -ldflags="-s -w" -o /ss7-gateway ./cmd/ss7-gateway

FROM alpine:3
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=builder /ss7-gateway /ss7-gateway
EXPOSE 2905 8080
ENTRYPOINT ["/ss7-gateway"]