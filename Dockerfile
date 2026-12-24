# The build stage runs on the host platform and cross-compiles for the target,
# so a multi-arch release never emulates the Go toolchain.
FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.26-alpine AS build

WORKDIR /src
COPY daemon/go.mod daemon/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY daemon/ ./
ARG VERSION=dev
ARG BUILD_TIMESTAMP=""
ARG TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION} -X main.buildTimestamp=${BUILD_TIMESTAMP}" -o /yantr .

# Runtime: the agent talks to the host's Podman daemon over a mounted socket,
# so it only needs the CLI (plus a compose provider) - Alpine keeps this thin.
# The node image contains no relay server; relays are external Rabta URLs
# configured from the panel.
FROM docker.io/library/alpine:latest

RUN apk add --no-cache podman podman-compose ca-certificates \
    && mkdir -p /etc/containers /data \
    && printf '[engine]\nremote = true\nactive_service = "host"\n\n[engine.service_destinations.host]\nuri = "unix:///run/podman/podman.sock"\n' > /etc/containers/containers.conf

COPY --from=build /yantr /usr/local/bin/yantr

# PUBLIC_KEY is required (-e PUBLIC_KEY=<panel hex>). On first boot, pass the
# panel's relay list in BOOTSTRAP_NODES (comma-separated URLs); after that the
# panel owns the list and syncs it into /data/relays.json. The host rootless
# Podman socket is mounted at /run/podman/podman.sock by install.sh, which also
# passes its host path as HOST_PODMAN_SOCKET for template socket mounts.

EXPOSE 2468
ENTRYPOINT ["/usr/local/bin/yantr"]
