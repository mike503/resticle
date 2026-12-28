# Build from the repo root:
#   docker build -f docker/Dockerfile -t resticle .
FROM --platform=$BUILDPLATFORM docker.io/library/golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
ARG VERSION=docker
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-s -w -X main.Version=${VERSION}" \
    -o /out/resticle ./cmd/resticle

FROM docker.io/library/alpine:3.22
LABEL org.opencontainers.image.source="https://github.com/mike503/resticle"
RUN apk add --no-cache ca-certificates openssh-client restic supercronic tzdata
COPY --from=build /out/resticle /usr/local/bin/resticle
COPY --chmod=755 docker/entrypoint.sh /usr/local/bin/entrypoint.sh
ENV RESTICLE_CONFIG=/config/config.yml \
    RESTICLE_CONTAINER=1 \
    RESTIC_CACHE_DIR=/cache \
    SCHEDULE="17 3 * * *"
ENTRYPOINT ["/usr/local/bin/entrypoint.sh"]
