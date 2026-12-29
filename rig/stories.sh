#!/usr/bin/env bash
# Runs the stories of one OCPP version against the CSMS of a rig. It is a program
# of the rig image; rig/run.sh starts it there.
#
# The settings come from rig/<csms>/rig.env and rig/run.sh:
#
#   RIG_VERSION   1.6, 2.0.1 or 2.1: all stories of this version. Empty: only
#                 the stories of RIG_SMOKE_STORIES.
#   RIG_FILTER    with a version, only the stories with these ids, separated by
#                 spaces; "*" stands for any text
#   RIG_SMOKE_STORIES  the few stories of a run without a version, which CI does:
#                 story files, relative to the scenarios of Octane. A score does
#                 not use them.
#   RIG_ENDPOINT  OCPP-J endpoint. Each endpoint can have a value of its own for
#                 a version, such as RIG_ENDPOINT_2_0_1.
#   RIG_BASIC_AUTH_ENDPOINT                security profile 1
#   RIG_TLS_ENDPOINT                       security profile 2
#   RIG_TLS_ECDSA_ENDPOINT                 the same with the ECDSA certificate
#   RIG_CLIENT_CERTIFICATE_ENDPOINT        security profile 3
#   RIG_CLIENT_CERTIFICATE_ECDSA_ENDPOINT  the same with the ECDSA certificate
#   RIG_LAB       set to 0 for a rig without the lab
#   RIG_CHECK     set to 0 to skip "octane adapter check", or to "adapter" to
#                 check the adapter without a station that connects
#   RIG_OWN_STATIONS  set to 0 for a CSMS that takes no new station for each
#                 story
#   RIG_USER      owner of the report files
set -euo pipefail

control=http://control-adapter:8100
version="${RIG_VERSION:-}"
name="${version:-short}"

# setting <name>: its value for the version, or else its value for all versions.
setting() {
  local own="$1_${version//./_}"
  echo "${!own:-${!1:-}}"
}

accepts() {
  local address="${1#*://}"
  address="${address%%/*}"
  (exec 3<>"/dev/tcp/${address%:*}/${address##*:}") 2>/dev/null
}

endpoint="$(setting RIG_ENDPOINT)"
for ((second = 0; second < 60; second++)); do
  accepts "${endpoint}" && break
  sleep 1
done
if ! accepts "${endpoint}"; then
  echo "rig: ${endpoint} takes no connection after 60 s" >&2
  exit 1
fi

check_mode="$(setting RIG_CHECK)"
if [[ "${check_mode:-1}" != 0 ]]; then
  check=(adapter check "${control}")
  [[ "${check_mode}" == adapter ]] || check+=(--csms-endpoint "${endpoint}")
  # The first requests can be too slow for a CSMS that has just started. So a
  # failed check gets two more attempts.
  for attempt in 1 2 3; do
    status=0
    octane "${check[@]}" || status=$?
    ((status != 0 && attempt < 3)) || break
    sleep 20
  done
  ((status == 0)) || exit "${status}"
fi

flags=(
  --csms-endpoint "${endpoint}"
  --control-endpoint "${control}"
  --csms-ca-file /tls/ca.pem
  --station-cert-file /tls/station.pem
  --station-key-file /tls/station.key
  --station-expired-cert-file /tls/station-expired.pem
  --station-other-cert-file /tls/station-other.pem
)

[[ "${RIG_OWN_STATIONS:-1}" == 0 ]] || flags+=(--own-stations)

add() {
  local value
  value="$(setting "$2")"
  [[ -z "${value}" ]] || flags+=("$1" "${value}")
}
add --csms-basic-auth-endpoint RIG_BASIC_AUTH_ENDPOINT
add --csms-tls-endpoint RIG_TLS_ENDPOINT
add --csms-tls-ecdsa-endpoint RIG_TLS_ECDSA_ENDPOINT
add --csms-client-certificate-endpoint RIG_CLIENT_CERTIFICATE_ENDPOINT
add --csms-client-certificate-ecdsa-endpoint RIG_CLIENT_CERTIFICATE_ECDSA_ENDPOINT

if [[ "${RIG_LAB:-1}" != 0 ]]; then
  # The VAT number of an EV driver is no value of the lab.
  curl --fail --silent http://lab:8110/values.json |
    sed 's/^{/{"vat-number": "DE123456789",/' >/tmp/values.json
  flags+=(--values-file /tmp/values.json)
fi

stories=()
case "${version}" in
  "") for story in ${RIG_SMOKE_STORIES}; do stories+=("/octane/scenarios/${story}"); done ;;
  1.6) stories=(/octane/scenarios/v16) ;;
  2.0.1) stories=(/octane/scenarios/v201) ;;
  # OCPP 2.1 has the stories of OCPP 2.0.1 too.
  2.1) stories=(/octane/scenarios/v201 /octane/scenarios/v21) ;;
  *)
    echo "rig: no such OCPP version: ${version}" >&2
    exit 2
    ;;
esac
[[ -z "${version}" ]] || flags+=(--ocpp-version "${version}")
read -r -a filters <<<"${RIG_FILTER:-}"
for filter in "${filters[@]}"; do
  flags+=(--story "${filter}")
done

# 16 printable characters, because a CSMS can store a password as text.
# Octane takes their hexadecimal form.
OCTANE_STATION_PASSWORD="$(openssl rand -hex 8 | tr -d '\n' | od -An -v -tx1 | tr -d ' \n')"
export OCTANE_STATION_PASSWORD

status=0
octane --config /rig/octane.yml --no-cache run "${stories[@]}" "${flags[@]}" \
  --report-dir "/results/${name}" --report-format json,html --progress text || status=$?
chown -R "${RIG_USER:-0:0}" /results
exit "${status}"
