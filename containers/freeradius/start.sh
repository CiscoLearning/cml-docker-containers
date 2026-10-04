#!/bin/bash
set -euo pipefail
PROVISION=/provision.json
OUT=/run/freeradius/cml-generated
rm -rf "$OUT"; mkdir -p "$OUT/raddb"
cp -a /etc/freeradius/3.0/. "$OUT/raddb/"
service-provisioner validate --service freeradius --input "$PROVISION"
service-provisioner generate --service freeradius --input "$PROVISION" --output-dir "$OUT/raddb"
chown -R freerad:freerad "$OUT/raddb"
/usr/sbin/freeradius -XC -d "$OUT/raddb"
exec /usr/sbin/freeradius -f -d "$OUT/raddb"
