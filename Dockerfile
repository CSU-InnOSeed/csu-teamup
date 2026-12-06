FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /teamup ./cmd/teamup

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && addgroup -S teamup && adduser -S -G teamup teamup
WORKDIR /app
COPY --from=build /teamup /usr/local/bin/teamup
COPY config.example.yaml /app/config.example.yaml
USER teamup
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/teamup"]
CMD ["-config", "/app/config.yaml"]
