#!/bin/bash
set -euo pipefail

PROVISION=/provision.json
OUT=/run/freeradius/cml-generated
LOG=/var/log/freeradius/cml-radius.log
rm -rf "$OUT"
mkdir -p "$OUT/raddb" "$(dirname "$LOG")"
cp -a /etc/freeradius/3.0/. "$OUT/raddb/"
service-provisioner validate --service freeradius --input "$PROVISION"
service-provisioner generate --service freeradius --input "$PROVISION" --output-dir "$OUT/raddb"

# /environment is an editable, trusted entrypoint hook. Unlike /boot.sh,
# which CML runs through day0cmd, it is sourced here so ARGS persists.
if [[ -f /environment ]]; then
  source /environment
fi

args=(-f -lstdout)
if [[ -f "$OUT/raddb/cml-debug" ]] && [[ "$(<"$OUT/raddb/cml-debug")" == enabled ]]; then
  args=(-X "${args[@]}")
fi
if [[ -n "${ARGS:-}" ]]; then
  read -r -a extra_args <<< "$ARGS"
  args=("${extra_args[@]}" "${args[@]}")
fi
export TERM=xterm
chown -R freerad:freerad "$OUT/raddb"

# Let CML attach its console/log plumbing before FreeRADIUS writes output.
sleep 1
/usr/sbin/freeradius -XC -d "$OUT/raddb"

# Keep FreeRADIUS foreground output and the legacy file log.
/usr/sbin/freeradius "${args[@]}" -d "$OUT/raddb" 2>&1 | tee -a "$LOG"
