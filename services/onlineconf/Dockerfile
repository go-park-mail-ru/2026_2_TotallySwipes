# Собирается из корня репозитория: docker build -f services/onlineconf/Dockerfile .
FROM golang:1.27 AS build
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /service ./services/onlineconf/cmd
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /healthcheck ./tools/healthcheck

FROM alpine:3.24
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=build /service /usr/local/bin/service
COPY --from=build /healthcheck /usr/local/bin/healthcheck
ENTRYPOINT ["/usr/local/bin/service"]
