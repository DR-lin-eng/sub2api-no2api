#!/bin/sh
set -eu

SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
BACKEND_DIR="$(CDPATH= cd -- "${SCRIPT_DIR}/.." && pwd)"
cd "${BACKEND_DIR}"

MODE="${1:-}"
SHARDS="${GO_TEST_SHARDS:-4}"
MAX_PATTERN_BYTES=48000

SHARDED_UNIT_PKGS="
github.com/DR-lin-eng/sub2api-no2api/internal/application/service
github.com/DR-lin-eng/sub2api-no2api/internal/transport/http/handler
"

usage() {
  echo "Usage: $0 <unit|integration|default>" >&2
  exit 2
}

is_sharded_pkg() {
  target="$1"
  for sharded_pkg in ${SHARDED_UNIT_PKGS}; do
    if [ "${sharded_pkg}" = "${target}" ]; then
      return 0
    fi
  done
  return 1
}

run_sharded_pkg() {
  tags="$1"
  pkg="$2"
  shards="$3"
  shard_tmpdir="$(mktemp -d)"

  if [ -n "${tags}" ]; then
    pkg_dir="$(go list -tags="${tags}" -f '{{.Dir}}' "${pkg}")"
  else
    pkg_dir="$(go list -f '{{.Dir}}' "${pkg}")"
  fi
  bin="${shard_tmpdir}/pkg.test"

  start_ts="$(date +%s)"
  if [ -n "${tags}" ]; then
    go test -tags="${tags}" -c -o "${bin}" "${pkg}"
  else
    go test -c -o "${bin}" "${pkg}"
  fi
  compile_ts="$(date +%s)"

  tests_file="${shard_tmpdir}/all_tests.txt"
  (
    cd "${pkg_dir}"
    "${bin}" -test.list '^(Test|Example|Fuzz)' | grep -E '^(Test|Example|Fuzz)' > "${tests_file}"
  )

  total="$(wc -l < "${tests_file}" | tr -d ' ')"
  if [ "${total}" -eq 0 ]; then
    echo "ERROR: ${pkg} matched 0 tests" >&2
    rm -rf "${shard_tmpdir}"
    return 1
  fi

  pids=""
  i=0
  while [ "${i}" -lt "${shards}" ]; do
    shard_list="${shard_tmpdir}/shard_${i}.txt"
    awk -v s="${shards}" -v idx="${i}" '(NR-1)%s==idx {print}' "${tests_file}" > "${shard_list}"
    if [ -s "${shard_list}" ]; then
      (
        cd "${pkg_dir}"
        log="${shard_tmpdir}/shard_${i}.log"
        : > "${log}"
        pattern=""
        while IFS= read -r name; do
          [ -z "${name}" ] && continue
          if [ -z "${pattern}" ]; then
            pattern="${name}"
          else
            next_len=$(( ${#pattern} + 1 + ${#name} ))
            if [ "${next_len}" -gt "${MAX_PATTERN_BYTES}" ]; then
              "${bin}" -test.run "^(${pattern})$" >> "${log}" 2>&1
              pattern="${name}"
            else
              pattern="${pattern}|${name}"
            fi
          fi
        done < "${shard_list}"
        if [ -n "${pattern}" ]; then
          "${bin}" -test.run "^(${pattern})$" >> "${log}" 2>&1
        fi
      ) &
      pids="${pids} $!"
    fi
    i=$((i + 1))
  done

  failed=0
  for pid in ${pids}; do
    if ! wait "${pid}"; then
      failed=1
    fi
  done
  end_ts="$(date +%s)"

  if [ "${failed}" -ne 0 ]; then
    echo "FAIL	${pkg}	($((end_ts - start_ts))s)" >&2
    i=0
    while [ "${i}" -lt "${shards}" ]; do
      log="${shard_tmpdir}/shard_${i}.log"
      if [ -f "${log}" ] && grep -qE '(^--- FAIL:|^FAIL$|^panic:)' "${log}"; then
        echo "=== shard ${i} failure output (${pkg}) ===" >&2
        cat "${log}" >&2
      fi
      i=$((i + 1))
    done
    rm -rf "${shard_tmpdir}"
    return 1
  fi

  printf 'ok  \t%s\t%ds (%d tests, %d shards, build %ds)\n' \
    "${pkg}" "$((end_ts - start_ts))" "${total}" "${shards}" "$((compile_ts - start_ts))"
  rm -rf "${shard_tmpdir}"
}

run_unit() {
  tmpdir="$(mktemp -d)"
  trap 'rm -rf "${tmpdir}"' EXIT

  go list -tags=unit -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./... > "${tmpdir}/unit_pkgs.txt"

  if [ ! -s "${tmpdir}/unit_pkgs.txt" ]; then
    echo "ERROR: no unit test packages discovered" >&2
    return 1
  fi

  other_pkgs=""
  heavy_pkgs=""
  while IFS= read -r unit_pkg; do
    [ -z "${unit_pkg}" ] && continue
    if [ "${SHARDS}" -gt 1 ] && is_sharded_pkg "${unit_pkg}"; then
      heavy_pkgs="${heavy_pkgs} ${unit_pkg}"
    else
      other_pkgs="${other_pkgs} ${unit_pkg}"
    fi
  done < "${tmpdir}/unit_pkgs.txt"

  if [ -n "${other_pkgs}" ]; then
    # shellcheck disable=SC2086
    go test -tags=unit ${other_pkgs}
  fi

  for heavy_pkg in ${heavy_pkgs}; do
    run_sharded_pkg "unit" "${heavy_pkg}" "${SHARDS}"
  done

  go test -tags=mcp_go_client_oauth ./internal/transport/http/server/routes -run TestMCPOAuthOfficialGoSDKInteroperability -count=1
}

run_integration() {
  tmpdir="$(mktemp -d)"
  trap 'rm -rf "${tmpdir}"' EXIT

  go list -f '{{.ImportPath}} {{len .TestGoFiles}} {{len .XTestGoFiles}}' ./... | sort > "${tmpdir}/default.txt"
  go list -tags=integration -f '{{.ImportPath}} {{len .TestGoFiles}} {{len .XTestGoFiles}}' ./... | sort > "${tmpdir}/integration.txt"

  integ_pkgs="$(comm -13 "${tmpdir}/default.txt" "${tmpdir}/integration.txt" | awk '{print $1}')"

  if [ -z "${integ_pkgs}" ]; then
    echo "ERROR: no integration test packages discovered" >&2
    return 1
  fi

  # shellcheck disable=SC2086
  go test -tags=integration ${integ_pkgs}
}

run_default() {
  tmpdir="$(mktemp -d)"
  trap 'rm -rf "${tmpdir}"' EXIT

  go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./... > "${tmpdir}/default_pkgs.txt"

  if [ ! -s "${tmpdir}/default_pkgs.txt" ]; then
    echo "ERROR: no test packages discovered" >&2
    return 1
  fi

  pkgs="$(cat "${tmpdir}/default_pkgs.txt")"
  # shellcheck disable=SC2086
  go test ${pkgs}
}

case "${MODE}" in
  unit)
    run_unit
    ;;
  integration)
    run_integration
    ;;
  default)
    run_default
    ;;
  *)
    usage
    ;;
esac
