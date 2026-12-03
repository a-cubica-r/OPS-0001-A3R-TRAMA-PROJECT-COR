#!/bin/sh
# Trama installer for Linux. POSIX sh, no admin rights.
set -eu

repo="trama-project/OPS-0001-A3R-TRAMA-PROJECT-COR"
binary="trama"
install_dir="${TRAMA_INSTALL_DIR:-$HOME/.local/bin}"
version="${TRAMA_VERSION:-latest}"
download_base="${TRAMA_DOWNLOAD_BASE:-}"

say() { printf '%s\n' "$*"; }
fail() { printf 'trama install: %s\n' "$*" >&2; exit 1; }

if [ "${1:-}" = "--uninstall" ]; then
  target="$install_dir/$binary"
  if [ -e "$target" ]; then
    rm -f "$target"
    say "Removed $target"
  else
    say "Nothing to remove at $target"
  fi
  exit 0
fi

os="$(uname -s)"
[ "$os" = "Linux" ] || fail "unsupported operating system: $os (Linux only)"

machine="$(uname -m)"
case "$machine" in
  x86_64|amd64) arch="amd64" ;;
  aarch64|arm64) arch="arm64" ;;
  *) fail "unsupported architecture: $machine" ;;
esac

if [ -n "$download_base" ]; then
  case "$download_base" in
    https://*) ;;
    *)
      [ -d "$download_base" ] || fail "TRAMA_DOWNLOAD_BASE must be an https URL or a local folder"
      download_base="$(cd "$download_base" && pwd)"
      ;;
  esac
fi

if [ "$version" = "latest" ]; then
  if [ -n "$download_base" ]; then
    base="$download_base"
  else
    base="https://github.com/$repo/releases/latest/download"
  fi
else
  if [ -n "$download_base" ]; then
    base="$download_base"
  else
    base="https://github.com/$repo/releases/download/v$version"
  fi
fi

name="trama-linux-$arch"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT INT TERM

fetch() {
  url="$1"
  out="$2"
  case "$url" in
    /*|.*)
      cp "$url" "$out"
      ;;
    https://*)
      if command -v curl >/dev/null 2>&1; then
        curl -fsSL "$url" -o "$out"
      elif command -v wget >/dev/null 2>&1; then
        wget -q "$url" -O "$out"
      else
        fail "curl or wget is required"
      fi
      ;;
    *)
      fail "downloads must use https or a local folder"
      ;;
  esac
}

say "Downloading $name"
fetch "$base/$name" "$tmp/$name"
fetch "$base/SHA256SUMS" "$tmp/SHA256SUMS"

expected="$(tr -d '\r' < "$tmp/SHA256SUMS" | awk -v name="$name" '$2 == name { print $1 }')"
[ -n "$expected" ] || fail "SHA256SUMS has no entry for $name"

if command -v sha256sum >/dev/null 2>&1; then
  actual="$(sha256sum "$tmp/$name" | awk '{ print $1 }')"
elif command -v shasum >/dev/null 2>&1; then
  actual="$(shasum -a 256 "$tmp/$name" | awk '{ print $1 }')"
else
  fail "sha256sum or shasum is required to verify the download"
fi

if [ "$actual" != "$expected" ]; then
  rm -f "$tmp/$name"
  fail "checksum mismatch for $name (expected $expected, got $actual)"
fi

mkdir -p "$install_dir"
cp "$tmp/$name" "$install_dir/$binary"
chmod 755 "$install_dir/$binary"
say "Installed $install_dir/$binary"

found="$(command -v trama 2>/dev/null || true)"
if [ -n "$found" ] && [ "$found" != "$install_dir/$binary" ]; then
  say "Warning: another trama is earlier in PATH: $found. Remove it or reorder PATH so $install_dir/$binary wins."
fi

if ! command -v git >/dev/null 2>&1; then
  say "Warning: git was not found; Trama needs git 2.30 or newer."
else
  git_version="$(git --version 2>/dev/null | awk '{ print $3 }')"
  git_major="$(printf '%s' "$git_version" | cut -d. -f1)"
  git_minor="$(printf '%s' "$git_version" | cut -d. -f2)"
  if [ -n "$git_major" ] && [ -n "$git_minor" ]; then
    if [ "$git_major" -lt 2 ] || { [ "$git_major" -eq 2 ] && [ "$git_minor" -lt 30 ]; }; then
      say "Warning: git $git_version is older than 2.30."
    fi
  fi
fi

case ":$PATH:" in
  *":$install_dir:"*) ;;
  *)
    say ""
    say "Add it to your PATH for this shell:"
    say "  export PATH=\"$install_dir:\$PATH\""
    say "For future shells, add that line to your shell profile."
    ;;
esac
