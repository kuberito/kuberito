# Changelog

All notable changes to this project are documented here. Versions follow
[Semantic Versioning](https://semver.org).

## v0.2.2 (2026-12-31)

- Security: built with Go 1.27.5 (was 1.27.4) and `golang.org/x/net` v0.64.0 (was v0.62.0).
  `govulncheck` found 4 vulnerabilities reachable from kuberito with v0.2.1: GO-2026-7052 (HTTP/2
  client), GO-2026-7051 (IDNA in `net/http` and `golang.org/x/net`), GO-2026-7049 (HTTP/2 through
  an HTTPS proxy) and GO-2026-7038 (`encoding/json`). Details in
  [docs/security-analysis.md](docs/security-analysis.md).
- Dependencies: `k8s.io/api`, `k8s.io/apimachinery` and `k8s.io/client-go` v0.37.3 (were
  v0.37.2); `go.etcd.io/etcd/client/v3` v3.7.5 (was v3.7.4); `charm.land/fang/v2` v2.1.0 (was
  v2.0.1), which adds `kuberito completion nushell`; `astral-sh/setup-uv` v10.4.1 in
  `install-smoke.yml`.

## v0.2.1 (2026-11-28)

- PyPI: `uvx kuberito`, `uv tool install kuberito`, `pipx install kuberito`. One wheel per
  platform (macOS 12+ and Linux glibc/musl, arm64/amd64) with the binary of the signed release
  archive in `kuberito-<version>.data/scripts/`, built by `scripts/build-wheels.py` (standard
  library, reproducible, same layout as kubestrata) after verifying the cosign signature and the
  checksums. Published by Trusted Publishing (environments `testpypi` for tags with a `-`, `pypi`
  for final tags, no stored token), with PEP 740 attestations. `install-smoke.yml` gains the `uv`
  method on the four runners.

## v0.2.0 (2026-11-28)

- Release parity with kubestrata: `release.yml` smoke-tests the linux/amd64 archive, signs
  `checksums.txt` with cosign keyless (identity
  `https://github.com/kuberito/kuberito/.github/workflows/release.yml@refs/tags/<tag>`), publishes
  tags with a `-` as GitHub pre-releases, pushes the Homebrew formula to
  [kuberito/homebrew-tap](https://github.com/kuberito/homebrew-tap) (`brew install
  kuberito/tap/kuberito`) and dispatches `install-smoke.yml`, which installs each release with
  brew, `go install` and the verified tarball on Linux and macOS, arm64 and amd64, and checks it
  without Docker (`scripts/smoke-check.sh`: version, `env`, the `down` guard). On a private
  repository the release fails at the signing step instead of publishing an unsigned release.
- Dependencies: `go.etcd.io/etcd/client/v3` v3.7.4 (was v3.7.3); `sigstore/cosign-installer`
  v4.1.4 in the workflows.
- Security: built with Go 1.27.4 (was 1.27.1) and `golang.org/x/net` v0.62.0 (was v0.61.0).
  `govulncheck` found 10 standard-library vulnerabilities reachable from kuberito with Go 1.27.1
  (GO-2026-6859, GO-2026-6809, GO-2026-6617, GO-2026-6613, GO-2026-6611, GO-2026-6610,
  GO-2026-6608, GO-2026-6607, GO-2026-6605, GO-2026-6603); `govulncheck -show verbose` now reports
  none. Upgrade from v0.1.0.
- `security.yml`: `govulncheck` on every change and weekly, failing when the code reaches a known
  vulnerability, and a `zizmor` audit of the workflows. Dependabot for Go modules (Kubernetes and
  `golang.org/x` grouped) and GitHub Actions. [docs/security-analysis.md](docs/security-analysis.md)
  (EN/PT-BR) lists the checks, the findings and how to repeat them on a release; SECURITY.md lists
  the supported versions.
- Docs for a public repository: README (EN/PT-BR) Install section (Homebrew
  `kuberito/tap/kuberito`, `go install`, the verified archive), requirements (a Docker engine, the
  memory of the two nodes), tested platforms, a Security section and badge, and the link to
  kubestrata. CI runs the unit tests and the build on `macos-15` too (no Docker there: the lab job
  stays on Linux).
- History audited before going public: gitleaks v8.30.1 over every commit found no secret
  (results in [docs/security-analysis.md](docs/security-analysis.md)).
- `kuberito --version` prints the version without the leading `v` when installed with
  `go install` too (`0.2.0`, not `v0.2.0`), the same string as the release archives and Homebrew.
- `kuberito age <kind>/<name> [-n namespace] --side source|target --created <time> [--changed <time>]
  [--no-children] [--format text|json]` backdates one existing object in a lab cluster. Times are
  `<N>d` or `<N>h` ago (up to 36500 days), `YYYY-MM-DD` or RFC3339 (from 1970-01-01, and within
  36500 days of now). The kind is resolved through discovery. Unless
  `--no-children`, the ReplicaSets, ReplicationControllers, Jobs and Pods in its owner chain get the
  rollout time (pods two minutes later), and a StatefulSet's claims and their volumes are dated
  too. It prints a before/after table, reads every date back through the API and exits non-zero
  when a planned date is not visible. `--format json` prints the same report with its own
  `schema_version` (1); each object has `role` `root` (the requested object) or `child`. It works
  only on the lab clusters: loopback API server, recorded etcd certificates, and the same
  `kube-system` UID in etcd and in the API.
- Tutorial [docs/tutorial-backdate.md](docs/tutorial-backdate.md)
  ([pt-BR](docs/tutorial-backdate.pt-BR.md)): create a deployment, backdate it, then watch a real
  change move the "changed" time and create a ReplicaSet dated today.
- An object with a single non-status `managedFields` entry now takes the change time on that
  entry when there is one. Scenario objects always have a second entry, so `up` is unchanged.
- `make lab-test` also runs `TestAgeDeployment` (namespace `kuberito-age-test`, deleted at the
  end).
- README: badges, a shorter quick start and a commands table.

## v0.1.0 (2026-11-17)

First release.

- `kuberito up [--profile mini|full] [--scenario file]` creates two kind clusters
  (`kuberito-source`, OpenShift-like; `kuberito-target`, EKS-like), seeds the embedded migration
  scenario and backdates creation and change times in etcd. Idempotent: re-running reuses the
  clusters, re-applies the scenario and recomputes the ages.
- Simulated OpenShift (Route, DeploymentConfig → ReplicationController → Pod, ImageStream, project
  annotations) and Gateway API (GatewayClass, Gateway, HTTPRoute) with minimal CRDs.
- Delivery tools simulated through field managers and labels: Helm (with release Secrets), Argo CD,
  Flux, `kubectl` (with `last-applied-configuration`) and an operator that owns its objects.
- Ground truth per cluster in `~/.kuberito/truth/<side>.json`.
- `status`, `env`, `shell`, `stop`, `start` and `down --yes`. The lab never writes to
  `~/.kube/config`.
- `make lab-test` / `make lab-test-restart`: checks a running lab against its truth, including a
  stop and start of both nodes.
- Tested on macOS arm64 with OrbStack and on Linux amd64 (GitHub Actions). Colima and Docker
  Desktop are not tested yet.
