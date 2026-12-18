# The build stage runs on the host platform and cross-compiles for the target,
# so a multi-arch release never emulates the Go toolchain.
FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.26-alpine AS build

WORKDIR /src
COPY core/go.mod core/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY core/ ./
ARG VERSION=dev
ARG TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /yantr .

# Rabta is a static Rust relay distributed as GitHub release binaries; fetch
# the target architecture and verify it against the release's SHA256SUMS.
FROM --platform=$BUILDPLATFORM alpine:latest AS rabta
ARG TARGETARCH
RUN apk add --no-cache ca-certificates curl \
    && base="https://github.com/besoeasy/rabta/releases/download/0.0.1" \
    && curl -fsSL "$base/SHA256SUMS" -o /tmp/SHA256SUMS \
    && curl -fsSL "$base/rabta-linux-${TARGETARCH}" -o "/tmp/rabta-linux-${TARGETARCH}" \
    && (cd /tmp && grep " rabta-linux-${TARGETARCH}$" SHA256SUMS | sha256sum -c -) \
    && install -m 0755 "/tmp/rabta-linux-${TARGETARCH}" /rabta

# Runtime: the agent talks to the host's Podman daemon over a mounted socket,
# so it only needs the CLI (plus a compose provider) - Alpine keeps this thin.
FROM docker.io/library/alpine:latest

RUN apk add --no-cache podman podman-compose ca-certificates \
    && mkdir -p /etc/containers /data \
    && printf '[engine]\nremote = true\nactive_service = "host"\n\n[engine.service_destinations.host]\nuri = "unix:///run/podman/podman.sock"\n' > /etc/containers/containers.conf

COPY --from=build /yantr /usr/local/bin/yantr
COPY --from=rabta /rabta /usr/local/bin/rabta
COPY --chmod=0755 docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh

# RABTA is required: pass one or more comma-separated relay URLs at runtime
# (for example -e RABTA=https://rabta.space). Without it yantr logs the
# missing setting and exits cleanly. The bundled relay's only configurable
# setting is RABTA_PORT; its data dir and storage budget are fixed.
ENV CONTAINER_HOST=unix:///run/podman/podman.sock \
    PODMAN_HOST=unix:///run/podman/podman.sock \
    PODMAN_SOCKET=/run/podman/podman.sock \
    DATA=/data \
    PORT=2468 \
    RABTA_PORT=2469

EXPOSE 2468 2469
# Tini-free supervision in a tiny POSIX shell script: starts both Rabta and
# yantr, forwards signals, and stops the sibling when either exits.
ENTRYPOINT ["/usr/local/bin/docker-entrypoint.sh"]
