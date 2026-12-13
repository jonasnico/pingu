FROM golang:1.27-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /watcher ./cmd/watcher

FROM alpine:3.21
RUN apk add --no-cache ca-certificates
WORKDIR /data
COPY --from=builder /watcher /usr/local/bin/watcher
ENV PORT=8080 DB_PATH=/data/webwatcher.db
EXPOSE 8080
CMD ["watcher"]
