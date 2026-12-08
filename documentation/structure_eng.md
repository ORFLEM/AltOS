# -- *AltOS* structure --:
v0.5.1 snapshot, 30 November 2026. Proposed mechanisms are not shipped features.

## -- Repository structure --:

Integration snapshot (not an exhaustive current checkout):

```text
altos/
├── Makefile          # Build and tests
├── documentation/   # RU / EN documentation
└── alt-pm/
    ├── validator/    # AltLang, Module Engine, BuildPlan
    ├── executor/     # Privileged execution
    ├── backends/
    │   └── xbps/
    ├── staging/      # Build environment
    ├── example-etc/  # Example declarations and generators
    ├── tests/        # Integration tests
    └── scripts/      # Auxiliary tools
```

## -- Tools used --:

- Go (standard library only) — altval, Module Engine, resolver, Backend Engine, privileged executor and the XBPS and APT-RPM adapters.
- Bash — staging-run and earlier Void bootstrap/packaging script.
- GNU Make — build and tests; Python 3 — mock tests.
- util-linux, coreutils, findutils, awk — staging utilities.
- Static XBPS install/query/pkgdb — package installation, queries and verification.
- Zig — proposed alt-engine, not integrated into the working pipeline.
- TUI — installer format selected; implementation technology not yet selected. JES is a separate project migrating from Quickshell/QML to VW (C++/Vulkan), not a dependency of the first ISO.

## -- Filesystem structure --:

AltOS combines NixOS-style declarations with Bedrock-style strata without requiring Nix. Nix itself supports caches and alternative package sources; the distinction is integration of existing package ecosystems.

- `/etc/altos` — system configuration.
- `/alt/stratas` — separate stratum root filesystems.
- `/alt/store` — proposed immutable artefact store.
- `/alt/profiles` — proposed generations and active state links.

The base layer handles boot, kernel, initramfs and integration. Replaceable kernels and PID1, two boot-selectable states and separate BSD/Darwin system backends are long-term plans. Incompatible system backends are not mixed in one active environment.

## -- Core architecture --:

```text
.alt → Module Engine → IR → Resolve / BuildPlan
     → Backend Request (JSON, unprivileged)
     → Privileged Executor (root, policy.json)
     → Staging Manager → backend (XBPS / APT-RPM) → rootfs
     → Core: configure + PID 1 and services from *.gen (altval -apply-init)
```

The package backend installs userspace and does not select PID 1. Core applies
rootfs configuration (hostname, locale, time, `machine-id`, SSH keys) in the
executor, and a separate `altval -apply-init` command renders init and services
from `boot.pid1.generator`. One package rootfs can therefore be paired with
different inits without changing the package base.

### AltLang / altval

Lexer, recursive parser, IR, import resolution, Module Engine, resolver and BuildPlan. Syntax includes four string forms (single/double quoted, single/multiline), `#` comments, comma-separated lists, blocks and `let`. Parsing syntax does not imply evaluation semantics.

Module Engine supports recursive imports, deduplication, cycle protection, relative paths, priorities and conflicts, `lib.mk.default`, `lib.mk.force`, `lib.mk.merge`, `lib.find.file`. `-eval` and `-plan` were tested. Full typing, option schemas, variables and interpolation are incomplete. `${bash: ...}` is not executed during eval; a separate trusted lock/update workflow is planned. Historical counts of 46 parser and 7 Module Engine tests are not a verified current total.

### Backend Engine / executor / staging

Backend Protocol v1 uses JSON; diagnostic logs go to stderr. The request is a projection of BuildPlan without executable paths. Executor v0.5 reads one request from stdin and matches administrator-installed `/etc/altos-executor/policy.json`. Runner, backend and tools live under root-controlled `/opt/altos-executor`. Direct privileged backend execution via altval is blocked; unprivileged mode remains for mocks.

Staging creates a separate mount namespace, minimal /dev, /proc and /sys, temporary directories, normalises PATH and detects CA bundles. Since v0.4 XBPS-specific bootstrap metadata checks live in the adapter. Trust bundle contains key plist and SHA256SUMS; v0.4.1 permits retry with a known key and index and rejects unknown or modified keys. v0.5.1 sets LANG and LC_ALL to C.UTF-8 to fix Unicode filename corruption.

This is not a security sandbox or audited security boundary. Trusted package scripts run as root; full process/network isolation is absent. Do not delegate via passwordless sudo. Independent key provenance remains unresolved. XBPS and RPM scripts run during rootfs assembly before publication; general scriptlet and activation policy for other backends is undecided.

## -- Stratum structure --:

A stratum contains rootfs, userspace, libraries, package database, ABI and package acquisition rules. Implemented integrations: Void x86_64/glibc with XBPS and runit, and ALT p11 x86_64/glibc with APT-RPM. The ALT stratum does not impose PID 1: its userspace is built without the `systemd` main package, and init plus services are selected by the plan and rendered by Core (`altval -apply-init`). Other RPM/APT backends (including dnf5/libsolv) and Flatpak remain development directions. Do not mix incompatible channels or ABIs.

Actual `alt-pm/example-etc/stratas.alt`:

```alt
{
 stratas.void { manager = xbps; mirrors = ['https://repo-fi.voidlinux.org/current']; abi { os = linux; libc = gnu; }; };
 managers.xbps = void;
}
```

The manager mapping selects the stratum; x86_64 is declared in target. This does not establish support for multiple instances of one manager. Intended lifecycle: declaration → plan → backend request → staging → verification → publication → generation integration. PID 1 is selected by the plan independently of packages and rendered by Core (`altval -apply-init`) over the finished rootfs. Publication and activation are not implemented.

ALT (dark-siders): the x86_64 bootstrap research is done. The p11 channel was chosen; trusted keys and mirrors, the RPM database, APT-RPM, scriptlets, ownership, capabilities, symlinks and integrity checks were verified. The first result is a verified separate rootfs; cross-stratum integration remains separate work. PID 1 is not part of the package stratum: the plan selects it and Core renders `*.gen`. dnf5/libsolv were not verified for p11, and unverified inits are not claimed as supported. Do not mix channels or ABIs without verification.

## -- Data formats --:

| Format | Purpose | Status |
|---|---|---|
| `.alt` | Configuration, imports, backend manifests | Partial |
| JSON | AST/IR, BuildPlan, Backend Protocol v1 | Prototype |
| TOML | Build and generation manifests | Proposed |
| `alt.lock` | Pin inputs and channels | Proposed |

## -- Store, FHS and generations --:

Proposed path format: `name-version-iter@hash`; SHA-256 truncated to 160 bits, encoded as 32 base32 characters. Input canonicalisation, binary package identity, content verification and substitution are not implemented. Input hashes do not guarantee bitwise reproducibility. Rolling repositories require pinned indexes and packages.

The intended active generation is projected into FHS through links and/or mounts, accounting for ELF loaders, ABI, absolute paths, conflicts and mutable directories. Command resolution across strata, shared /home and /etc, services and updates remain open. Symlinks alone do not solve ABI issues. `generation.toml`, atomic switching, Btrfs snapshots, rollback and GC are future work. Atomic link replacement is not instantaneous replacement of processes or PID1.

## -- Detailed development roadmap --:

A: parser/IR prototype; B: Module Engine/eval/plan working with incomplete typing and semantics; C1: Void bootstrap/packaging and integrity checked, script automated; C2: real XBPS install verified; C2b: real APT-RPM install in a VM verified (686 packages with the earlier `systemd` seed; the init-neutral seed is covered by unit and mock tests); C3: staging verified on NixOS and Void.

- F0.1–F0.3: functionally verified; independent key provenance and security review remain open.
- F0.4: prepared/running/failed/complete states, interrupted build detection, clean-root retry with retained cache, sync and package database verification, readiness manifest. Never publish partial builds.
- F0.5: materialise kernelVariant and initrdModules or reject unsupported selections explicitly. Stock Void kernel is acceptable for first ISO if explicitly selected.
- F0.6: regression and negative tests for policy, paths, keys, Unicode, failures, ownership, SUID, triggers, initramfs and cleanup; package verified runtime.
- F1: proposed Void live via void-mklive, x86_64 UEFI, console, networking, firmware, Btrfs, partitioning tools, GRUB EFI, Core and example configs. Void is installation environment, not mandatory architectural base. Verify current void-mklive interface first.
- F2: boot QEMU/OVMF then ASUS TUF FX505 without writing internal disks; check network, storage, USB, mount namespace and Core.
- F3: build fresh stratum from live ISO on dedicated test media/partition; verify package database, ownership, triggers, initramfs and mount cleanup. Do not reuse live rootfs as installed system.
- F4: define minimal FHS and bootable root, persistent /etc, /var, /home, UUID fstab, root subvolume and saved declaration. Direct Void rootfs boot may be an interim milestone, not full Bedrock-style projection. Avoid cyclic links and hidden ELF loader.
- F5: GRUB EFI on dedicated ESP, correct root= and rootflags, kernel and initramfs. MVP stock Void kernel and runit; Secure Boot and replaceable kernel/PID1 separate. Initramfs must account for target disk rather than live host-only environment.
- F6: boot without ISO; verify PID1, root mount, network, login, configuration persistence and Core. Only then is installation verified.
- F7: agree stable CLI contract with binarylinuxx: parameters, config, progress, errors and disk-operation confirmation. TUI does not manage packages directly. Cancellation and recovery interfaces are proposals, not implemented APIs.
- F8–F9: generations and rollback, second stratum and cross-stratum command resolution; test recovery and ABI independence.
- Later: store, lock, GC, replaceable system components and ecosystem.

The current Void VM was installed from ordinary Void ISO in BIOS mode, not AltOS ISO or UEFI. First ISO milestone: boot on laptop and build verified stratum from declaration. First installed AltOS milestone: boot independently from target disk. These are distinct milestones.
