# syntax=docker/dockerfile:1

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY web ./web
ARG VERSION=dev
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags="-s -w -X main.version=${VERSION}" \
    -o /out/azteca-server ./cmd/server

FROM alpine:3.21
ARG VERSION=dev
LABEL org.opencontainers.image.source="https://github.com/Azael-Tech-Training/azteca-rev-eng" \
      org.opencontainers.image.description="TV Azteca En Vivo Go + Datastar SSR & Android TV BFF" \
      org.opencontainers.image.version="${VERSION}"
RUN apk add --no-cache ca-certificates tzdata wget \
    && addgroup -g 1000 azteca \
    && adduser -D -u 1000 -G azteca azteca
COPY --from=build /out/azteca-server /app/azteca-server
USER 1000:1000
ENV PORT=8080 \
    TZ=America/Mexico_City
EXPOSE 8080
STOPSIGNAL SIGTERM
HEALTHCHECK --interval=15s --timeout=3s --start-period=5s --retries=3 \
    CMD wget -qO- "http://127.0.0.1:${PORT}/health" >/dev/null || exit 1
CMD ["/app/azteca-server"]
