#!/usr/bin/env bash
set -euo pipefail

# ============================================================
# AltOS — ALT p11 stratum bootstrap & packager
# Target: x86_64 / glibc; PID 1 выбирает AltOS Core, а не пакеты
#
# Run inside ALT p11 (Live ISO or installed system) as root.
# Verified on ALT Workstation 11.1 Live ISO x86_64 (2025-08-20).
# ============================================================

STRATUM_NAME="${STRATUM_NAME:-alt}"
WORK_DIR="${WORK_DIR:-/mnt/altos}"
ROOTFS_DIR="${ROOTFS_DIR:-${WORK_DIR}/rootfs/${STRATUM_NAME}}"
APTBOX_DIR="${APTBOX_DIR:-${WORK_DIR}/aptbox}"
STATE_DIR="${STATE_DIR:-${WORK_DIR}/aptstate}"
CACHE_DIR="${CACHE_DIR:-${WORK_DIR}/aptcache}"
APT_CONF="${APT_CONF:-${WORK_DIR}/apt.conf}"
OUT_DIR="${OUT_DIR:-${WORK_DIR}/out}"
MANIFEST_PATH="${MANIFEST_PATH:-${OUT_DIR}/${STRATUM_NAME}.manifest}"
VERIFY_PATH="${VERIFY_PATH:-${OUT_DIR}/${STRATUM_NAME}.verify.txt}"
ARCHIVE_PATH="${ARCHIVE_PATH:-${OUT_DIR}/${STRATUM_NAME}-stratum.tar.zst}"
DESC_PATH="${DESC_PATH:-${OUT_DIR}/${STRATUM_NAME}-stratum.json}"

REPO_BASE="${REPO_BASE:-http://ftp.altlinux.org/pub/distributions/ALTLinux}"
BRANCH="${BRANCH:-p11/branch}"
ARCH="${ARCH:-x86_64}"

SEED_PACKAGES=(basesystem)
INTERACTIVE_PACKAGES=(interactivesystem)
# Seed set. Keep in sync with system.packages in
# alt-pm/example-etc/configuration-alt.alt: the mock integration test compares
# both lists, so the standalone script and the declaration cannot drift apart.
# The userspace stratum deliberately does not install systemd: ALT packages
# depend on libsystemd/libudev and SysV service helpers, not on PID 1. The init
# system and /sbin/init are supplied later by AltOS Core.
BASE_PACKAGES=(
    openssh-server
    NetworkManager
    tzdata
    iproute2
    iputils
    sudo
    glibc-locales
)

ALLOW_NONEMPTY="${ALLOW_NONEMPTY:-0}"
PACK_STRATUM="${PACK_STRATUM:-1}"
ZSTD_LEVEL="${ZSTD_LEVEL:-19}"

STRATUM_HOSTNAME="${STRATUM_HOSTNAME:-altlinux}"
LOCALE="${LOCALE:-ru_RU.UTF-8}"
TIMEZONE="${TIMEZONE:-Europe/Moscow}"
KEYRING="${KEYRING:-/usr/lib/alt-gpgkeys/pubring.gpg}"
# Optional: the PID 1 type recorded in the description. Empty means the field
# is omitted; Core decides which init the finished rootfs receives.
INIT="${INIT:-}"

# ============================================================
# 0. Guards
# ============================================================

if [[ "${EUID}" -ne 0 ]]; then
    echo "ERROR: run as root" >&2
    exit 1
fi

REQUIRED_HOST_TOOLS=(rpm rpmkeys gpg apt-get tar zstd sha256sum mknod)
MISSING_HOST_TOOLS=()
for tool in "${REQUIRED_HOST_TOOLS[@]}"; do
    command -v "${tool}" >/dev/null 2>&1 || MISSING_HOST_TOOLS+=("${tool}")
done
if [[ "${#MISSING_HOST_TOOLS[@]}" -gt 0 ]]; then
    echo "ERROR: missing host tools: ${MISSING_HOST_TOOLS[*]}" >&2
    exit 1
fi

if ! rpm -q apt >/dev/null 2>&1; then
    echo "ERROR: apt-rpm not found; this script must run inside ALT Linux" >&2
    exit 1
fi

if [[ ! -f "${KEYRING}" ]]; then
    echo "ERROR: ALT keyring not found: ${KEYRING}" >&2
    echo "Hint: find it with 'rpm -ql alt-gpgkeys | grep pubring'" >&2
    exit 1
fi

if [[ -d "${ROOTFS_DIR}" ]] && [[ -n "$(ls -A "${ROOTFS_DIR}" 2>/dev/null)" ]] \
   && [[ "${ALLOW_NONEMPTY}" != "1" ]]; then
    echo "ERROR: target root is not empty: ${ROOTFS_DIR}" >&2
    echo "Hint: remove it or set ALLOW_NONEMPTY=1 to continue anyway" >&2
    exit 1
fi

# ============================================================
# 1. Directories
# ============================================================

echo "== [1/11] directories =="
install -d -m 0755 "${ROOTFS_DIR}" \
    "${ROOTFS_DIR}/dev" "${ROOTFS_DIR}/proc" "${ROOTFS_DIR}/sys" \
    "${ROOTFS_DIR}/var/lib/rpm" \
    "${STATE_DIR}/lists/partial" \
    "${CACHE_DIR}/archives/partial" \
    "${OUT_DIR}"
install -d -m 1777 "${ROOTFS_DIR}/tmp" "${ROOTFS_DIR}/var/tmp"

# ============================================================
# 2. Device nodes (rpm scriptlets need /dev/null etc.)
# ============================================================

echo "== [2/11] device nodes =="
for spec in "null 1 3" "zero 1 5" "full 1 7" "random 1 8" "urandom 1 9" "tty 5 0"; do
    read -r name major minor <<< "${spec}"
    [[ -e "${ROOTFS_DIR}/dev/${name}" ]] \
        || mknod -m 666 "${ROOTFS_DIR}/dev/${name}" c "${major}" "${minor}"
done

# ============================================================
# 3. rpmdb
# ============================================================

echo "== [3/11] rpmdb =="
rpm --root "${ROOTFS_DIR}" --initdb
rpm --root "${ROOTFS_DIR}" -qa >/dev/null

# ============================================================
# 4. aptbox
#
# apt-rpm needs vendors.list.d and pkgpriorities from the host:
# pointing Dir::Etc into an empty target root fails with
# "Unknown vendor ID" and "could not open pkgpriorities".
# ============================================================

echo "== [4/11] aptbox =="
rm -rf "${APTBOX_DIR}"
install -d -m 0755 "${APTBOX_DIR}"
cp -a /etc/apt/. "${APTBOX_DIR}/"
rm -f "${APTBOX_DIR}"/sources.list.d/*.list

cat > "${APTBOX_DIR}/sources.list" <<EOF
rpm [${BRANCH%%/*}] ${REPO_BASE} ${BRANCH}/${ARCH} classic
rpm [${BRANCH%%/*}] ${REPO_BASE} ${BRANCH}/noarch classic
EOF

cat > "${APT_CONF}" <<EOF
RPM::RootDir "${ROOTFS_DIR}";
Dir::Etc "${APTBOX_DIR}";
Dir::State "${STATE_DIR}";
Dir::Cache "${CACHE_DIR}";
APT::Architecture "${ARCH}";
APT::Architectures { "${ARCH}"; "noarch"; };
RPM::Allow-Duplicated { "^gpg-pubkey\$"; };
RPM::Allow-Duplicated-Warning "false";
EOF

# ============================================================
# 5. Signing keys
# ============================================================

echo "== [5/11] keys =="
KEYS_ASC="${WORK_DIR}/keys.asc"
gpg --no-default-keyring --keyring "${KEYRING}" --export --armor > "${KEYS_ASC}"
rpmkeys --root "${ROOTFS_DIR}" --import "${KEYS_ASC}"
echo "keys imported: $(rpm --root "${ROOTFS_DIR}" -qa 'gpg-pubkey*' | wc -l)"

# ============================================================
# 6. Private tmp (the alt-os-release trigger needs it)
# ============================================================

echo "== [6/11] /tmp/.private =="
install -d -m 0711 "${ROOTFS_DIR}/tmp/.private"
install -d -m 0700 -o root -g root "${ROOTFS_DIR}/tmp/.private/root"

# ============================================================
# 7. Indexes and install
# ============================================================

echo "== [7/11] apt-get update =="
apt-get -c "${APT_CONF}" update

echo "== [7/11] install =="
apt-get -c "${APT_CONF}" install -y "${SEED_PACKAGES[@]}"

# The alt-os-release trigger needs /tmp/.private/root; it is created
# above, but retry once if the trigger still failed.
if [[ ! -s "${ROOTFS_DIR}/etc/os-release" ]]; then
    echo "WARN: os-release missing, reinstalling alt-os-release" >&2
    apt-get -c "${APT_CONF}" install -y --reinstall alt-os-release || true
fi
if [[ ! -s "${ROOTFS_DIR}/etc/os-release" ]]; then
    echo "ERROR: /etc/os-release was not created" >&2
    exit 1
fi

apt-get -c "${APT_CONF}" install -y "${INTERACTIVE_PACKAGES[@]}"
apt-get -c "${APT_CONF}" install -y "${BASE_PACKAGES[@]}"

# ============================================================
# 8. Configuration
# ============================================================

echo "== [8/11] configuration =="
echo "LANG=${LOCALE}" > "${ROOTFS_DIR}/etc/locale.conf"
echo "${STRATUM_HOSTNAME}" > "${ROOTFS_DIR}/etc/hostname"
ln -sf "/usr/share/zoneinfo/${TIMEZONE}" "${ROOTFS_DIR}/etc/localtime"

# Empty machine-id: otherwise every clone of the image shares one id.
: > "${ROOTFS_DIR}/etc/machine-id"
rm -f "${ROOTFS_DIR}/var/lib/dbus/machine-id"

# Do not generate SSH host keys: sshd creates them on first boot.
rm -f "${ROOTFS_DIR}"/etc/openssh/ssh_host_* 2>/dev/null || true

# PID 1 is deliberately not installed here: the package stratum only provides
# userspace. AltOS Core chooses init and renders /sbin/init and service
# directories from the plan (`altval -apply-init -root ...`).

# ============================================================
# 9. Checks
# ============================================================

echo "== [9/11] checks =="
PKG_COUNT="$(rpm --root "${ROOTFS_DIR}" -qa | wc -l)"
echo "packages: ${PKG_COUNT}"

rpm --root "${ROOTFS_DIR}" -Va > "${VERIFY_PATH}" 2>&1 || true
echo "rpm -Va lines: $(wc -l < "${VERIFY_PATH}")"

# Every symlink must resolve inside the rootfs. Absolute targets are
# checked against the rootfs; relative targets resolve from the link's
# own directory. /proc, /dev, /run and /sys targets are runtime mounts
# and are skipped.
DANGLING=0
while IFS= read -r link; do
    target="$(readlink "${link}")"
    if [[ "${target}" == /* ]]; then
        case "${target}" in
            /proc/*|/dev/*|/run/*|/sys/*) continue ;;
        esac
        resolved="${ROOTFS_DIR}${target}"
    else
        resolved="$(dirname "${link}")/${target}"
    fi
    if [[ ! -e "${resolved}" ]]; then
        echo "WARN: dangling symlink: ${link#"${ROOTFS_DIR}"} -> ${target}" >&2
        DANGLING=$((DANGLING + 1))
    fi
done < <(find "${ROOTFS_DIR}" -xdev -type l -print)
echo "dangling symlinks: ${DANGLING}"

if [[ -s "${ROOTFS_DIR}/etc/machine-id" ]]; then
    echo "ERROR: machine-id is not empty" >&2
    exit 1
fi

if grep -rIl -E '/home/|/nix/store' "${ROOTFS_DIR}/etc" >/dev/null 2>&1; then
    echo "WARN: host paths found in /etc; review before publishing" >&2
fi

du -sh "${ROOTFS_DIR}"

# ============================================================
# 10. Manifest and description
# ============================================================

echo "== [10/11] manifest =="
rpm --root "${ROOTFS_DIR}" -qa \
    --qf '%{NAME} %{EPOCH}:%{VERSION}-%{RELEASE} %{ARCH}\n' \
    | sort > "${MANIFEST_PATH}"

{
    echo "{"
    echo "  \"name\": \"${STRATUM_NAME}\","
    echo "  \"distro\": \"ALT ${BRANCH%%/*}\","
    echo "  \"arch\": \"${ARCH}\","
    echo "  \"libc\": \"glibc\","
    if [[ -n "${INIT}" ]]; then
        echo "  \"init\": \"${INIT}\","
    fi
    echo "  \"manager\": \"apt-rpm\","
    echo "  \"repository\": \"${REPO_BASE} ${BRANCH}/${ARCH} classic\","
    echo "  \"packages\": ${PKG_COUNT},"
    echo "  \"built\": \"$(date -u +%Y-%m-%dT%H:%M:%SZ)\""
    echo "}"
} > "${DESC_PATH}"

# ============================================================
# 11. Archive
# ============================================================

if [[ "${PACK_STRATUM}" == "1" ]]; then
    echo "== [11/11] archive =="
    tar --numeric-owner --xattrs --acls \
        --exclude=./proc/* --exclude=./sys/* --exclude=./dev/* \
        --exclude=./run/* --exclude=./tmp/* \
        -C "${ROOTFS_DIR}" -cpf - . \
        | zstd "-${ZSTD_LEVEL}" -T0 -o "${ARCHIVE_PATH}"

    sha256sum "${ARCHIVE_PATH}" > "${ARCHIVE_PATH}.sha256"
    zstd -t "${ARCHIVE_PATH}"
fi

echo
echo "== done =="
echo "rootfs:   ${ROOTFS_DIR} (${PKG_COUNT} packages)"
echo "manifest: ${MANIFEST_PATH}"
echo "verify:   ${VERIFY_PATH}"
if [[ "${PACK_STRATUM}" == "1" ]]; then
    echo "archive:  ${ARCHIVE_PATH}"
    cat "${ARCHIVE_PATH}.sha256"
fi
