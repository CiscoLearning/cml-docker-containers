#!/bin/bash
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$root"

make -B -C containers/dnsmasq docker BUILD_NETWORK="${BUILD_NETWORK:-host}"
make -C containers/dnsmasq definitions

tag=$(make -C containers/dnsmasq -pn | awk -F ' := ' '/^TAG :=/ { tag = $2 } END { print tag }')
if [[ -z "$tag" ]]; then
  echo "unable to determine dnsmasq image tag" >&2
  exit 1
fi
image="dnsmasq:$tag"
artifact_dir="BUILD/debian/refplat-images-docker/var/lib/libvirt/images"
tarball="$artifact_dir/virl-base-images/dnsmasq-$tag/dnsmasq-$tag.tar.gz"
definition="$artifact_dir/node-definitions/dnsmasq.yaml"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

cat >"$tmp/valid.json" <<'JSON'
{
  "provisioningVersion": 1,
  "interfaces": ["eth0"],
  "dns": {
    "cacheSize": 0,
    "localRecords": [{
      "name": "router.lab.example",
      "addresses": ["192.0.2.1"]
    }]
  }
}
JSON

cat >"$tmp/invalid.json" <<'JSON'
{
  "provisioningVersion": 1,
  "interfaces": ["eth0"],
  "dns": { "unexpected": true }
}
JSON

docker run --rm --entrypoint /bin/sh -v "$tmp/valid.json:/provision.json:ro" "$image" -ec '
  test ! -e /usr/local/go/bin/go
  service-provisioner generate --service dnsmasq --input /provision.json --output-dir /tmp/generated
  grep -Fx "cache-size=0" /tmp/generated/dnsmasq.conf
  dnsmasq --test --conf-file=/tmp/generated/dnsmasq.conf
'

set +e
timeout 3 docker run --rm -v "$tmp/valid.json:/provision.json:ro" "$image" >"$tmp/valid.log" 2>&1
status=$?
set -e
if [[ $status -ne 124 ]]; then
  cat "$tmp/valid.log" >&2
  exit "$status"
fi

grep -F "dnsmasq: syntax check OK." "$tmp/valid.log"

docker run --rm -v "$tmp/invalid.json:/provision.json:ro" "$image" >"$tmp/invalid.log" 2>&1 && {
  cat "$tmp/invalid.log" >&2
  echo "invalid provision unexpectedly started dnsmasq" >&2
  exit 1
}
grep -F "additional properties 'unexpected' not allowed" "$tmp/invalid.log"

test -s "$tarball"
test -s "$definition"
tar tzf "$tarball" | grep -qx 'manifest.json'
grep -F 'type=bind,source=cfg/provision.json,target=/provision.json' "$definition"
grep -F 'name: schema.json' "$definition"
grep -F 'name: provision.json' "$definition"
if grep -Fq 'name: dnsmasq.conf' "$definition"; then
  echo "generated node definition still exposes raw dnsmasq.conf" >&2
  exit 1
fi

echo "dnsmasq provisioning image and generated-artifact checks passed"
