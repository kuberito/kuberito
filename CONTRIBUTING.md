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

Add the version section to `CHANGELOG.md` (`## vX.Y.Z (date)`), then push a `vX.Y.Z` tag.
`release.yml`:

1. runs the tests and builds four archives (darwin and linux, arm64 and amd64) with
   `checksums.txt`;
2. smoke-tests the linux/amd64 archive with [`scripts/smoke-check.sh`](scripts/smoke-check.sh);
3. signs `checksums.txt` with cosign keyless; on a private repository the job fails here instead
   of publishing an unsigned release, because the Sigstore log is public;
4. publishes the GitHub release with the changelog section as notes, as a pre-release for a tag
   with a `-` (`v0.2.0-rc.1`);
5. pushes `Formula/kuberito.rb` ([`scripts/homebrew-formula.sh`](scripts/homebrew-formula.sh)) to
   [kuberito/homebrew-tap](https://github.com/kuberito/homebrew-tap) with the deploy key in the
   secret `HOMEBREW_TAP_DEPLOY_KEY`; skipped with a warning when the secret is missing, and always
   for a pre-release;
6. in the `pypi` job, downloads the archives, checks the cosign signature, packs one wheel per
   platform with the same binary ([`scripts/build-wheels.py`](scripts/build-wheels.py)) and
   publishes them by Trusted Publishing, with PEP 740 attestations: environment `testpypi` for a
   tag with a `-`, `pypi` for a final tag, both limited to tags `v*`;
7. dispatches [`install-smoke.yml`](.github/workflows/install-smoke.yml), which installs the
   release with brew, `go install`, the verified tarball and `uv tool install` on Linux and macOS,
   arm64 and amd64.
