# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.25-alpine AS build
WORKDIR /src
ENV GOTOOLCHAIN=auto
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
ARG VERSION=dev
ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/bubble-league ./cmd/server

FROM alpine:3.21
ARG VERSION=dev
LABEL org.opencontainers.image.source="https://github.com/Azael-Tech-Training/bubble-league" \
      org.opencontainers.image.description="Bubble League 125-cell isometric Go + Datastar multiplayer game" \
      org.opencontainers.image.version="${VERSION}"
RUN apk add --no-cache ca-certificates wget \
    && addgroup -g 1000 bubble \
    && adduser -D -u 1000 -G bubble bubble \
    && mkdir -p /app/web/static
COPY --from=build /out/bubble-league /app/bubble-league
COPY --chown=1000:1000 web/static /app/web/static
WORKDIR /app
USER 1000:1000
ENV PORT=8080 \
    BUBBLE_LEAGUE_STATIC_DIR=/app/web/static
EXPOSE 8080
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=15s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- "http://127.0.0.1:${PORT}/health" >/dev/null || exit 1
ENTRYPOINT ["/app/bubble-league"]
