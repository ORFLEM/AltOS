# Building the ALT stratum for AltOS

**Language:** English · [Русский](./alt-stratum-build_rus.md)

A practical guide: from a clean ALT Linux VM to a rootfs that can be connected
to the AltOS pipeline.

> **Status.** The manual ALT rootfs bootstrap and the pipeline integration are
> verified. The `apt-rpm` adapter, toolroot, trust bundle and ALT declarations
> are implemented: `executor` → `staging-run` → `apt-rpm-adapter` installs the
> userspace base into a clean root. The package stratum no longer imposes
> PID 1: `systemd` is excluded from the seed set, and the adapter never calls
> `systemctl` or creates `/sbin/init`. Shared rootfs configuration (hostname,
> locale, time, `machine-id`, SSH keys) moved to Core (executor), while PID 1
> and services are selected by the plan and rendered by the separate entry
> point `altval -apply-init` from `*.gen`. The manifest, description, archive,
> `sha256` and publication remain in the backend operation `finalize`; the
> `init` field in the description is plan metadata. `finalize` was verified on
> the finished 686-package rootfs through the executor.
>
> **Verified** on the ALT Workstation 11.1 Live ISO x86_64 (2025-08-20) with
> the `p11/branch` repository as of 2026-12-02. Package names and versions
> follow the branch snapshot — check them with `apt-cache` on your machine.
>
> **Limitation.** The numbers in sections 1 and 9 belong to the previous seed
> that installed `systemd` explicitly. The new init-neutral set is covered by
> unit and mock integration tests; a real repeat run on ALT with a fresh
> manifest is a separate verification.

---

## 1. Results of the verified run

| Parameter | Value |
|---|---|
| Distribution | ALT p11 (`p11/branch`, `os-release` reports 11.5) |
| Architecture | `x86_64` (+ `noarch`) |
| libc | glibc 2.38 |
| init | systemd 258.9 (in the historical run; the current seed sets no PID 1) |
| Package manager | `apt-rpm` (rpm 4.13) |
| Packages in rootfs | 686 (historical run) |
| rootfs size | 556 MiB |
| Archive | `alt-stratum.tar.zst`, 96,945,542 bytes (92.5 MiB) |
| sha256 | `9a621522d45dcb97aa2debe721e15b561671ea4984030a41ca65128e73f06280` |
| Kernel | intentionally not installed |

Artifacts: `alt-stratum.tar.zst`, `alt-stratum.tar.zst.sha256`,
`alt.manifest` (686 lines), `alt-stratum.json`.

What the result means:

- **`apt` is not installed in the target rootfs.** That is expected: `apt-rpm`
  belongs to the build environment and installs packages into a foreign root.
  The stratum needs `rpm` and an rpmdb, not `apt`.
- **No kernel or initramfs in the stratum.** They come from the AltOS base
  layer.
- `/bin`, `/sbin`, `/lib`, `/lib64` are symlinks to `usr/*`, as in ALT.
- `machine-id` is empty and there are no SSH host keys: they are created on
  first boot.

### 1.1 Pipeline run

The same package set is installed not only by the script but also through the
regular AltOS path:

```
executor → staging-run → apt-rpm-adapter → apt-rpm
```

| Parameter | Value |
|---|---|
| Declaration | `alt-pm/example-etc/configuration-alt.alt` |
| Operation | `install` |
| Packages installed | 686 (historical run) |
| Unpack and scriptlet errors | 0 |
| Manifest | matches the reference by names; only `libpcsclite` differs (updated on the mirror) |
| `chroot` check | `/bin/sh` runs, `/etc/os-release` is created |
| Core configuration | `hostname`, `locale.conf`, `localtime`, empty `machine-id`; SSH host keys removed |
| PID 1 and services | selected by the plan independently of packages: `altval -apply-init` renders `*.gen` into the rootfs (covered by unit/mock tests) |
| Compared with the manual rootfs | no configuration gaps; only package and runtime files differ |

Core (the executor), not the package adapter, applies rootfs configuration:
the request carries a `configure` block, but the executor strips it before
calling the backend. PID 1 and services are a separate `altval -apply-init`
operation (section 12.10). Stages 9–11 (checks, manifest, archive and
publication) moved to a separate backend operation `finalize` (section 12.11).
The 686 package count and `chroot` results belong to the previous run with an
explicit `systemd`; after removing the main package the manifest must be
rebuilt and compared again.

---

## 2. Do you need an ALT Linux VM

Yes. More precisely, you need an **ALT environment with a working `apt-rpm`**,
not necessarily a fully installed system.

| Option | Requirements | Status |
|---|---|---|
| VM booted from the ALT p11 Live ISO | QEMU/KVM + ISO + a disk for the build | **verified**: no installation needed |
| VM with installed ALT p11 | QEMU/KVM + ISO | also works, 15–20 minutes longer |
| chroot on a real ALT host | ALT p11 on hardware | risk of touching the host |
| NixOS or Debian as the host | — | not suitable |

Do **not** try to build an ALT rootfs directly from NixOS or Debian. RPM
scriptlets, the rpmdb and `apt-rpm` assume the native environment; a
cross-bootstrap without ALT userspace fails unpredictably.

**A Live session is ephemeral:** its root is an overlay in RAM. Keep the build
on a separate VM disk (`/dev/sda`), not in `/`. The disk survives a reboot,
but it must be mounted again manually.

**The rootfs does not have to be bootable.** A stratum is userspace with its
own package database; the kernel and boot process come from the base layer.
No bootloader is needed inside the rootfs, and `chroot` checks are enough.

---

## 3. Overall scheme

```
ALT p11 VM (Live or installed)
  │
  ├─ VM disk: GPT + ext4                (parted, mkfs.ext4)
  ├─ rootfs directories + rpmdb         (rpm --initdb)
  ├─ aptbox: copy of /etc/apt           (vendors, pkgpriorities)
  ├─ apt.conf with RPM::RootDir         (packages go to the target, not the VM)
  ├─ ALT keys → target rpmdb            (427 keys)
  ├─ /tmp/.private/root                 (required by the alt-os-release trigger)
  ├─ seed: basesystem → interactivesystem
  ├─ base: sshd, NetworkManager, utilities (no imposed PID 1)
  ├─ setup: locale, hostname, timezone, machine-id
  ├─ checks: rpm -Va, symlinks, setuid, leaks, chroot
  └─ packaging: tar.zst + manifest + sha256
        │
        ├─ AltOS: apt-rpm backend → staging-run → rootfs
        └─ AltOS Core: configure in the executor, PID 1 and services from *.gen
```

---

## 4. Requirements

- 5 GB for the rootfs, APT cache and state (measured: 556 MiB + 235 MiB cache
  + 222 MiB indexes). 15–20 GB with headroom.
- At least 4 GB RAM. The Live ISO mounts its root in memory, so 2 GB of free
  overlay space is tight but workable when the build goes to disk.
- root inside the VM (`sudo` or a direct root login).
- Network access to the ALT mirror.
- For integration: Go, GNU Make, Bash (see the root `Makefile`).

```bash
df -h /mnt
free -h
nproc
```

---

## 5. Stage 1. ALT environment

### 5.1 Image

Download the x86_64 p11 ISO:

<https://ftp.altlinux.org/pub/distributions/ALTLinux/p11/images/>

The file name depends on the snapshot (looks like `alt-p11.*-x86_64.iso`).
A checksum is usually published next to it — verify it:

```bash
sha256sum -c <file>.sha256
```

The verified run used `ALT Workstation 11.1 x86_64 2025-08-20`.

### 5.2 Creating the VM (QEMU/KVM)

```bash
qemu-img create -f qcow2 alt-p11.qcow2 40G

qemu-system-x86_64 \
  -enable-kvm -machine q35 -cpu host \
  -m 8192 -smp 4 \
  -drive file=alt-p11.qcow2,if=virtio,format=qcow2 \
  -cdrom alt-p11-x86_64.iso \
  -boot order=d \
  -nic user,model=virtio-net-pci \
  -device virtio-vga -display gtk
```

Alternatively, `virt-manager`: create a VM, attach the ISO, 40 GB disk,
8 GB RAM, NAT networking.

The verified run used a 60 GiB VM disk (`/dev/sda`, `QEMU HARDDISK`) and
reached the VM over SSH.

### 5.3 Live session or installation

Installing ALT to disk is **optional**. A Live session already provides
everything needed: `apt-rpm`, `rpm`, `rpmkeys`, `gpg`, `tar`, `zstd` and
network access.

If you prefer to install: use the regular installer with `/` (ext4) and swap,
any user with `sudo`, DHCP, and no extra repositories.

### 5.4 Build disk

Keep everything you create on a separate VM disk, not in the overlay:

```bash
lsblk -o NAME,SIZE,TYPE,FSTYPE,MOUNTPOINTS
# NAME  SIZE TYPE FSTYPE MOUNTPOINTS
# sda    60G disk
# sr0   6.4G rom  iso9660 /image

sudo parted -s /dev/sda mklabel gpt mkpart primary ext4 1MiB 100%
sudo partprobe /dev/sda
sudo udevadm settle

sudo mkfs.ext4 -F -L altos /dev/sda1
sudo mkdir -p /mnt/altos
sudo mount /dev/sda1 /mnt/altos

findmnt -no SOURCE,FSTYPE,SIZE,AVAIL /mnt/altos
# /dev/sda1 ext4 58.8G 55.7G
```

`/dev/sda` here is a disk **inside the VM**. Confirm that before partitioning:
`lsblk -d -o NAME,SIZE,MODEL` reports `QEMU HARDDISK` (or a similar virtual
device).

### 5.5 Environment checks

```bash
cat /etc/altlinux-release
apt-repo
rpm --eval '%{_arch}'
rpm -q apt rpm systemd
```

Verified output:

```
ALT Workstation 11.1 (Prometheus)
rpm [p11] ... p11/branch/x86_64 classic
rpm [p11] ... p11/branch/x86_64-i586 classic
rpm [p11] ... p11/branch/noarch classic
x86_64
apt-0.5.15lorg2-alt97.x86_64
rpm-4.13.0.1-alt40.x86_64
systemd-255.22-alt1.x86_64
```

Host and target versions differ, which is expected: the host keeps the Live
snapshot versions while the target receives the current `p11/branch` state
(systemd 258.9, rpm 4.13.0.1-alt45 in the verified run). The `systemd` in this
list belongs to the VM host and does not define the stratum PID 1.

`x86_64-i586` is not needed for the build: `x86_64` + `noarch` is enough.

---

## 6. Stage 2. Target rootfs and aptbox

All commands below run inside the VM as root.

### 6.1 Variables

```bash
export WORK=/mnt/altos
export ROOT="$WORK/rootfs/alt"
export APTBOX="$WORK/aptbox"
export STATE="$WORK/aptstate"
export CACHE="$WORK/aptcache"
export CONF="$WORK/apt.conf"
export OUT="$WORK/out"
```

### 6.2 Directories

```bash
install -d -m 0755 "$ROOT" "$ROOT/dev" "$ROOT/proc" "$ROOT/sys" \
  "$ROOT/var/lib/rpm" "$ROOT/tmp" "$ROOT/var/tmp" \
  "$STATE/lists/partial" "$CACHE/archives/partial" "$OUT"

chmod 1777 "$ROOT/tmp" "$ROOT/var/tmp"
```

### 6.3 Device nodes in the rootfs

RPM scriptlets access `/dev/null` and `/dev/zero`. Until the rootfs is booted
as a system those nodes do not exist, so create them up front:

```bash
for spec in "null 1 3" "zero 1 5" "full 1 7" "random 1 8" "urandom 1 9" "tty 5 0"; do
  read -r name major minor <<< "$spec"
  [ -e "$ROOT/dev/$name" ] || mknod -m 666 "$ROOT/dev/$name" c "$major" "$minor"
done
```

On a real system init or udev creates them. The archive excludes these nodes
(see section 10).

### 6.4 Initializing the rpmdb

```bash
rpm --root "$ROOT" --initdb
rpm --root "$ROOT" -qa    # empty, no errors
```

If you see `cannot open Packages database`, `var/lib/rpm` was not created or
was created elsewhere.

### 6.5 Why aptbox is required instead of `Dir::Etc` into the rootfs

The first attempt — pointing `Dir::Etc` at `$ROOT/etc/apt` — **does not work**:

```
E: Unknown vendor ID 'p11' in line 1 of source list ...
E: Could not open file $ROOT/etc/apt/pkgpriorities - open (2 No such file ...)
```

ALT's `apt-rpm` requires not only `sources.list` but also `vendors.list.d/*`
and `pkgpriorities`. Copying them into the target rootfs is wrong: that is
build infrastructure and does not belong in the image.

The fix is an **aptbox**: a copy of the host `/etc/apt` stored next to the
rootfs. `Dir::Etc` points at it, while `RPM::RootDir` points at the target.

```bash
rm -rf "$APTBOX"
mkdir -p "$APTBOX"
cp -a /etc/apt/. "$APTBOX"/

# host repositories are not needed — put our own into sources.list
rm -f "$APTBOX"/sources.list.d/*.list

cat > "$APTBOX/sources.list" <<'EOF'
rpm [p11] http://ftp.altlinux.org/pub/distributions/ALTLinux p11/branch/x86_64 classic
rpm [p11] http://ftp.altlinux.org/pub/distributions/ALTLinux p11/branch/noarch classic
EOF

cat > "$CONF" <<EOF
RPM::RootDir "$ROOT";
Dir::Etc "$APTBOX";
Dir::State "$STATE";
Dir::Cache "$CACHE";
APT::Architecture "x86_64";
APT::Architectures { "x86_64"; "noarch"; };
RPM::Allow-Duplicated { "^gpg-pubkey\$"; };
RPM::Allow-Duplicated-Warning "false";
EOF
```

Check the isolation — the output must not point inside `$ROOT` for `Dir::Etc`
and must show `RPM::RootDir`:

```bash
apt-config -c "$CONF" dump | grep -E 'Dir::Etc|RPM::RootDir'
```

`RPM::Allow-Duplicated` for `gpg-pubkey` silences warnings: the ALT key set
contains several `gpg-pubkey` packages with the same name, which is normal.

### 6.6 Repositories

Use `p11` only. Mixing `p11` and `Sisyphus` in one `sources.list` is not
allowed: they are different branches with incompatible dependencies.

Take the source lines from `apt-repo` on your machine — do not invent them:

```
rpm [p11] http://ftp.altlinux.org/pub/distributions/ALTLinux p11/branch/x86_64 classic
rpm [p11] http://ftp.altlinux.org/pub/distributions/ALTLinux p11/branch/noarch classic
```

p11 directory layout: `<arch>/base/pkglist.classic.xz`, packages in
`<arch>/RPMS.classic/`.

### 6.7 Signature keys

In ALT the keys live in the binary keyring
`/usr/lib/alt-gpgkeys/pubring.gpg`, not in `/etc/apt/trusted.gpg.d`. `rpmkeys
--import` rejects it directly:

```
error: /usr/lib/alt-gpgkeys/pubring.gpg: key 1 not an armored public key.
```

Export the keyring in armored form and import it:

```bash
gpg --no-default-keyring --keyring /usr/lib/alt-gpgkeys/pubring.gpg \
    --export --armor > "$WORK/keys.asc"

rpmkeys --root "$ROOT" --import "$WORK/keys.asc"
rpm --root "$ROOT" -qa 'gpg-pubkey*' | wc -l
```

Verified result: **427 keys**.

### 6.8 `/tmp/.private` before the first install

The `alt-os-release` package trigger creates a private directory under `/tmp`
and fails when the parent is missing:

```
error: %triggerin(alt-os-release-0.3.0-alt1.noarch) scriptlet failed
```

Create the directories beforehand — cheaper than debugging the install later:

```bash
install -d -m 0711 "$ROOT/tmp/.private"
install -d -m 0700 -o root -g root "$ROOT/tmp/.private/root"
```

`/tmp` is not archived, so these directories are absent from the built image;
init or the service manager creates them at boot.

---

## 7. Stage 3. Seed: the minimal base

### 7.1 Refreshing indexes

```bash
apt-get -c "$CONF" update
```

Verified output: `release` for x86_64 and noarch, then `pkglist` 29.2 MB and
7.9 MB — 37.2 MB in a few seconds.

Typical failures: an expired `Release`, the wrong architecture, an unreachable
mirror. Check `date` in the VM and the `sources.list` lines.

### 7.2 basesystem

With this p11 snapshot a two-phase seed was **not** required — `basesystem`
installs directly:

```bash
apt-get -c "$CONF" install -y basesystem
```

Verified result: **87 packages**, including `setup`, `glibc-core`, `bash`,
`coreutils`, `rootfiles`, `pam*` and the Workstation branding.

If scriptlets fail because `/bin/sh` is missing from the new root, use the
two-phase fallback: download the packages, unpack them without scriptlets,
then complete the install through apt.

```bash
apt-get -c "$CONF" --download-only install -y setup glibc-core

rpm --root "$ROOT" -Uvh --nodeps --noscripts \
  "$CACHE"/archives/setup-*.rpm \
  "$CACHE"/archives/glibc-core-*.rpm
```

### 7.3 Checking `alt-os-release`

After `basesystem`, confirm the file exists. If the trigger failed, reinstall
the package (the directories from 6.8 must exist):

```bash
apt-get -c "$CONF" install -y --reinstall alt-os-release
head -5 "$ROOT/etc/os-release"
```

Expected: `NAME="ALT"`, `ID=altlinux`, `VERSION="11.5"`.
`RELEASE_TYPE="stable"` confirms the p11 branch rather than Sisyphus.

### 7.4 interactivesystem

ALT has no `base` metapackage. The base is `basesystem`; the interactive base
is `interactivesystem`.

```bash
apt-get -c "$CONF" install -y interactivesystem
```

Verified result: **19 packages** (shell utilities, `less`, `man-db`, `kbd`,
`file`, `passwd`, `which`, `sash`, `time`).

### 7.5 Post-seed checks

```bash
rpm --root "$ROOT" -qa | wc -l
rpm --root "$ROOT" -q basesystem interactivesystem
ls -ld "$ROOT/bin" "$ROOT/usr/bin"
```

`basesystem` in p11 has version `1:sisyphus-alt25` — that is a **historical
version string**, not a Sisyphus marker. The branch is defined by the
repository and by `RELEASE_TYPE` in `os-release`.

---

## 8. Stage 4. The base system

Check package names before installing:

```bash
apt-cache -c "$CONF" search systemd
apt-cache -c "$CONF" search '^kernel-image-'
apt-cache -c "$CONF" search openssh
```

### 8.1 Base set without an imposed init

```bash
apt-get -c "$CONF" install -y openssh-server NetworkManager \
  tzdata iproute2 iputils

apt-get -c "$CONF" install -y sudo glibc-locales
```

`systemd` is deliberately **not** in this set: the stratum provides userspace
and the package database, while AltOS Core selects PID 1. ALT packages need
`libsystemd.so.0` and `libudev.so.1` (the `libsystemd` and `libudev1`
packages) plus SysV infrastructure `/etc/rc.d/init.d`, `service` and
`chkconfig`, but not `systemd` as PID 1. The dependency classification is in
section 13.1.

If a specific package really needs a systemd utility without PID 1 (for
example `systemd-tmpfiles`), add `systemd-utils-standalone` selectively. The
main `systemd` package is needed only when the plan deliberately selects
systemd and its generator — then Core, not the adapter, renders `/sbin/init`
and the services.

The verified run with an explicit `systemd` had 151 packages in the first step
and 2 in the second; after removing the main package the set changes. Use the
manifest and `rpm -qa` as the reference, not a fixed number.

The package stratum does not create `/sbin/init`. That is expected: the entry
point is written by `altval -apply-init` from the generator's `pid1.link`
(section 8.7).

### 8.2 Kernel

Available in p11: `kernel-image-6.12`, `kernel-image-6.18`,
`kernel-image-for-vm`, `kernel-image-rt`, `kernel-image-talos`.

```bash
apt-cache -c "$CONF" search '^kernel-image-'
```

**The stratum does not install a kernel.** It is only needed if you build a
standalone bootable system — then install `kernel-image-<version>` and
generate an initramfs (see 8.6).

### 8.3 SSH and networking

```bash
apt-get -c "$CONF" install -y openssh-server NetworkManager
```

ALT keeps its SSH configuration in `/etc/openssh/`, not `/etc/ssh/` — that is
normal, not an error. Do not copy host keys from the VM and do not generate
them by hand: `sshd` creates them on first boot.

```bash
ls "$ROOT"/etc/openssh/ssh_host_* 2>/dev/null \
  && echo 'WARN: host keys present' \
  || echo 'host keys: absent'
```

### 8.4 Locale, hostname, timezone

```bash
echo 'LANG=ru_RU.UTF-8' > "$ROOT/etc/locale.conf"
echo 'altlinux' > "$ROOT/etc/hostname"
ln -sf /usr/share/zoneinfo/Europe/Moscow "$ROOT/etc/localtime"
```

The locale package in p11 is `glibc-locales` (about 14 MB, unpacking to
~234 MB). Check with `chroot "$ROOT" locale -a | grep -i ru_RU`.

### 8.5 machine-id

An empty `machine-id` is mandatory: otherwise every clone of the stratum gets
the same id.

```bash
: > "$ROOT/etc/machine-id"
rm -f "$ROOT/var/lib/dbus/machine-id"
```

### 8.6 fstab and initramfs

Neither is needed for a stratum: the base layer handles partitioning and
booting. Do not write an `fstab` with the build disk UUID — that leaks build
state into the image.

If you do build a bootable system:

```bash
cat > "$ROOT/etc/fstab" <<'EOF'
UUID=<root partition UUID> / ext4 defaults 0 1
EOF

chroot "$ROOT" mkinitrd --help   # check the syntax, then generate
```

### 8.7 PID 1 and services

The package layer does not enable services. For a stratum, Core does that as a
separate command on top of the finished rootfs:

```bash
alt-pm/validator/altval -apply-init -root "$ROOT" \
  alt-pm/example-etc/configuration-alt.alt
```

The command reads `boot.pid1.generator` from the plan, renders service files
and activation symlinks and, when the spec defines `pid1.link`, creates
`/sbin/init`. See `alt-pm/example-etc/runit.gen` for a runit spec example
(section 12.5).

Manual `systemctl enable` is not used for a stratum: it executes target code
and ties the userspace to systemd. If you build a standalone bootable system,
init is selected the same way — through the plan and the generator. A missing
`/sbin/init` in a freshly installed package rootfs is normal, not an error.
The generator does not install init itself: the `runit`/`systemd` binary must
exist in the rootfs (a package or the base layer). Otherwise `pid1.link`
remains dangling — an intentional cost of separating the layers, not a render
error.

---

## 9. Stage 5. rootfs checks

Run every command in this section **as root**. Without root some files and
directories are unreadable and the checks under-report: `rpm -Va` may print
zero lines and `find` loses setgid directories.

### 9.1 Package database and `rpm -Va`

```bash
rpm --root "$ROOT" -qa | wc -l
rpm --root "$ROOT" -Va | wc -l
rpm --root "$ROOT" -Va | awk '{print $1}' | sort | uniq -c | sort -rn
```

Verified result: 686 packages, 932 `-Va` lines, of which:

```
921 S.5....T.
  5 .M....G..
  3 .M.......
  1 missing
  1 SM5....T.
  1 .......T.
```

This is normal for a fresh install: size/mtime/digest change after scriptlets
(`mime`, `nsswitch`, `passwdqc`), plus one genuinely absent file —
`/usr/lib64/gio/modules/giomodule.cache`, generated on first boot. No
package files should be missing.

### 9.2 File ownership

```bash
rpm --root "$ROOT" -qf -- "$(find "$ROOT" -xdev -type f -not -path "$ROOT/proc/*" -not -path "$ROOT/sys/*" | sed "s|^$ROOT||")" 2>/dev/null | grep -c 'not owned'
```

That command is expensive; in practice, check `/etc`, `/usr/local`, `/opt` and
`/root` directly and review what you find.

### 9.3 Privileges

```bash
find "$ROOT" -xdev \( -perm -4000 -o -perm -2000 \) -printf '%m %p\n' | sort
getcap -r "$ROOT" 2>/dev/null
```

Run this **as root**. Without root some directories are unreadable, `find`
silently drops entries and reports a shorter list (14 instead of 49 in the
verified run).

Verified result: **49 entries** — 12 setuid files and 37 setgid directories.

Setuid files:

```
2711 /usr/bin/at           2711 /usr/bin/crontab      2711 /usr/bin/passwd
2711 /usr/bin/wall         2711 /usr/bin/write        2711 /usr/lib/chkpwd/tcb_chkpwd
2711 /usr/libexec/ping/ping
4510 /usr/lib/dbus-1/dbus-daemon-launch-helper
4710 /usr/bin/sudo         4710 /usr/bin/sudoreplay
4711 /usr/bin/mount        4711 /usr/bin/umount
```

Setgid directories:

- 33 directories `/etc/tcb/<user>` (2710) — ALT's password scheme;
- `/usr/lib/rpm` and `/var/log/journal` (2755);
- `/var/spool/cron` (3730) and `/var/spool/mail` (3771).

No capabilities are set. `getcap` may be absent from the Live ISO — then check
with `getfattr -m security.capability -d -R "$ROOT"` from the host.

### 9.4 Symlinks

```bash
find "$ROOT" -xdev -type l -lname '/*' -printf '%p -> %l\n' | wc -l
```

Verified result: 59 absolute symlinks. All resolve **inside** the rootfs.
The standard kinds:

- alternatives: `/etc/alternatives/links/|usr|sbin|systemd-sysctl`;
- systemd stubs: `/dev/null` (`netfs.service`, `single.service`, ...);
- `/bin/true` for `update-alternatives`;
- `/etc/mtab -> /proc/mounts` — a runtime target;
- `/usr/bin/ping`, `/usr/bin/ping6` → `/usr/libexec/ping/ping`;
- licenses in `/usr/share/doc/*` → `/usr/share/license/*`.

Check that none escapes the root by resolving the target and accounting for
where it lives. Relative targets resolve from the link's own directory,
absolute ones from `$ROOT`. `/proc`, `/dev`, `/run` and `/sys` are runtime
mounts and are skipped.

```bash
DANGLING=0
while IFS= read -r link; do
  target="$(readlink "$link")"
  if [[ "$target" == /* ]]; then
    case "$target" in /proc/*|/dev/*|/run/*|/sys/*) continue ;; esac
    resolved="$ROOT$target"
  else
    resolved="$(dirname "$link")/$target"
  fi
  if [[ ! -e "$resolved" ]]; then
    echo "DANGLING: ${link#"$ROOT"} -> $target"
    DANGLING=$((DANGLING + 1))
  fi
done < <(find "$ROOT" -xdev -type l -print)
echo "dangling: $DANGLING"
```

Verified result: `dangling: 0`. Do not compare `readlink` output against an
absolute path only: most targets are relative, and a naive check produces
hundreds of false positives.

### 9.5 Host data leaks

```bash
grep -rIl -E '/home/|/nix/store|'"$WORK" "$ROOT/etc" || echo 'none in /etc'
ls -l "$ROOT/etc/resolv.conf" "$ROOT/etc/mtab" 2>/dev/null
test ! -s "$ROOT/etc/machine-id" && echo 'machine-id: empty'
test ! -e "$ROOT/root/.ssh/authorized_keys" && echo 'authorized_keys: absent'
```

Verified result: no build paths or home directories in `/etc`, `machine-id`
empty, no `authorized_keys` and no host keys.

### 9.6 chroot check

```bash
mount --bind /dev  "$ROOT/dev"
mount --bind /proc "$ROOT/proc"
mount --bind /sys  "$ROOT/sys"

chroot "$ROOT" /bin/sh -c '
  rpm -q basesystem openssh-server NetworkManager libsystemd libudev1
  /usr/bin/ldd --version | head -1
  locale -a | grep -i ru_RU | head -3
'

umount -R "$ROOT/dev" "$ROOT/proc" "$ROOT/sys"
findmnt -R "$ROOT"
```

Verified result: `rpm -q` answers for every listed package, glibc 2.38, the
`ru_RU.utf8` locale is present. After `umount`, nothing remains mounted under
`/mnt/altos` except the partition itself. `systemd` as PID 1 is deliberately
absent from this list; the library packages `libsystemd`/`libudev1` are
checked separately.

Always unmount: `du` over a rootfs with `/proc` mounted fails and overstates
the size.

### 9.7 Manifest

```bash
rpm --root "$ROOT" -qa --qf '%{NAME} %{EPOCH}:%{VERSION}-%{RELEASE} %{ARCH}\n' \
  | sort > "$OUT/alt.manifest"
wc -l "$OUT/alt.manifest"
```

Verified result: 686 lines, a stable format suitable for comparing builds.

---

## 10. Stage 6. Packaging

```bash
tar --numeric-owner --xattrs --acls \
  --exclude=./proc/* --exclude=./sys/* --exclude=./dev/* \
  --exclude=./run/* --exclude=./tmp/* \
  -C "$ROOT" -cpf - . | zstd -19 -T0 -o "$OUT/alt-stratum.tar.zst"

sha256sum "$OUT/alt-stratum.tar.zst" > "$OUT/alt-stratum.tar.zst.sha256"
zstd -t "$OUT/alt-stratum.tar.zst"
```

Verified result:

```
96945542 bytes (92.5 MiB)
9a621522d45dcb97aa2debe721e15b561671ea4984030a41ca65128e73f06280
```

`alt-stratum.json` is a short image card. The `init` field appears only when
Core applied PID 1; the packaging script does not write it by default:

```json
{
  "name": "alt",
  "distro": "ALT p11",
  "arch": "x86_64",
  "libc": "glibc",
  "init": "runit",
  "manager": "apt-rpm",
  "packages": 686
}
```

`init` records the plan's choice, not the fact that the `systemd` package was
installed. The number 686 in the example belongs to the previous run; in a new
build use the actual `rpm --root "$ROOT" -qa | wc -l`.

Inspect the archive without unpacking:

```bash
tar --numeric-owner -tvf <(zstd -dc "$OUT/alt-stratum.tar.zst") | head
tar -tf <(zstd -dc "$OUT/alt-stratum.tar.zst") | grep -E '^\./(proc|sys|dev|tmp|run)/' | head
```

The second output must be empty: device nodes, `/proc`, `/sys`, `/run` and
`/tmp` are not archived.

Moving the artifacts out:

```bash
scp <user>@<vm>:/mnt/altos/out/alt-stratum.tar.zst* .
sha256sum -c alt-stratum.tar.zst.sha256
```

---

## 11. Stage 7. Boot test (optional)

`chroot` is enough for a stratum. If you need to boot it as a standalone OS,
do not install GRUB by hand — pass the kernel and initramfs to QEMU directly:

```bash
qemu-system-x86_64 -enable-kvm -m 4096 -smp 2 \
  -kernel "$ROOT/boot/vmlinuz-<version>" \
  -initrd "$ROOT/boot/initrd-<version>.img" \
  -append 'root=/dev/vda rw console=ttyS0' \
  -drive file=alt-root.img,if=virtio,format=raw \
  -nographic
```

`alt-root.img` is created from the rootfs separately (`mkfs.ext4` + copy).
That requires a kernel package and an initramfs, neither of which the stratum
includes by default.

---

## 12. Stage 8. AltOS integration

The integration is implemented and verified in a VM. Below is what the
repository contains.

### 12.1 Backend manifest

`alt-pm/backends/apt-rpm/apt-rpm.backend.alt`:

```
{
 backend {
  name = apt-rpm;
  version = '0.1';
  protocol = '1';
  executable = './apt-rpm-adapter';
  operations = [install, inspect, sync];
 };
}
```

### 12.2 Adapter and tools

`alt-pm/backends/apt-rpm/adapter.go` implements Backend Protocol v1
(`install`, `inspect`, `sync`):

- one JSON request per stdin line, one JSON response per stdout line;
- logs go to stderr only;
- never read the host `/etc/apt`: everything comes from `tools`;
- absolute paths, the `x86_64` architecture, package names and the repository
  scheme are validated;
- `repository` is the **branch root**
  (`http://ftp.altlinux.org/pub/distributions/ALTLinux/p11/branch`); the
  adapter appends `<arch>` and `noarch` with the `classic` component;
- `aptbox` and `apt.conf` are created inside the request `cache`:
  `<cache>/aptbox`, `<cache>/apt.conf`, `<cache>/state`, `<cache>/archives`;
- keys come from the `tools/apt-rpm-trust/` bundle (`keys.asc` +
  `SHA256SUMS`); the adapter verifies the hash and imports them into the
  target rpmdb;
- installation is phased: `basesystem` → `interactivesystem` → the rest;
- after installation `/etc/os-release` must exist;
- the adapter is init-neutral: it never calls `systemctl`, never creates
  `/sbin/init` and does not configure the rootfs. `init` in the request is
  only metadata for the stratum description; `configure` never reaches the
  backend because Core applies it.

Nothing is read from the host package manager. `tools/apt-rpm/bin/{apt-get,rpm}`,
`tools/apt-rpm/lib64/apt/methods/*`, `tools/apt-rpm/lib/rpm/*` are a flat
directory (no symlinks or hardlinks) built **inside ALT** by
`alt-pm/scripts/build-alt-toolroot.sh`:

```bash
sudo env TOOLS_DIR=/opt/altos-executor/tools \
  ./alt-pm/scripts/build-alt-toolroot.sh
```

The script copies the binaries and methods, resolves the shared-library
closure, copies `/etc/apt` into `aptbox-template`, exports the armored ALT keys
into `apt-rpm-trust`, checks the executor invariants (`root` owner, no symlinks
or hardlinks, no group/other write) and smoke-tests `rpm`/`apt-get`.
The adapter runs the tools with `LD_LIBRARY_PATH` and `RPM_CONFIGDIR` pointing
at this directory.

### 12.3 Mount points and the `filesystem` package

`staging-run` mounts `dev`, `proc` and `sys` in a private mount namespace.
The `filesystem` package owns `/proc` and `/sys` and chowns them while
unpacking; on procfs/sysfs that is `EPERM`. The `basesystem` transaction loses
`filesystem`, and then `glibc-core` cannot unpack
`/lib64/ld-linux-x86-64.so.2`. Every following scriptlet fails with
`exit status 127`, because the root has no libc and no `/bin/sh`.

The adapter therefore unmounts `proc` and `sys` before installation (they
belong to its private namespace) and leaves plain empty directories. `dev`
stays mounted: tmpfs supports `chown`, and scriptlets need `/dev/null` and
similar nodes. RPM scriptlets do not need `/proc` or `/sys`.

### 12.4 Makefile

```make
.PHONY: apt-rpm
apt-rpm:
	cd alt-pm/backends/apt-rpm && $(GO) build -o apt-rpm-adapter adapter.go
```

and add the target to `build`.

### 12.5 Declarations

`alt-pm/example-etc/stratas.alt` describes both strata and managers:

```
{
 stratas.void { manager = xbps; mirrors = ['https://repo-fi.voidlinux.org/current']; abi { os = linux; libc = gnu; }; };
 stratas.altlinux { manager = apt-rpm; mirrors = ['http://ftp.altlinux.org/pub/distributions/ALTLinux/p11/branch']; abi { os = linux; libc = gnu; }; };
 managers.xbps = void;
 managers.apt-rpm = altlinux;
}
```

Note that the ALT mirror is the **branch root**, without `<arch>`/`classic`.
The adapter appends them, so the same declaration works for `x86_64` and
`noarch`.

`alt-pm/example-etc/configuration-alt.alt` — the ALT example:

```
{
 imports = [./hardware-conf.alt, ./stratas.alt];
 system.packages = with apt-rpm: [basesystem, interactivesystem,
   openssh-server, NetworkManager, tzdata, iproute2, iputils, sudo,
   glibc-locales];
 general.hostname = lib.mk.force: 'altos';
}
```

`system.packages` is the same set as `BASE_PACKAGES` in the script from
section 15, so the manifest matches the manual build. The lists are checked by
`alt-pm/tests/mock-integration-apt-rpm.sh`: the declaration is the source of
truth, and the script cannot silently drift from it. There is no `systemd` in
the set: the stratum provides userspace, and PID 1 is selected separately.

PID 1 is declared in `alt-pm/example-etc/hardware-conf.alt`:

```
{
 target { arch = x86_64; abi { os = linux; libc = gnu; }; };
 boot.pid1 { type = runit; generator = ./runit.gen; };
 general.hostname = lib.mk.default: 'localhost';
 general.locale = lib.mk.default: 'ru_RU.UTF-8';
 general.timezone = lib.mk.default: 'Europe/Moscow';
}
```

- `boot.pid1.type` — the init name (`runit`, `systemd`, ...); the resolver
  puts it into `BuildPlan.Pid1.Type` and into the request `init` field as
  metadata.
- `boot.pid1.generator` — a flat specification file from which Core renders
  services and the entry point.
- `boot.pid1.serviceDir` and `boot.pid1.activeDir` are optional and override
  the directories from the spec.

The `runit.gen` spec (format read by `gen_engine.go`):

```
{
 pid1.type = runit;
 pid1.bin = /sbin/runit;
 pid1.link = /sbin/init;
 flags.service_dir = /etc/sv;
 flags.active_dir = /etc/runit/runsvdir/default;
 flags.log_dir = /var/log/runit;

 service_layout.files = [
  { rel_path = "run"; mode = "0755"; template = '''#!/bin/sh
exec 2>&1
{{.EnvExports}}{{.AfterChecks}}{{.OnceGuard}}exec {{.Exec}}
'''; }
  { rel_path = "log/run"; mode = "0755"; when = "has_log"; template = '''#!/bin/sh
mkdir -p {{.LogDir}}/{{.Name}}
exec chpst -u _logd svlogd -tt {{.LogDir}}/{{.Name}}
'''; }
 ];

 service_layout.symlinks = [
  { from = "{{.ServiceDir}}/{{.Name}}"; to = "{{.ActiveDir}}/{{.Name}}"; when = "enabled"; }
 ];
}
```

`pid1.type` in the spec must match the plan: the init cannot be swapped by a
generator file, and a mismatch is an error. `pid1.bin` and `pid1.link` must be
absolute. `pid1.link` is optional: without it Core does not create `/sbin/init`
and does not impose an entry point. The generator does not install the init
binary itself — it must come from the stratum packages or the base layer.

The resolver copies `general.hostname`, `general.locale` and
`general.timezone` into the request's `configure` block. Core (the executor)
applies them after a successful installation (section 12.10), not the package
adapter. `general.hostname` in `configuration-alt.alt` overrides the default
through `lib.mk.force`.

For `systemd` there is `alt-pm/example-etc/generators/systemd.gen`: it defines
a unit, the wants symlink and the `ServiceType`, `RestartPolicy`,
`AfterUnits` and `Environment` variables. This is a template: a full systemd
run as PID 1 has not been verified in this tree, so do not treat systemd as a
verified target. The matrix is in section 13.2.

### 12.6 Executor policy

`/etc/altos-executor/policy.json`:

```json
{
  "request": {
    "protocol": "1",
    "operation": "install",
    "root": "/mnt/altos-stage/root",
    "cache": "/mnt/altos-stage/cache",
    "tools": "/opt/altos-executor/tools",
    "arch": "x86_64",
    "repository": "http://ftp.altlinux.org/pub/distributions/ALTLinux/p11/branch",
    "packages": ["basesystem", "interactivesystem", "openssh-server",
                 "NetworkManager", "tzdata", "iproute2", "iputils", "sudo",
                 "glibc-locales"],
    "init": "runit",
    "configure": {
      "hostname": "altos",
      "locale": "ru_RU.UTF-8",
      "timezone": "Europe/Moscow"
    }
  },
  "runner": "/opt/altos-executor/staging-run",
  "backend": "/opt/altos-executor/apt-rpm-adapter"
}
```

The executor matches the request against the policy **field by field**:
`protocol`, `operation`, `root`, `cache`, `tools`, `arch`, `repository`,
`stratum`, `init`, `configure` and `finalize` must match exactly, and
`packages` must be a subset of the allowlist. The request is generated by
`altval`; it takes `configure` from `general.hostname`, `general.locale` and
`general.timezone`, and `init` from `boot.pid1.type`.

`configure` is part of the Core contract: the executor applies rootfs
configuration itself and strips the block before calling the package backend.
`init` is metadata: the backend receives the name only for the stratum
description and does not install PID 1.

The policy allows exactly one operation. Use `install` for installation and
`finalize` for packaging an already installed rootfs (a separate policy file or
an updated `operation` field). `Stratum` in the request is the publication
directory name; it defaults to the stratum name from the plan (`altlinux`).

### 12.7 Running

```bash
make apt-rpm

sudo install -d -m 0755 /mnt/altos-stage/{root,cache} /etc/altos-executor
sudo install -d -m 0755 /opt/altos-executor/tools

# once: toolroot, aptbox-template and trust bundle inside ALT
sudo env TOOLS_DIR=/opt/altos-executor/tools \
  ./alt-pm/scripts/build-alt-toolroot.sh

./alt-pm/validator/altval -backend-request=apt-rpm \
  -root /mnt/altos-stage/root \
  -cache /mnt/altos-stage/cache \
  -tools /opt/altos-executor/tools \
  alt-pm/example-etc/configuration-alt.alt > request.json

sudo install -m 0644 policy.json /etc/altos-executor/policy.json
sudo /opt/altos-executor/alt-executor < request.json
```

Success is `{"protocol":"1","ok":true}` and the installed userspace in the
target root. After a successful installation the executor applies `configure`
(hostname, locale, time, `machine-id`, SSH keys).

PID 1 and services are layered on top of the finished rootfs as a separate
command:

```bash
./alt-pm/validator/altval -apply-init -root /mnt/altos-stage/root \
  alt-pm/example-etc/configuration-alt.alt
```

The command prints `{"root": ..., "init": "runit", "services": N}`. It does not
install packages and does not call a backend: it only reads the plan generator
and writes service files, symlinks and (when `pid1.link` is set) `/sbin/init`.
Repeated runs are idempotent.

Packaging an existing rootfs is a separate `finalize` operation:

```bash
./alt-pm/validator/altval -backend-request=apt-rpm -finalize \
  -output /mnt/altos-stage/out \
  -publish /alt/stratas/altlinux \
  -root /mnt/altos-stage/root \
  -cache /mnt/altos-stage/cache \
  -tools /opt/altos-executor/tools \
  alt-pm/example-etc/configuration-alt.alt > finalize.json

sudo /opt/altos-executor/alt-executor < finalize.json
```

The policy for this operation must set `"operation": "finalize"` together with
the same `stratum`, `finalize.output` and `finalize.publish` as the request.
The executor calls the backend directly: `staging-run` is not needed and would
reject a populated root.

### 12.8 `staging-run` constraints

`alt-pm/staging/staging-run`:

- requires root and an **empty** target root;
- rejects any symlinks, special files, hardlinks and writable entries **before**
  starting the backend;
- mounts `dev/proc/sys` in a separate mount namespace;
- is not a security sandbox.

Consequences for RPM:

- the adapter must create the directory tree and device nodes itself;
- the adapter unmounts `proc` and `sys` before installation (section 12.3);
- a second run over a partially populated root is impossible — use a fresh
  empty directory;
- `/bin -> usr/bin` and similar symlinks appear only after the backend starts,
  which is fine: the check happens before installation.

### 12.9 CA certificate path

The executor hardcodes its environment:

```
SSL_CA_CERT_FILE=/etc/ssl/certs/ca-certificates.crt
SSL_CA_CERT_PATH=/etc/ssl/certs
```

ALT may not have that file. Options: symlink it to the real bundle on the
executor host, or change the path list in `executor/main.go`. This is a known
limitation, not an ALT stratum bug.

### 12.10 Rootfs configuration and PID 1

Configuration is split into two independent parts:

1. **Rootfs configuration** (Core, inside `install`). After a successful
   installation the executor itself writes `/etc/hostname` and
   `/etc/locale.conf`, points `/etc/localtime` at the zone, empties
   `/etc/machine-id`, removes `/var/lib/dbus/machine-id` and the sshd host
   keys. The package backend never receives the `configure` block: the
   executor strips it before calling the adapter.
2. **PID 1 and services** (Core, separate `altval -apply-init` command). Core
   reads `boot.pid1.generator`, renders service files and activation symlinks
   and, when `pid1.link` is set, creates `/sbin/init`. Packages and init are
   independent: the root could be built by any package backend.

Why `-apply-init` is not part of `install`: `staging-run` requires an empty
root and rejects a populated one (section 12.8), and init is not a package
transaction. The command is idempotent and can run over a finished rootfs as
many times as needed.

Empty `configure` fields are rejected rather than silently defaulted: defaults
live in the resolver (`localhost`, `ru_RU.UTF-8`, `Europe/Moscow`). An unknown
zone or a missing generator directory is a build error, not a silent skip. A
`pid1.type` mismatch between the plan and the spec is also an error.

Packaging moved to `finalize` and works over a completed rootfs
(section 12.11).

### 12.11 Publication (`finalize` operation)

`finalize` replaces stages 9–11 of the script from section 15 and does not
install anything again. The request carries the same `root`, `cache`, `tools`,
`repository`, `arch`, `init` and `configure` (the latter only to match the
policy exactly; `finalize` does not apply it), plus:

| Field | Value |
|---|---|
| `operation` | `finalize` |
| `stratum` | stratum name, defaults to the plan name (`altlinux`) |
| `init` | metadata for the selected PID 1; written into the stratum description |
| `finalize.output` | directory for the manifest, description, archive and `sha256` |
| `finalize.publish` | publication directory (defaults to `<stratasDir>/<stratum>`) |

What the adapter does:

1. verifies the root is installed: a non-empty `/etc/os-release` and a
   `var/lib/rpm` directory; otherwise it fails without packaging;
2. reads the manifest with `rpm --root <root> -qa` in the format
   `NAME EPOCH:VERSION-RELEASE ARCH` and sorts the lines;
3. writes `<stratum>-stratum.json` with distro, arch, libc, init, manager,
   repository, package count and build time;
4. packs the rootfs into `<stratum>-stratum.tar.zst`
   (`tar --numeric-owner --xattrs --acls`, excluding `proc/sys/dev/run/tmp`),
   verifies it with `zstd -t` and computes `sha256`;
5. publishes all four files atomically: first into a temporary directory, then
   replaces the publication directory.

`output` and `publish` must be absolute, clean paths and must not live inside
the staging root — both the adapter and the executor check this before running
any command. Publication does not touch the rootfs: installation and packaging
are separate.

### 12.12 Reruns and a partially populated root

The operations intentionally behave differently:

| Operation | Root required | How it runs | Rerun behaviour |
|---|---|---|---|
| `install` | empty disposable root | through `staging-run` | impossible on a partially populated root: the runner rejects a non-empty/unsafe root before starting the backend |
| `sync` | empty disposable root | through `staging-run` | same as `install`: only a fresh empty directory |
| `inspect` | already installed rootfs | directly executor → backend | repeatable; reads rpmdb (`rpm --root -qa`) |
| `finalize` | already installed rootfs (`/etc/os-release`, `var/lib/rpm`) | directly executor → backend | repeatable over a finished rootfs; publication is atomic |
| `-apply-init` | finished rootfs | `altval` without a backend | repeatable; files and symlinks are overwritten |

Practical meaning:

- if `install` was interrupted and the root is partially populated, it cannot be
  safely "continued" on top: create a new clean root and run `install` again;
- the cache can be kept — it lives outside the rootfs and is reused;
- after a successful `install`, `inspect`, `finalize` and `altval -apply-init` can
  be run separately on the same rootfs;
- `build-alt-stratum.sh` behaves the same: a non-empty root is rejected unless
  explicitly overridden (`ALLOW_NONEMPTY=1`).

---

## 13. Limitations and common errors

| Symptom | Cause | Fix |
|---|---|---|
| `cannot open Packages database` | rpmdb not created | `rpm --root "$ROOT" --initdb` |
| `key 1 not an armored public key` | importing a binary keyring | `gpg --export --armor`, then `rpmkeys --import` |
| `Unknown vendor ID 'p11'` | no `vendors.list.d` (no aptbox) | point `Dir::Etc` at a copy of `/etc/apt` |
| `could not open ... pkgpriorities` | no aptbox/pkgpriorities | same |
| `%triggerin(alt-os-release) scriptlet failed` | no `/tmp/.private/root` | create 0711/0700 before installing |
| `%prein/%post ... exit status 127`, `cpio: open` on `/lib64/...` | `proc`/`sys` mounted: `filesystem` cannot `chown /proc`, `glibc-core` fails to unpack | the adapter unmounts `proc`/`sys` before installing (12.3) |
| `cpio: chown` on `/proc` | same | same |
| `file ... conflicts` | the root is not empty | use a fresh empty directory |
| `NOKEY` / `signature ... BAD` | keys not imported | `rpmkeys --root ... --import`, verify p11 |
| `Release file expired` | wrong clock or mirror | check `date`, pick a live mirror |
| dependencies pull Sisyphus | mixed branches | keep p11 only |
| `systemctl: not found` | the package stratum is init-neutral | expected: Core selects PID 1 via `-apply-init` |
| `/sbin/init` is missing | init is not part of the package layer | set `pid1.link` in the generator or leave the choice to Core |
| `systemd` is absent but `systemd-tmpfiles` is needed | the main package is not required | add `systemd-utils-standalone` selectively |
| `pid1.type` mismatch | plan and spec disagree | make `*.gen` match `boot.pid1.type` |
| empty `/etc/ssh` | ALT keeps the config in `/etc/openssh` | expected |
| `W: multiple versions of "gpg-pubkey"` | duplicate keys | `RPM::Allow-Duplicated` |
| `unsafe staging entry` | symlinks left in the root | clean the root before running |
| `untrusted path` | path is writable by others | `chown root`, `chmod go-w` |
| `request outside administrator policy` | policy mismatch | compare every request field |
| `executor busy` | concurrent run | wait for completion |

Also:

- **p11 and Sisyphus are incompatible.** One rootfs — one branch.
- **Etersoft's RPM-MD repodata exists for Sisyphus only.** p11 ships APT
  pkglist, so `dnf5` is not a ready-made solution for p11.
- **`build-void-stratum.sh` is not a trust reference.** It picks a static
  XBPS binary by scraping HTML without hash or signature verification and
  hardcodes `libc=gnu` in the manifest. ALT needs pinned hashes and a real
  `rpm -qa`.
- **`basesystem-sisyphus-alt25` is not Sisyphus.** It is a historical package
  version string; the branch is visible through `RELEASE_TYPE="stable"` and
  the repository.

### 13.1 Classifying RPM dependencies

The word "systemd" in a dependency does not mean the package needs PID 1. For
ALT p11 dependencies fall into three classes:

| Class | Examples | What it is | Needs PID 1 |
|---|---|---|---|
| Libraries | `libsystemd.so.0`, `libudev.so.1` (the `libsystemd`, `libudev1` packages) | ABI for journal, sd_notify, udev | no |
| Utilities and interfaces | `systemd-tmpfiles`, `systemd-sysctl`, `systemd-sysusers` (`systemd-utils-standalone`), SysV `/etc/rc.d/init.d`, `service`, `chkconfig` | helper commands and compatibility | no |
| systemd runtime | `/sbin/init`, the main `systemd` package, `systemctl` for activation | PID 1 and service management | yes, only when systemd is selected |

Practical rules:

- do not remove `libsystemd`/`libudev1` "because systemd": `dbus`,
  `NetworkManager`, `openssh-server`, `polkit`, `sudo`, `audit` and `rsyslog`
  depend on them;
- do not install the main `systemd` package just for the libraries: it is
  needed as PID 1 only for a systemd plan;
- `systemd-utils-standalone` is a selective dependency when a specific package
  needs a utility but not PID 1;
- ALT SysV scripts (`/etc/rc.d/init.d`, `chkconfig`) are a package
  compatibility layer, not the chosen init. Their presence does not make the
  stratum a systemd stratum;
- `basesystem` is a virtual provide from `basesystem-sisyphus-alt25.noarch.rpm`;
  its dependencies do not pull in PID 1.

The limits are per package, not per stratum: if a package genuinely needs
systemd as PID 1 (a unit with `Requires=systemd` and runtime activation), that
is recorded separately; the stratum as a whole stays init-neutral.

### 13.2 Init compatibility matrix

| Stratum | init | What was verified | Status |
|---|---|---|---|
| ALT p11 x86_64/glibc | runit | package install without systemd; `-apply-init` renders `run`, `log/run`, activation and `/sbin/init`; mock integration passes. The runit binary is not part of the seed | rendering working example |
| ALT p11 x86_64/glibc | systemd | `generators/systemd.gen` builds a unit and a wants symlink; a full systemd run as PID 1 was not verified | template, no support claim |
| Void x86_64/glibc | runit | a real Void stratum build and boot | verified separately |
| other inits | — | no generator or verification | not supported |

"Working example" means the build and render mechanism is verified, not that
the image already boots as a full OS. Boot, kernel and initramfs belong to the
base layer.

---

## 14. Checklist

- [ ] ALT p11 VM, network and mirror reachable.
- [ ] The build disk is a separate virtual disk, not the overlay.
- [ ] `rpmdb` initialized, `rpm -qa` works.
- [ ] Device nodes (`null`, `zero`, ...) created before the first install.
- [ ] aptbox prepared, `Dir::Etc` points at it, `RPM::RootDir` at the target.
- [ ] `sources.list` contains p11 only.
- [ ] Keys exported in armored form and imported (427).
- [ ] `/tmp/.private/root` created (0711/0700).
- [ ] `basesystem` and `interactivesystem` installed.
- [ ] `sshd`, `NetworkManager`, `sudo`, locales and `libsystemd`/`libudev1`
      installed; the main `systemd` package is not required.
- [ ] The package stratum contains no `/sbin/init` and never calls `systemctl`.
- [ ] `machine-id` empty, no host keys or `authorized_keys`.
- [ ] `rpm -Va` reviewed (932 lines in the previous run; compare with the new seed).
- [ ] Absolute symlinks resolve inside the root.
- [ ] setuid/setgid matches the standard ALT set.
- [ ] `chroot` works, mounts removed.
- [ ] `altval -apply-init` created services and, when `pid1.link` is set,
      `/sbin/init`; the type matches `boot.pid1.type`.
- [ ] `manifest`, `tar.zst` and `sha256` created and verified; the description
      `init` field matches the plan.

---

## 15. Appendix. Build script

The reproducible script lives in the repository:

```
alt-pm/scripts/build-alt-stratum.sh
```

Run it **inside ALT p11 as root**. It follows stages 6–10, checks its own
preconditions and packages the result by default.

What it does:

1. checks root, `rpm`, `apt-get`, `gpg`, `tar`, `zstd` and the ALT keyring;
2. creates directories, device nodes and the rpmdb;
3. builds aptbox and `apt.conf` with `RPM::RootDir`;
4. exports the keys in armored form and imports them;
5. creates `/tmp/.private/root`;
6. installs `basesystem`, then `interactivesystem`, then the base set;
7. configures locale, hostname, timezone and an empty `machine-id`; it does
   not install PID 1 or enable services — that is Core's job;
8. checks `rpm -Va`, symlinks, setuid/setgid and host path leaks;
9. writes the manifest and `alt-stratum.json` (the `init` field only when
   `INIT` is set);
10. packs `tar.zst` and computes sha256.

Variables (all have defaults):

| Variable | Default | Purpose |
|---|---|---|
| `WORK_DIR` | `/mnt/altos` | build root on the VM disk |
| `STRATUM_NAME` | `alt` | rootfs and artifact name |
| `ROOTFS_DIR` | `$WORK_DIR/rootfs/$STRATUM_NAME` | target rootfs |
| `APTBOX_DIR` | `$WORK_DIR/aptbox` | copy of `/etc/apt` |
| `STATE_DIR` | `$WORK_DIR/aptstate` | APT state |
| `CACHE_DIR` | `$WORK_DIR/aptcache` | package cache |
| `OUT_DIR` | `$WORK_DIR/out` | manifest, archive, sha256 |
| `REPO_BASE` | `http://ftp.altlinux.org/.../ALTLinux` | mirror |
| `BRANCH` | `p11/branch` | branch |
| `ARCH` | `x86_64` | architecture |
| `STRATUM_HOSTNAME` | `altlinux` | `/etc/hostname` |
| `LOCALE` | `ru_RU.UTF-8` | locale |
| `TIMEZONE` | `Europe/Moscow` | timezone |
| `INIT` | empty | PID 1 type for the description; when empty the field is omitted |
| `ALLOW_NONEMPTY` | `0` | allow a non-empty root |
| `PACK_STRATUM` | `1` | build the archive |
| `ZSTD_LEVEL` | `19` | compression level |

Example run:

```bash
sudo ./alt-pm/scripts/build-alt-stratum.sh

# different disk and custom paths
sudo env WORK_DIR=/mnt/altos OUT_DIR=/mnt/altos/out \
  ./alt-pm/scripts/build-alt-stratum.sh
```

A second run over a populated root is rejected (`ALLOW_NONEMPTY=1` disables
the check). The previous run with an explicit `systemd` yielded 686 packages on
a clean root; after removing the main package the manifest must be rebuilt and
compared again. The script never creates `/sbin/init` and never calls
`systemctl`.

---

## 16. Next steps

The seed set is fixed: `configuration-alt.alt` is the source of truth, and
`alt-pm/tests/mock-integration-apt-rpm.sh` checks that its `system.packages`
matches `BASE_PACKAGES` in the script from section 15.

The next verification is a real ALT p11 run with the new init-neutral seed:
rebuild the manifest, confirm `systemd` is not installed as PID 1, apply
`-apply-init` with runit and record the result. The systemd generator stays a
template until a separate boot run.

Rerun behaviour is documented in section 12.12: `install`/`sync` require a new
clean disposable root, while `inspect`/`finalize`/`-apply-init` operate on an
already finished rootfs.

Also verified: `inspect` and `sync` ran through the executor on the ALT VM.
`inspect` ran against the finished rootfs and returned 686 `rpm -qa` records
(including imported keys); `sync` ran in a disposable staging root through
`staging-run`, updated indexes and completed with `{"ok":true}`.

Reproducibility note: the archive `sha256` does not match between two builds —
`tar` keeps mtimes and traversal order. The stable artifact for comparison is
the manifest (686 names and versions), not the archive hash. Matching `sha256`
is only expected when repacking the same rootfs.
