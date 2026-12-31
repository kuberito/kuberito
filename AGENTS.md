---
type: guide
summary: "Contrato de contexto do repo kuberito para agentes: lab Go (MIT) com dois clusters kind (source OpenShift simulado, target EKS simulado), cenário de migração declarativo e datas retroativas gravadas no etcd; verdade-base do e2e do kubestrata."
updated: 2026-12-31
tags: [agents, kubernetes, lab, migration]
---

# AGENTS.md — kuberito

> Contrato de contexto para agentes (LLM) e para o operador.
> Objetivo: sessão fria → produtiva em < 2 min.
> Atualize "Estado atual" ao encerrar qualquer sessão de trabalho relevante.
> Data plane transversal: `~/Tarscase/workspacePessoal/leosavio-org`
> (`knowledge/registry/repos.json`, `knowledge/intent/`, `guide-for-ai.md`).
> Frente no data plane: `leosavio-org/knowledge/work/kubestrata.md` (o lab é parte dela).

## O que é

CLI em Go, MIT, repo `kuberito/kuberito` (**privado**; fica público depois da revisão da
preparação de 2026-11-27, decisão do operador). Cria dois
clusters kind sobre qualquer engine Docker, `kuberito-source` (OpenShift simulado) e
`kuberito-target` (EKS simulado), aplica um cenário de migração declarativo e grava datas de
criação no passado direto no etcd. Serve ao e2e do `kubestrata` e a cursos.

## Stack e arquitetura

| Componente | Tecnologia | Nota |
|---|---|---|
| `internal/scenario` | YAML embutido + planner | `Build(side, profile, now)` determinístico; perfis `mini`/`full` com apps de enchimento por semente |
| `internal/lab` | `sigs.k8s.io/kind` v0.33 como biblioteca | node `kindest/node:v1.37.0` fixado por digest; etcd publicado em porta loopback livre; kubeconfig isolado `~/.kuberito/kubeconfig` |
| `internal/seed` | client-go dynamic | server-side apply com field managers simulados (helm, argocd-controller, kustomize-controller, kubectl-client-side-apply, kuberito-operator); segunda mudança por merge patch |
| `internal/age` | etcd client v3.7 + protobuf do apimachinery | reescreve `creationTimestamp` e `managedFields`; txn por mod revision; `Targets` (cenário) e `ObjectTargets` (um objeto + cadeia de owners) dividem as regras de horário dos filhos; `Check` relê pela API; `SameCluster` compara o UID do `kube-system` no etcd e na API |
| `internal/cli` | Cobra + Fang v2 + Lip Gloss v2 | `up`, `status`, `age`, `env`, `shell`, `stop`, `start`, `down --yes`; `RunAge` é o caminho comum do comando e do teste de lab |
| PyPI | job `pypi` do `release.yml` + `scripts/build-wheels.py` | wheel por plataforma com o binário do pacote assinado (cosign e checksum conferidos antes), mesmo layout do kubestrata; Trusted Publishing da conta `leosavio`, environments `testpypi` (tag com `-`) e `pypi` (tag final), só tags `v*` |

## Estado atual (onde parei)

> Última atualização: 2026-12-31 (manutenção, release v0.2.2)

Manutenção (2026-12-31): o `security.yml` semanal falhava desde 2026-12-15 (run 52345526679):
`govulncheck` com GO-2026-7052, GO-2026-7051, GO-2026-7049 e GO-2026-7038 alcançáveis com Go 1.27.4
e `golang.org/x/net` v0.62.0 (a partir de `internal/seed/seed.go:79`, cliente dinâmico). PR #16: `go
1.27.5` e `x/net` v0.64.0 (só o Go deixava a GO-2026-7051 pelo `x/net`), achado datado em
`docs/security-analysis.md` (+pt-BR), README e SECURITY.md. O `install-smoke.yml` semanal falhou em
2026-12-22 e 2026-12-29 por jobs macOS cancelados sem runner ("The job was not acquired by Runner of
type hosted even after multiple attempts", capacidade do GitHub para macOS); nada a mudar no repo,
reexecução resolve. Dependabot: #12 (setup-uv 10.4.1), #13 (k8s 0.37.3), #14 (fang 2.1.0, ganha
`completion nushell`) e #15 (etcd client 3.7.5) mergeados. **v0.2.2** (PR #17): `v0.2.2-rc.1` às
21:21Z (TestPyPI, install-smoke ok), final às 22:00Z; cosign, checksum, `go1.27.5` no binário,
`govulncheck -mode binary` limpo, fórmula 0.2.2 no tap, 4 wheels no PyPI com attestation PEP 740,
`uvx kuberito==0.2.2` e install-smoke 16/16 (run 53045697008) conferidos. sha256 do
`kuberito_0.2.2_linux_amd64.tar.gz`:
`10b06856a74289ce4cdecb19457c8a4c550165aca8b0fe4b01837518478d766e` (o kubestrata fixa em
`KUBERITO_VERSION`/`KUBERITO_SHA256`). Gates no `main` final: `make check`, `make lab-test`, `make
lab-test-restart` verdes; lab de pé com `--profile full` para a sessão do kubestrata.

PyPI (pedido do operador, 2026-11-28): nome `kuberito` livre no PyPI e no TestPyPI; environments
`testpypi` e `pypi` (só tags `v*`) no repo; pending publishers cadastrados pelo operador nos dois.
PR #9: job `pypi` no `release.yml`, método `uv` no `install-smoke.yml`, docs. Antes do merge, wheels
montados à mão a partir da v0.2.0: reproduzíveis, `twine check` ok, `uv tool install` e
`smoke-check.sh` ok. `v0.2.1-rc.1`: 4 wheels no TestPyPI, `install-smoke` 16/16. **v0.2.1** (tag 31
min depois da rc, PR #10): 4 wheels em https://pypi.org/project/kuberito/, attestation PEP 740
conferida com `pypi-attestations`, `uvx kuberito==0.2.1 --version` ok, cosign e fórmula 0.2.1 no
tap conferidos, `install-smoke` 16/16 sem falha do proxy do Go. Passo a passo genérico:
`leosavio-org/knowledge/tooling/publicacao-de-ferramentas.md`.

2026-11-28: PR #4 (R1–R7) mergeado; na revisão, o passo de assinatura passou a falhar em repo
privado em vez de publicar sem assinatura. Histórico conferido de novo com gitleaks v8.30.1 (13
commits, nenhum segredo). Repo público; Dependabot (alertas e updates de segurança), secret
scanning com push protection, private vulnerability reporting e CodeQL default setup ligados.
`kuberito/homebrew-tap` criado, com deploy key de escrita (a org passou a permitir deploy keys) e
o secret `HOMEBREW_TAP_DEPLOY_KEY`. Release v0.2.0 (PR #7): primeira assinada, 4 pacotes,
`checksums.txt` e o bundle do Sigstore; `cosign verify-blob` conferido à mão; fórmula 0.2.0 no tap;
`install-smoke` 12/12. Issue #2 fechada. No kubestrata, `KUBERITO_PUBLIC=true` e o `lab.yml` fixa o
sha256 do pacote linux/amd64 da v0.2.0 (verde no kubestrata#19). Para trocar a versão do lab no
kubestrata, atualizar `KUBERITO_VERSION` e `KUBERITO_SHA256` juntos.

Sessão 2026-11-27 (branch `feat/public-ready`, um commit por item, sem push): R1 auditoria do
histórico (gitleaks v8.30.1, 6 commits, nenhum segredo; só o e-mail público do mantenedor; o
`AGENTS.md` cita o caminho local do data plane, mantido como no kubestrata); R2 `release.yml` igual
ao do kubestrata (smoke do pacote linux/amd64, cosign keyless pulado com aviso enquanto privado,
pré-release para tag com `-`, fórmula em `kuberito/homebrew-tap` com `HOMEBREW_TAP_DEPLOY_KEY`,
disparo do `install-smoke.yml`), `scripts/homebrew-formula.sh`, `scripts/smoke-check.sh`
(versão, `env`, trava do `down`, sem Docker) e `install-smoke.yml` (brew, go install, tarball em 4
runners); R3 `--version` sem `v` com teste; R4 Go 1.27.4 e `x/net` v0.62.0 (`govulncheck -show
verbose` limpo), `security.yml`, Dependabot, `docs/security-analysis.md` (+pt-BR) e versões
suportadas no SECURITY.md; R5 README (+pt-BR) com Install, requisitos, plataformas testadas e
Security, testes unitários e build no `macos-15` no CI; R6 `make lab-test` e `make lab-test-restart`
verdes, lab de pé. Falta, nesta ordem: tornar público, ligar CodeQL/Dependabot/secret scanning,
criar `kuberito/homebrew-tap` com a deploy key, tag v0.2.0 (nenhuma release foi exercitada), conferir
o `install-smoke`, ligar `KUBERITO_PUBLIC=true` no kubestrata.

1ª sessão: lab funcionando de ponta a ponta. `up --profile full` do zero em 91 s (imagem do node em
cache): 324/155 objetos, 79/44 pods, 1,28/0,96 GiB de memória nos nodes; envelhecimento 472/230
chaves no etcd, 0 datas divergentes na releitura pela API. E2e com o `kubestrata collect`: 318 e
151 objetos conferidos contra a verdade-base, 0 divergência de data e de manager, 0 vazamento do
segredo de demonstração (texto e base64), da annotation last-applied e do account id do ARN.

2ª rodada (mesmo dia): `make lab-test` / `make lab-test-restart` (`test/lab`, tag `lab`) conferem
o lab contra a verdade-base, incluindo stop/start dos nodes (datas mantidas, API pronta em ~7 s).
CronJobs agora terminam `Succeeded` (o envelhecimento dispara a execução perdida); re-run do `up`
aplica mudanças do cenário em objetos `kubectl` (Pod avulso fica como está). CI (`ci.yml`): lint,
testes e o lab real no `ubuntu-24.04` com restart, verde. Release v0.1.0 por `release.yml`
(quatro pacotes + checksums; cosign só quando o repo for público). Colima e Docker Desktop: issue #1.

3ª rodada (2026-11-18, não commitada pelo agente): comando `kuberito age <kind>/<nome> --side
--created [--changed] [--no-children] [--format text|json]`. Resolve o kind por discovery
(RESTMapper + short names), segue a cadeia de `ownerReferences` (ReplicaSet, ReplicationController,
Job, Pod; claims e PVs de StatefulSet), grava no etcd pelo mesmo `Apply` do `up` e relê pela API;
sai ≠ 0 quando uma data planejada não aparece. Só no lab: API em loopback, estado e certificados do
`up`, mesmo UID do `kube-system` no etcd e na API (recusa verificada com a porta do etcd do target
apontada para o source). Mudança de comportamento no `retime`: objeto com uma única entrada de
`managedFields` fora de status recebe o horário de change nela (caso `kubectl create`; o cenário
sempre tem duas entradas). Tutorial `docs/tutorial-backdate.md` (+ `.pt-BR.md`) executado de ponta a
ponta no lab; README com badges (CI nativo, MIT e Go estáticos), início rápido de 4 comandos e
tabela de comandos. Teste de lab `TestAgeDeployment` (namespace `kuberito-age-test`, apagado no fim).

Passe de correções da revisão (2026-11-18, não commitado): datas absolutas só de 1970-01-01 em
diante e a até 36500 dias de agora; JSON do `age` com `role` `root`/`child` e `AgeSchemaVersion`
próprio (separado do `SchemaVersion` das truth files); testes unitários da releitura com data
divergente (`readBack` → `Problems()`/`Err()`, cliente dinâmico fake) e da recusa do `SameCluster`
(`sameUID` com Namespace em protobuf, sem etcd); `TestAgeDeployment` apaga um `kuberito-age-test`
residual antes de esperar. Tutorial: "Why this needs etcd" fala só do `creationTimestamp`, e uma
nota explica que rodar o `age` de novo depois de um rollout dá a mesma data a todos os ReplicaSets
(alternativa: `--no-children` no deployment e `age replicaset/<mais novo>` à parte, verificada no lab).

## Próximos passos

- [x] Release v0.2.0 com o `age`, assinada e com a fórmula no tap (2026-11-28)
- [ ] Issue #1: testar no Colima e no Docker Desktop
- [x] Tornar o repo público (2026-11-28)
- [x] Issue #2: fechada com a v0.2.0 assinada
- [ ] Avaliar perfil com mais de um node por cluster (drain, PDB, zonas)
- [ ] `age`: seguir objetos de operator (owner = custom resource) se algum curso pedir

## Comandos essenciais

```sh
make check                      # gofmt + vet + staticcheck (se instalado) + test -race + build
make up                         # build + kuberito up (perfil mini)
bin/kuberito up --profile full  # cenário maior
bin/kuberito status
bin/kuberito age deployment/demo -n kuberito-tutorial --side source --created 400d --changed 30d
eval "$(bin/kuberito env)"      # ou: bin/kuberito shell
make down                       # kuberito down --yes
```

## Fontes de verdade locais

| Artefato | Caminho |
|---|---|
| Cenário padrão | internal/scenario/scenarios/migration.yaml |
| CRDs simuladas | internal/scenario/crds/ |
| Guia OpenShift → Kubernetes | docs/openshift-to-kubernetes.md (+ `.pt-BR.md`) |
| Tutorial de data retroativa (`age`) | docs/tutorial-backdate.md (+ `.pt-BR.md`) |
| Verdade-base gerada | ~/.kuberito/truth/{source,target}.json (fora do repo) |
| ADRs / Tech debt | docs/adr/ e docs/tech-debt.md (a criar no primeiro caso) |

## Guardrails

- Só clusters kind criados pelo próprio lab (`kuberito-source`, `kuberito-target`). Nunca escrever
  em etcd ou API de outro cluster.
- Nunca escrever no `~/.kube/config`: o kind recebe um kubeconfig temporário e o lab usa o próprio.
- etcd do lab só em `127.0.0.1`; certificados em `~/.kuberito/etcd/` com `0600`.
- Valores "secretos" do cenário são fictícios (`kuberito-demo-not-a-secret`, conta `000000000000`)
  e existem para provar a sanitização de ferramentas de inventário.
- `down` exige `--yes`.
- Idioma (operador, 2026-11-17): inglês principal em código, contextos, cenário e docs; tradução
  em `*.pt-BR.md` separado. AGENTS.md e ADRs em PT-BR.
- Licença: MIT (`LICENSE`). OrbStack: licença pessoal só para uso pessoal; o lab é agnóstico de
  engine Docker (Colima como caminho grátis para uso comercial).
