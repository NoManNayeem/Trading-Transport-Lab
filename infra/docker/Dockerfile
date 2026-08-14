# Multi-stage build for the Go binaries (gateway, ttl, loadgen). The runtime
# image includes iproute2 so `tc`/`netem` and `ip netns` work when the container
# is run privileged with NET_ADMIN (PRD §21-24; netem host = privileged Docker).
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/gateway ./services/gateway \
 && CGO_ENABLED=0 go build -o /out/ttl ./cmd/ttl \
 && CGO_ENABLED=0 go build -o /out/loadgen ./services/loadgen

FROM debian:trixie-slim
RUN apt-get update && apt-get install -y --no-install-recommends \
      iproute2 iputils-ping ca-certificates \
 && rm -rf /var/lib/apt/lists/*
WORKDIR /app
COPY --from=build /out/gateway /out/ttl /out/loadgen /usr/local/bin/
COPY experiments /app/experiments
# Certs and data are bind-mounted at runtime (see docker-compose.yml).
EXPOSE 8080 8443/udp
CMD ["gateway"]
