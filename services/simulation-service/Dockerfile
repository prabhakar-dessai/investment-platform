# syntax=docker/dockerfile:1.7

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/svc ./cmd

# grpc-health-probe is used by docker-compose healthchecks
FROM golang:1.26-alpine AS probe
RUN apk add --no-cache curl && \
    curl -fsSL -o /grpc_health_probe https://github.com/grpc-ecosystem/grpc-health-probe/releases/download/v0.4.25/grpc_health_probe-linux-amd64 && \
    chmod +x /grpc_health_probe

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/svc /svc
COPY --from=probe /grpc_health_probe /grpc_health_probe
USER nonroot:nonroot
EXPOSE 9090
ENTRYPOINT ["/svc"]
