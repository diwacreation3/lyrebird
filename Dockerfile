# syntax=docker/dockerfile:1
# SPDX-License-Identifier: AGPL-3.0-or-later

# ---- build stage ----
FROM golang:1.26.4-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .

ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build \
      -trimpath \
      -ldflags="-s -w -X main.version=${VERSION}" \
      -o /out/lyrebird ./cmd/server

# ---- runtime stage ----
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/lyrebird /lyrebird
COPY config.example.yml /etc/lyrebird/config.example.yml

USER nonroot:nonroot
EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD ["/lyrebird", "--healthcheck", "--config", "/etc/lyrebird/config.yml"]

ENTRYPOINT ["/lyrebird"]
CMD ["--config", "/etc/lyrebird/config.yml"]
