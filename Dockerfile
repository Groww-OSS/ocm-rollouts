# Build the manager binary
FROM golang:1.25-alpine AS builder
ARG TARGETOS
ARG TARGETARCH

RUN mkdir /build

WORKDIR /build

# Install dependencies for Helm installation
RUN apk add --no-cache \
    ca-certificates \
    wget \
    curl

# Copy and install Helm
COPY install-helm.sh /tmp/install-helm.sh
RUN chmod +x /tmp/install-helm.sh && \
    /tmp/install-helm.sh && \
    helm version

# Copy the Go Modules manifests
COPY go.mod go.mod
COPY go.sum go.sum
# cache deps before building and copying source so that we don't need to re-download as much
# and so that source changes don't invalidate our downloaded layer
RUN go mod download

# Copy the go source
COPY cmd/main.go cmd/main.go
COPY api/ api/
COPY internal/ internal/

# Build
# the GOARCH has no default value to allow the binary to be built according to the host where the command
# was called. For example, if we call make docker-build in a local env which has the Apple Silicon M1 SO
# the docker BUILDPLATFORM arg will be linux/arm64 when for Apple x86 it will be linux/amd64. Therefore,
# by leaving it empty we can ensure that the container and binary shipped on it will have the same platform.
RUN CGO_ENABLED=0 GOOS=${TARGETOS:-linux} GOARCH=${TARGETARCH} go build -a -o manager cmd/main.go

# Final stage for run image, using alpine as we need to run helm commands
FROM alpine:3.19

WORKDIR /var/app
COPY --from=builder /build/manager .

# Copy Helm binary from builder stage
COPY --from=builder /usr/local/bin/helm /usr/local/bin/helm

USER 65532:65532

ENTRYPOINT ["/var/app/manager"]
