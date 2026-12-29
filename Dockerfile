# syntax=docker/dockerfile:1

# ---- 1. web UI ---------------------------------------------------------------
FROM --platform=$BUILDPLATFORM node:26-slim AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# ---- 2. Go binary --------------------------------------------------------------
FROM --platform=$BUILDPLATFORM golang:1.27-trixie AS build
ARG TARGETOS
ARG TARGETARCH
ARG VERSION=dev
ARG COMMIT=""
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /src/web/build ./web/build
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}" \
    -o /out/ciganskatorba ./cmd/ciganskatorba

# ---- 3. runtime with the toolbox -----------------------------------------------
FROM denoland/deno:bin-2.9.10 AS deno

FROM python:3.14-slim-trixie
ARG VERSION=dev
ARG COMMIT=""
LABEL org.opencontainers.image.title="CiganskaTorba" \
      org.opencontainers.image.description="Self-hosted web app that wraps download scripts and remembers what was downloaded" \
      org.opencontainers.image.source="https://github.com/MrNechev/CiganskaTorba" \
      org.opencontainers.image.licenses="MIT" \
      org.opencontainers.image.version="${VERSION}" \
      org.opencontainers.image.revision="${COMMIT}"

# hadolint ignore=DL3008
RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      ffmpeg libimage-exiftool-perl imagemagick libheif-examples jq curl ca-certificates tini \
 && rm -rf /var/lib/apt/lists/*

COPY --from=deno /deno /usr/local/bin/deno
COPY toolbox/requirements.txt /app/toolbox/requirements.txt
RUN pip install --no-cache-dir --root-user-action=ignore -r /app/toolbox/requirements.txt

COPY --from=build /out/ciganskatorba /usr/local/bin/ciganskatorba
COPY tools/builtin /app/tools/builtin

# /config: app state. /data/*: one root per mounted directory.
RUN mkdir -p /config /data && chmod 0777 /config
ENV CT_CONFIG_DIR=/config \
    CT_DATA_DIR=/data \
    CT_BUILTIN_TOOLS_DIR=/app/tools/builtin \
    CT_PORT=8080 \
    HOME=/config/home \
    PYTHONUNBUFFERED=1 \
    PYTHONDONTWRITEBYTECODE=1

# Runs as the compose `user:` (PUID:PGID); this is only the fallback.
USER 1000:1000
EXPOSE 8080
VOLUME ["/config"]
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 CMD ["ciganskatorba", "healthcheck"]
ENTRYPOINT ["tini", "--", "ciganskatorba"]
CMD ["serve"]
