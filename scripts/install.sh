#!/bin/sh
# Install the latest SilentDrop on macOS or Linux.
#
#   SILENTDROP_DIR   where to put the program (default: ~/.local/bin)
set -eu

main() {
  url=${SILENTDROP_URL:-https://github.com/akram-jemal/silentdrop/releases/latest/download}
  dir=${SILENTDROP_DIR:-$HOME/.local/bin}

  case $(uname -s) in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) fail "this script supports macOS and Linux. For Windows, download the zip file from the releases page" ;;
  esac
  case $(uname -m) in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *) fail "there is no build for $(uname -m)" ;;
  esac

  file=silentdrop_${os}_$arch.tar.gz
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  echo "Downloading SilentDrop for $os $arch"
  curl -fsSL "$url/$file" -o "$tmp/$file" || fail "the download failed"
  curl -fsSL "$url/checksums.txt" -o "$tmp/checksums.txt" || fail "the checksum download failed"

  want=$(awk -v f="$file" '$2 == f {print $1}' "$tmp/checksums.txt")
  if command -v sha256sum >/dev/null; then
    got=$(sha256sum "$tmp/$file" | cut -d ' ' -f 1)
  else
    got=$(shasum -a 256 "$tmp/$file" | cut -d ' ' -f 1)
  fi
  [ -n "$want" ] && [ "$want" = "$got" ] || fail "the download does not match its checksum"

  tar -xzf "$tmp/$file" -C "$tmp" silentdrop
  mkdir -p "$dir"
  install -m 755 "$tmp/silentdrop" "$dir/silentdrop"
  echo "Installed to $dir/silentdrop"
  case ":$PATH:" in
    *":$dir:"*) echo "Run: silentdrop" ;;
    *) echo "Add $dir to your PATH, or run: $dir/silentdrop" ;;
  esac
}

fail() {
  echo "silentdrop: $1" >&2
  exit 1
}

main
