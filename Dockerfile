FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod main.go remote.go menu.json ./
COPY public ./public
RUN CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o /out/indian-cafe .

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && addgroup -S -g 10001 cafe && adduser -S -D -H -u 10001 -G cafe cafe && mkdir -p /data && chown 10001:10001 /data
COPY --from=build /out/indian-cafe /usr/local/bin/indian-cafe
USER 10001:10001
ENV PORT=3000 CAFE_DATA_FILE=/data/requests.json COOKIE_SECURE=true
EXPOSE 3000
HEALTHCHECK --interval=30s --timeout=4s --start-period=10s --retries=3 CMD wget -q -O /dev/null http://127.0.0.1:3000/healthz || exit 1
ENTRYPOINT ["/usr/local/bin/indian-cafe"]
