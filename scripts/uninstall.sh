#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<USAGE
Usage: uninstall.sh [--prefix DIR] [--dry-run]

Removes installed binaries from the prefix, based on executables present in this build/ directory.

Examples:
  sudo ./build/uninstall.sh
  sudo ./build/uninstall.sh --prefix /usr/local/bin
USAGE
}

prefix=""
dry_run=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --prefix)
      shift
      prefix="${1:-}"
      ;;
    --dry-run)
      dry_run=1
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "unknown arg: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
  shift || true
done

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"

if [[ -z "$prefix" ]]; then
  case "$(uname -s)" in
    Darwin)
      if [[ -d "/opt/homebrew/bin" ]]; then
        prefix="/opt/homebrew/bin"
      else
        prefix="/usr/local/bin"
      fi
      ;;
    Linux)
      prefix="/usr/local/bin"
      ;;
    *)
      prefix="/usr/local/bin"
      ;;
  esac
fi

if [[ ! -d "$prefix" ]]; then
  echo "prefix dir does not exist: $prefix" >&2
  exit 1
fi

bins=()
for f in "$script_dir"/*; do
  [[ -f "$f" ]] || continue
  [[ -x "$f" ]] || continue
  case "$(basename "$f")" in
    *.sh) continue ;;
    .DS_Store) continue ;;
  esac
  bins+=("$(basename "$f")")
done

if [[ "${#bins[@]}" -eq 0 ]]; then
  echo "no executables found in $script_dir (nothing to uninstall)" >&2
  exit 0
fi

echo "Removing ${#bins[@]} binaries from: $prefix"
for base in "${bins[@]}"; do
  target="$prefix/$base"
  if [[ "$dry_run" -eq 1 ]]; then
    echo "  would remove: $target"
  else
    rm -f "$target"
    echo "  removed: $base"
  fi
done

echo "Done."
