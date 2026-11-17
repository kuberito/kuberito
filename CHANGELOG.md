# Changelog

All notable changes to this project are documented here. Versions follow
[Semantic Versioning](https://semver.org).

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
