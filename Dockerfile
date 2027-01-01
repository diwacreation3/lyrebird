# syntax=docker/dockerfile:1
# SPDX-License-Identifier: AGPL-3.0-or-later

# ---- web build stage ----
FROM node:22-alpine AS web
WORKDIR /web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# ---- server build stage ----
FROM golang:1.26.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /web/build ./web/build

ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build \
      -trimpath \
      -ldflags="-s -w -X main.version=${VERSION}" \
      -o /out/lyrebird ./cmd/server

# Pre-create runtime dirs owned by the nonroot user (65532) so the image
# can run without mounted volumes — /data for the DB/covers/trash, /music
# for the library (empty by default, mounts replace the whole dir).
RUN mkdir -p /out/rootfs/data /out/rootfs/music && chown -R 65532:65532 /out/rootfs

# ---- runtime stage ----
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build --chown=65532:65532 /out/rootfs/ /
COPY --from=build /out/lyrebird /lyrebird
COPY config.example.yml /etc/lyrebird/config.yml

USER nonroot:nonroot
EXPOSE 3699

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD ["/lyrebird", "--healthcheck", "--config", "/etc/lyrebird/config.yml"]

ENTRYPOINT ["/lyrebird"]
CMD ["--config", "/etc/lyrebird/config.yml"]
