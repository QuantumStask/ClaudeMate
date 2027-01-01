#!/bin/sh
# Installs the latest ClaudeMate release on macOS or Linux:
#   curl -fsSL https://raw.githubusercontent.com/QuantumStask/ClaudeMate/main/install.sh | sh
#
# CLAUDEMATE_INSTALL_DIR   where to put the program (default: ~/.local/bin)
# CLAUDEMATE_DOWNLOAD_URL  where to get the archives, for a mirror or a test
set -eu

fail() {
  echo "claudemate: $*" >&2
  exit 1
}

sha256() {
  if command -v sha256sum >/dev/null; then
    sha256sum "$1"
  else
    shasum -a 256 "$1"
  fi | cut -d ' ' -f 1
}

# Everything is in a function, so a download cut off halfway runs nothing.
main() {
  url=${CLAUDEMATE_DOWNLOAD_URL:-https://github.com/QuantumStask/ClaudeMate/releases/latest/download}
  dir=${CLAUDEMATE_INSTALL_DIR:-$HOME/.local/bin}

  case $(uname -s) in
    Darwin) os=macos ;;
    Linux) os=linux ;;
    *) fail "this script supports macOS and Linux; on Windows use install.ps1" ;;
  esac
  case $(uname -m) in
    arm64 | aarch64) arch=arm64 ;;
    x86_64 | amd64) arch=amd64 ;;
    *) fail "there is no release for $(uname -m)" ;;
  esac
  for tool in curl tar; do
    command -v "$tool" >/dev/null || fail "$tool is required"
  done

  archive=claudemate_${os}_${arch}.tar.gz
  tmp=$(mktemp -d)
  trap 'rm -rf "${tmp:?}"' EXIT
  trap 'exit 1' HUP INT TERM

  echo "Downloading $archive"
  curl -fsSL -o "$tmp/$archive" "$url/$archive" || fail "could not download $url/$archive"
  curl -fsSL -o "$tmp/checksums.txt" "$url/checksums.txt" || fail "could not download $url/checksums.txt"

  expected=$(awk -v name="$archive" '$2 == name { print $1 }' "$tmp/checksums.txt")
  [ -n "$expected" ] || fail "checksums.txt does not list $archive"
  [ "$(sha256 "$tmp/$archive")" = "$expected" ] || fail "the checksum of $archive does not match; nothing was installed"

  tar -xzf "$tmp/$archive" -C "$tmp" claudemate
  mkdir -p "$dir"
  dir=$(cd "$dir" && pwd)
  # A rename replaces the program safely even while it runs.
  cp "$tmp/claudemate" "$dir/.claudemate.new"
  chmod 755 "$dir/.claudemate.new"
  mv -f "$dir/.claudemate.new" "$dir/claudemate"
  echo "Installed $("$dir/claudemate" --version) to $dir/claudemate"

  case ":$PATH:" in
    *":$dir:"*) echo "Run: claudemate" ;;
    *)
      echo "Run: \"$dir/claudemate\""
      echo "To run it as just \"claudemate\", add this line to your shell profile (such as ~/.zshrc or ~/.bashrc):"
      echo "  export PATH=\"$dir:\$PATH\""
      ;;
  esac
}

main
