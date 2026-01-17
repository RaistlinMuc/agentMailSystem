#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<USAGE
Usage: install.sh [--prefix DIR] [--dry-run] [--build]

Installs all executable files from this build/ directory into a global PATH location.

Examples:
  sudo ./build/install.sh
  sudo ./build/install.sh --prefix /usr/local/bin
  ./build/install.sh --dry-run
USAGE
}

prefix=""
dry_run=0
do_build=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --prefix)
      shift
      prefix="${1:-}"
      ;;
    --dry-run)
      dry_run=1
      ;;
    --build)
      do_build=1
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

if [[ "$do_build" -eq 1 ]]; then
  repo_root="$(cd -- "$script_dir/.." && pwd)"
  (cd -- "$repo_root" && make build)
fi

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
  bins+=("$f")
done

if [[ "${#bins[@]}" -eq 0 ]]; then
  echo "no executables found in $script_dir (run: make build)" >&2
  exit 1
fi

echo "Installing ${#bins[@]} binaries to: $prefix"
for f in "${bins[@]}"; do
  base="$(basename "$f")"
  if [[ "$dry_run" -eq 1 ]]; then
    echo "  would install: $base -> $prefix/$base"
  else
    install -m 0755 "$f" "$prefix/$base"
    echo "  installed: $base"
  fi
done

echo "Done."
