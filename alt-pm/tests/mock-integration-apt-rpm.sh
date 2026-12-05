#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
work=$(realpath "$(mktemp -d)")
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/root" "$work/cache" \
  "$work/tools/apt-rpm/bin" "$work/tools/apt-rpm/lib64/apt/methods" "$work/tools/apt-rpm/lib/rpm" \
  "$work/tools/aptbox-template/sources.list.d" "$work/tools/aptbox-template/vendors.list.d" "$work/tools/aptbox-template/apt.conf.d" \
  "$work/tools/apt-rpm-trust" "$work/backend" "$work/bin"

# The mock root must look installed enough for the reconfigure phase: systemd
# itself, the requested unit files and one timezone. The real systemctl is
# replaced by a stub so the test never touches the host.
prepare_root() {
  find "$work/root" -mindepth 1 -delete
  mkdir -p "$work/root/usr/lib/systemd/system" \
    "$work/root/usr/share/zoneinfo/Europe" "$work/root/usr/bin" \
    "$work/root/etc" "$work/root/var/lib/rpm"
  : > "$work/root/usr/lib/systemd/system/sshd.service"
  : > "$work/root/usr/lib/systemd/system/NetworkManager.service"
  : > "$work/root/usr/share/zoneinfo/Europe/Moscow"
  : > "$work/root/usr/bin/systemctl"
  chmod +x "$work/root/usr/bin/systemctl"
  printf 'PRETTY_NAME="ALT mock"\n' > "$work/root/etc/os-release"
}

cat > "$work/bin/systemctl" <<'MOCK'
#!/bin/sh
set -eu
log=$(cd "$(dirname "$0")/.." && pwd)/log
{ printf 'systemctl'; for a in "$@"; do printf ' %s' "$a"; done; printf '\n'; } >> "$log"
[ "${MOCK_SYSTEMCTL_FAIL:-0}" = 0 ] || exit 97
MOCK
chmod +x "$work/bin/systemctl"
export PATH="$work/bin:$PATH"
prepare_root

(cd validator; GO111MODULE=off go test -count=1 -v; GO111MODULE=off go build -o "$work/altval" .)
go build -o "$work/backend/apt-rpm-adapter" backends/apt-rpm/adapter.go
cp backends/apt-rpm/apt-rpm.backend.alt "$work/backend/"

printf '# mock vendor\n' > "$work/tools/aptbox-template/vendors.list.d/alt.list"
printf 'Important:\n  basesystem\n' > "$work/tools/aptbox-template/pkgpriorities"
printf '// mock\n' > "$work/tools/aptbox-template/apt.conf.d/00-mock.conf"

cat > "$work/tools/apt-rpm/bin/apt-get" <<'MOCK'
#!/bin/sh
set -eu
log=$(cd "$(dirname "$0")/../../.." && pwd)/log
[ -n "${LD_LIBRARY_PATH:-}" ] || exit 91
[ -n "${RPM_CONFIGDIR:-}" ] || exit 92
{ printf 'apt-get'; for a in "$@"; do printf ' %s' "$a"; done; printf '\n'; } >> "$log"
conf=""; prev=""
for a in "$@"; do [ "$prev" = "-c" ] && conf=$a; prev=$a; done
[ -n "$conf" ] && [ -f "$conf" ] || exit 93
root=$(sed -n 's/^RPM::RootDir "\(.*\)";$/\1/p' "$conf")
[ -n "$root" ] || exit 94
[ ! -e "$log.fail" ] || exit 42
case " $* " in
  *" install "*) mkdir -p "$root/etc"; printf 'PRETTY_NAME="ALT mock"\n' > "$root/etc/os-release" ;;
esac
MOCK
chmod +x "$work/tools/apt-rpm/bin/apt-get"

cat > "$work/tools/apt-rpm/bin/rpm" <<'MOCK'
#!/bin/sh
set -eu
log=$(cd "$(dirname "$0")/../../.." && pwd)/log
[ -n "${LD_LIBRARY_PATH:-}" ] || exit 91
[ -n "${RPM_CONFIGDIR:-}" ] || exit 92
{ printf 'rpm'; for a in "$@"; do printf ' %s' "$a"; done; printf '\n'; } >> "$log"
root=""; prev=""
for a in "$@"; do [ "$prev" = "--root" ] && root=$a; prev=$a; done
[ -n "$root" ] || exit 95
case " $* " in
  *" --initdb "*) mkdir -p "$root/var/lib/rpm" ;;
  *" --import "*) [ "${MOCK_IMPORT_OK:-1}" = 1 ] || exit 96 ;;
  *" -qa "*) printf 'mock-pkg 1:1-1 x86_64\n' ;;
esac
MOCK
chmod +x "$work/tools/apt-rpm/bin/rpm"

printf -- '-----BEGIN PGP PUBLIC KEY BLOCK-----\nmock\n-----END PGP PUBLIC KEY BLOCK-----\n' > "$work/tools/apt-rpm-trust/keys.asc"
(cd "$work/tools/apt-rpm-trust"; sha256sum keys.asc > SHA256SUMS)

"$work/altval" -plan example-etc/configuration-alt.alt > "$work/plan.json"
args=(-backend-request apt-rpm -root "$work/root" -cache "$work/cache" -tools "$work/tools")
"$work/altval" "${args[@]}" example-etc/configuration-alt.alt > "$work/request.json"
"$work/altval" "${args[@]}" -backend-manifest "$work/backend/apt-rpm.backend.alt" example-etc/configuration-alt.alt > "$work/response.json"

python3 - "$work" <<'PY'
import json, pathlib, re, sys
w = pathlib.Path(sys.argv[1])
r = json.loads((w/'request.json').read_text())
assert r['arch'] == 'x86_64', r
assert r['repository'] == 'http://ftp.altlinux.org/pub/distributions/ALTLinux/p11/branch', r
assert r['packages'] == ['basesystem', 'interactivesystem', 'systemd', 'openssh-server', 'NetworkManager', 'tzdata', 'iproute2', 'iputils', 'sudo', 'glibc-locales'], r
assert r['configure'] == {'hostname': 'altos', 'locale': 'ru_RU.UTF-8', 'timezone': 'Europe/Moscow'}, r
assert json.loads((w/'response.json').read_text())['ok']

# The declaration is the source of truth for the seed set; the standalone
# script must install exactly the same packages.
script = pathlib.Path('scripts/build-alt-stratum.sh').read_text()
match = re.search(r'^BASE_PACKAGES=\(\n(.*?)\n\)', script, re.M | re.S)
assert match, 'BASE_PACKAGES not found in build-alt-stratum.sh'
base = [line.strip() for line in match.group(1).splitlines() if line.strip()]
assert r['packages'] == ['basesystem', 'interactivesystem'] + base, (r['packages'], base)
print('PASS: seed set matches configuration-alt.alt and build-alt-stratum.sh')
conf = (w/'cache/apt.conf').read_text()
assert f'RPM::RootDir "{w}/root";' in conf, conf
assert f'Dir::Etc "{w}/cache/aptbox";' in conf, conf
assert f'Dir::State "{w}/cache/state";' in conf, conf
assert f'Dir::Cache "{w}/cache";' in conf, conf
assert f'Dir::Bin::methods "{w}/tools/apt-rpm/lib64/apt/methods";' in conf, conf
assert 'APT::Architecture "x86_64";' in conf, conf
src = (w/'cache/aptbox/sources.list').read_text().splitlines()
assert src == [
    'rpm http://ftp.altlinux.org/pub/distributions/ALTLinux/p11/branch x86_64 classic',
    'rpm http://ftp.altlinux.org/pub/distributions/ALTLinux/p11/branch noarch classic',
], src
log = (w/'log').read_text().splitlines()
assert log == [
    f'rpm --root {w}/root --initdb',
    f'rpm --root {w}/root --import {w}/tools/apt-rpm-trust/keys.asc',
    f'apt-get -c {w}/cache/apt.conf update',
    f'apt-get -c {w}/cache/apt.conf install -y basesystem',
    f'apt-get -c {w}/cache/apt.conf install -y interactivesystem',
    f'apt-get -c {w}/cache/apt.conf install -y systemd openssh-server NetworkManager tzdata iproute2 iputils sudo glibc-locales',
    f'systemctl --root={w}/root enable sshd.service NetworkManager.service',
], log
assert (w/'root/etc/hostname').read_text() == 'altos\n'
assert (w/'root/etc/locale.conf').read_text() == 'LANG=ru_RU.UTF-8\n'
localtime = w/'root/etc/localtime'
assert localtime.is_symlink(), localtime
assert str(localtime.readlink()) == '/usr/share/zoneinfo/Europe/Moscow', localtime.readlink()
assert (w/'root/etc/machine-id').read_text() == ''
assert (w/'root/sbin/init').is_symlink(), 'sbin/init'
print('PASS: apt-rpm request, aptbox, sources, install order and reconfigure')
PY

prepare_root
: > "$work/log"
touch "$work/log.fail"
if "$work/altval" "${args[@]}" -backend-manifest "$work/backend/apt-rpm.backend.alt" example-etc/configuration-alt.alt; then
  echo 'FAIL: native failure ignored'; exit 1
fi
rm -f "$work/log.fail"
echo 'PASS: native failure propagated'

prepare_root
: > "$work/log"
cat > "$work/runner" <<'MOCK'
#!/bin/sh
set -eu
[ "$#" = 4 ]
[ -d "$1" ] && [ -d "$2" ] && [ -d "$3" ]
exec "$4"
MOCK
chmod +x "$work/runner"
"$work/altval" "${args[@]}" -staging-runner "$work/runner" -backend-manifest "$work/backend/apt-rpm.backend.alt" example-etc/configuration-alt.alt > "$work/staged.json"
python3 -c 'import json,sys; assert json.load(open(sys.argv[1]))["ok"]' "$work/staged.json"
echo 'PASS: staging runner dispatch'

prepare_root
: > "$work/log"
printf tampered >> "$work/tools/apt-rpm-trust/keys.asc"
if "$work/altval" "${args[@]}" -backend-manifest "$work/backend/apt-rpm.backend.alt" example-etc/configuration-alt.alt; then
  echo 'FAIL: tampered key accepted'; exit 1
fi
[ ! -s "$work/log" ] || { echo 'FAIL: commands ran with tampered key'; exit 1; }
echo 'PASS: tampered key rejected'
printf -- '-----BEGIN PGP PUBLIC KEY BLOCK-----\nmock\n-----END PGP PUBLIC KEY BLOCK-----\n' > "$work/tools/apt-rpm-trust/keys.asc"
(cd "$work/tools/apt-rpm-trust"; sha256sum keys.asc > SHA256SUMS)

prepare_root
: > "$work/log"
python3 - "$work" > "$work/badrepo.json" <<'PY'
import json, sys
w = sys.argv[1]
print(json.dumps({"protocol": "1", "operation": "sync", "root": w + "/root",
                  "cache": w + "/cache", "tools": w + "/tools", "arch": "x86_64",
                  "repository": "ssh://example.invalid", "packages": []}))
PY
"$work/backend/apt-rpm-adapter" < "$work/badrepo.json" > "$work/badrepo.out"
python3 - "$work" <<'PY'
import json, sys, pathlib
w = pathlib.Path(sys.argv[1])
r = json.loads((w/'badrepo.out').read_text())
assert not r['ok'], r
assert 'unsupported repository scheme' in r['error'], r
assert not (w/'log').read_text().strip(), 'commands ran for an invalid repository'
print('PASS: unsupported repository rejected')
PY

python3 - "$work" > "$work/inspect.json" <<'PY'
import json, sys
w = sys.argv[1]
print(json.dumps({"protocol": "1", "operation": "inspect", "root": w + "/root",
                  "cache": w + "/cache", "tools": w + "/tools", "arch": "x86_64",
                  "repository": "", "packages": []}))
PY
"$work/backend/apt-rpm-adapter" < "$work/inspect.json" > "$work/inspect.out"
python3 - "$work" <<'PY'
import json, sys, pathlib
w = pathlib.Path(sys.argv[1])
r = json.loads((w/'inspect.out').read_text())
assert r['ok'], r
assert 'mock-pkg 1:1-1 x86_64' in r['output'], r
print('PASS: inspect delegates to rpm -qa')
PY

: > "$work/log"
python3 - "$work" > "$work/sync.json" <<'PY'
import json, sys
w = sys.argv[1]
print(json.dumps({"protocol": "1", "operation": "sync", "root": w + "/root",
                  "cache": w + "/cache", "tools": w + "/tools", "arch": "x86_64",
                  "repository": "http://ftp.altlinux.org/pub/distributions/ALTLinux/p11/branch",
                  "packages": []}))
PY
"$work/backend/apt-rpm-adapter" < "$work/sync.json" > "$work/sync.out"
python3 - "$work" <<'PY'
import json, sys, pathlib
w = pathlib.Path(sys.argv[1])
assert json.loads((w/'sync.out').read_text())['ok']
log = (w/'log').read_text().splitlines()
assert log == [
    f'rpm --root {w}/root --initdb',
    f'rpm --root {w}/root --import {w}/tools/apt-rpm-trust/keys.asc',
    f'apt-get -c {w}/cache/apt.conf update',
], log
print('PASS: sync only updates indexes')
PY

: > "$work/log"
python3 - "$work" > "$work/badcfg.json" <<'PY'
import json, sys
w = sys.argv[1]
print(json.dumps({"protocol": "1", "operation": "install", "root": w + "/root",
                  "cache": w + "/cache", "tools": w + "/tools", "arch": "x86_64",
                  "repository": "http://ftp.altlinux.org/pub/distributions/ALTLinux/p11/branch",
                  "packages": ["basesystem"],
                  "configure": {"hostname": "../bad", "locale": "ru_RU.UTF-8",
                                "timezone": "Europe/Moscow"}}))
PY
"$work/backend/apt-rpm-adapter" < "$work/badcfg.json" > "$work/badcfg.out"
python3 - "$work" <<'PY'
import json, sys, pathlib
w = pathlib.Path(sys.argv[1])
r = json.loads((w/'badcfg.out').read_text())
assert not r['ok'], r
assert 'invalid hostname' in r['error'], r
assert not (w/'log').read_text().strip(), 'commands ran for an invalid configure block'
print('PASS: invalid configure rejected before install')
PY

: > "$work/log"
python3 - "$work" > "$work/cfg-sync.json" <<'PY'
import json, sys
w = sys.argv[1]
print(json.dumps({"protocol": "1", "operation": "sync", "root": w + "/root",
                  "cache": w + "/cache", "tools": w + "/tools", "arch": "x86_64",
                  "repository": "http://ftp.altlinux.org/pub/distributions/ALTLinux/p11/branch",
                  "packages": [], "configure": {"hostname": "altos",
                  "locale": "ru_RU.UTF-8", "timezone": "Europe/Moscow"}}))
PY
"$work/backend/apt-rpm-adapter" < "$work/cfg-sync.json" > "$work/cfg-sync.out"
python3 - "$work" <<'PY'
import json, sys, pathlib
w = pathlib.Path(sys.argv[1])
r = json.loads((w/'cfg-sync.out').read_text())
assert not r['ok'], r
assert 'configure requires install or finalize' in r['error'], r
assert not (w/'log').read_text().strip(), 'commands ran for configure on sync'
print('PASS: configure rejected outside install/finalize')
PY

prepare_root
rm -f "$work/root/usr/lib/systemd/system/sshd.service"
: > "$work/log"
python3 - "$work" > "$work/nounit.json" <<'PY'
import json, sys
w = sys.argv[1]
print(json.dumps({"protocol": "1", "operation": "install", "root": w + "/root",
                  "cache": w + "/cache", "tools": w + "/tools", "arch": "x86_64",
                  "repository": "http://ftp.altlinux.org/pub/distributions/ALTLinux/p11/branch",
                  "packages": ["basesystem", "openssh-server"],
                  "configure": {"hostname": "altos", "locale": "ru_RU.UTF-8",
                                "timezone": "Europe/Moscow"}}))
PY
"$work/backend/apt-rpm-adapter" < "$work/nounit.json" > "$work/nounit.out"
python3 - "$work" <<'PY'
import json, sys, pathlib
w = pathlib.Path(sys.argv[1])
r = json.loads((w/'nounit.out').read_text())
assert not r['ok'], r
assert 'service unit sshd.service is not installed' in r['error'], r
assert 'apt-get' in (w/'log').read_text(), 'packages were not installed before the check'
print('PASS: missing service unit fails reconfigure')
PY

prepare_root
: > "$work/log"
python3 - "$work" > "$work/sysfail.json" <<'PY'
import json, sys
w = sys.argv[1]
print(json.dumps({"protocol": "1", "operation": "install", "root": w + "/root",
                  "cache": w + "/cache", "tools": w + "/tools", "arch": "x86_64",
                  "repository": "http://ftp.altlinux.org/pub/distributions/ALTLinux/p11/branch",
                  "packages": ["basesystem", "openssh-server"],
                  "configure": {"hostname": "altos", "locale": "ru_RU.UTF-8",
                                "timezone": "Europe/Moscow"}}))
PY
MOCK_SYSTEMCTL_FAIL=1 "$work/backend/apt-rpm-adapter" < "$work/sysfail.json" > "$work/sysfail.out"
python3 - "$work" <<'PY'
import json, sys, pathlib
w = pathlib.Path(sys.argv[1])
r = json.loads((w/'sysfail.out').read_text())
assert not r['ok'], r
assert 'systemctl enable' in r['error'], r
print('PASS: systemctl failure fails the build')
PY

# ============================================================
# Finalize phase: manifest, description, archive, checksum, publish.
# ============================================================

cat > "$work/bin/tar" <<'MOCK'
#!/bin/sh
set -eu
printf 'mock-tar-stream\n'
MOCK
chmod +x "$work/bin/tar"
cat > "$work/bin/zstd" <<'MOCK'
#!/bin/sh
set -eu
out=""; test_mode=0; prev=""
for a in "$@"; do
  [ "$prev" = "-o" ] && out=$a
  [ "$a" = "-t" ] && test_mode=1
  prev=$a
done
if [ "$test_mode" = 1 ]; then cat "$2" >/dev/null; exit 0; fi
[ -n "$out" ] || exit 78
cat > "$out"
MOCK
chmod +x "$work/bin/zstd"

prepare_root
: > "$work/log"
cat > "$work/fail-runner" <<'MOCK'
#!/bin/sh
exit 99
MOCK
chmod +x "$work/fail-runner"
final_args=(-backend-request apt-rpm -finalize -output "$work/out" -publish "$work/publish" \
  -root "$work/root" -cache "$work/cache" -tools "$work/tools" \
  -staging-runner "$work/fail-runner")
"$work/altval" "${final_args[@]}" example-etc/configuration-alt.alt > "$work/final-request.json"
"$work/altval" "${final_args[@]}" -backend-manifest "$work/backend/apt-rpm.backend.alt" example-etc/configuration-alt.alt > "$work/final-response.json"

python3 - "$work" <<'PY'
import hashlib, json, pathlib, sys
w = pathlib.Path(sys.argv[1])
req = json.loads((w/'final-request.json').read_text())
assert req['operation'] == 'finalize', req
assert req['stratum'] == 'altlinux', req
assert req['finalize'] == {'output': str(w/'out'), 'publish': str(w/'publish')}, req
assert json.loads((w/'final-response.json').read_text())['ok']
# Packaging must not repeat the install transaction.
assert 'apt-get' not in (w/'log').read_text(), (w/'log').read_text()

manifest = (w/'out/altlinux.manifest').read_text()
assert manifest == 'mock-pkg 1:1-1 x86_64\n', manifest
desc = json.loads((w/'out/altlinux-stratum.json').read_text())
assert desc['name'] == 'altlinux', desc
assert desc['distro'] == 'ALT p11', desc
assert desc['arch'] == 'x86_64', desc
assert desc['init'] == 'systemd', desc
assert desc['manager'] == 'apt-rpm', desc
assert desc['packages'] == 1, desc

archive = w/'out/altlinux-stratum.tar.zst'
assert archive.read_bytes() == b'mock-tar-stream\n', archive.read_bytes()
sha = (w/'out/altlinux-stratum.tar.zst.sha256').read_text()
expected = hashlib.sha256(archive.read_bytes()).hexdigest()
assert sha == f'{expected}  altlinux-stratum.tar.zst\n', sha

published = sorted(p.name for p in (w/'publish').iterdir())
assert published == ['altlinux-stratum.json', 'altlinux-stratum.tar.zst',
                     'altlinux-stratum.tar.zst.sha256', 'altlinux.manifest'], published
assert (w/'publish/altlinux.manifest').read_text() == manifest
print('PASS: finalize skips staging-run and publishes atomically')
PY

# A finalize path inside the staging root must be rejected before any command runs.
prepare_root
: > "$work/log"
python3 - "$work" > "$work/badfinal.json" <<'PY'
import json, sys
w = sys.argv[1]
print(json.dumps({"protocol": "1", "operation": "finalize", "root": w + "/root",
                  "cache": w + "/cache", "tools": w + "/tools", "arch": "x86_64",
                  "repository": "http://ftp.altlinux.org/pub/distributions/ALTLinux/p11/branch",
                  "stratum": "altlinux",
                  "finalize": {"output": w + "/root/out", "publish": w + "/publish"}}))
PY
"$work/backend/apt-rpm-adapter" < "$work/badfinal.json" > "$work/badfinal.out"
python3 - "$work" <<'PY'
import json, sys, pathlib
w = pathlib.Path(sys.argv[1])
r = json.loads((w/'badfinal.out').read_text())
assert not r['ok'], r
assert 'finalize path inside staging root' in r['error'], r
assert not (w/'log').read_text().strip(), 'commands ran with a finalize path inside the root'
print('PASS: finalize path inside root rejected')
PY

# Finalize requires explicit output/publish paths.
prepare_root
: > "$work/log"
python3 - "$work" > "$work/nopaths.json" <<'PY'
import json, sys
w = sys.argv[1]
print(json.dumps({"protocol": "1", "operation": "finalize", "root": w + "/root",
                  "cache": w + "/cache", "tools": w + "/tools", "arch": "x86_64",
                  "repository": "http://ftp.altlinux.org/pub/distributions/ALTLinux/p11/branch"}))
PY
"$work/backend/apt-rpm-adapter" < "$work/nopaths.json" > "$work/nopaths.out"
python3 - "$work" <<'PY'
import json, sys, pathlib
w = pathlib.Path(sys.argv[1])
r = json.loads((w/'nopaths.out').read_text())
assert not r['ok'], r
assert 'finalize requires finalize paths' in r['error'], r
assert not (w/'log').read_text().strip(), 'commands ran without finalize paths'
print('PASS: finalize without paths rejected')
PY

# A root without os-release is incomplete and must not be packaged.
prepare_root
rm -f "$work/root/etc/os-release"
: > "$work/log"
python3 - "$work" > "$work/incomplete.json" <<'PY'
import json, sys
w = sys.argv[1]
print(json.dumps({"protocol": "1", "operation": "finalize", "root": w + "/root",
                  "cache": w + "/cache", "tools": w + "/tools", "arch": "x86_64",
                  "repository": "http://ftp.altlinux.org/pub/distributions/ALTLinux/p11/branch",
                  "stratum": "altlinux",
                  "finalize": {"output": w + "/out", "publish": w + "/publish"}}))
PY
"$work/backend/apt-rpm-adapter" < "$work/incomplete.json" > "$work/incomplete.out"
python3 - "$work" <<'PY'
import json, sys, pathlib
w = pathlib.Path(sys.argv[1])
r = json.loads((w/'incomplete.out').read_text())
assert not r['ok'], r
assert 'os-release is missing' in r['error'], r
assert not (w/'log').read_text().strip(), 'commands ran for an incomplete root'
print('PASS: incomplete root is not packaged')
PY
