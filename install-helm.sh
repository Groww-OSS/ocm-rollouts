#!/bin/sh
set -eux -o pipefail

# Helm version to install
HELM_VERSION=${HELM_VERSION:-3.18.4}

# Installation directory
INSTALL_DIR=${INSTALL_DIR:-/usr/local/bin}

# Detect architecture
ARCHITECTURE=""
case $(uname -m) in
    x86_64)     ARCHITECTURE="amd64" ;;
    aarch64)    ARCHITECTURE="arm64" ;;
    armv7l)     ARCHITECTURE="arm" ;;
    arm64)      ARCHITECTURE="arm64" ;;
    ppc64le)    ARCHITECTURE="ppc64le" ;;
    s390x)      ARCHITECTURE="s390x" ;;
    *)
        echo "Unsupported architecture: $(uname -m)"
        exit 1
        ;;
esac

echo "Installing Helm v${HELM_VERSION} for linux-${ARCHITECTURE}..."

# Download helm
DOWNLOAD_URL="https://get.helm.sh/helm-v${HELM_VERSION}-linux-${ARCHITECTURE}.tar.gz"
TEMP_DIR=$(mktemp -d)
cd "$TEMP_DIR"

echo "Downloading from: $DOWNLOAD_URL"
if command -v wget >/dev/null 2>&1; then
    wget "$DOWNLOAD_URL" -O helm.tar.gz
elif command -v curl >/dev/null 2>&1; then
    curl -Lf --retry 3 -o helm.tar.gz "$DOWNLOAD_URL"
else
    echo "Error: Neither wget nor curl is available"
    exit 1
fi

# Extract helm
tar -xzf helm.tar.gz

# Install helm binary
install -m 0755 "linux-${ARCHITECTURE}/helm" "${INSTALL_DIR}/helm"

# Verify installation
helm version

# Cleanup
cd /
rm -rf "$TEMP_DIR"

echo "Helm installed successfully at ${INSTALL_DIR}/helm"
