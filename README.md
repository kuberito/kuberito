# kuberito

[![CI](https://github.com/kuberito/kuberito/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/kuberito/kuberito/actions/workflows/ci.yml?query=branch%3Amain)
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

## Quick start

```sh
git clone https://github.com/kuberito/kuberito && cd kuberito
make build && export PATH="$PWD/bin:$PATH"   # or unpack the v0.1.0 archive from the releases page
kuberito up                                   # two clusters, scenario seeded and aged (~90 s, node image cached)
eval "$(kuberito env)"                        # KUBECONFIG=~/.kuberito/kubeconfig in this shell
kubectl --context kuberito-source -n legacy-portal get dc,rc,pods,route   # AGE in years, not seconds
```

Next: [backdate your own deployment](docs/tutorial-backdate.md), step by step (needs a build
from `main`: `kuberito age` is not in v0.1.0).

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

- macOS on Apple silicon (other platforms are not tested yet)
- A Docker engine: [OrbStack](https://orbstack.dev), [Colima](https://github.com/abiosoft/colima)
  or Docker Desktop. OrbStack is free for personal use only; commercial use needs a paid
  license. Colima is MIT-licensed.
- Go 1.27 to build. kind and kubectl are optional: kuberito embeds kind as a library.

## Install

Download the archive for your platform from the
[releases page](https://github.com/kuberito/kuberito/releases) and check it with
`sha256sum -c --ignore-missing checksums.txt`, or build from source with `make build`.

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

See also [CONTRIBUTING.md](CONTRIBUTING.md), [SECURITY.md](SECURITY.md) and
[CHANGELOG.md](CHANGELOG.md).

## License

[MIT](LICENSE)
