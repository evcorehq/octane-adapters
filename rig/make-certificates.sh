#!/usr/bin/env bash
# Makes the TLS files of a rig run: a root certificate, two server
# certificates for the CSMS that it signs, one with an RSA key and one
# with an ECDSA key, and the client certificate of the station. The four
# cipher suites that the OCPP 1.6 Security Whitepaper requires need both
# kinds of server certificate (requirement A00.FR.317).
#
# Usage: rig/make-certificates.sh <directory>
#
#   ca.pem       the root certificate, for the stations and the CSMS
#   ca.key       its private key
#   server.pem   both server certificates, for the CSMS
#   server.key   the private keys of both, for the CSMS
#   rsa.pem      the RSA server certificate alone
#   rsa.key      its private key
#   ecdsa.pem    the ECDSA server certificate alone
#   ecdsa.key    its private key
#   station.pem  the client certificate of the station, for security
#                profile 3
#   station.key  its private key
#   station-expired.pem  a certificate for the same key that is not valid any more
#   station-other.pem    a certificate for the same key with the name of another
#                        station
#   signing-ca.pem  another root certificate, for a CSMS that signs the new
#                certificate of a station and must tell it from the first one
#   signing-ca.key  its private key
#   client-ca.pem   both root certificates
#   iso15118/    the files of the Plug and Charge CAs: mo-root.pem with
#                the root certificate, v2g-root.pem with the root certificate that
#                Octane installs too, and cpo-sub-ca.pem with cpo-sub-ca.key,
#                which signs the V2G certificates of stations
#   proxy.pem    the client certificate of the TLS proxy, for a CSMS that checks
#                who sends it the requests
#   proxy.key    its private key
#
# Every run makes new files, valid for a week. They protect nothing: the
# keys are readable for everybody, because the programs run in containers
# under other users.
set -euo pipefail

dir="${1:?usage: rig/make-certificates.sh <directory>}"
days=7
organization="octaneadapters rig"

p256=(-newkey ec -pkeyopt ec_paramgen_curve:P-256)

mkdir -p "${dir}/iso15118"
cd "${dir}"

quiet_openssl() {
  local output
  if ! output="$(openssl "$@" 2>&1)"; then
    echo "${output}" >&2
    return 1
  fi
}

quiet_openssl req -x509 -newkey rsa:2048 -nodes -sha256 -days "${days}" \
  -subj "/O=${organization}/CN=Rig root" \
  -addext "basicConstraints=critical,CA:TRUE" \
  -addext "keyUsage=critical,keyCertSign,cRLSign" \
  -keyout ca.key -out ca.pem

quiet_openssl req -x509 "${p256[@]}" -nodes -sha256 -days "${days}" \
  -subj "/O=${organization}/CN=Rig signing CA" \
  -addext "basicConstraints=critical,CA:TRUE" \
  -addext "keyUsage=critical,keyCertSign,cRLSign" \
  -keyout signing-ca.key -out signing-ca.pem
cat ca.pem signing-ca.pem >client-ca.pem

# The commonName is the host name of the CSMS, and organizationName is
# set (requirements A00.FR.509 and A00.FR.510). The lab has the same certificate,
# also when it plays the VAT service of the European Commission.
cat >server.ext <<'EXTENSIONS'
basicConstraints=critical,CA:FALSE
keyUsage=critical,digitalSignature,keyEncipherment
extendedKeyUsage=serverAuth
subjectAltName=DNS:csms,DNS:lab,DNS:ec.europa.eu
EXTENSIONS

# The commonName is the serial number of the station, and the organizationName is
# the CPO (requirements A00.FR.404 and A00.FR.405). The serial number is also the
# identity of the station, because some CSMSs compare the two.
cat >station.ext <<'EXTENSIONS'
basicConstraints=critical,CA:FALSE
keyUsage=critical,digitalSignature
extendedKeyUsage=clientAuth
EXTENSIONS

# request <name> <commonName> <key options...>: a new key and a request for it.
request() {
  local name="$1" common_name="$2"
  shift 2
  quiet_openssl req -new -nodes "$@" \
    -subj "/O=${organization}/CN=${common_name}" \
    -keyout "${name}.key" -out "${name}.csr"
}

# sign <name> <extensions> <options...>: the certificate for <name>.csr.
sign() {
  local name="$1" extensions="$2"
  shift 2
  quiet_openssl x509 -req -sha256 -in "${name}.csr" "$@" \
    -CA ca.pem -CAkey ca.key -set_serial "0x$(openssl rand -hex 16)" \
    -extfile "${extensions}" -out "${name}.pem"
}

request rsa csms -newkey rsa:2048
sign rsa server.ext -days "${days}"
request ecdsa csms "${p256[@]}"
sign ecdsa server.ext -days "${days}"
request proxy tls-proxy "${p256[@]}"
sign proxy station.ext -days "${days}"

request station CP01 "${p256[@]}"
sign station station.ext -days "${days}"
cp station.csr station-expired.csr
sign station-expired station.ext \
  -not_before 20260101000000Z -not_after 20260201000000Z
quiet_openssl req -new -key station.key -out station-other.csr \
  -subj "/O=${organization}/CN=CP99"
sign station-other station.ext -days "${days}"

cat >sub-ca.ext <<'EXTENSIONS'
basicConstraints=critical,CA:TRUE,pathlen:0
keyUsage=critical,keyCertSign,cRLSign
EXTENSIONS
request iso15118/cpo-sub-ca "Rig CPO sub CA" "${p256[@]}"
sign iso15118/cpo-sub-ca sub-ca.ext -days "${days}"
# A CSMS that installs only the V2G roots of its files must have the one that the
# stories install.
cat /octane/test_certificate.pem ca.pem >iso15118/v2g-root.pem
cp ca.pem iso15118/mo-root.pem

cat rsa.pem ecdsa.pem >server.pem
cat rsa.key ecdsa.key >server.key
rm -f ./*.csr ./*.ext iso15118/*.csr
chmod 644 ./*.pem ./*.key iso15118/*
