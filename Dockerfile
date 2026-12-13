FROM golang:1.27-alpine@sha256:116c17d8c68fa18fe4d06e6701246279c4640780f2b45d91282fa33b3bc8e3b1 AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /watcher ./cmd/watcher

FROM alpine:3.21@sha256:bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab
RUN apk add --no-cache ca-certificates
WORKDIR /data
COPY --from=builder /watcher /usr/local/bin/watcher
ENV PORT=8080 DB_PATH=/data/webwatcher.db
EXPOSE 8080
CMD ["watcher"]
