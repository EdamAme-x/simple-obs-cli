#!/bin/sh
# End-to-end test for install.sh and `obs-cli update` against a local mirror.
# Usage: scripts/test-install.sh   (needs go, python3)
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
pid=
cleanup() { [ -n "$pid" ] && kill "$pid" 2>/dev/null; rm -rf "$work"; }
trap cleanup EXIT INT TERM
fail() { echo "FAIL: $*" >&2; exit 1; }
ok() { echo "ok: $*"; }

os=$(go env GOOS); arch=$(go env GOARCH); plat="${os}_${arch}"
port=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1])')
base="http://127.0.0.1:$port"
mkdir -p "$work/www/versions" "$work/www/dl"

build() { # version
  mkdir -p "$work/www/dl/$1"
  (cd "$root" && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$1" -o "$work/www/dl/$1/obs-cli_$plat" ./cmd/obs-cli)
  (cd "$work/www/dl/$1" && { sha256sum "obs-cli_$plat" 2>/dev/null || shasum -a 256 "obs-cli_$plat"; } >checksums.txt)
  (cd "$root" && go run ./tools/genmanifest -version "$1" -checksums "$work/www/dl/$1/checksums.txt" -download "$base/dl/$1") >"$work/www/versions/$1.json"
}
build v0.0.1
build v9.9.9
cp "$work/www/versions/v9.9.9.json" "$work/www/manifest.json"
(cd "$work/www" && exec python3 -m http.server "$port" --bind 127.0.0.1 >/dev/null 2>&1) &
pid=$!
for _ in $(seq 50); do python3 -c "import urllib.request; urllib.request.urlopen('$base/manifest.json')" 2>/dev/null && break; sleep 0.1; done

run_install() { # extra env...
  env -i PATH=/usr/bin:/bin HOME="$work/home" SHELL=/bin/bash OBS_CLI_DIST_URL="$base" OBS_CLI_INSTALL_DIR="$work/home/bin" "$@" sh "$root/install.sh"
}

# 1. latest
run_install >/dev/null 2>&1 || fail "install latest"
[ "$("$work/home/bin/obs-cli" version)" = v9.9.9 ] || fail "latest version"
rc="$work/home/.bashrc"; [ "$os" = darwin ] && rc="$work/home/.bash_profile"
grep -qF "export PATH=\"$work/home/bin:\$PATH\"" "$rc" || fail "PATH not added to $rc"
ok "install latest + PATH"

# 2. idempotent profile edit
run_install >/dev/null 2>&1 || fail "reinstall"
[ "$(grep -c 'export PATH' "$rc")" = 1 ] || fail "PATH added twice"
ok "reinstall is idempotent"

# 3. pinned version, with and without the v prefix
run_install OBS_CLI_VERSION=0.0.1 >/dev/null 2>&1 || fail "install pinned"
[ "$("$work/home/bin/obs-cli" version)" = v0.0.1 ] || fail "pinned version"
ok "pinned version"

# 4. self-update from the same mirror
OBS_CLI_DIST_URL="$base" "$work/home/bin/obs-cli" update --check | grep -q '"updateAvailable": true' || fail "update --check"
OBS_CLI_DIST_URL="$base" "$work/home/bin/obs-cli" update >/dev/null || fail "update"
[ "$("$work/home/bin/obs-cli" version)" = v9.9.9 ] || fail "updated version"
OBS_CLI_DIST_URL="$base" "$work/home/bin/obs-cli" update | grep -q "up to date" || fail "up to date"
ok "obs-cli update"

# 5. compact manifest is parsed too
python3 -c "import json,sys; json.dump(json.load(open(sys.argv[1])), open(sys.argv[1],'w'))" "$work/www/manifest.json"
rm -rf "$work/home/bin"
run_install OBS_CLI_NO_MODIFY_PATH=1 >/dev/null 2>&1 || fail "compact manifest"
[ "$("$work/home/bin/obs-cli" version)" = v9.9.9 ] || fail "compact manifest version"
ok "compact manifest"

# 6. tampered binary is rejected and nothing is installed
rm -rf "$work/home/bin"
echo tampered >>"$work/www/dl/v9.9.9/obs-cli_$plat"
if run_install >/dev/null 2>"$work/err"; then fail "tampered binary installed"; fi
grep -q "checksum mismatch" "$work/err" || fail "no checksum error: $(cat "$work/err")"
[ ! -e "$work/home/bin/obs-cli" ] || fail "binary left behind"
OBS_CLI_DIST_URL="$base" "$work/www/dl/v0.0.1/obs-cli_$plat" update 2>&1 | grep -q "checksum mismatch" || fail "update accepted tampered binary"
ok "checksum verification"

# 7. unknown platform / missing version
sed "s/\"$plat\"/\"plan9_386\"/" "$work/www/versions/v0.0.1.json" >"$work/www/manifest.json"
if run_install >/dev/null 2>"$work/err"; then fail "installed without a build"; fi
grep -q "no build for $plat" "$work/err" || fail "no platform error"
if run_install OBS_CLI_VERSION=v1.2.3 >/dev/null 2>&1; then fail "installed missing version"; fi
ok "error cases"
echo "all installer tests passed"
