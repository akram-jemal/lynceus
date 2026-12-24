#!/bin/sh
# Install the latest Lynceus on macOS or Linux.
#
#   LYNCEUS_DIR   where to put the program (default: ~/.local/bin)
set -eu

main() {
  url=${LYNCEUS_URL:-https://github.com/akram-jemal/lynceus/releases/latest/download}
  dir=${LYNCEUS_DIR:-$HOME/.local/bin}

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

  file=lynceus_${os}_$arch.tar.gz
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  echo "Downloading Lynceus for $os $arch"
  curl -fsSL "$url/$file" -o "$tmp/$file" || fail "the download failed"
  curl -fsSL "$url/checksums.txt" -o "$tmp/checksums.txt" || fail "the checksum download failed"

  want=$(awk -v f="$file" '$2 == f {print $1}' "$tmp/checksums.txt")
  if command -v sha256sum >/dev/null; then
    got=$(sha256sum "$tmp/$file" | cut -d ' ' -f 1)
  else
    got=$(shasum -a 256 "$tmp/$file" | cut -d ' ' -f 1)
  fi
  [ -n "$want" ] && [ "$want" = "$got" ] || fail "the download does not match its checksum"

  tar -xzf "$tmp/$file" -C "$tmp" lynceus
  mkdir -p "$dir"
  install -m 755 "$tmp/lynceus" "$dir/lynceus"
  echo "Installed to $dir/lynceus"
  case ":$PATH:" in
    *":$dir:"*) echo "Run: lynceus" ;;
    *) echo "Add $dir to your PATH, or run: $dir/lynceus" ;;
  esac
}

fail() {
  echo "lynceus: $1" >&2
  exit 1
}

main
