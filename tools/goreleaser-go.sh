#!/usr/bin/env bash
set -euo pipefail

# GoReleaser gobinary wrapper.
# When PREBUILT_BINARIES_DIR is set (CI matrix build), copy the prebuilt binary
# for the requested GOOS/GOARCH instead of recompiling. Locally, delegate to go.
if [ -n "${PREBUILT_BINARIES_DIR:-}" ] && [ "${1:-}" = "build" ]; then
  out_path=""
  shift
  while [ "$#" -gt 0 ]; do
    case "$1" in
      -o)
        if [ "$#" -lt 2 ]; then
          echo "goreleaser-go.sh: missing argument for -o" >&2
          exit 1
        fi
        out_path="$2"
        shift 2
        ;;
      -o=*)
        out_path="${1#-o=}"
        shift
        ;;
      *)
        shift
        ;;
    esac
  done

  if [ -z "$out_path" ]; then
    echo "goreleaser-go.sh: could not determine -o output path" >&2
    exit 1
  fi
  if [ -z "${GOOS:-}" ] || [ -z "${GOARCH:-}" ]; then
    echo "goreleaser-go.sh: GOOS and GOARCH must be set when using PREBUILT_BINARIES_DIR" >&2
    exit 1
  fi

  ext=""
  if [ "$GOOS" = "windows" ]; then
    ext=".exe"
  fi

  prebuilt=""
  for candidate in \
    "${PREBUILT_BINARIES_DIR}/sub2api_${GOOS}_${GOARCH}${ext}" \
    "${PREBUILT_BINARIES_DIR}/prebuilt-${GOOS}_${GOARCH}/sub2api${ext}" \
    "${PREBUILT_BINARIES_DIR}/${GOOS}_${GOARCH}/sub2api${ext}"; do
    if [ -f "$candidate" ]; then
      prebuilt="$candidate"
      break
    fi
  done
  if [ -z "$prebuilt" ]; then
    echo "goreleaser-go.sh: prebuilt binary not found for ${GOOS}_${GOARCH} under ${PREBUILT_BINARIES_DIR}" >&2
    exit 1
  fi

  mkdir -p "$(dirname "$out_path")"
  cp "$prebuilt" "$out_path"
  chmod +x "$out_path"
  exit 0
fi

exec go "$@"
