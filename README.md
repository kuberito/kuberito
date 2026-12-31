# kuberito

[![CI](https://github.com/kuberito/kuberito/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/kuberito/kuberito/actions/workflows/ci.yml?query=branch%3Amain)
[![security](https://github.com/kuberito/kuberito/actions/workflows/security.yml/badge.svg?branch=main)](docs/security-analysis.md)
[![License: MIT](https://img.shields.io/badge/license-MIT-yellow)](LICENSE)
[![Go 1.27](https://img.shields.io/badge/go-1.27-00ADD8)](go.mod)

[Português](README.pt-BR.md)

> **Status: pre-release.** Built as the test lab of [kubestrata](https://github.com/kubestrata/kubestrata)
> and as a teaching environment. Interfaces may change.

A minimal two-cluster Kubernetes lab for your laptop with a realistic **migration scenario**:

| Context | Simulates | Contents |
|---|---|---|
| `kuberito-source` | a legacy **OpenShift** cluster | DeploymentConfig → ReplicationController → Pod, Routes, ImageStreams, Helm releases, Argo CD, Flux, `kubectl`-applied and operator-managed apps, StatefulSets with volumes, an orphan pod, ingress-nginx Ingresses |
| `kuberito-target` | an **EKS** destination | the apps of migration waves 1 to 3 managed by Argo CD, Gateway API (Gateway + HTTPRoutes), IRSA service accounts, two apps that exist only in the target |

Objects get **creation dates in the past** (up to 3 years), written directly in etcd, so
inventories and dashboards look like real, aged clusters. Each wave appears as a band of ages in
the target.

## Install

Homebrew (macOS and Linux), from the [`kuberito/homebrew-tap`](https://github.com/kuberito/homebrew-tap) tap:

```sh
brew install kuberito/tap/kuberito
```

Homebrew 7.0.11 and later refuse formulae from non-official taps until you trust them. If
`brew install` stops with "Refusing to load formula ... from untrusted tap", run
`brew trust --formula kuberito/tap/kuberito` and install again.

PyPI (macOS 12+ and Linux, arm64/amd64; from v0.2.1 on), with
[uv](https://docs.astral.sh/uv/) or pipx. The wheel carries the same signed Go binary as the
release archive; there is no Python code:

```sh
uvx kuberito --version          # run once, without installing
uv tool install kuberito        # or: pipx install kuberito
```

Go toolchain (Go 1.27 or newer). The binary lands in `$(go env GOPATH)/bin`, which must be on your
`PATH`:

```sh
go install github.com/kuberito/kuberito/cmd/kuberito@latest
export PATH="$(go env GOPATH)/bin:$PATH"
```

Release archive (darwin/linux, arm64/amd64), verifying the checksum and the keyless signature
(releases after v0.1.0; v0.1.0 has checksums only):

```sh
v=0.2.2; os=darwin; arch=arm64
base="https://github.com/kuberito/kuberito/releases/download/v${v}"
curl -fsSLO "${base}/kuberito_${v}_${os}_${arch}.tar.gz"
curl -fsSLO "${base}/checksums.txt"
curl -fsSLO "${base}/checksums.txt.sigstore.json"
cosign verify-blob --bundle checksums.txt.sigstore.json \
  --certificate-identity "https://github.com/kuberito/kuberito/.github/workflows/release.yml@refs/tags/v${v}" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com checksums.txt
grep " kuberito_${v}_${os}_${arch}.tar.gz\$" checksums.txt | shasum -a 256 -c -
tar -xzf "kuberito_${v}_${os}_${arch}.tar.gz" kuberito
```

On Linux, `sha256sum -c -` does the same as `shasum -a 256 -c -`. To build from a clone instead,
`make build` writes `bin/kuberito`.

The PyPI wheels have [PEP 740](https://peps.python.org/pep-0740/) attestations from Trusted
Publishing: PyPI shows them under **Provenance** on each file's page, and
[`pypi-attestations`](https://github.com/pypi/pypi-attestations) checks one against this
repository:

```sh
uvx pypi-attestations verify pypi --repository https://github.com/kuberito/kuberito \
  "pypi:kuberito-${v}-py3-none-macosx_12_0_arm64.whl"
```

### Tested platforms

| Platform | Lab (`kuberito up`, lab tests) | Install smoke ([`install-smoke.yml`](.github/workflows/install-smoke.yml)) |
|---|---|---|
| darwin/arm64 | by hand, OrbStack on an M4 | `macos-15`: brew · go install · tarball · uv |
| darwin/amd64 | not tested | `macos-15-intel`: brew · go install · tarball · uv |
| linux/amd64 | CI, `ubuntu-24.04` with Docker ([`ci.yml`](.github/workflows/ci.yml)) | `ubuntu-24.04`: brew · go install · tarball · uv |
| linux/arm64 | not tested | `ubuntu-24.04-arm`: brew · go install · tarball · uv |

GitHub's macOS runners have no Docker engine, so on macOS CI runs the unit tests and the build
only, and the install smoke checks what works without Docker: `kuberito --version`, `kuberito env`
(the lab home is created owner-only and `~/.kube` is never touched) and the `down` guard
([`scripts/smoke-check.sh`](scripts/smoke-check.sh)). It runs after every release, every Tuesday
and on demand (`gh workflow run install-smoke.yml -f version=vX.Y.Z`). Colima and Docker Desktop
are not tested yet ([issue #1](https://github.com/kuberito/kuberito/issues/1)).

## Quick start

```sh
kuberito up                                   # two clusters, scenario seeded and aged (~90 s, node image cached)
eval "$(kuberito env)"                        # KUBECONFIG=~/.kuberito/kubeconfig in this shell
kubectl --context kuberito-source -n legacy-portal get dc,rc,pods,route   # AGE in years, not seconds
```

Next: [backdate your own deployment](docs/tutorial-backdate.md), step by step (`kuberito age`
needs v0.2.0 or later).

To see the lab through an inventory tool, [kubestrata](https://github.com/kubestrata/kubestrata)
collects both clusters and puts them side by side:
`kubestrata collect -c kuberito-source -c kuberito-target && kubestrata compare -c kuberito-source -c kuberito-target --open`.

## Commands

| Command | What it does |
|---|---|
| `kuberito up [--profile mini\|full] [--scenario file]` | Creates both clusters if needed, seeds the scenario and backdates it. Idempotent |
| `kuberito status` | Clusters, pods and node memory per context |
| `kuberito age <kind>/<name> --side source\|target --created <time> [--changed <time>]` | Backdates one object and what its controllers made, then reads the dates back ([tutorial](docs/tutorial-backdate.md)) |
| `kuberito env` | Prints the `KUBECONFIG` export: `eval "$(kuberito env)"` |
| `kuberito shell` | Opens a subshell that sees only the lab kubeconfig; `exit` returns |
| `kuberito stop` / `kuberito start` | Stops the nodes keeping their state / starts them again |
| `kuberito down --yes` | Deletes both clusters and the lab files |

kuberito never writes to `~/.kube/config`.

## Requirements

- A Docker engine: [OrbStack](https://orbstack.dev), [Colima](https://github.com/abiosoft/colima)
  or Docker Desktop on macOS, Docker Engine on Linux. OrbStack is free for personal use only;
  commercial use needs a paid license. Colima is MIT-licensed. kuberito does not install one.
- Memory for two kind nodes: measured on an M4, about 1.7 GiB for both nodes with the `mini`
  profile and 2.2 GiB with `full` (table below), on top of what the Docker engine uses itself.
  The first `up` downloads the kind node image (`kindest/node:v1.37.0`, pinned by digest).
- macOS on Apple silicon or Linux amd64 for the lab (see Tested platforms).
- Go 1.27 only to build from source. kind and kubectl are optional: kuberito embeds kind as a
  library.

## Profiles (measured on an M4, kind node image cached)

| Profile | Objects (source / target) | Pods (source / target) | Node memory (source / target) | `up` from scratch |
|---|---|---|---|---|
| `mini` (default) | 139 / 71 | 31 / 20 | 0.98 GiB / 0.75 GiB | about 90 s |
| `full` | 324 / 155 | 79 / 44 | 1.28 GiB / 0.96 GiB | 91 s |

## How aging works

The API server sets `metadata.creationTimestamp` when an object is created and ignores the value
a client sends, so there is no API to backdate an object. kuberito publishes each cluster's etcd
on a loopback port, connects with the API server's etcd client certificate, and rewrites
`creationTimestamp` and the `managedFields` times of every lab object: protobuf for built-in
types, JSON for custom resources. The API server watches etcd, so the new dates appear at once.
After aging, `up` reads every object back through the API and reports any date that differs from
the plan.

Each run of `up` writes the expected inventory to `~/.kuberito/truth/<side>.json` (ID, creation
and change time, manager, wave), the ground truth for end-to-end tests of inventory tools.

`kuberito age` runs the same code on one object you created yourself, plus the ReplicaSets,
ReplicationControllers, Jobs, Pods, claims and volumes that its controllers made. Before writing,
it checks that the etcd it reaches and the API belong to the same lab cluster.

## Scenario

The default scenario is embedded (`internal/scenario/scenarios/migration.yaml`): five teams, six
namespaces, Helm, Argo CD, Flux, `kubectl` and an operator. Use `--scenario file.yaml` for your
own. For OpenShift users, [docs/openshift-to-kubernetes.md](docs/openshift-to-kubernetes.md) maps
each OpenShift object of the lab to its Kubernetes counterpart.

## Testing

```sh
make check              # unit tests, no cluster
make up && make lab-test          # a running lab against its truth files, plus `age` on a throwaway namespace
make lab-test-restart             # same, plus a stop and start of both nodes
```

The `age` lab test creates the namespace `kuberito-age-test`, ages a deployment in it and deletes
it at the end.

## Limitations

- OpenShift and Gateway API types are **simulated** with minimal CRDs and no controllers: there
  is no OpenShift router, deployer or image registry. kuberito creates the ReplicationController
  that the OpenShift deployer would create.
- Ingress objects have no ingress controller, and Gateways have no gateway controller.
- One node per cluster. Only kind clusters, never your real clusters.
- Tested on macOS arm64 with OrbStack and on Linux amd64 in CI. Colima and Docker Desktop are not
  tested yet ([issue #1](https://github.com/kuberito/kuberito/issues/1)).

## Security

- A local lab: etcd and the API servers listen on `127.0.0.1` only, the lab's kubeconfig and etcd
  certificates live under `~/.kuberito` with owner-only modes, `~/.kube/config` is never read or
  written, and the scenario's secrets are fake values ([SECURITY.md](SECURITY.md)).
- Every change and every week: `govulncheck` and `zizmor`; Dependabot for modules and actions.
- Latest analysis, 2026-12-31: no known vulnerability reachable from the code with Go 1.27.5 and
  `golang.org/x/net` v0.64.0 (v0.2.2). v0.2.1 and earlier carry standard-library and
  `golang.org/x/net` vulnerabilities fixed there: upgrade. Before going public (2026-11-27)
  gitleaks found no secret in the git history.

Checks, findings and how to repeat them on a release:
[docs/security-analysis.md](docs/security-analysis.md).

See also [CONTRIBUTING.md](CONTRIBUTING.md), [SECURITY.md](SECURITY.md) and
[CHANGELOG.md](CHANGELOG.md).

## License

[MIT](LICENSE)
