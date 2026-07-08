# ArkGateway Go Edge Gateway — Multi-stage Docker build
#
# Build:
#   docker build -t ark-gateway:latest -f gateway/Dockerfile gateway/
#
# Run (standalone):
#   docker run -e REDIS_HOST=redis -e KAFKA_BOOTSTRAP_SERVERS=kafka:29092 ark-gateway:latest

FROM golang:1.24-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o gateway ./cmd/gateway

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata curl
COPY --from=builder /app/gateway /usr/local/bin/gateway

ENV GATEWAY_ADDR=:9081
EXPOSE 9081

HEALTHCHECK --interval=10s --timeout=3s --retries=3 \
  CMD curl -f http://localhost:9081/health || exit 1

ENTRYPOINT ["gateway"]
