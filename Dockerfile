# Both build stages run on the build machine's own platform; Go compiles for the target.
FROM --platform=$BUILDPLATFORM node:22-alpine AS ui
WORKDIR /ui
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
RUN apk add --no-cache ca-certificates tzdata && mkdir /data
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY migrations.go ./
COPY cmd/ ./cmd/
COPY db/ ./db/
COPY internal/ ./internal/
ARG TARGETOS TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/luix-db-admin ./cmd/dbadmin

# No RUN from here on, so other platforms need no emulation.
FROM alpine:3.21
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=build --chown=1000:1000 /data /data
COPY --from=build /out/luix-db-admin /app/luix-db-admin
COPY --from=ui /ui/dist /app/static

ENV APP_ENV=prod TZ=UTC SERVER_PORT=3040 DATA_DIR=/data STATIC_DIR=/app/static
WORKDIR /app
USER 1000:1000
VOLUME /data
EXPOSE 3040
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -q -O /dev/null "http://127.0.0.1:${SERVER_PORT}/health" || exit 1
ENTRYPOINT ["/app/luix-db-admin"]
