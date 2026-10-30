# Multi-stage build producing a static mcp-obsidian image: linux/arm64 on
# the Pi, where pcloud-infra's pi5-apps compose stack builds it for the
# scoped vault doors; host arch for `make image`.
#
# The image carries the binary and nothing else. Every knob comes from the
# runtime environment (docs/env-vars.md); mount the vault at /vault.
FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
# Static (CGO off), stripped, no build paths. The version lands in both
# `-version` and the serverInfo / healthz the transports report.
RUN CGO_ENABLED=0 go build -trimpath \
      -ldflags "-s -w -X main.Version=${VERSION} -X github.com/sahaand/mcp-obsidian-go/internal/mcpserver.Version=${VERSION}" \
      -o /out/mcp-obsidian ./cmd/mcp-obsidian

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/mcp-obsidian /usr/local/bin/mcp-obsidian
# Only the mount point is preset. Transport, bind and token stay explicit:
# left unset, the server speaks stdio, and the http transport binds the
# container's own loopback, so a bare `docker run` exposes nothing.
ENV OBSIDIAN_VAULT_PATH=/vault
EXPOSE 22360
USER nonroot:nonroot
# An empty -env-file skips the .env lookup: config comes from the
# container environment only.
ENTRYPOINT ["/usr/local/bin/mcp-obsidian", "-env-file", ""]
