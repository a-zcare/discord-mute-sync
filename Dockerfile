FROM golang:1.26.11-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY server ./server
COPY web ./web
RUN CGO_ENABLED=0 go build -trimpath -o /mute-sync-server ./server

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && mkdir /data && chown 65532:65532 /data
COPY --from=build /mute-sync-server /usr/local/bin/mute-sync-server
COPY server/LICENSE /usr/share/licenses/mute-sync-server/LICENSE
USER 65532:65532
ENV MUTE_DB=/data/mute.sqlite MUTE_LISTEN=0.0.0.0:8080
HEALTHCHECK CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["/usr/local/bin/mute-sync-server"]
