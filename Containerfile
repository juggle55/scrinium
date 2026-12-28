# Scrinium container image: one static binary on distroless, ~20 MB.
# Build:  make container   (Podman, or Docker if there is only that)
#
# For another platform, such as a Raspberry Pi:  podman build --platform linux/arm64 .
# Both stages that run something run on the computer that builds, and Go compiles for the
# other one, so this needs no emulation. Keep it like that: no RUN in the last stage.

# --- 1. frontend --------------------------------------------------------------
FROM --platform=$BUILDPLATFORM docker.io/library/node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# --- 2. backend ---------------------------------------------------------------
FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
ARG VERSION=dev
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath \
      -ldflags "-s -w -X main.version=${VERSION}" \
      -o /out/scrinium ./cmd/scrinium \
 && mkdir -p /out/data /out/backups

# --- 3. runtime ---------------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot
# "source" connects the package on GitHub with this repository.
LABEL org.opencontainers.image.source="https://github.com/juggle55/scrinium" \
      org.opencontainers.image.title="Scrinium" \
      org.opencontainers.image.description="Self-hosted mail, calendar and contacts" \
      org.opencontainers.image.licenses="MIT"
COPY --from=build /out/scrinium /scrinium
# Owned by the nonroot user (65532) so a fresh named volume is writable.
COPY --from=build --chown=65532:65532 /out/data /data
COPY --from=build --chown=65532:65532 /out/backups /backups
ENV SCRINIUM_DATA_DIR=/data \
    SCRINIUM_LISTEN=:8080
VOLUME /data
EXPOSE 8080
USER nonroot:nonroot
# Docker uses this one. Podman ignores it in images of the OCI format, so the Quadlet unit sets it itself.
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/scrinium", "healthcheck"]
ENTRYPOINT ["/scrinium"]
