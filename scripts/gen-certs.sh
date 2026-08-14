#!/usr/bin/env bash
# Generate a short-lived ECDSA P-256 certificate for WebTransport local dev.
#
# Chromium's `serverCertificateHashes` path (used to avoid a public CA in dev)
# requires (verified Aug 2026):
#   - ECDSA with the secp256r1 / NIST P-256 curve (RSA is rejected)
#   - certificate validity < 14 days
#   - the client must pass the SHA-256 hash of the DER cert + allowPooling:false
#
# Because of the 14-day rule this script must be re-run periodically. The printed
# SHA-256 hash is what the browser client passes in `serverCertificateHashes`.
set -euo pipefail

CERT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)/infra/certs"
mkdir -p "$CERT_DIR"

KEY="$CERT_DIR/localhost-key.pem"
CERT="$CERT_DIR/localhost.pem"
HASH_FILE="$CERT_DIR/localhost.hash"
DAYS=13 # must be < 14

echo "Generating ECDSA P-256 cert (valid ${DAYS} days) in $CERT_DIR"

openssl ecparam -name prime256v1 -genkey -noout -out "$KEY"

openssl req -new -x509 \
  -key "$KEY" \
  -out "$CERT" \
  -days "$DAYS" \
  -subj "/CN=localhost" \
  -addext "subjectAltName=DNS:localhost,IP:127.0.0.1,IP:::1"

# SHA-256 of the DER-encoded certificate — this is the value the browser needs.
HASH_HEX="$(openssl x509 -in "$CERT" -outform der | openssl dgst -sha256 | sed 's/^.*= //')"
printf '%s\n' "$HASH_HEX" > "$HASH_FILE"

echo
echo "Certificate:      $CERT"
echo "Private key:      $KEY"
echo "SHA-256 (hex):    $HASH_HEX"
echo "Saved hash to:    $HASH_FILE"
echo
echo "Pass this to the browser as serverCertificateHashes (allowPooling must be false)."
