<div align="center">
	<img src="https://img.shields.io/github/last-commit/ORFLEM/AltOS?color=bbbbbb&label=Last%20commit&logo=git&style=for-the-badge&logoColor=D9E0EE&labelColor=1E202B" alt="last-commit">
	<img src="https://img.shields.io/github/repo-size/ORFLEM/AltOS?color=bbbbbb&label=Project%20size&logo=protondrive&style=for-the-badge&logoColor=D9E0EE&labelColor=1E202B" alt="repo-size">
	<img src="https://img.shields.io/github/stars/ORFLEM/AltOS?color=bbbbbb&label=Project%20stars&logo=andela&style=for-the-badge&logoColor=D9E0EE&labelColor=1E202B" alt="stars">
	<img src="./images/horizon.svg" width="350px">
	<h1>AltOS</h1>
	<p>Beyond the traditional operating system.</p>
</div>

***

<div align="left">
	<h3>-- About the project -- :</h3>
	<p>
	<i>AltOS</i> (Alternative OS Vision) - a declarative meta-distribution and, in the future, a system constructor.<br>
	<br>
	The initial idea is to combine the declarative approach of NixOS with the strata of Bedrock Linux, without tying the user to one package manager or package base.<br>
	Instead of reinstalling the system when distro-hopping, the goal is to change its configuration, including package ecosystems, kernel and PID1.<br>
	<br>
	The Linux part is currently in development, the first stratum is Void Linux (glibc, XBPS, runit).<br>
	The v0.5.1 prototype was tested on Void Linux in QEMU/KVM; earlier rootfs builds were tested on NixOS.<br>
	<br>
	<i>AltOS should not limit the user to a single distribution.</i>
	</p>
	<h3>-- Developers --:</h3>
	<ul>
	<li><a href="https://github.com/ORFLEM">_ORFLEM_</a> - founder, AltLang, Core, architecture and strata integration.</li>
	<li><a href="https://github.com/dark-siders">dark-siders</a> (Darkside) - ALT stratum development and research focused on ALT Linux.</li>
	<li><a href="https://github.com/binarylinuxx">binarylinuxx</a> - AltOS TUI installer development; author of Runix.</li>
	</ul>
	<h3>-- Further direction --:</h3>
	<p>
	<b>[c]</b> F0.1 - basic staging<br>
	<b>[c]</b> F0.2 - trust bundle verification (independent key provenance verification pending)<br>
	<b>[c]</b> F0.3 - executor integration prototype<br>
	<b>[i]</b> F0.4 - recovery / retry<br>
	<b>[n]</b> F0.5 - kernel selection<br>
	<b>[i]</b> F0.6 - integration tests<br>
	<b>[p]</b> F1-F3 - Live ISO and stratum build<br>
	<b>[p]</b> F4-F6 - FHS, bootloader and first boot<br>
	<b>[p]</b> F7 - installer<br>
	<b>[p]</b> F8-F9 - generations, rollback and second stratum<br>
	<br>
	c = completed; n = not completed; i = in progress; p = planned.<br>
	</p>
</div>

## -- IMPORTANT -- :
- AltOS is not bootable yet, there is no ISO or PC installation.
- A 136-package rootfs build and package database check were performed in a VM, not an AltOS boot test.
- Staging and executor are not a security sandbox; package scripts run as root. Use a separate VM for privileged tests, not your main system.
- Multiple active strata, atomic generations, rollback and PID1 switching are planned.

## [*AltOS* structure](./structure_eng.md)

## -- How *AltOS* works --:

### What is a stratum?

A stratum is a separate software ecosystem within AltOS, with its own userspace, rootfs, package database, libraries and ABI. It does not have to be independently bootable. In the intended Linux architecture, strata share one active kernel; the base layer handles boot and system integration.

For example, the Void stratum is built using XBPS, while the ALT stratum uses APT-RPM and the ALT package ecosystem. This does not mean RPM and XBPS should install into the same rootfs. Each stratum has its own dependencies and package database. ABI (application binary interface) determines compatibility between programs, libraries and the ELF loader.

A stratum is neither a VM with its own kernel, a security sandbox, nor a package repository. A repository supplies packages; a stratum is the assembled environment. A generation describes the state of the entire system, potentially including several strata.

### Backends

A package backend adapts a package manager to Core; it is not the stratum itself. A system backend is a proposed integration layer for an OS family (Linux, eventually BSD/Darwin). Incompatible system backends are not mixed in one active environment.

### AltLang and declarative configuration

The user describes the desired state, Core calculates a plan and the executor applies it. Actual example from `alt-pm/example-etc/configuration.alt`:

```alt
{
 imports = [./hardware-conf.alt, ./stratas.alt];
 system.packages = with xbps: [base-system, openssh, bash];
 general.hostname = lib.mk.force: 'altos';
}
```

`-eval` merges modules; `-plan` produces a plan. Neither installs nor activates the system. Full typing and variable evaluation remain incomplete.

### Multiple strata and generations

The intended system integrates selected package ecosystems into a common environment. An immutable store, generations, rollback, replaceable kernels and PID1, and two selectable boot states are planned. Switching a generation link does not automatically replace running processes or the kernel. Rolling-release inputs need pinning. Void rootfs (XBPS/runit) and ALT p11 rootfs (APT-RPM) builds have been verified. The ALT stratum does not impose PID 1: its package layer is built without the `systemd` main package, while init and services are selected by the plan and rendered by Core (`altval -apply-init`).

## -- Current state of *AltOS* --:

- v0.3: 136 packages installed on NixOS; dracut generated initramfs; ownership, SUID and OpenSSH triggers checked. Linux 6.18.65 was installed instead of the requested linux-zen.
- v0.4–v0.4.1: generic staging, trust bundle and retry after sync failure tested on NixOS; mocks reject unknown or modified keys.
- v0.5: separate executor tested in a Void VM (QEMU/KVM, runit, Btrfs, SSH). After a DNS failure, 136 packages were installed; ownership, sudo 4755, OpenSSH triggers, chroot and absence of visible leftover mounts checked. pkgdb detected a corrupted Unicode certificate filename.
- v0.5.1: C.UTF-8 executor environment fixed the filename; clean build with existing cache: 0 downloaded, 136 installed and configured, `{"protocol":"1","ok":true}`. `xbps-pkgdb -a` printed no errors; its exit status was not separately recorded. Full metadata recheck after the fix is not recorded.
- ALT p11 (2026-12-02): `executor → staging-run → apt-rpm-adapter` installed 686 packages into a clean root with no errors (historical seed with explicit `systemd`); the manifest matched the manual build by names (only `libpcsclite` differs, updated on the mirror). `chroot` and `/etc/os-release` verified. The package layer is now init-neutral: `systemd` is out of the seed, and the adapter never calls `systemctl` or creates `/sbin/init`. Core applies rootfs configuration (hostname, locale, time, empty `machine-id`, SSH keys) in the executor; PID 1 and services are rendered by `altval -apply-init` from `*.gen`. The new set is covered by unit and mock integration tests; a real repeat run is a separate verification.

Open issues: intermittent DNS failure, false-success XBPS sync, partial-install recovery, rootfs manifest, independent signing-key provenance, executor audit, input pinning and actual kernel selection. For ALT the manifest, description, archive, `sha256` and publishing to `/alt/stratas` are now a separate `finalize` operation; `finalize` was verified on a finished rootfs (686-line manifest, 94,907,283-byte archive, `zstd -t` and publication passed). The `init` field in the description is plan metadata; `generators/systemd.gen` remains a template, and a full systemd run as PID 1 was not verified. `inspect` (686 `rpm -qa` records) and `sync` (index update in a disposable root) were also verified through the executor on an ALT VM. No standalone boot has been verified.

## -- Building *AltOS* --:

Go, GNU Make, Bash and Python 3 (mock tests) are required. From the repository root:

```bash
make -j$(nproc)
make test
./alt-pm/validator/altval -eval alt-pm/example-etc/configuration.alt
./alt-pm/validator/altval -plan alt-pm/example-etc/configuration.alt
```

This builds altval, alt-executor, xbps-adapter and apt-rpm-adapter and runs unit/mock tests, not an OS installation.

### Building a real stratum

Use a disposable VM. An administrator must provision verified executor, staging-run, xbps-adapter and static XBPS install/query/pkgdb tools under `/opt/altos-executor`, with tools in `tools/` and independently verified trust bundle in `tools/xbps-trust/`. For ALT, `apt-rpm-adapter`, the flat `tools/apt-rpm` toolroot, `tools/aptbox-template` and `tools/apt-rpm-trust` live there as well; `scripts/build-alt-toolroot.sh` builds them inside ALT. Trusted paths must be root-owned and not writable by ordinary users. Use dedicated fresh root and cache directories, never an existing system.

From `alt-pm`:

```bash
sudo install -d -m 0755 /mnt/altos-stage5/{root,cache} /etc/altos-executor
./validator/altval -backend-request=xbps \
  -root /mnt/altos-stage5/root \
  -cache /mnt/altos-stage5/cache \
  -tools /opt/altos-executor/tools \
  example-etc/configuration.alt > request.json
```

The administrator reviews and creates policy.json with `request` (the approved JSON request), `runner` (`/opt/altos-executor/staging-run`) and `backend` (`/opt/altos-executor/xbps-adapter`). After review:

```bash
sudo install -m 0644 policy.json /etc/altos-executor/policy.json
sudo /opt/altos-executor/alt-executor < request.json
sudo /opt/altos-executor/tools/xbps-pkgdb.static -r /mnt/altos-stage5/root -a
```

Do not replace policy during execution or run altval as root. See [F0.3 notes](../alt-pm/F0.3.md), accounting for the v0.5.1 UTF-8 fix.

The ALT stratum is wired into the pipeline through the `apt-rpm` adapter; a 686-package installation has been verified in a VM. A manual ALT p11 rootfs build — with verified commands, measured results and limitations — is described in [alt-stratum-build_eng.md](./alt-stratum-build_eng.md).

### Cleaning

From the repository root, `make clean` removes built binaries, not the installed runtime, cache or strata.

## -- License --:
These project is distributed under the **BSD 3-Clause License**.

In simple terms this means:
- You can do anything with the code, but the author retains copyright on the project.
- You are required to indicate the original project and author in a fork, even if it is closed-source.
- You may not use the author's persona (nickname, other mentions) to promote your version of the project without permission.

This guarantees that the author's name and project will always be credited, and the author's name will not become a tool for promoting other forks.

Full license text see in the [LICENSE](./LICENSE) file.

