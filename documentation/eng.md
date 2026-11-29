<div align="center">
	<img src="https://img.shields.io/github/last-commit/ORFLEM/AltOS?color=bbbbbb&label=Last%20commit&logo=git&style=for-the-badge&logoColor=D9E0EE&labelColor=1E202B" alt="last-commit">
	<img src="https://img.shields.io/github/repo-size/ORFLEM/AltOS?color=bbbbbb&label=Project%20size&logo=protondrive&style=for-the-badge&logoColor=D9E0EE&labelColor=1E202B" alt="repo-size">
	<img src="https://img.shields.io/github/stars/ORFLEM/AltOS?color=bbbbbb&label=Project%20stars&logo=andela&style=for-the-badge&logoColor=D9E0EE&labelColor=1E202B" alt="stars">
	<img src="./images/horizon.svg" width="350px">
	<h1>> AltOS _</h1>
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

## [*AltOS* structure (rus)](../altos.md)

## -- How *AltOS* works --:
- `.alt` - declarative language, module system and configuration.
- `altval` - parser, IR, Module Engine and BuildPlan.
- Backend Protocol - JSON interface between Core and package backends.
- Executor / Staging - execution of an approved request and rootfs preparation.
- XBPS adapter - first working package backend.

Planned system structure:
- `/alt/store` - immutable store.
- `/alt/stratas` - stratum root filesystems.
- `/alt/profiles` - generations and active state.
- `/etc/altos` - configuration.

## -- Building *AltOS* --:
The prototype requires Go, GNU Make, Bash and Python 3 (mock tests).
From the repository root:
```bash
make -j$(nproc)
make test
```
Configuration evaluation:
```bash
./alt-pm/validator/altval -eval alt-pm/example-etc/configuration.alt
./alt-pm/validator/altval -plan alt-pm/example-etc/configuration.alt
```
This builds the tools, not the OS. Details: [altos.md (rus)](../altos.md).

## -- License --:
The project is distributed under the **BSD 3-Clause License**.

See [LICENSE](../LICENSE) for the full licence text.
