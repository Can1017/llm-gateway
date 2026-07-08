# SSE load test — run inside ark-infra Docker network (bypasses host port forwarding).
#
# Build:
#   docker build -f cmd/sse-loadtest/Dockerfile -t ark-sse-loadtest .
#
# Run (stack must be up):
#   docker compose --profile loadtest run --rm sse-loadtest -api-key sk-xxx -concurrency 500

FROM golang:1.24-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o sse-loadtest ./cmd/sse-loadtest

FROM alpine:3.21

RUN apk add --no-cache ca-certificates tzdata

COPY --from=builder /app/sse-loadtest /usr/local/bin/sse-loadtest
COPY cmd/sse-loadtest/example_request.json /etc/arkgateway/example_request.json

ENV GATEWAY_URL=http://nginx

ENTRYPOINT ["sse-loadtest"]
CMD ["-body-file", "/etc/arkgateway/example_request.json"]
