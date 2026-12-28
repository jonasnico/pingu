FROM golang:1.27-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /watcher ./cmd/watcher

FROM alpine:3.25@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
RUN apk add --no-cache ca-certificates
WORKDIR /data
COPY --from=builder /watcher /usr/local/bin/watcher
ENV PORT=8080 DB_PATH=/data/webwatcher.db
EXPOSE 8080
CMD ["watcher"]
