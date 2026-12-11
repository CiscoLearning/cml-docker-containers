#!/bin/bash
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$root"

make -B -C containers/dnsmasq-ng docker BUILD_NETWORK="${BUILD_NETWORK:-host}"
make -C containers/dnsmasq-ng definitions

tag=$(make -C containers/dnsmasq-ng -pn | awk -F ' := ' '/^TAG :=/ { tag = $2 } END { print tag }')
if [[ -z "$tag" ]]; then
  echo "unable to determine dnsmasq image tag" >&2
  exit 1
fi
image="dnsmasq-ng:$tag"
artifact_dir="BUILD/debian/refplat-images-docker/var/lib/libvirt/images"
tarball="$artifact_dir/virl-base-images/dnsmasq-ng-$tag/dnsmasq-ng-$tag.tar.gz"
definition="$artifact_dir/node-definitions/dnsmasq-ng.yaml"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

cat >"$tmp/valid.json" <<'JSON'
{
  "provisioningVersion": 1,
  "interfaces": ["eth0"],
  "debug": true,
  "dns": {
    "cacheSize": 0,
    "localRecords": [{
      "name": "router.lab.example",
      "addresses": ["192.0.2.1"]
    }]
  }
}
JSON

cat >"$tmp/dhcp.json" <<'JSON'
{
  "provisioningVersion": 1,
  "interfaces": ["eth0", "eth1", "eth2"],
  "dns": {},
  "dhcp": {
    "authoritative": true,
    "options": { "dnsServers": ["192.0.2.53"] },
    "pools": [
      {
        "id": "users",
        "interface": "eth1",
        "subnet": "192.0.2.0/24",
        "start": "192.0.2.100",
        "end": "192.0.2.110",
        "leaseTime": "12h",
        "options": { "routers": ["192.0.2.1"] }
      },
      {
        "id": "guests",
        "interface": "eth2",
        "subnet": "198.51.100.0/24",
        "start": "198.51.100.100",
        "end": "198.51.100.110",
        "leaseTime": "12h",
        "options": { "routers": ["198.51.100.1"] }
      }
    ],
    "reservations": [{
      "id": "router",
      "macAddress": "52:54:00:12:34:56",
      "address": "192.0.2.10",
      "hostname": "router.lab.example",
      "leaseTime": "infinite"
    }]
  }
}
JSON

cat >"$tmp/invalid-dhcp.json" <<'JSON'
{
  "provisioningVersion": 1,
  "interfaces": ["eth0"],
  "dns": {},
  "dhcp": {
    "pools": [{
      "id": "broken",
      "interface": "eth0",
      "subnet": "192.0.2.0/24",
      "start": "192.0.2.200",
      "end": "192.0.2.100",
      "leaseTime": "12h"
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
  grep -Fx "bind-interfaces" /tmp/generated/dnsmasq.conf
  grep -Fx "no-resolv" /tmp/generated/dnsmasq.conf
  grep -Fx "no-hosts" /tmp/generated/dnsmasq.conf
  grep -Fx "log-queries" /tmp/generated/dnsmasq.conf
  grep -Fx "log-dhcp" /tmp/generated/dnsmasq.conf
  grep -Fx "cache-size=0" /tmp/generated/dnsmasq.conf
  dnsmasq --test --conf-file=/tmp/generated/dnsmasq.conf
'

docker run --rm --entrypoint /bin/sh -v "$tmp/dhcp.json:/provision.json:ro" "$image" -ec '
  service-provisioner generate --service dnsmasq --input /provision.json --output-dir /tmp/dhcp-generated
  test "$(grep -cFx "dhcp-option=option:dns-server,192.0.2.53" /tmp/dhcp-generated/dnsmasq.conf)" -eq 1
  grep -Fx "dhcp-authoritative" /tmp/dhcp-generated/dnsmasq.conf
  grep -Fx "dhcp-range=set:pool-users,192.0.2.100,192.0.2.110,255.255.255.0,12h" /tmp/dhcp-generated/dnsmasq.conf
  grep -Fx "dhcp-range=set:pool-guests,198.51.100.100,198.51.100.110,255.255.255.0,12h" /tmp/dhcp-generated/dnsmasq.conf
  grep -Fx "dhcp-option=tag:pool-users,option:router,192.0.2.1" /tmp/dhcp-generated/dnsmasq.conf
  grep -Fx "dhcp-option=tag:pool-guests,option:router,198.51.100.1" /tmp/dhcp-generated/dnsmasq.conf
  grep -Fx "dhcp-host=52:54:00:12:34:56,router.lab.example,192.0.2.10,infinite" /tmp/dhcp-generated/dnsmasq.conf
  dnsmasq --test --conf-file=/tmp/dhcp-generated/dnsmasq.conf
'

docker run --rm --entrypoint /bin/sh -v "$tmp/invalid-dhcp.json:/provision.json:ro" "$image" -ec '
  ! service-provisioner generate --service dnsmasq --input /provision.json --output-dir /tmp/invalid-dhcp-generated
  test ! -e /tmp/invalid-dhcp-generated/dnsmasq.conf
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

container_id=$(docker run -d --rm \
  -v "$tmp/invalid.json:/provision.json:ro" \
  "$image")
trap 'docker rm -f "$container_id" >/dev/null 2>&1 || true; rm -rf "$tmp"' EXIT
sleep 1
if [[ "$(docker inspect -f '{{.State.Running}}' "$container_id")" != true ]]; then
  docker logs "$container_id" >&2
  echo "invalid provision stopped the diagnostic container" >&2
  exit 1
fi
docker exec "$container_id" test "$(docker exec "$container_id" cat /run/dnsmasq/provisioning-status)" = "failed: validate provisioning document"
docker exec "$container_id" grep -F "additional properties 'unexpected' not allowed" /run/dnsmasq/provisioning.log
docker logs "$container_id" 2>&1 | grep -F "additional properties 'unexpected' not allowed"
docker exec "$container_id" sh -ec '! grep -qx dnsmasq /proc/[0-9]*/comm'
docker rm -f "$container_id" >/dev/null
trap 'rm -rf "$tmp"' EXIT

test -s "$tarball"
test -s "$definition"
tar tzf "$tarball" | grep -qx 'manifest.json'
grep -F 'type=bind,source=cfg/provision.json,target=/provision.json' "$definition"
grep -F 'name: schema.json' "$definition"
grep -F 'name: provision.json' "$definition"
grep -F 'echo "READY" >/dev/console' "$definition"
grep -F 'cat /run/dnsmasq/provisioning.log >/dev/console 2>/dev/null || true' "$definition"
if grep -Fq 'name: dnsmasq.conf' "$definition"; then
  echo "generated node definition still exposes raw dnsmasq.conf" >&2
  exit 1
fi

echo "dnsmasq-ng provisioning image and generated-artifact checks passed"
