# Changelog

All notable changes to this project are documented here. Versions follow
[Semantic Versioning](https://semver.org).

## Unreleased

- Release parity with kubestrata: `release.yml` smoke-tests the linux/amd64 archive, signs
  `checksums.txt` with cosign keyless (identity
  `https://github.com/kuberito/kuberito/.github/workflows/release.yml@refs/tags/<tag>`), publishes
  tags with a `-` as GitHub pre-releases, pushes the Homebrew formula to
  [kuberito/homebrew-tap](https://github.com/kuberito/homebrew-tap) (`brew install
  kuberito/tap/kuberito`) and dispatches `install-smoke.yml`, which installs each release with
  brew, `go install` and the verified tarball on Linux and macOS, arm64 and amd64, and checks it
  without Docker (`scripts/smoke-check.sh`: version, `env`, the `down` guard).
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
