# Scrinium container image: one static binary on distroless, ~20 MB.
# Build:  podman build -t localhost/scrinium:dev .

# --- 1. frontend --------------------------------------------------------------
FROM docker.io/library/node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json* ./
# Switch to plain `npm ci` once package-lock.json is committed.
RUN if [ -f package-lock.json ]; then npm ci; else npm install; fi
COPY web/ ./
RUN npm run build

# --- 2. backend ---------------------------------------------------------------
FROM docker.io/library/golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
COPY --from=web /src/web/dist ./web/dist
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath \
      -ldflags "-s -w -X main.version=${VERSION}" \
      -o /out/scrinium ./cmd/scrinium \
 && mkdir -p /out/data

# --- 3. runtime ---------------------------------------------------------------
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/scrinium /scrinium
# Owned by the nonroot user (65532) so a fresh named volume is writable.
COPY --from=build --chown=65532:65532 /out/data /data
ENV SCRINIUM_DATA_DIR=/data \
    SCRINIUM_LISTEN=:8080
VOLUME /data
EXPOSE 8080
USER nonroot:nonroot
# Docker-format images only; Podman Quadlet sets HealthCmd itself.
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/scrinium", "healthcheck"]
ENTRYPOINT ["/scrinium"]
