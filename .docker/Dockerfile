# Use Debian 12 as base image
# syntax=docker/dockerfile:1.6

ARG TARGETPLATFORM
ARG TARGETARCH
FROM --platform=${TARGETPLATFORM} debian:12

# Install essential packages
RUN apt-get update && apt-get install -y \
    zsh \
    curl \
    git \
    wget \
    vim \
    sudo \
    && rm -rf /var/lib/apt/lists/*

# Create frizzle user (pin UID for volume consistency)
ENV GOPATH=/home/frizzle/go
RUN useradd --uid 1000 --create-home --shell /bin/zsh frizzle
RUN mkdir -p /home/frizzle/go && chown -R frizzle:frizzle /home/frizzle/go


# Add frizzle user to sudoers with no password
RUN echo "frizzle ALL=(ALL) NOPASSWD:ALL" >> /etc/sudoers

# Install Go (architecture-aware)
ARG TARGETARCH
ENV GO_VERSION=1.21.6
RUN set -eux; \
    case "$TARGETARCH" in \
      amd64|arm64) GO_ARCH="$TARGETARCH" ;; \
      *) echo "Unsupported arch: $TARGETARCH"; exit 1 ;; \
    esac; \
    wget -q https://go.dev/dl/go${GO_VERSION}.linux-${GO_ARCH}.tar.gz; \
    tar -C /usr/local -xzf go${GO_VERSION}.linux-${GO_ARCH}.tar.gz; \
    rm go${GO_VERSION}.linux-${GO_ARCH}.tar.gz

# Set up environment
ENV PATH="/usr/local/go/bin:${PATH}"

# Install Oh-My-Zsh
RUN sh -c "$(wget -O- https://raw.githubusercontent.com/ohmyzsh/ohmyzsh/master/tools/install.sh)" "" --unattended

# Install Go tools
USER frizzle
ENV PATH="/home/frizzle/go/bin:${PATH}"
RUN go install github.com/go-delve/delve/cmd/dlv@latest && \
    go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest

# Set up working directory
WORKDIR /app

# Copy application code
COPY . .

# Default command
CMD ["zsh"]
