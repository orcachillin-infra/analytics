FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /analytics ./cmd/analytics

FROM alpine:3.20
# run as root: caddy (also root in its container) writes the access log
# as root:0600, so a non-root user cannot tail it
COPY --from=build /analytics /usr/local/bin/analytics
EXPOSE 8787
ENTRYPOINT ["/usr/local/bin/analytics"]
