#!/usr/bin/env bash
set -euo pipefail

# ============================================================
# AltOS — flat apt-rpm toolroot builder
# Target of the toolroot: x86_64 glibc host (ALT p11 recommended)
#
# Run inside ALT p11 (Live ISO or installed system) as root.
# Produces a "flat" tools directory for alt-executor:
#
#   TOOLS_DIR/apt-rpm/bin/{apt-get,rpm}
#   TOOLS_DIR/apt-rpm/lib64/{*.so*,apt/methods/*}
#   TOOLS_DIR/apt-rpm/lib/rpm/...
#   TOOLS_DIR/aptbox-template/...      (copy of /etc/apt)
#   TOOLS_DIR/apt-rpm-trust/{keys.asc,SHA256SUMS}
#
# No symlinks, no hardlinks, no group/other write: the executor
# tree() check requires exactly that.
# ============================================================

TOOLS_DIR="${TOOLS_DIR:-/mnt/altos/toolroot}"
OUT_DIR="${OUT_DIR:-/mnt/altos/out}"
ARCHIVE_PATH="${ARCHIVE_PATH:-${OUT_DIR}/apt-rpm-toolroot.tar.zst}"
KEYRING="${KEYRING:-/usr/lib/alt-gpgkeys/pubring.gpg}"
APT_METHODS="${APT_METHODS:-/usr/lib64/apt/methods}"
RPM_CONFIG="${RPM_CONFIG:-/usr/lib/rpm}"
PACK="${PACK:-1}"
ZSTD_LEVEL="${ZSTD_LEVEL:-19}"

TOOLROOT="${TOOLS_DIR}/apt-rpm"
APTBOX_TEMPLATE="${TOOLS_DIR}/aptbox-template"
TRUST_DIR="${TOOLS_DIR}/apt-rpm-trust"

# ============================================================
# 0. Guards
# ============================================================

if [[ "${EUID}" -ne 0 ]]; then
    echo "ERROR: run as root" >&2
    exit 1
fi

REQUIRED_HOST_TOOLS=(rpm apt-get gpg ldd find install sha256sum tar zstd)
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

if [[ ! -d "${APT_METHODS}" ]]; then
    echo "ERROR: apt methods directory not found: ${APT_METHODS}" >&2
    exit 1
fi

# ============================================================
# 1. Directories
# ============================================================

echo "== [1/7] directories =="
rm -rf "${TOOLS_DIR}"
install -d -m 0755 "${TOOLROOT}/bin" \
    "${TOOLROOT}/lib64/apt/methods" \
    "${TOOLROOT}/lib/rpm" \
    "${APTBOX_TEMPLATE}" \
    "${TRUST_DIR}" \
    "${OUT_DIR}"

# ============================================================
# 2. Binaries and apt methods
# ============================================================

echo "== [2/7] binaries and methods =="
install -m 0755 /usr/lib/apt/apt-get "${TOOLROOT}/bin/apt-get"
install -m 0755 /usr/bin/rpm "${TOOLROOT}/bin/rpm"

METHODS=0
while IFS= read -r -d '' method; do
    name="$(basename "${method}")"
    install -m 0755 "${method}" "${TOOLROOT}/lib64/apt/methods/${name}"
    METHODS=$((METHODS + 1))
done < <(find -L "${APT_METHODS}" -maxdepth 1 -type f -print0)
echo "methods: ${METHODS}"

# rpm reads macros and platform data from RPM_CONFIGDIR; dereference
# the helper symlinks so the tree stays flat.
cp -aL --no-preserve=links "${RPM_CONFIG}/." "${TOOLROOT}/lib/rpm/"

# ============================================================
# 3. Shared library closure
# ============================================================

echo "== [3/7] shared libraries =="
queue=()
while IFS= read -r -d '' elf; do
    queue+=("${elf}")
done < <(find "${TOOLROOT}/bin" "${TOOLROOT}/lib64/apt/methods" -maxdepth 1 -type f -print0)

LIBS=0
i=0
while (( i < ${#queue[@]} )); do
    elf="${queue[$i]}"
    i=$((i + 1))
    while IFS= read -r lib; do
        [[ "${lib}" == *"not found"* ]] && { echo "ERROR: unresolved library for ${elf}: ${lib}" >&2; exit 1; }
        base="$(basename "${lib}")"
        [[ -e "${TOOLROOT}/lib64/${base}" ]] && continue
        install -m 0644 "${lib}" "${TOOLROOT}/lib64/${base}"
        queue+=("${TOOLROOT}/lib64/${base}")
        LIBS=$((LIBS + 1))
    done < <(ldd "${elf}" 2>/dev/null | awk '/=> \//{print $3} /^[[:space:]]*\//{print $1}')
done
echo "libraries: ${LIBS}"

# ============================================================
# 4. aptbox template and trusted keys
# ============================================================

echo "== [4/7] aptbox template and keys =="
cp -a --no-preserve=links /etc/apt/. "${APTBOX_TEMPLATE}/"
rm -f "${APTBOX_TEMPLATE}"/sources.list.d/*

gpg --no-default-keyring --keyring "${KEYRING}" --export --armor \
    > "${TRUST_DIR}/keys.asc"
(
    cd "${TRUST_DIR}"
    sha256sum keys.asc > SHA256SUMS
)
echo "keys: $(grep -c 'BEGIN PGP PUBLIC KEY BLOCK' "${TRUST_DIR}/keys.asc" || true)"

# ============================================================
# 5. Flat tree invariants (executor tree() requirements)
# ============================================================

echo "== [5/7] invariants =="
chown -R root:root "${TOOLS_DIR}"
chmod -R go-w "${TOOLS_DIR}"

LINKS="$(find "${TOOLS_DIR}" -type l | wc -l)"
HARDLINKS="$(find "${TOOLS_DIR}" -type f -links +1 | wc -l)"
WRITABLE="$(find "${TOOLS_DIR}" \( ! -user root -o -perm /022 \) | wc -l)"
echo "symlinks: ${LINKS}, hardlinks: ${HARDLINKS}, untrusted: ${WRITABLE}"
if [[ "${LINKS}" != "0" || "${HARDLINKS}" != "0" || "${WRITABLE}" != "0" ]]; then
    echo "ERROR: toolroot does not satisfy executor tree() checks" >&2
    exit 1
fi

# ============================================================
# 6. Smoke test
# ============================================================

echo "== [6/7] smoke test =="
env -i PATH="${TOOLROOT}/bin:/usr/bin:/bin" \
    LD_LIBRARY_PATH="${TOOLROOT}/lib64:${TOOLROOT}/lib" \
    RPM_CONFIGDIR="${TOOLROOT}/lib/rpm" \
    "${TOOLROOT}/bin/rpm" --version
env -i PATH="${TOOLROOT}/bin:/usr/bin:/bin" \
    LD_LIBRARY_PATH="${TOOLROOT}/lib64:${TOOLROOT}/lib" \
    RPM_CONFIGDIR="${TOOLROOT}/lib/rpm" \
    "${TOOLROOT}/bin/apt-get" --version | head -2

# ============================================================
# 7. Archive
# ============================================================

if [[ "${PACK}" == "1" ]]; then
    echo "== [7/7] archive =="
    tar -C "${TOOLS_DIR}" -cpf - . | zstd "-${ZSTD_LEVEL}" -T0 -o "${ARCHIVE_PATH}"
    sha256sum "${ARCHIVE_PATH}" > "${ARCHIVE_PATH}.sha256"
    zstd -t "${ARCHIVE_PATH}"
else
    echo "== [7/7] archive skipped =="
fi

echo
echo "== done =="
echo "tools:   ${TOOLS_DIR}"
du -sh "${TOOLS_DIR}"
if [[ "${PACK}" == "1" ]]; then
    echo "archive: ${ARCHIVE_PATH}"
    cat "${ARCHIVE_PATH}.sha256"
fi
