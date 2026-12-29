#!/usr/bin/env bash
# Runs Octane stories against one CSMS, through its adapter. It needs Docker only.
#
# Usage:
#   rig/run.sh <csms>                     a few stories, as CI does
#   rig/run.sh <csms> score               every story of every OCPP version that
#                                         the CSMS speaks, three times, each time
#                                         on a new server; then the Octane Score
#   rig/run.sh <csms> <version> [story...]  every story of one OCPP version, once,
#                                         or the stories with these ids
#
# Environment:
#   RIG_RUNS  the number of runs for a score (default: 3)
#   RIG_PARALLEL  set to 1 to do the runs of a score at the same time, each on
#                 servers of its own. This needs more memory.
#   RIG_KEEP  set to 1 to leave the CSMS running after a run
#
# The reports and the logs of the CSMS go to results/<csms>/<run>/.
#
# rig/<csms>/compose.yaml has the CSMS with all versions pinned, and
# rig/<csms>/rig.env its endpoints. The image with our side (rig/Dockerfile) has
# Octane at the commit in rig/octane.commit.
set -euo pipefail

csms="${1:?usage: rig/run.sh <csms> [score | <version> [story...]]}"
mode="${2:-}"
rig="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
results="${rig%/*}/results/${csms}"

if [[ ! -f "${rig}/${csms}/compose.yaml" ]]; then
  echo "rig: no such CSMS: ${csms}" >&2
  exit 2
fi

compose=(docker compose --file "${rig}/${csms}/compose.yaml")
OCTANE_COMMIT="$(tr -d '[:space:]' <"${rig}/octane.commit")"
RIG_USER="$(id -u):$(id -g)"
export OCTANE_COMMIT RIG_USER

stop() {
  "${compose[@]}" --profile stories logs --no-color >"${RIG_RESULTS}/compose${RIG_VERSION:+-${RIG_VERSION}}.log" 2>&1 || true
  if [[ "${RIG_KEEP:-0}" != 1 ]]; then
    "${compose[@]}" --profile stories down --volumes --remove-orphans >/dev/null 2>&1 || true
  fi
}

# one <run> <version> <story>: a run on a new server. Failed stories are a
# result, so they stop only the run of CI.
one() {
  export RIG_RESULTS="${results}/$1" RIG_VERSION="$2" RIG_FILTER="$3"
  # The report of an earlier run must not pass for one of this run.
  rm -rf "${RIG_RESULTS:?}/${2:-short}"
  mkdir -p "${RIG_RESULTS}"
  "${compose[@]}" --profile stories down --volumes --remove-orphans >/dev/null 2>&1 || true
  trap stop EXIT
  "${compose[@]}" up --detach --wait --wait-timeout 900 --quiet-pull
  local status=0
  "${compose[@]}" run --rm --no-deps octane || status=$?
  stop
  trap - EXIT
  # Octane ends with 1 when a story failed.
  if ((status > 1)) || { ((status == 1)) && [[ -z "$2" ]]; }; then
    return "${status}"
  fi
  # A run that ended before its stories has no report.
  if ! compgen -G "${RIG_RESULTS}/${2:-short}/*/octane.json" >/dev/null; then
    echo "rig: $1 ${2:-short} has no report" >&2
    return 1
  fi
}

# versions_of <run>: every version that the CSMS speaks, one after the other.
versions_of() {
  local version
  for version in $(sed -n 's/^RIG_VERSIONS=//p' "${rig}/${csms}/rig.env"); do
    one "score/run-$1" "${version}" ""
  done
}

"${compose[@]}" build certificates

case "${mode}" in
  "") one short "" "" ;;
  score)
    rm -rf "${results}/score"
    pids=()
    for ((run = 1; run <= ${RIG_RUNS:-3}; run++)); do
      if [[ "${RIG_PARALLEL:-0}" == 1 ]]; then
        # Each run has servers and networks of its own.
        COMPOSE_PROJECT_NAME="rig-${csms}-${run}" RIG_SUBNET="$((16 * run))" \
          versions_of "${run}" &
        pids+=("$!")
      else
        versions_of "${run}"
      fi
    done
    # Wait for all of them, also after one failed: each stops its own servers.
    failed=0
    # Bash 3.2 of macOS stops at "${pids[@]}" when the list is empty.
    for pid in ${pids[@]+"${pids[@]}"}; do
      wait "${pid}" || failed=$?
    done
    if ((failed)); then
      exit "${failed}"
    fi
    reports=()
    for report in "${results}"/score/run-*/*/; do
      reports+=("/results/${report#"${results}"/score/}")
    done
    docker run --rm --volume "${results}/score:/results:ro" octane-rig:local \
      octane score "${reports[@]}" | tee "${results}/score/score.txt"
    ;;
  *) one single "${mode}" "${*:3}" ;;
esac
