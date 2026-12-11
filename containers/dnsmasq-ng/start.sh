#!/bin/bash
set -u -o pipefail

PROVISION=/provision.json
RUNTIME_DIR=/run/dnsmasq
OUTPUT_DIR="$RUNTIME_DIR/generated"
CONFIG="$OUTPUT_DIR/dnsmasq.conf"
LOG="$RUNTIME_DIR/provisioning.log"
STATUS="$RUNTIME_DIR/provisioning-status"

mkdir -p "$RUNTIME_DIR"
: >"$LOG"
rm -rf "$OUTPUT_DIR"

provisioning_failure() {
  local phase="$1"
  local message
  message=$(
    cat <<EOF

dnsmasq provisioning failed during: $phase
dnsmasq has NOT been started.
Inspect $STATUS and $LOG inside the running container.
$(if [[ -f "$CONFIG" ]]; then echo "Generated configuration: $CONFIG"; fi)
EOF
  )
  printf 'failed: %s\n' "$phase" >"$STATUS"
  printf '%s\n' "$message" | tee -a "$LOG" >&2
  exec tail -n +1 -F "$LOG"
}

run_phase() {
  local phase="$1"
  shift
  local command_status

  printf '\n==> %s\n' "$phase" | tee -a "$LOG" >&2
  "$@" 2>&1 | tee -a "$LOG"
  command_status=${PIPESTATUS[0]}
  if ((command_status != 0)); then
    provisioning_failure "$phase"
  fi
}

wait_for_interface() {
  local interface="$1"
  local elapsed=0
  local timeout=30

  while [[ ! -d "/sys/class/net/$interface" ]]; do
    if ((elapsed == 0)); then
      printf '\n==> wait for configured interface %s\n' "$interface" | tee -a "$LOG" >&2
    fi
    if ((elapsed >= timeout)); then
      provisioning_failure "wait for configured interface $interface (interface does not exist after ${timeout}s)"
    fi
    sleep 1
    elapsed=$((elapsed + 1))
  done
}

if [[ ! -r "$PROVISION" ]]; then
  provisioning_failure "read provision document ($PROVISION)"
fi

run_phase "validate provisioning document" \
  service-provisioner validate --service dnsmasq --input "$PROVISION"
run_phase "generate dnsmasq configuration" \
  service-provisioner generate --service dnsmasq --input "$PROVISION" --output-dir "$OUTPUT_DIR"
while IFS= read -r interface; do
  wait_for_interface "$interface"
done < <(sed -n 's/^interface=//p' "$CONFIG")
run_phase "validate generated dnsmasq configuration" \
  dnsmasq --test --conf-file="$CONFIG"

exec dnsmasq --no-daemon --conf-file="$CONFIG" --log-facility=-
