# Security analysis

[Português](security-analysis.pt-BR.md)

This page lists the security checks that run on kuberito, how to repeat them on a release you
downloaded, and every finding so far with what was done about it. What kuberito touches and how to
report a vulnerability are in [SECURITY.md](../SECURITY.md).

Results below are dated. The checks keep running in CI, and the repository's **Security** tab
shows the alerts open right now.

## Checks

| Check | Finds | Runs | Blocks |
|---|---|---|---|
| [`govulncheck`](https://go.dev/doc/security/vuln/) v1.10.0 ([`security.yml`](../.github/workflows/security.yml)) | known vulnerabilities from the Go vulnerability database, in the standard library and in modules, that kuberito's code reaches (call graph) | every pull request, every push to `main`, weekly | yes, on any reachable vulnerability |
| [`zizmor`](https://docs.zizmor.sh/) 1.33.1 ([`security.yml`](../.github/workflows/security.yml)) | GitHub Actions weaknesses: permissions, dangerous triggers, template injection, environment files, unpinned actions | every pull request, every push to `main`, weekly | yes, on any finding |
| CodeQL (repository settings, default setup) | static analysis of the Go code and the workflows | every pull request, every push to `main`, weekly, once enabled | alerts on the pull request and in **Security** |
| Dependabot alerts and security updates | advisories for the modules in `go.mod` and for the actions | continuously, once enabled | opens a pull request with the fix |
| Dependabot version updates ([`dependabot.yml`](../.github/dependabot.yml)) | newer modules (Kubernetes and `golang.org/x` grouped) and actions | weekly | opens a pull request |
| Secret scanning and push protection | credentials committed to the repository | on every push, once enabled | a push with a detected secret is rejected |
| `go vet`, `staticcheck` ([`ci.yml`](../.github/workflows/ci.yml)) | bug patterns | every pull request, every push to `main` | yes |
| [`install-smoke.yml`](../.github/workflows/install-smoke.yml) | the installed binary reports its version and keeps its files under the lab home, never in `~/.kube` | after every release, weekly | yes |
| [gitleaks](https://github.com/gitleaks/gitleaks) v8.30.1, by hand | secrets in the whole git history | before the repository went public | — |

CodeQL, Dependabot alerts and secret scanning are repository settings: they are switched on when
the repository becomes public.

The standard-library findings depend on the Go version that builds the binary, which is the `go`
line of [`go.mod`](../go.mod) (the release workflow reads it). A new Go advisory fails the weekly
`govulncheck` run even without a change here; the fix is a toolchain bump and a release.

## Supply chain

- Every action is pinned to a commit SHA. Workflows default to `contents: read`; only the release
  job (`contents: write`, `id-token: write`) and the job that starts the install smoke
  (`actions: write`) get more.
- Release archives are built with `CGO_ENABLED=0`, `-trimpath` and fixed archive metadata.
  `checksums.txt` is signed with cosign keyless (Sigstore, GitHub OIDC); the README shows how to
  verify an archive. While the repository was private the signature was skipped, because the
  Sigstore transparency log is public: v0.1.0 has no signature. The release workflow now fails on
  a private repository instead of publishing an unsigned release.
- The PyPI wheels (from v0.2.1 on) carry the binary of the signed archive and are
  published by Trusted Publishing with PEP 740 attestations, after the workflow checks the cosign
  signature: `uvx pypi-attestations verify pypi --repository https://github.com/kuberito/kuberito
  pypi:<wheel file name>` checks one.
- The Homebrew formula pins each archive by `sha256`. The release workflow updates
  [kuberito/homebrew-tap](https://github.com/kuberito/homebrew-tap) with a deploy key that can
  write to that repository only.
- The kind node image is pinned by digest in the code (`internal/lab`).

## Repeat the checks on a release

```sh
v=0.2.1
gh release download "v${v}" -R kuberito/kuberito -p "kuberito_${v}_linux_amd64.tar.gz"
tar -xzf "kuberito_${v}_linux_amd64.tar.gz" kuberito
go version kuberito                                     # Go toolchain the binary was built with
go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 -mode binary ./kuberito
```

From a clone, `go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 -show verbose ./...` also lists
vulnerabilities in modules the code does not call, and
`go run github.com/zricethezav/gitleaks/v8@v8.30.1 git --redact .` scans the history.

## Findings

### 2026-12-31, `main` at `e384815` (after v0.2.1)

| Tool | Finding | Outcome |
|---|---|---|
| `govulncheck` | 4 vulnerabilities reachable with Go 1.27.4 and `golang.org/x/net` v0.62.0, published 2026-12-08: GO-2026-7052 (CVE-2026-97047, HTTP/2 client in the standard library and in `golang.org/x/net/http2`, reached from `internal/seed` through the client-go dynamic client), GO-2026-7051 (CVE-2026-97044, IDNA processing in `net/http` and `golang.org/x/net`), GO-2026-7049 (CVE-2026-97053, HTTPS proxy HTTP/2 connection pooling in `net/http`), GO-2026-7038 (CVE-2026-97050, `encoding/json` decoding errors). The weekly run fails from 2026-12-15 on | fixed for v0.2.2: built with Go 1.27.5 and `golang.org/x/net` v0.64.0. Go 1.27.5 alone still leaves GO-2026-7051 reachable through `golang.org/x/net` v0.62.0, so both changes are needed |
| `govulncheck` | 2 more in the standard library, not reached by the code: GO-2026-7039 (CVE-2026-97049, `mime/multipart`), GO-2026-7037 (CVE-2026-97048, media type parsing) | fixed for v0.2.2 by Go 1.27.5; `-show verbose` reports none |

v0.2.1 and earlier were built with Go 1.27.4 or older and carry the reachable vulnerabilities
above. Upgrade to v0.2.2.

### 2026-11-27, `main` at `05604cb` (after v0.1.0), before going public

| Tool | Finding | Outcome |
|---|---|---|
| `govulncheck` | 10 standard-library vulnerabilities reachable with Go 1.27.1, in `net/http`, the HTTP/2 client, `crypto/tls`, `crypto/x509` and `net/textproto`: GO-2026-6859, GO-2026-6809, GO-2026-6617, GO-2026-6613, GO-2026-6611, GO-2026-6610, GO-2026-6608, GO-2026-6607, GO-2026-6605, GO-2026-6603. Fixed in Go 1.27.2 to 1.27.4 | fixed for the next release: built with Go 1.27.4 |
| `govulncheck` | 5 more in the standard library and 2 in `golang.org/x/net` v0.61.0 (GO-2026-6866, GO-2026-6860), not reached by the code | fixed for the next release: Go 1.27.4, `golang.org/x/net` v0.62.0; `-show verbose` reports none |
| gitleaks v8.30.1 (`git --redact`, all refs) | no secret in the 6 commits | — |
| history review (e-mail addresses, hosts, URLs, kubeconfigs, keys, tokens) | one author address, the maintainer's public one; only public URLs (`github.com`, `orbstack.dev`) and test literals (`127.0.0.1`, `10.0.0.1`, `example.com`); no kubeconfig or key material. `AGENTS.md` names the maintainer's local path to the project's planning repository | kept: the same pointer is in the public kubestrata repository |
| `zizmor` | no findings on the workflows of the next release | — |

v0.1.0 was built with Go 1.27.1 and carries the standard-library vulnerabilities above; it is
also unsigned. Upgrade to the next release.
