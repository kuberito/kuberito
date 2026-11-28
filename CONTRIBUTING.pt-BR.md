# Como contribuir

[English](CONTRIBUTING.md)

Issues e pull requests são bem-vindos. Regras curtas:

| Tema | Regra |
|---|---|
| Escopo | um lab pequeno para notebook: dois clusters kind, um formato de cenário, sem controllers para as APIs simuladas. Ideias maiores começam como issue |
| Mudança de cenário | edite `internal/scenario/scenarios/migration.yaml` ou o planner; mantenha o `Build` determinístico (nenhum relógio além do horário da semente, nenhuma iteração de map sem ordenar) |
| APIs simuladas | as CRDs de `internal/scenario/crds/` mantêm o grupo, a versão, o kind e o escopo reais; marque com `kuberito.io/simulated: "true"` |
| Segredos falsos | só `kuberito-demo-not-a-secret` e a conta AWS `000000000000`; eles existem para testar ferramentas de inventário |
| Verificação | `make check` (gofmt, vet, staticcheck, `go test -race`, build); em mudança do lab também `make up` e `make lab-test-restart` |
| Workflows | actions fixadas pelo SHA completo do commit com a tag em comentário; `permissions:` mínimas; `persist-credentials: false` |
| Commits | em inglês, no imperativo (`feat:`, `fix:`, `docs:`, `chore:`) |
| Docs | os arquivos em inglês são a versão oficial; mantenha a tradução `*.pt-BR.md` em dia no mesmo PR quando possível |

Decisões de arquitetura, quando houver, vão para `docs/adr/` (em português). ADR aceita não é
reescrita; mudança vira ADR nova.

## Release

Acrescente a seção da versão no `CHANGELOG.md` (`## vX.Y.Z (data)`) e publique uma tag `vX.Y.Z`. O
`release.yml`:

1. roda os testes e gera quatro pacotes (darwin e linux, arm64 e amd64) com o `checksums.txt`;
2. faz o smoke test do pacote linux/amd64 com o [`scripts/smoke-check.sh`](scripts/smoke-check.sh);
3. assina o `checksums.txt` com cosign keyless; num repositório privado o job falha aqui em vez de
   publicar uma release sem assinatura, porque o log do Sigstore é público;
4. publica a release no GitHub com a seção do changelog como notas, como pré-release para tag com
   `-` (`v0.2.0-rc.1`);
5. envia o `Formula/kuberito.rb` ([`scripts/homebrew-formula.sh`](scripts/homebrew-formula.sh)) para
   o [kuberito/homebrew-tap](https://github.com/kuberito/homebrew-tap) com a deploy key do secret
   `HOMEBREW_TAP_DEPLOY_KEY`; pulado com aviso quando o secret não existe, e sempre numa
   pré-release;
6. no job `pypi`, baixa os pacotes, confere a assinatura cosign, monta um wheel por plataforma com o
   mesmo binário ([`scripts/build-wheels.py`](scripts/build-wheels.py)) e publica por Trusted
   Publishing, com attestations PEP 740: environment `testpypi` para tag com `-`, `pypi` para a
   tag final, os dois só para tags `v*`;
7. dispara o [`install-smoke.yml`](.github/workflows/install-smoke.yml), que instala a release com
   brew, `go install`, o tarball verificado e `uv tool install` no Linux e no macOS, arm64 e amd64.
