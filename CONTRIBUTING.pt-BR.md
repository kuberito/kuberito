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

Acrescente a seção da versão no `CHANGELOG.md` e publique uma tag `vX.Y.Z`. O `release.yml` roda os
testes, gera quatro pacotes (darwin e linux, arm64 e amd64), escreve o `checksums.txt`, assina com
cosign (keyless, só enquanto o repositório for público) e publica a release no GitHub com a seção
do changelog como notas.
