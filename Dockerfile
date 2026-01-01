# Multi-stage build producing a single static binary on an empty base image.
#
# The COPY --from=ui in the api stage must come BEFORE go build. //go:embed
# resolves at compile time, so getting that order wrong produces an image that
# builds cleanly and serves a 404 on its front page.
#
# Base images are pinned by digest, not tag. A tag is a moving pointer, so
# a tag alone makes builds unreproducible and leaves nothing to audit if an
# upstream image is ever compromised. The tag is kept beside the digest so it is
# readable, and .github/dependabot.yml raises PRs to refresh it.

# ---- build the SPA ---------------------------------------------------------
FROM node:24-alpine@sha256:ebfe2f90462722a7a4de65e91990e97fe0d401c70e0e762c5b53302f905ec1c1 AS ui

WORKDIR /src/frontend

# Manifests first, so the dependency layer caches independently of source
# changes — editing a .vue file should not trigger a reinstall.
COPY frontend/package.json frontend/package-lock.json* ./
RUN npm ci

COPY frontend/ ./
# Vite is configured with outDir ../build/spa, so this writes to /src/build/spa.
RUN npm run build

# ---- build the Go binary ---------------------------------------------------
FROM golang:1.27-alpine@sha256:4cb7ac979db5fcc41cae44b2227ba5ab8a51e8807f40d9ba4dee20a0ad960b5b AS api

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

# The handoff. Must precede go build.
COPY --from=ui /src/build/spa ./build/spa

ARG VERSION=dev
# CGO_ENABLED=0 produces a fully static binary, which is what makes the empty
# runtime stage possible.
RUN CGO_ENABLED=0 GOOS=linux go build \
      -trimpath \
      -ldflags "-s -w -X main.Version=${VERSION}" \
      -o /out/netboot .

# ---- assemble the runtime filesystem --------------------------------------
#
# Everything the binary needs from a base image, and nothing else: CA
# certificates, a passwd entry, a writable /tmp, and a data directory.
FROM golang:1.27-alpine@sha256:4cb7ac979db5fcc41cae44b2227ba5ab8a51e8807f40d9ba4dee20a0ad960b5b AS rootfs

RUN apk add --no-cache ca-certificates

RUN set -eux; \
    mkdir -p /rootfs/etc/ssl/certs; \
    cp /etc/ssl/certs/ca-certificates.crt /rootfs/etc/ssl/certs/; \
    # 65532 is the conventional "nonroot" id, matching distroless, so volume
    # permissions set up for a distroless image keep working.
    echo 'nonroot:x:65532:65532:nonroot:/home/nonroot:/sbin/nologin' > /rootfs/etc/passwd; \
    echo 'nonroot:x:65532:' > /rootfs/etc/group; \
    # os.TempDir() returns /tmp unconditionally, and SQLite writes temp files
    # there. Without it both fail at runtime rather than at start.
    mkdir -m 1777 /rootfs/tmp; \
    mkdir -p /rootfs/data /rootfs/home/nonroot; \
    chown 65532:65532 /rootfs/data; \
    chown -R 65532:65532 /rootfs/home/nonroot

# ---- runtime ---------------------------------------------------------------
FROM scratch

ARG VERSION=dev
LABEL org.opencontainers.image.title="Netboot" \
      org.opencontainers.image.description="network boot and unattended installs for bare metal and virtual machines" \
      org.opencontainers.image.source="https://github.com/gonetboot/netboot" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.version="${VERSION}"

COPY --from=rootfs /rootfs/ /
COPY --from=api /out/netboot /netboot

# Numeric rather than a name, so Kubernetes' runAsNonRoot admission check can
# verify the image runs unprivileged without resolving /etc/passwd.
USER 65532:65532

WORKDIR /data
VOLUME ["/data"]

EXPOSE 8080

# The binary checks itself, because there is nothing else in here to do it
# with. Kubernetes should use an httpGet probe instead.
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --retries=3 \
    CMD ["/netboot", "healthcheck"]

# Defaults chosen so `docker run gonetboot/netboot` works with no arguments. ADDR binds
# every interface because a container's own address is not knowable in
# advance; DB_NAME points at the writable /data volume.
ENV APP_ENV=production \
    ADDR=0.0.0.0:8080 \
    LOG_FORMAT=json \
    HOME=/home/nonroot

ENV DB_DRIVER=sqlite \
    DB_NAME=/data/netboot.db


ENTRYPOINT ["/netboot"]
