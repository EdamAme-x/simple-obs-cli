#!/bin/sh
# Tests scripts/publish-manifest.sh against a local bare repository.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }
sum=e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855
printf '%s  obs-cli_linux_amd64\n%s  obs-cli_windows_amd64.exe\n' "$sum" "$sum" >"$work/checksums.txt"

git init -q --bare "$work/remote.git"
git clone -q "$root" "$work/repo" 2>/dev/null
git -C "$work/repo" remote set-url origin "$work/remote.git"
publish() { (cd "$work/repo" && sh "$root/scripts/publish-manifest.sh" "$1" "$work/checksums.txt" "https://dl/$1") >/dev/null; }
show() { git -C "$work/remote.git" show "dist:$1"; }
latest() { show manifest.json | sed -n 's/.*"version": "\(.*\)",/\1/p'; }

publish v1.0.0
[ "$(latest)" = v1.0.0 ] || fail "first release"
show README.md | grep -q "Do not edit" || fail "README"
show versions/v1.0.0.json | grep -q '"windows_amd64": {"url": "https://dl/v1.0.0/obs-cli_windows_amd64.exe"' || fail "asset line"
echo "ok: creates dist branch"

publish v1.10.0
[ "$(latest)" = v1.10.0 ] || fail "newer release"
publish v1.9.0
[ "$(latest)" = v1.10.0 ] || fail "older release overwrote latest"
show versions/v1.9.0.json >/dev/null || fail "older release not stored"
publish v2.0.0-rc.1
[ "$(latest)" = v1.10.0 ] || fail "pre-release overwrote latest"
echo "ok: latest only moves forward"

publish v1.10.0
[ "$(git -C "$work/remote.git" rev-list --count dist)" = 4 ] || fail "republish created a commit"
echo "ok: idempotent"
[ -z "$(git -C "$work/repo" worktree list | sed 1d)" ] || fail "worktree left behind"
[ "$(git -C "$work/remote.git" log -1 --format=%an dist)" = "github-actions[bot]" ] || fail "author"
echo "all publish tests passed"
