#!/bin/sh
# Install obs-cli: curl -fsSL https://raw.githubusercontent.com/EdamAme-x/simple-obs-cli/main/install.sh | sh
# Env: OBS_CLI_VERSION (default: latest), OBS_CLI_INSTALL_DIR (default: ~/.local/bin)
set -eu
repo="EdamAme-x/simple-obs-cli"
os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in linux|darwin) ;; *) echo "unsupported OS: $os (on Windows use install.ps1)" >&2; exit 1 ;; esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "unsupported arch: $(uname -m)" >&2; exit 1 ;;
esac
if [ -n "${OBS_CLI_VERSION:-}" ]; then base="https://github.com/$repo/releases/download/$OBS_CLI_VERSION"
else base="https://github.com/$repo/releases/latest/download"; fi
dir="${OBS_CLI_INSTALL_DIR:-$HOME/.local/bin}"
mkdir -p "$dir"
curl -fsSL "$base/obs-cli_${os}_${arch}" -o "$dir/obs-cli.tmp"
chmod +x "$dir/obs-cli.tmp"
mv "$dir/obs-cli.tmp" "$dir/obs-cli"
echo "installed: $dir/obs-cli"

case ":$PATH:" in
  *":$dir:"*) ;;
  *)
    line="export PATH=\"$dir:\$PATH\""
    case "${SHELL:-}" in
      */zsh) rc="$HOME/.zshrc" ;;
      */bash) rc="$HOME/.bashrc"; [ "$os" = darwin ] && rc="$HOME/.bash_profile" ;;
      */fish) rc="$HOME/.config/fish/config.fish"; line="fish_add_path $dir" ;;
      *) rc="$HOME/.profile" ;;
    esac
    grep -qsF "$line" "$rc" || printf '\n%s\n' "$line" >> "$rc"
    echo "added $dir to PATH in $rc (open a new shell, or: $line)"
    ;;
esac
