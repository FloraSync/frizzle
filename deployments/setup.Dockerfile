# minimal Dockerfile for the setup binary
FROM golang:1.22-bullseye AS build
WORKDIR /src
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -o /out/setup ./cmd/setup

FROM gcr.io/distroless/base-debian12
WORKDIR /app
COPY --from=build /out/setup /app/setup
ENTRYPOINT ["/app/setup"]

