# Building the ALT stratum for AltOS

**Language:** English · [Русский](./alt-stratum-build_rus.md)

A practical guide: from a clean ALT Linux VM to a rootfs that can be connected
to the AltOS pipeline.

> **Status.** The manual ALT rootfs bootstrap and the pipeline integration are
> verified. The `apt-rpm` adapter, toolroot, trust bundle and ALT declarations
> are implemented: `executor` → `staging-run` → `apt-rpm-adapter` installs
> 686 packages into a clean root with no errors, and the manifest matches the
> reference by package set. The reconfigure phase (hostname, locale, time,
> `machine-id`, service enabling) runs inside the adapter. The manifest,
> description, archive, `sha256` and publication to `/alt/stratas` are now a
> separate backend operation `finalize`, and `generators/systemd.gen` ships in
> `example-etc`. `finalize` was verified on the finished 686-package rootfs
> through the executor: a 686-line manifest, the archive and `sha256` were
> created, and both `zstd -t` and publication passed.
>
> **Verified** on the ALT Workstation 11.1 Live ISO x86_64 (2025-08-20) with
> the `p11/branch` repository as of 2026-12-02. Package names and versions
> follow the branch snapshot — check them with `apt-cache` on your machine.

---

## 1. Results of the verified run

| Parameter | Value |
|---|---|
| Distribution | ALT p11 (`p11/branch`, `os-release` reports 11.5) |
| Architecture | `x86_64` (+ `noarch`) |
| libc | glibc 2.38 |
| init | systemd 258.9 |
| Package manager | `apt-rpm` (rpm 4.13) |
| Packages in rootfs | 686 |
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
| Packages installed | 686 |
| Unpack and scriptlet errors | 0 |
| Manifest | matches the reference by names; only `libpcsclite` differs (updated on the mirror) |
| `chroot` check | `/bin/sh` runs, `/etc/os-release` is created |
| Reconfigure | `hostname`, `locale.conf`, `localtime`, empty `machine-id`; `sshd` and `NetworkManager` enabled |
| Compared with the manual rootfs | no configuration gaps; only package and runtime files differ |

The adapter now performs stage 8 (system settings and services) itself from the
`configure` block (section 12.10). Stages 9–11 (checks, manifest, archive and
publication) moved to a separate backend operation `finalize` (section 12.11).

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
  ├─ base: systemd, sshd, NetworkManager
  ├─ setup: locale, hostname, timezone, machine-id
  ├─ checks: rpm -Va, symlinks, setuid, leaks, chroot
  └─ packaging: tar.zst + manifest + sha256
        │
        └─ AltOS: apt-rpm backend → staging-run → rootfs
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
(systemd 258.9, rpm 4.13.0.1-alt45 in the verified run).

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

On a real system systemd/udev creates them. The archive excludes these nodes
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
systemd creates them at boot.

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

### 8.1 systemd and the base set

```bash
apt-get -c "$CONF" install -y systemd openssh-server NetworkManager \
  tzdata iproute2 iputils

apt-get -c "$CONF" install -y sudo glibc-locales
```

Verified result: 151 packages in the first step, 2 in the second; 686 total.

p11 has no `systemd-sysvinit` — `systemctl enable` works without it. Check
`/sbin/init` and create the symlink if needed:

```bash
ls -l "$ROOT/sbin/init" || ln -sf /usr/lib/systemd/systemd "$ROOT/sbin/init"
```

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

### 8.7 Enabling services

```bash
chroot "$ROOT" /usr/bin/systemctl enable sshd.service NetworkManager.service
ls -l "$ROOT/etc/systemd/system/multi-user.target.wants/"
```

Verified result: `sshd.service` and `NetworkManager.service` appeared in
`multi-user.target.wants`.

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
  rpm -q basesystem systemd openssh-server NetworkManager
  /usr/bin/ldd --version | head -1
  locale -a | grep -i ru_RU | head -3
'

umount -R "$ROOT/dev" "$ROOT/proc" "$ROOT/sys"
findmnt -R "$ROOT"
```

Verified result: `rpm -q` answers for all four packages, glibc 2.38, the
`ru_RU.utf8` locale is present. After `umount`, nothing remains mounted under
`/mnt/altos` except the partition itself.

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

`alt-stratum.json` is a short image card:

```json
{
  "name": "alt",
  "distro": "ALT p11",
  "arch": "x86_64",
  "libc": "glibc",
  "init": "systemd",
  "manager": "apt-rpm",
  "packages": 686
}
```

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
- after installation `/etc/os-release` must exist.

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
 system.packages = with apt-rpm: [basesystem, interactivesystem, systemd,
   openssh-server, NetworkManager, tzdata, iproute2, iputils, sudo,
   glibc-locales];
 general.hostname = lib.mk.force: 'altos';
}
```

`system.packages` is the same set as `BASE_PACKAGES` in the script from
section 15, so the manifest matches the manual build. The lists are checked by
`alt-pm/tests/mock-integration-apt-rpm.sh`: the declaration is the source of
truth, and the script cannot silently drift from it.

To switch to systemd, replace the `boot.pid1` block in
`alt-pm/example-etc/hardware-conf.alt` with:

```
{
 target { arch = x86_64; abi { os = linux; libc = gnu; }; };
 boot.pid1 {
  type = systemd;
  bin = /lib/systemd/systemd;
  generator = ./generators/systemd.gen;
 };
 general.hostname = lib.mk.default: 'localhost';
 general.locale = lib.mk.default: 'ru_RU.UTF-8';
 general.timezone = lib.mk.default: 'Europe/Moscow';
}
```

The resolver copies these three fields into the request's `configure` block and
the adapter applies them after installation (section 12.10). The
`general.hostname` in `configuration-alt.alt` overrides the default through
`lib.mk.force`.

`systemd` needs `generators/systemd.gen`. It ships in
`alt-pm/example-etc/generators/systemd.gen`: `gen_engine.go` already supports
the `systemd` type, and the file defines the unit, the wants symlink and the
`ServiceType`, `RestartPolicy`, `AfterUnits` and `Environment` variables.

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
    "packages": ["basesystem", "interactivesystem", "systemd", "openssh-server",
                 "NetworkManager", "tzdata", "iproute2", "iputils", "sudo",
                 "glibc-locales"],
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
`stratum`, `configure` and `finalize` must match exactly, and `packages` must
be a subset of the allowlist. The request is generated by `altval`; it takes
`configure` from `general.hostname`, `general.locale` and `general.timezone`.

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

Success is `{"protocol":"1","ok":true}` and 686 packages in the target root.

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

### 12.10 The reconfigure phase

After a successful install the adapter brings the rootfs to the stratum state.
The phase is idempotent and runs inside the same `install` operation — a
separate operation is impossible because `staging-run` rejects an already
populated root (section 12.8).

What the adapter does:

- writes `/etc/hostname` and `/etc/locale.conf` from `configure`;
- points `/etc/localtime` at `/usr/share/zoneinfo/<timezone>`;
- empties `/etc/machine-id` and removes `/var/lib/dbus/machine-id`, so every
  clone generates its own id;
- removes sshd host keys — they are created on first boot;
- checks `/sbin/init` and links it to systemd when missing;
- enables services derived from packages: `openssh-server` → `sshd.service`,
  `NetworkManager` → `NetworkManager.service`. It uses
  `systemctl --root=<root>`, so no target code is executed.

Empty `configure` fields are rejected rather than silently defaulted: defaults
live in the resolver (`altos`, `ru_RU.UTF-8`, `Europe/Moscow`). An unknown zone
or a missing unit is a build error, not a silent skip.

Reconfigure stays inside `install`: a separate operation is impossible because
`staging-run` rejects an already populated root. Packaging moved to `finalize`
and works over a completed rootfs (section 12.11).

### 12.11 Publication (`finalize` operation)

`finalize` replaces stages 9–11 of the script from section 15 and does not
install anything again. The request carries the same `root`, `cache`, `tools`,
`repository`, `arch` and `configure`, plus:

| Field | Value |
|---|---|
| `operation` | `finalize` |
| `stratum` | stratum name, defaults to the plan name (`altlinux`) |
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

Practical meaning:

- if `install` was interrupted and the root is partially populated, it cannot be
  safely "continued" on top: create a new clean root and run `install` again;
- the cache can be kept — it lives outside the rootfs and is reused;
- after a successful `install`, `inspect` and `finalize` can be run separately on
  the same rootfs;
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
| `systemd-sysvinit: (none)` | absent in p11 | not needed, `systemctl enable` works |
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
- [ ] `systemd`, `sshd`, `NetworkManager`, `sudo` and locales installed.
- [ ] `/sbin/init` points at `systemd`.
- [ ] `machine-id` empty, no host keys or `authorized_keys`.
- [ ] `rpm -Va` reviewed (932 lines, one missing generated file).
- [ ] Absolute symlinks resolve inside the root.
- [ ] setuid/setgid matches the standard ALT set.
- [ ] `chroot` works, mounts removed.
- [ ] `manifest`, `tar.zst`, `sha256` created and verified.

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
7. configures locale, hostname, timezone, an empty `machine-id`, `/sbin/init`;
8. enables `sshd.service` and `NetworkManager.service`;
9. checks `rpm -Va`, symlinks, setuid/setgid and host path leaks;
10. writes the manifest and `alt-stratum.json`;
11. packs `tar.zst` and computes sha256.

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
the check). On a clean root the run yields 686 packages and the same manifest
as in section 1.

---

## 16. Next steps

The seed set is fixed: `configuration-alt.alt` is the source of truth, and
`alt-pm/tests/mock-integration-apt-rpm.sh` checks that its `system.packages`
matches `BASE_PACKAGES` in the script from section 15.

Rerun behaviour is documented in section 12.12: `install`/`sync` require a new
clean disposable root, while `inspect`/`finalize` operate on an already
finished rootfs.

Also verified: `inspect` and `sync` ran through the executor on the ALT VM.
`inspect` ran against the finished rootfs and returned 686 `rpm -qa` records
(including imported keys); `sync` ran in a disposable staging root through
`staging-run`, updated indexes and completed with `{"ok":true}`.

Reproducibility note: the archive `sha256` does not match between two builds —
`tar` keeps mtimes and traversal order. The stable artifact for comparison is
the manifest (686 names and versions), not the archive hash. Matching `sha256`
is only expected when repacking the same rootfs.
