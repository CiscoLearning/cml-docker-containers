#!/bin/bash
set -euo pipefail

PROVISION=/provision.json
OUTPUT_DIR=/run/dnsmasq/generated
CONFIG="$OUTPUT_DIR/dnsmasq.conf"

if [[ ! -r "$PROVISION" ]]; then
  echo "dnsmasq: missing readable $PROVISION" >&2
  exit 1
fi

rm -rf "$OUTPUT_DIR"
mkdir -p "$OUTPUT_DIR"

service-provisioner validate --service dnsmasq --input "$PROVISION"
service-provisioner generate --service dnsmasq --input "$PROVISION" --output-dir "$OUTPUT_DIR"
dnsmasq --test --conf-file="$CONFIG"
exec dnsmasq --no-daemon --conf-file="$CONFIG" --log-queries --log-dhcp --log-facility=-
