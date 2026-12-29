#!/usr/bin/env bash
# Sets up EVtivity through its REST API, as an operator does:
#
#   - the root certificate of the rig is one that EVtivity trusts for Plug and
#     Charge;
#   - the lab is the contract certificate provider (pnc.provider hubject);
#   - the station CP01 has its client certificate. EVtivity takes a certificate
#     with security profile 3 only when the station got it with SignCertificate,
#     and has no API for the certificate of a new station. So the station asks for
#     it once, before the stories, and the operator gives /tls/station.pem.
#
# Usage: setup.sh <address of the API> <OCPP-J endpoint>
set -euo pipefail

api="$1"
endpoint="$2"
station=CP01

# call <method> <path>: a request with the JSON on standard input.
call() {
  curl --fail-with-body --silent --show-error --request "$1" \
    --header "Authorization: Bearer ${token}" \
    --header "Content-Type: application/json" \
    --data @- "${api}/v1$2"
}

# pem: a PEM file as the text of JSON, which has \n for the end of a line.
pem() {
  awk '{ printf "%s\\n", $0 }' "$1"
}

# value <name>: the first value of a member in the JSON on standard input.
value() {
  sed -nE "s/.*\"data\":\[\{[^}]*\"$1\":\"?([^\",}]+).*/\1/p"
}

login="$(curl --fail-with-body --silent --show-error \
  --header "Content-Type: application/json" \
  --data "{\"email\":\"${EVTIVITY_EMAIL}\",\"password\":\"${EVTIVITY_PASSWORD}\"}" \
  "${api}/v1/auth/login")"
token="$(sed -E 's/.*"token":"([^"]+)".*/\1/' <<<"${login}")"

for kind in V2GRootCertificate MORootCertificate; do
  call POST /pnc/ca-certificates >/dev/null \
    <<<"{\"certificateType\":\"${kind}\",\"certificate\":\"$(pem /tls/ca.pem)\"}"
done

call PUT /pnc/settings >/dev/null <<'SETTINGS'
{
  "hubjectBaseUrl": "http://provider:8110",
  "hubjectTokenUrl": "http://provider:8110/token",
  "hubjectClientId": "rig",
  "hubjectClientSecret": "rig"
}
SETTINGS

call POST /stations <<<"{\"stationId\":\"${station}\",\"ocppProtocol\":\"ocpp2.0.1\"}" >/dev/null
row="$(call GET "/stations?search=${station}" </dev/null | value id)"
call PATCH "/stations/${row}" <<<'{"securityProfile":0}' >/dev/null
call POST "/stations/${row}/approve" <<<"{}" >/dev/null || true

openssl req -new -key /tls/station.key -out /tmp/station.csr \
  -subj "$(openssl x509 -in /tls/station.pem -noout -subject -nameopt compat | sed 's/^subject=//')"
sed "s|@csr@|$(pem /tmp/station.csr | sed 's/\\/\\\\/g')|" \
  /evtivity/certificate.story >/tmp/certificate.story

octane --config /rig/octane.yml --no-cache run /tmp/certificate.story \
  --csms-endpoint "${endpoint}" --report-dir /tmp/report &
story=$!

request=
# The story has 35 seconds before it asks, and Octane needs a moment to start.
for ((second = 0; second < 45; second++)); do
  request="$(call GET '/pnc/csr-requests?status=pending' </dev/null | value id)"
  [[ -n "${request}" ]] && break
  sleep 1
done
if [[ -z "${request}" ]]; then
  echo "setup: the station asked for no certificate" >&2
  exit 1
fi
call POST "/pnc/csr-requests/${request}/sign" >/dev/null \
  <<<"{\"signedCertificateChain\":\"$(pem /tls/station.pem)\"}"

wait "${story}"
