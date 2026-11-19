# Build stages
FROM golang:1.26.4-alpine AS builder

WORKDIR /app

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source code
COPY . .

# Build the application
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o main .

# Final stage
FROM alpine:latest

# redis is the in-container cache (see docker-entrypoint.sh); tini is PID 1
# so signals reach the API and exited children are reaped. Nothing else:
# the image shares the host's disk with other containers.
RUN apk --no-cache add ca-certificates redis tini

WORKDIR /root/

# Copy the binary from builder
COPY --from=builder /app/main .
COPY docker-entrypoint.sh /docker-entrypoint.sh

# Heap target: set by the API from the container's --memory limit, less
# Redis (base.SetMemoryLimit). GOMEMLIMIT in the env file overrides it.

EXPOSE 3000

# Marks the container unhealthy when the API or its database stops answering
HEALTHCHECK --interval=30s --timeout=5s --start-period=180s --retries=3 \
  CMD wget -qO- "http://127.0.0.1:${PORT:-3000}/api/v1/health" >/dev/null || exit 1

# Redis + the API (-g: a stop signal reaches both)
ENTRYPOINT ["/sbin/tini", "-g", "--", "/docker-entrypoint.sh"]