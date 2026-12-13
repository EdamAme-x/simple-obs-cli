#!/bin/sh
# Install obs-cli on Linux / macOS:
#   curl -fsSL https://raw.githubusercontent.com/EdamAme-x/simple-obs-cli/master/install.sh | sh
#
# Environment:
#   OBS_CLI_VERSION         version to install, e.g. v1.2.3 (default: latest)
#   OBS_CLI_INSTALL_DIR     install directory (default: ~/.local/bin)
#   OBS_CLI_NO_MODIFY_PATH  set to 1 to leave shell profiles untouched
#   OBS_CLI_DIST_URL        manifest base URL, e.g. an internal mirror
#                           (default: https://raw.githubusercontent.com/EdamAme-x/simple-obs-cli/dist)
set -eu

DIST_URL="${OBS_CLI_DIST_URL:-https://raw.githubusercontent.com/EdamAme-x/simple-obs-cli/dist}"
DIST_URL="${DIST_URL%/}"
INSTALL_DIR="${OBS_CLI_INSTALL_DIR:-$HOME/.local/bin}"

say() { printf '%s\n' "$*" >&2; }
die() { say "error: $*"; exit 1; }

fetch() { # url dest
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --proto '=https,http' --retry 3 "$1" -o "$2"
  elif command -v wget >/dev/null 2>&1; then
    wget -q -O "$2" "$1"
  else
    die "curl or wget is required"
  fi
}

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1
  elif command -v shasum >/dev/null 2>&1; then shasum -a 256 "$1" | cut -d' ' -f1
  elif command -v openssl >/dev/null 2>&1; then openssl dgst -sha256 "$1" | sed 's/.*= *//'
  else die "sha256sum, shasum or openssl is required"
  fi
}

detect_platform() {
  os=$(uname -s | tr '[:upper:]' '[:lower:]')
  case "$os" in
    linux | darwin) ;;
    *) die "unsupported OS: $os (on Windows use install.ps1)" ;;
  esac
  case "$(uname -m)" in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *) die "unsupported architecture: $(uname -m)" ;;
  esac
  echo "${os}_${arch}"
}

# Prints "<url> <sha256>" for a platform. Works on pretty and compact JSON;
# relies on the manifest writing "url" before "sha256" (see internal/update).
manifest_asset() { # manifest platform
  tr -d '\n\r' <"$1" | sed -n "s/.*\"$2\"[[:space:]]*:[[:space:]]*{[[:space:]]*\"url\"[[:space:]]*:[[:space:]]*\"\([^\"]*\)\"[[:space:]]*,[[:space:]]*\"sha256\"[[:space:]]*:[[:space:]]*\"\([0-9a-fA-F]\{64\}\)\".*/\1 \2/p"
}

manifest_version() {
  tr -d '\n\r' <"$1" | sed -n 's/^[[:space:]]*{[[:space:]]*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p'
}

add_to_path() {
  case ":$PATH:" in *":$INSTALL_DIR:"*) return ;; esac
  if [ "${OBS_CLI_NO_MODIFY_PATH:-0}" = 1 ]; then
    say "note: $INSTALL_DIR is not in PATH"
    return
  fi
  line="export PATH=\"$INSTALL_DIR:\$PATH\""
  case "${SHELL:-}" in
    */zsh) rc="${ZDOTDIR:-$HOME}/.zshrc" ;;
    */bash) if [ "$(uname -s)" = Darwin ]; then rc="$HOME/.bash_profile"; else rc="$HOME/.bashrc"; fi ;;
    */fish)
      rc="$HOME/.config/fish/config.fish"
      line="fish_add_path $INSTALL_DIR"
      ;;
    *) rc="$HOME/.profile" ;;
  esac
  mkdir -p "$(dirname "$rc")"
  grep -qsF "$line" "$rc" || printf '\n# obs-cli\n%s\n' "$line" >>"$rc"
  say "added $INSTALL_DIR to PATH in $rc (restart your shell, or run: $line)"
}

main() {
  platform=$(detect_platform)
  version="${OBS_CLI_VERSION:-latest}"
  case "$version" in
    latest) manifest_url="$DIST_URL/manifest.json" ;;
    v*) manifest_url="$DIST_URL/versions/$version.json" ;;
    *) manifest_url="$DIST_URL/versions/v$version.json" ;;
  esac

  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT INT TERM
  fetch "$manifest_url" "$tmp/manifest.json" || die "cannot download $manifest_url"
  resolved=$(manifest_version "$tmp/manifest.json")
  asset=$(manifest_asset "$tmp/manifest.json" "$platform")
  [ -n "$asset" ] || die "no build for $platform in $manifest_url"
  url=${asset% *}
  want=${asset#* }

  say "downloading obs-cli $resolved ($platform)"
  fetch "$url" "$tmp/obs-cli" || die "cannot download $url"
  got=$(sha256 "$tmp/obs-cli")
  [ "$(echo "$got" | tr 'A-F' 'a-f')" = "$(echo "$want" | tr 'A-F' 'a-f')" ] || die "checksum mismatch for $url (expected $want, got $got)"

  mkdir -p "$INSTALL_DIR"
  chmod 0755 "$tmp/obs-cli"
  mv -f "$tmp/obs-cli" "$INSTALL_DIR/obs-cli"
  say "installed $INSTALL_DIR/obs-cli $("$INSTALL_DIR/obs-cli" version)"
  add_to_path
}

main "$@"
