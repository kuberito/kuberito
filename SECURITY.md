# Security

## Scope

kuberito is a local lab. It creates kind clusters on your Docker engine and is not meant for shared
or production environments.

| Area | What kuberito does |
|---|---|
| etcd | published only on `127.0.0.1`, on a free port per cluster; the client certificate is copied to `~/.kuberito/etcd/<side>/` with mode `0600` |
| kubeconfig | written to `~/.kuberito/kubeconfig` (`0600`); `~/.kube/config` is never read or written |
| Secrets in the scenario | fake values only (`kuberito-demo-not-a-secret`, AWS account `000000000000`) |
| Other clusters | kuberito talks only to the clusters it created (`kuberito-source`, `kuberito-target`) |

## Supported versions

Fixes go to the latest release only. v0.2.1 and earlier were built with Go 1.27.4 or older and
carry vulnerabilities that v0.2.2 fixes (Go 1.27.5, `golang.org/x/net` v0.64.0; see
[docs/security-analysis.md](docs/security-analysis.md)); v0.1.0 is also not signed: upgrade.

## Automated checks

`govulncheck` and `zizmor` run on every change and weekly; CodeQL, Dependabot and secret scanning
run from the repository settings. The list of checks, the findings so far and how to repeat them on
a release are in [docs/security-analysis.md](docs/security-analysis.md).

## Reporting a vulnerability

Use GitHub's private vulnerability reporting on this repository (**Security** → **Report a
vulnerability**). Do not open a public issue for a security problem. You will get an answer within
7 days.
