FROM golang:1.23-alpine AS builder
WORKDIR /app
COPY go.mod .
COPY main.go .
RUN CGO_ENABLED=0 GOOS=linux go build -o carrier-simulator .

FROM scratch
COPY --from=builder /app/carrier-simulator /carrier-simulator
EXPOSE 2775 8080
ENTRYPOINT ["/carrier-simulator"]
