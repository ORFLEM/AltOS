#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
base=$PWD
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/root" "$work/cache" "$work/tools" "$work/backend"
(cd validator; GO111MODULE=off go test -count=1 -v; GO111MODULE=off go build -o "$work/altval" .)
go build -o "$work/backend/xbps-adapter" backends/xbps/adapter.go
cp backends/xbps/xbps.backend.alt "$work/backend/"
cat > "$work/tools/xbps-install.static" <<'MOCK'
#!/bin/sh
set -eu
[ "$XBPS_ARCH" = x86_64 ]
printf '%s\n' "$@" > "$MOCK_ARGS"
[ "${MOCK_FAIL:-0}" = 0 ] || exit 42
printf 'MOCK: install accepted\n'
MOCK
chmod +x "$work/tools/xbps-install.static"
mkdir -p "$work/tools/xbps-trust"
printf 'mock key' > "$work/tools/xbps-trust/abcd.plist"
(cd "$work/tools/xbps-trust"; sha256sum abcd.plist > SHA256SUMS)
export MOCK_ARGS="$work/args"
"$work/altval" -plan example-etc/configuration.alt > "$work/plan.json"
args=(-backend-request xbps -root "$work/root" -cache "$work/cache" -tools "$work/tools")
"$work/altval" "${args[@]}" example-etc/configuration.alt > "$work/request.json"
"$work/altval" "${args[@]}" -backend-manifest "$work/backend/xbps.backend.alt" example-etc/configuration.alt > "$work/response.json"
python3 - "$work" <<'PY'
import json, pathlib, sys
p=pathlib.Path(sys.argv[1]); r=json.loads((p/'request.json').read_text()); a=(p/'args').read_text().splitlines(); assert json.loads((p/'response.json').read_text())['ok']; assert a==['-r',r['root'],'-c',r['cache'],'-i','-R',r['repository'],'-y',*r['packages']],a; assert r['packages']; print('PASS: request and native argv match')
PY
rm -rf "$work/root/var"
if MOCK_FAIL=1 "$work/altval" "${args[@]}" -backend-manifest "$work/backend/xbps.backend.alt" example-etc/configuration.alt; then echo 'FAIL: native failure ignored'; exit 1; fi
 echo 'PASS: native failure propagated'

rm -rf "$work/root/var"
cat > "$work/runner" <<'MOCK'
#!/bin/sh
set -eu
[ "$#" = 4 ]
[ -d "$1" ] && [ -d "$2" ] && [ -d "$3" ]
exec "$4"
MOCK
chmod +x "$work/runner"
"$work/altval" "${args[@]}" -staging-runner "$work/runner" -backend-manifest "$work/backend/xbps.backend.alt" example-etc/configuration.alt > "$work/staged.json"
python3 -c 'import json,sys; assert json.load(open(sys.argv[1]))["ok"]' "$work/staged.json"
echo 'PASS: staging runner dispatch'

rm -rf "$work/root/var"
printf tampered >> "$work/tools/xbps-trust/abcd.plist"
if "$work/altval" "${args[@]}" -backend-manifest "$work/backend/xbps.backend.alt" example-etc/configuration.alt; then exit 1; fi
echo 'PASS: tampered key rejected'
(cd "$work/tools/xbps-trust"; sha256sum abcd.plist > SHA256SUMS)
mkdir -p "$work/root/var/db/xbps/keys"
touch "$work/root/var/db/xbps/keys/unknown.plist"
if "$work/altval" "${args[@]}" -backend-manifest "$work/backend/xbps.backend.alt" example-etc/configuration.alt; then exit 1; fi
echo 'PASS: unknown preexisting key rejected'
rm -f "$work/root/var/db/xbps/keys/unknown.plist"
cp "$work/tools/xbps-trust/abcd.plist" "$work/root/var/db/xbps/keys/abcd.plist"
mkdir -p "$work/root/var/db/xbps/https___repo-fi_voidlinux_org_current"
touch "$work/root/var/db/xbps/https___repo-fi_voidlinux_org_current/x86_64-repodata"
"$work/altval" "${args[@]}" -backend-manifest "$work/backend/xbps.backend.alt" example-etc/configuration.alt > /dev/null
echo 'PASS: retry with known key and index'
printf bad >> "$work/root/var/db/xbps/keys/abcd.plist"
if "$work/altval" "${args[@]}" -backend-manifest "$work/backend/xbps.backend.alt" example-etc/configuration.alt; then exit 1; fi
echo 'PASS: modified existing key rejected'
