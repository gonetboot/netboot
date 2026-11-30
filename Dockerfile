# One static binary on an image with nothing else in it.
#
# The images this is built with are pinned by what is in them, because a tag can be moved.
# Dependabot asks for the next one. Both run on the processor of the computer that builds, also when
# the image is for another: Go compiles for all of them, and none has to be emulated.

# ---- the interface ------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS ui
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
# One of its pages is the reference of the API.
COPY docs/api.md /src/docs/
RUN npm run build

# ---- the server ---------------------------------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS server
RUN apk add --no-cache ca-certificates libcap
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# Before the server is compiled, which takes them in: the interface, and what Windows PE
# fetches files with.
COPY --from=ui /src/build/spa ./build/spa
RUN for arch in amd64:x86_64 arm64:aarch64; do \
      CGO_ENABLED=0 GOOS=windows GOARCH="${arch%:*}" go build -trimpath -ldflags "-s -w" \
        -o "build/winpe/netboot-fetch-${arch#*:}.exe" ./cmd/netboot-fetch || exit 1; \
    done
ARG VERSION=dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath -ldflags "-s -w -X main.Version=${VERSION}" \
      -o /out/netboot .
# Machines ask on ports 67 and 69, which take this when it is not root that listens there. The
# file has to have it, because there is nothing in the image to hand it on. So a container that
# is denied every capability does not start: it needs NET_BIND_SERVICE, which it has by default.
RUN setcap cap_net_bind_service=+ep /out/netboot

# What a program expects to find around it. 65532 is what such images call nobody in
# particular, so a volume made for another one of them fits.
RUN mkdir -p /root-of-it/etc/ssl/certs /root-of-it/data /root-of-it/tmp \
 && cp /etc/ssl/certs/ca-certificates.crt /root-of-it/etc/ssl/certs/ \
 && echo 'netboot:x:65532:65532::/data:/sbin/nologin' > /root-of-it/etc/passwd \
 && echo 'netboot:x:65532:' > /root-of-it/etc/group \
 && chmod 1777 /root-of-it/tmp \
 && chown 65532:65532 /root-of-it/data
# Whose work all of it is. Nobody can look around in here, but `docker cp` gets it out.
RUN mkdir /root-of-it/licenses \
 && cp LICENSE NOTICE /root-of-it/licenses/ \
 && scripts/licenses.sh "linux/${TARGETARCH}" > /root-of-it/licenses/THIRD-PARTY-LICENSES.txt

# ---- what is shipped ----------------------------------------------------------------------
FROM scratch
ARG VERSION=dev
LABEL org.opencontainers.image.title="Netboot" \
      org.opencontainers.image.description="Boots and installs Linux and Windows over the network, on bare metal and virtual machines." \
      org.opencontainers.image.source="https://github.com/gonetboot/netboot" \
      org.opencontainers.image.licenses="Apache-2.0" \
      org.opencontainers.image.version="${VERSION}"
COPY --from=server /root-of-it/ /
COPY --from=server /out/netboot /netboot

# By number, because Kubernetes cannot tell from a name that this is not root.
USER 65532:65532
WORKDIR /data
VOLUME ["/data"]
ENV HOME=/data DATA_DIR=/data LOG_FORMAT=json
# HTTP, and what machines ask before that: DHCP, TFTP, and DHCP once more beside another server.
EXPOSE 8080 443 67/udp 69/udp 4011/udp

# Asked by the program itself: there is no other in here.
HEALTHCHECK --interval=30s --timeout=6s --start-period=30s CMD ["/netboot", "healthcheck"]
ENTRYPOINT ["/netboot"]
