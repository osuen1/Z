FROM golang:1.26-alpine AS backend
RUN apk add --no-cache build-base
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go schema.sql ./
RUN --mount=type=cache,target=/root/.cache/go-build go test -trimpath ./... && go build -trimpath -ldflags="-s -w" -o /orbita .

FROM node:24-alpine AS frontend
WORKDIR /src
COPY web/package*.json ./
RUN npm ci --no-fund --no-audit
COPY web/ ./
RUN npm run build

FROM alpine:3.23
WORKDIR /app
RUN addgroup -S orbit && adduser -S -G orbit orbit && mkdir -m 0700 /data && chown orbit:orbit /data
COPY --from=backend /orbita ./
COPY --from=frontend /src/dist web/dist
USER orbit
ENV ADDR=:8080 DATA_DIR=/data
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=3s --start-period=5s CMD wget -q -O /dev/null http://127.0.0.1:8080/health || exit 1
ENTRYPOINT ["/app/orbita"]
