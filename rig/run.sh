#!/usr/bin/env bash
# Runs Octane stories against one CSMS, through its adapter.
#
# Usage: rig/run.sh <csms>
#
# Steps:
#   1. Build Octane at the commit in rig/octane.commit.
#   2. Make the TLS files of the run, start rig/<csms>/compose.yaml and wait
#      until it is healthy and its OCPP-J endpoint takes connections.
#   3. Check the adapter with "octane adapter check", then run the stories. The
#      report goes to results/<csms>/<run id>/.
#   4. Save the logs in .cache/rig/<csms>/compose.log and stop the CSMS.
#
# rig/<csms>/rig.env holds the settings of the CSMS. A value in the
# environment wins over it:
#
#   RIG_STORIES              story files, relative to the Octane checkout
#   RIG_ENDPOINT             OCPP-J endpoint
#   RIG_BASIC_AUTH_ENDPOINT  OCPP-J endpoint for security profile 1
#   RIG_TLS_ENDPOINT         OCPP-J endpoint for security profile 2
#   RIG_CONTROL              address of the adapter
#                            (default: http://localhost:8100)
#   RIG_CHECK_STATION        set to 0 to check the adapter without a station
#                            that connects to the CSMS
#   RIG_KEEP_UP              set to 1 to leave the CSMS running
#   OCTANE_STATION_PASSWORD  password of the stations, in hexadecimal form
#                            (default: a new one for each run)
set -euo pipefail

csms="${1:?usage: rig/run.sh <csms>}"
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
compose_file="${root}/rig/${csms}/compose.yaml"

if [[ ! -f "${compose_file}" ]]; then
  echo "rig: no such CSMS: ${csms}" >&2
  exit 2
fi

for tool in git go docker openssl; do
  if ! command -v "${tool}" >/dev/null 2>&1; then
    echo "rig: ${tool} is required" >&2
    exit 2
  fi
done

while IFS='=' read -r key value; do
  [[ -z "${key}" || "${key}" == \#* ]] && continue
  if [[ -z "${!key:-}" ]]; then
    export "${key}=${value}"
  fi
done <"${root}/rig/${csms}/rig.env"

cache="${root}/.cache/rig"
octane_dir="${cache}/octane"
octane_commit="$(tr -d '[:space:]' <"${root}/rig/octane.commit")"
tls_dir="${cache}/tls"
compose=(docker compose --file "${compose_file}")

# 1. Build Octane.
if [[ ! -d "${octane_dir}/.git" ]]; then
  git clone --quiet --filter=blob:none \
    https://github.com/evcorehq/octane "${octane_dir}"
fi
if ! git -C "${octane_dir}" cat-file -e "${octane_commit}^{commit}" 2>/dev/null; then
  git -C "${octane_dir}" fetch --quiet origin
fi
git -C "${octane_dir}" -c advice.detachedHead=false \
  checkout --quiet "${octane_commit}"
(cd "${octane_dir}" && go build -o "${cache}/bin/octane" ./cmd/octane)

stories=()
for story in ${RIG_STORIES}; do
  stories+=("${octane_dir}/${story}")
done

# 2. Start the CSMS.
stop() {
  mkdir -p "${cache}/${csms}"
  "${compose[@]}" logs --no-color >"${cache}/${csms}/compose.log" 2>&1 || true
  if [[ "${RIG_KEEP_UP:-0}" != 1 ]]; then
    "${compose[@]}" down --volumes >/dev/null 2>&1 || true
  fi
}

"${root}/rig/make-certificates.sh" "${tls_dir}"
trap stop EXIT
# A CSMS that never gets healthy fails the run here, with its logs, before the
# time limit of the CI job.
"${compose[@]}" up --detach --wait --wait-timeout 900 --quiet-pull --build

accepts() {
  local address="${1#*://}"
  address="${address%%/*}"
  (exec 3<>"/dev/tcp/${address%:*}/${address##*:}") 2>/dev/null
}
for address in "${RIG_ENDPOINT}" "${RIG_CONTROL:=http://localhost:8100}"; do
  for ((second = 0; second < 60; second++)); do
    accepts "${address}" && continue 2
    sleep 1
  done
  echo "rig: ${address} takes no connection after 60 s" >&2
  exit 1
done

# 3. Check the adapter, then run the stories.
check=(adapter check "${RIG_CONTROL}")
if [[ "${RIG_CHECK_STATION:-1}" != 0 ]]; then
  check+=(--csms-endpoint "${RIG_ENDPOINT}")
fi
"${cache}/bin/octane" "${check[@]}"

flags=(--csms-endpoint "${RIG_ENDPOINT}" --control-endpoint "${RIG_CONTROL}")
if [[ -n "${RIG_BASIC_AUTH_ENDPOINT:-}" ]]; then
  flags+=(--csms-basic-auth-endpoint "${RIG_BASIC_AUTH_ENDPOINT}")
fi
if [[ -n "${RIG_TLS_ENDPOINT:-}" ]]; then
  flags+=(--csms-tls-endpoint "${RIG_TLS_ENDPOINT}"
    --csms-ca-file "${tls_dir}/ca.pem"
    --station-cert-file "${tls_dir}/station.pem"
    --station-key-file "${tls_dir}/station.key")
fi

# 16 printable characters, because a CSMS can store a password as text.
# Octane takes their hexadecimal form.
if [[ -z "${OCTANE_STATION_PASSWORD:-}" ]]; then
  OCTANE_STATION_PASSWORD="$(openssl rand -hex 8 | tr -d '\n' |
    od -An -v -tx1 | tr -d ' \n')"
fi
export OCTANE_STATION_PASSWORD

"${cache}/bin/octane" --config "${root}/rig/octane.yml" --no-cache \
  run "${stories[@]}" "${flags[@]}" --report-dir "${root}/results/${csms}"
