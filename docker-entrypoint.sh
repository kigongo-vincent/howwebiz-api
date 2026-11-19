#!/bin/sh
# Production entrypoint: Redis and the API in one container.
#
# Redis is a cache only (no persistence, nothing written to disk) on
# loopback, so nothing outside the container can reach it and no password
# is needed. Its address is fixed here: whatever the env file says, prod
# talks to this Redis. If it ever
# exits it is restarted; meanwhile the API serves uncached.
set -eu

REDIS_PORT=6379
# REDIS_MAXMEMORY caps the cache (default 48mb; 128mb with LOW_MEMORY=false).
# REDIS_ENABLED=false runs no Redis at all: the API serves uncached.
LOW="$(printf '%s' "${LOW_MEMORY:-true}" | tr 'A-Z' 'a-z')"
if [ "$LOW" = "true" ] || [ "$LOW" = "1" ]; then
  REDIS_MAXMEMORY="${REDIS_MAXMEMORY:-48mb}"
else
  REDIS_MAXMEMORY="${REDIS_MAXMEMORY:-128mb}"
fi
export REDIS_MAXMEMORY

case "$(printf '%s' "${REDIS_ENABLED:-true}" | tr 'A-Z' 'a-z')" in
  false|0|no|off)
    echo "redis: disabled (REDIS_ENABLED=false), serving uncached" >&2
    export REDIS_ENABLED=false
    exec ./main
    ;;
esac

(
  while true; do
    redis-server \
      --bind 127.0.0.1 --port "$REDIS_PORT" --protected-mode yes \
      --save "" --appendonly no \
      --maxmemory "$REDIS_MAXMEMORY" --maxmemory-policy allkeys-lru \
      --loglevel warning
    echo "redis exited ($?), restarting in 1s" >&2
    sleep 1
  done
) &

export REDIS_ENABLED=true
export REDIS_ADDR="127.0.0.1:${REDIS_PORT}"
exec ./main
