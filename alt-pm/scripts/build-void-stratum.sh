#!/usr/bin/env bash
set -euo pipefail

# ============================================================
# AltOS — Void stratum bootstrap & packager
# Target: x86_64 / glibc / runit
# ============================================================

STRATUM_NAME="${STRATUM_NAME:-void}"
REPO_URL="${REPO_URL:-https://repo-fi.voidlinux.org/current}"
STATIC_BASE_URL="${STATIC_BASE_URL:-https://repo-default.voidlinux.org/static}"
ARCH="${XBPS_ARCH:-x86_64}"

WORK_DIR="${WORK_DIR:-/mnt/altos-stage2}"
ROOTFS_DIR="${ROOTFS_DIR:-${WORK_DIR}/rootfs/${STRATUM_NAME}}"
CACHE_DIR="${CACHE_DIR:-${WORK_DIR}/cache/xbps}"
TOOLS_DIR="${TOOLS_DIR:-${WORK_DIR}/tools}"
MANIFEST_PATH="${MANIFEST_PATH:-${WORK_DIR}/manifests/${STRATUM_NAME}.manifest}"
ARCHIVE_PATH="${ARCHIVE_PATH:-${WORK_DIR}/${STRATUM_NAME}-stratum.tar.zst}"

RUN_RECONFIGURE="${RUN_RECONFIGURE:-1}"
CHOWN_ROOT="${CHOWN_ROOT:-1}"
PACK_STRATUM="${PACK_STRATUM:-1}"
ZSTD_LEVEL="${ZSTD_LEVEL:-19}"

PACKAGES=(
    base-system
    openssh
)

RUNIT_SERVICES=(
    sshd
    udevd
)

MISSING_DIRS=(
    etc/xbps.d
    var/chroot/ssh
    etc/ssh/sshd_config.d
    run/runit/runsvdir/current
    tmp
)

# ============================================================
# 0.1 Host tool dependencies check
# ============================================================

REQUIRED_HOST_TOOLS=(
    curl
    tar
    grep
    chroot
)

if [[ "${PACK_STRATUM}" == "1" ]]; then
    REQUIRED_HOST_TOOLS+=(zstd sha256sum)
fi

if [[ "${RUN_RECONFIGURE}" == "1" ]]; then
    REQUIRED_HOST_TOOLS+=(mount umount)
fi

MISSING_HOST_TOOLS=()
for tool in "${REQUIRED_HOST_TOOLS[@]}"; do
    if ! command -v "${tool}" >/dev/null 2>&1; then
        MISSING_HOST_TOOLS+=("${tool}")
    fi
done

if [[ "${#MISSING_HOST_TOOLS[@]}" -gt 0 ]]; then
    echo "ERROR: Missing required host tools in PATH: ${MISSING_HOST_TOOLS[*]}" >&2
    echo "Hint: run inside a shell that provides these utilities (e.g. nix-shell -p ${MISSING_HOST_TOOLS[*]})." >&2
    exit 1
fi

# ============================================================
# 0. CA certificates
# ============================================================

CA_FILE="${SSL_CA_CERT_FILE:-/etc/ssl/certs/ca-certificates.crt}"

if [[ ! -f "${CA_FILE}" && -f "/etc/ssl/certs/ca-bundle.crt" ]]; then
    CA_FILE="/etc/ssl/certs/ca-bundle.crt"
fi

if [[ ! -f "${CA_FILE}" ]]; then
    echo "ERROR: CA bundle not found: ${CA_FILE}" >&2
    exit 1
fi

CA_DIR="${SSL_CA_CERT_PATH:-/etc/ssl/certs}"

if [[ ! -d "${CA_DIR}" ]]; then
    CA_DIR="/etc/ssl/certs"
fi

# ============================================================
# 1. Prepare directories
# ============================================================

mkdir -p \
    "${ROOTFS_DIR}" \
    "${CACHE_DIR}" \
    "${TOOLS_DIR}" \
    "$(dirname "${MANIFEST_PATH}")" \
    "$(dirname "${ARCHIVE_PATH}")"

XBPS_INSTALL="${TOOLS_DIR}/xbps-install.static"
XBPS_QUERY="${TOOLS_DIR}/xbps-query.static"

# ============================================================
# 2. Download static XBPS if missing
# ============================================================

if [[ ! -x "${XBPS_INSTALL}" || ! -x "${XBPS_QUERY}" ]]; then
    echo "[1/7] Downloading static XBPS..."

    curl -4 -fsSL \
        "${STATIC_BASE_URL}/" \
        -o "${TOOLS_DIR}/static-index.html"

    grep -oE 'xbps-static-[^"]+\.tar\.(xz|zst|gz)' \
        "${TOOLS_DIR}/static-index.html" \
        | grep -E '\.x86_64(-musl)?\.tar\.(xz|zst|gz)$' \
        | sort -u \
        | tail -n 1 > "${TOOLS_DIR}/.pkg_name" || true

    PKG_TAR="$(cat "${TOOLS_DIR}/.pkg_name")"

    if [[ -z "${PKG_TAR}" ]]; then
        echo "ERROR: Cannot find static XBPS archive." >&2
        exit 1
    fi

    curl -4 -fsSL \
        "${STATIC_BASE_URL}/${PKG_TAR}" \
        -o "${TOOLS_DIR}/${PKG_TAR}"

    INSTALL_BIN="$(
        tar -tf "${TOOLS_DIR}/${PKG_TAR}" \
        | grep -E '(^|/)xbps-install\.static$' \
        | head -n 1 || true
    )"

    QUERY_BIN="$(
        tar -tf "${TOOLS_DIR}/${PKG_TAR}" \
        | grep -E '(^|/)xbps-query\.static$' \
        | head -n 1 || true
    )"

    if [[ -z "${INSTALL_BIN}" || -z "${QUERY_BIN}" ]]; then
        echo "ERROR: Static XBPS binaries not found in archive." >&2
        exit 1
    fi

    tar -xf "${TOOLS_DIR}/${PKG_TAR}" \
        -C "${TOOLS_DIR}" \
        "${INSTALL_BIN}" \
        "${QUERY_BIN}"

    cp "${TOOLS_DIR}/${INSTALL_BIN#./}" "${XBPS_INSTALL}"
    cp "${TOOLS_DIR}/${QUERY_BIN#./}" "${XBPS_QUERY}"

    chmod +x "${XBPS_INSTALL}" "${XBPS_QUERY}"
fi

# ============================================================
# 3. Host diagnostics
# ============================================================

echo "[2/7] Host diagnostics..."

echo "Host PATH: ${PATH}"
echo "Host mkdir: $(command -v mkdir || echo missing)"
echo "Host chown: $(command -v chown || echo missing)"

echo "Target mkdir:"
ls -l "${ROOTFS_DIR}/usr/bin/mkdir" 2>/dev/null || true

echo "Target chown:"
ls -l "${ROOTFS_DIR}/usr/bin/chown" 2>/dev/null || true

# ============================================================
# 4. Install packages into target rootfs
# ============================================================

echo "[3/7] Installing packages..."
echo "Rootfs: ${ROOTFS_DIR}"
echo "Architecture: ${ARCH}"
echo "Repository: ${REPO_URL}"

env \
    XBPS_ARCH="${ARCH}" \
    SSL_CA_CERT_FILE="${CA_FILE}" \
    SSL_CA_CERT_PATH="${CA_DIR}" \
    "${XBPS_INSTALL}" \
        -S -y \
        -r "${ROOTFS_DIR}" \
        -c "${CACHE_DIR}" \
        -R "${REPO_URL}" \
        "${PACKAGES[@]}"

# ============================================================
# 5. Post-bootstrap fixes & runit services
# ============================================================

echo "[4/7] Applying post-bootstrap directories and runit services..."

for d in "${MISSING_DIRS[@]}"; do
    mkdir -p "${ROOTFS_DIR}/${d}"
    chmod 0755 "${ROOTFS_DIR}/${d}"
    if [[ "${CHOWN_ROOT}" == "1" && "$(id -u)" -eq 0 ]]; then
        chown 0:0 "${ROOTFS_DIR}/${d}"
    fi
done

for svc in "${RUNIT_SERVICES[@]}"; do
    if [[ -d "${ROOTFS_DIR}/etc/sv/${svc}" ]]; then
        ln -sfn "/etc/sv/${svc}" "${ROOTFS_DIR}/run/runit/runsvdir/current/${svc}"
        echo "Enabled runit service: ${svc}"
    else
        echo "WARNING: runit service not found in /etc/sv: ${svc}" >&2
    fi
done

if [[ "${RUN_RECONFIGURE}" == "1" ]]; then
    if [[ "$(id -u)" -ne 0 ]]; then
        echo "ERROR: RUN_RECONFIGURE=1 requires root privileges for chroot." >&2
        exit 1
    fi

    cleanup_mounts() {
        umount -R \
            "${ROOTFS_DIR}/dev/pts" \
            "${ROOTFS_DIR}/dev" \
            "${ROOTFS_DIR}/sys" \
            "${ROOTFS_DIR}/proc" 2>/dev/null || true
    }
    trap cleanup_mounts EXIT

    mount --bind /dev "${ROOTFS_DIR}/dev"
    mount --bind /dev/pts "${ROOTFS_DIR}/dev/pts"
    mount -t sysfs sysfs "${ROOTFS_DIR}/sys"
    mount -t proc proc "${ROOTFS_DIR}/proc"

    chroot "${ROOTFS_DIR}" /usr/bin/env -i \
        HOME=/root \
        TERM="${TERM:-xterm-256color}" \
        PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
        /usr/bin/xbps-reconfigure -a

    cleanup_mounts
    trap - EXIT
fi

# ============================================================
# 6. Validate rootfs
# ============================================================

echo "[5/7] Validating rootfs..."

REQUIRED_BINS=(
    mkdir
    chown
    sh
)

for bin in "${REQUIRED_BINS[@]}"; do
    if [[ -x "${ROOTFS_DIR}/usr/bin/${bin}" ]]; then
        echo "OK: usr/bin/${bin}"
    elif [[ -x "${ROOTFS_DIR}/bin/${bin}" ]]; then
        echo "OK: bin/${bin}"
    else
        echo "ERROR: missing executable: ${bin}" >&2
        exit 1
    fi
done

for dir in etc usr var bin sbin "${MISSING_DIRS[@]}"; do
    if [[ -d "${ROOTFS_DIR}/${dir}" ]]; then
        echo "OK: directory ${dir}"
    else
        echo "WARNING: missing directory ${dir}" >&2
    fi
done

if [[ "${CHOWN_ROOT}" == "1" && "$(id -u)" -eq 0 ]]; then
    chown -R 0:0 "${ROOTFS_DIR}"
fi

# ============================================================
# 7. Generate manifest & pack stratum archive
# ============================================================

echo "[6/7] Generating manifest..."

{
    echo "stratum=${STRATUM_NAME}"
    echo "arch=${ARCH}"
    echo "libc=gnu"
    echo "init=runit"
    echo "repo=${REPO_URL}"
    echo "xbps_static_archive=$(cat "${TOOLS_DIR}/.pkg_name" 2>/dev/null || echo unknown)"
    echo "---"

    env \
        XBPS_ARCH="${ARCH}" \
        SSL_CA_CERT_FILE="${CA_FILE}" \
        SSL_CA_CERT_PATH="${CA_DIR}" \
        "${XBPS_QUERY}" \
            -r "${ROOTFS_DIR}" \
            -l | sort

} > "${MANIFEST_PATH}"

if [[ "${PACK_STRATUM}" == "1" ]]; then
    echo "[7/7] Packing stratum archive..."

    tar --numeric-owner --xattrs --acls -cf - -C "${ROOTFS_DIR}" . \
        | zstd "-${ZSTD_LEVEL}" -T0 -o "${ARCHIVE_PATH}"

    zstd -t "${ARCHIVE_PATH}"
    (
        cd "$(dirname "${ARCHIVE_PATH}")"
        sha256sum "$(basename "${ARCHIVE_PATH}")" > "$(basename "${ARCHIVE_PATH}").sha256"
    )
    echo "Archive:  ${ARCHIVE_PATH}"
    echo "Checksum: ${ARCHIVE_PATH}.sha256"
else
    echo "[7/7] Skipping archive packaging (PACK_STRATUM=${PACK_STRATUM})."
fi

echo
echo "============================================"
echo "Void stratum build completed."
echo "Rootfs:   ${ROOTFS_DIR}"
echo "Manifest: ${MANIFEST_PATH}"
echo "============================================"
