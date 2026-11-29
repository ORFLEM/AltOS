# Staging Environment Manager v0.3 (Linux prototype)
Copy only `validator/backend_engine.go`, `validator/main.go`, `backends/xbps/adapter.go`, and the new `staging/` directory from this snapshot, merging local changes. The other files are v0.2 references. Build as your normal user. The runner is explicitly opt-in; the old raw backend mode remains for diagnostics. Never use raw mode for production installation.

Use a fresh root under a root-controlled parent, separate from cache/tools. All executables, manifests, configuration, repository and cache must be trusted before running as root. Do not reuse the old rootless root or cache. Example from validator directory:

```bash
GO111MODULE=off go build -o altval .
(cd ../backends/xbps && GO111MODULE=off go build -o xbps-adapter adapter.go)
sudo install -d -m 0755 /var/lib/altos-test-v03 /var/lib/altos-test-v03/{root,cache}
sudo ./altval -backend-request=xbps \
  -backend-manifest ../backends/xbps/xbps.backend.alt \
  -staging-runner ../staging/staging-run \
  -root /var/lib/altos-test-v03/root \
  -cache /var/lib/altos-test-v03/cache \
  -tools /tmp/altos-test/tools/usr/bin \
  ../example-etc/configuration.alt
```

For this developer-only test the tools path above assumes the already checked archive; for production put verified tools and all executable inputs in root-controlled paths. XBPS `-y` can accept repository keys automatically; verify/pin the repository signing key independently before running a privileged build. No key pinning is implemented here. The runner needs Bash, util-linux (unshare, mount, findmnt), coreutils, findutils and awk on the host. On NixOS use a trusted root PATH containing these utilities. CA bundle discovery uses common host paths, preserving explicit SSL_CA_CERT_FILE/PATH overrides. Target PATH includes standard directories; host PATH remains as fallback for native tools. This is a mount namespace, not a security sandbox: trusted package scripts can still access host resources, and /proc and /sys expose host information. No PID/network isolation, process supervision, timeout, or reproducible repository snapshot yet. Mount cleanup relies on namespace lifetime; surviving children can retain mounts. Fresh root required; retry with a new directory after failure. No activation or boot test. Real namespace execution is blocked in the development container (EPERM); mock tests do not prove XBPS triggers work.
