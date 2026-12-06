# syntax=docker/dockerfile:1
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /out/mangaku ./cmd/mangaku

# distroless/static ships CA certificates and tzdata (needed for HTTPS to sources)
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/mangaku /usr/local/bin/mangaku
ENV MANGAKU_ADDR=:8080 MANGAKU_DATA=/data MANGAKU_LIBRARY=/library MANGAKU_SOURCES=/sources
VOLUME ["/data"]
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s CMD ["/usr/local/bin/mangaku", "healthcheck"]
ENTRYPOINT ["/usr/local/bin/mangaku"]
