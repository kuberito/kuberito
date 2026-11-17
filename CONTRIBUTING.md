# Contributing

[Português](CONTRIBUTING.pt-BR.md)

Issues and pull requests are welcome. Short rules:

| Topic | Rule |
|---|---|
| Scope | a small lab for laptops: two kind clusters, one scenario format, no controllers for simulated APIs. Bigger ideas start as an issue |
| Scenario changes | edit `internal/scenario/scenarios/migration.yaml` or the planner; keep `Build` deterministic (no clock other than the seed time, no unsorted map iteration) |
| Simulated APIs | CRDs in `internal/scenario/crds/` keep the real group, version, kind and scope; mark them `kuberito.io/simulated: "true"` |
| Fake secrets | only `kuberito-demo-not-a-secret` and the AWS account `000000000000`; they exist to test inventory tools |
| Checks | `make check` (gofmt, vet, staticcheck, `go test -race`, build); for lab changes also `make up` and `make lab-test-restart` |
| Workflows | actions pinned to a full commit SHA with the tag in a comment; minimal `permissions:`; `persist-credentials: false` |
| Commits | English, imperative mood (`feat:`, `fix:`, `docs:`, `chore:`) |
| Docs | English files are the official version; keep the `*.pt-BR.md` translation in sync in the same PR when possible |

Architecture decisions, when needed, go to `docs/adr/` (written in Portuguese). An accepted ADR is
not rewritten; a change takes a new ADR.

## Release

Add the version section to `CHANGELOG.md`, then push a `vX.Y.Z` tag. `release.yml` tests, builds
four archives (darwin and linux, arm64 and amd64), writes `checksums.txt`, signs it with cosign
(keyless, only while the repository is public) and publishes the GitHub release with the changelog
section as notes.
