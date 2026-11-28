# syntax=docker/dockerfile:1.7
# Static binary on distroless: no shell, no package manager, non-root user.

FROM --platform=$BUILDPLATFORM golang:1.26.11-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
ARG TARGETOS TARGETARCH
ARG VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/geoip ./cmd/geoip

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/geoip /geoip
USER nonroot:nonroot
EXPOSE 8080
ENV GEOIP_LISTEN=:8080 GEOIP_CITY_DB=/data/GeoLite2-City.mmdb
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/geoip", "-healthcheck"]
ENTRYPOINT ["/geoip"]
