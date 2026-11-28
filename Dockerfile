# syntax=docker/dockerfile:1.7
# Static binary on distroless: no shell, no package manager, non-root user.

FROM --platform=$BUILDPLATFORM golang:1.26.11-alpine@sha256:ecb67f987aa1a57794c91d19ade7ae0209f2f0f5496aaef9e6ae85ddf92d02ab AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
ARG TARGETOS TARGETARCH
ARG VERSION=dev
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=${VERSION}" -o /out/geoip ./cmd/geoip

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /out/geoip /geoip
USER nonroot:nonroot
# 8080 = API (put it behind your proxy); 9100 = Prometheus /metrics (keep it internal).
EXPOSE 8080 9100
ENV GEOIP_LISTEN=:8080 GEOIP_METRICS_LISTEN=:9100 GEOIP_CITY_DB=/data/GeoLite2-City.mmdb
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/geoip", "-healthcheck"]
ENTRYPOINT ["/geoip"]
