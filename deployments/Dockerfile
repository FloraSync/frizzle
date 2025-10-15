# minimal Dockerfile for the server binary
FROM --platform=$TARGETPLATFORM golang:1.22-bullseye AS build
WORKDIR /src
# Pre-fetch modules separately for better caching across builds
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG GOOS=linux
ARG GOARCH=amd64
RUN GOOS=$GOOS GOARCH=$GOARCH CGO_ENABLED=0 go build -trimpath -ldflags='-s -w' -o server ./cmd/server

FROM --platform=$TARGETPLATFORM gcr.io/distroless/base-debian12
WORKDIR /app
COPY --from=build /src/server /app/server
EXPOSE 8800
ENTRYPOINT ["/app/server"]
