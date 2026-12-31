# kuberito

[![CI](https://github.com/kuberito/kuberito/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/kuberito/kuberito/actions/workflows/ci.yml?query=branch%3Amain)
[![security](https://github.com/kuberito/kuberito/actions/workflows/security.yml/badge.svg?branch=main)](docs/security-analysis.pt-BR.md)
[![License: MIT](https://img.shields.io/badge/license-MIT-yellow)](LICENSE)
[![Go 1.27](https://img.shields.io/badge/go-1.27-00ADD8)](go.mod)

[English](README.md)

> **Status: pré-release.** Feito como lab de teste do [kubestrata](https://github.com/kubestrata/kubestrata)
> e como ambiente de ensino. As interfaces podem mudar.

Um lab Kubernetes mínimo com dois clusters no seu notebook e um **cenário de migração** realista:

| Contexto | Simula | Conteúdo |
|---|---|---|
| `kuberito-source` | um cluster **OpenShift** legado | DeploymentConfig → ReplicationController → Pod, Routes, ImageStreams, releases Helm, Argo CD, Flux, apps aplicadas com `kubectl` e gerenciadas por operator, StatefulSets com volume, um pod órfão, Ingresses do ingress-nginx |
| `kuberito-target` | um destino **EKS** | as apps das ondas 1 a 3 de migração gerenciadas pelo Argo CD, Gateway API (Gateway + HTTPRoutes), service accounts com IRSA, duas apps que só existem no destino |

Os objetos ganham **datas de criação no passado** (até 3 anos), gravadas direto no etcd, então
inventários e dashboards parecem clusters reais e antigos. Cada onda aparece como uma faixa de
idade no destino.

## Instalação

Homebrew (macOS e Linux), a partir do tap [`kuberito/homebrew-tap`](https://github.com/kuberito/homebrew-tap):

```sh
brew install kuberito/tap/kuberito
```

O Homebrew 7.0.11 e posteriores recusam fórmulas de taps não oficiais até você confiar neles. Se o
`brew install` parar com "Refusing to load formula ... from untrusted tap", rode
`brew trust --formula kuberito/tap/kuberito` e instale de novo.

PyPI (macOS 12+ e Linux, arm64/amd64; a partir da v0.2.1), com
[uv](https://docs.astral.sh/uv/) ou pipx. O wheel traz o mesmo binário Go assinado do pacote da
release; não há código Python:

```sh
uvx kuberito --version          # roda uma vez, sem instalar
uv tool install kuberito        # ou: pipx install kuberito
```

Toolchain Go (Go 1.27 ou mais novo). O binário vai para `$(go env GOPATH)/bin`, que precisa estar
no seu `PATH`:

```sh
go install github.com/kuberito/kuberito/cmd/kuberito@latest
export PATH="$(go env GOPATH)/bin:$PATH"
```

Pacote da release (darwin/linux, arm64/amd64), conferindo o checksum e a assinatura keyless
(releases depois da v0.1.0; a v0.1.0 só tem checksums):

```sh
v=0.2.1; os=darwin; arch=arm64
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

No Linux, `sha256sum -c -` faz o mesmo que `shasum -a 256 -c -`. Para compilar a partir de um
clone, `make build` grava `bin/kuberito`.

Os wheels do PyPI têm attestations [PEP 740](https://peps.python.org/pep-0740/) do Trusted
Publishing: o PyPI mostra essas attestations em **Provenance** na página de cada arquivo, e o
[`pypi-attestations`](https://github.com/pypi/pypi-attestations) confere uma contra este
repositório:

```sh
uvx pypi-attestations verify pypi --repository https://github.com/kuberito/kuberito \
  "pypi:kuberito-${v}-py3-none-macosx_12_0_arm64.whl"
```

### Plataformas testadas

| Plataforma | Lab (`kuberito up`, testes de lab) | Install smoke ([`install-smoke.yml`](.github/workflows/install-smoke.yml)) |
|---|---|---|
| darwin/arm64 | à mão, OrbStack num M4 | `macos-15`: brew · go install · tarball · uv |
| darwin/amd64 | não testado | `macos-15-intel`: brew · go install · tarball · uv |
| linux/amd64 | CI, `ubuntu-24.04` com Docker ([`ci.yml`](.github/workflows/ci.yml)) | `ubuntu-24.04`: brew · go install · tarball · uv |
| linux/arm64 | não testado | `ubuntu-24.04-arm`: brew · go install · tarball · uv |

Os runners macOS do GitHub não têm engine Docker, então no macOS o CI roda só os testes unitários e
o build, e o install smoke confere o que funciona sem Docker: `kuberito --version`, `kuberito env`
(o diretório do lab é criado só para o dono e o `~/.kube` nunca é tocado) e a trava do `down`
([`scripts/smoke-check.sh`](scripts/smoke-check.sh)). Ele roda depois de toda release, toda terça e
sob demanda (`gh workflow run install-smoke.yml -f version=vX.Y.Z`). Colima e Docker Desktop ainda
não foram testados ([issue #1](https://github.com/kuberito/kuberito/issues/1)).

## Início rápido

```sh
kuberito up                                   # dois clusters, cenário criado e envelhecido (~90 s, imagem do node em cache)
eval "$(kuberito env)"                        # KUBECONFIG=~/.kuberito/kubeconfig neste shell
kubectl --context kuberito-source -n legacy-portal get dc,rc,pods,route   # AGE em anos, não em segundos
```

Próximo passo: [dê data retroativa ao seu próprio deployment](docs/tutorial-backdate.pt-BR.md),
passo a passo (o `kuberito age` precisa da v0.2.0 ou mais nova).

Para ver o lab por uma ferramenta de inventário, o [kubestrata](https://github.com/kubestrata/kubestrata)
coleta os dois clusters e põe um ao lado do outro:
`kubestrata collect -c kuberito-source -c kuberito-target && kubestrata compare -c kuberito-source -c kuberito-target --open`.

## Comandos

| Comando | O que faz |
|---|---|
| `kuberito up [--profile mini\|full] [--scenario arquivo]` | Cria os dois clusters se preciso, aplica o cenário e dá as datas retroativas. Idempotente |
| `kuberito status` | Clusters, pods e memória do node por contexto |
| `kuberito age <kind>/<nome> --side source\|target --created <tempo> [--changed <tempo>]` | Dá data retroativa a um objeto e ao que os controllers dele criaram, e relê as datas ([tutorial](docs/tutorial-backdate.pt-BR.md)) |
| `kuberito env` | Imprime o export do `KUBECONFIG`: `eval "$(kuberito env)"` |
| `kuberito shell` | Abre um subshell que só enxerga o kubeconfig do lab; `exit` volta |
| `kuberito stop` / `kuberito start` | Para os nodes mantendo o estado / sobe de novo |
| `kuberito down --yes` | Apaga os dois clusters e os arquivos do lab |

O kuberito nunca escreve no `~/.kube/config`.

## Requisitos

- Uma engine Docker: [OrbStack](https://orbstack.dev), [Colima](https://github.com/abiosoft/colima)
  ou Docker Desktop no macOS, Docker Engine no Linux. O OrbStack é grátis só para uso pessoal; uso
  comercial pede licença paga. O Colima é MIT. O kuberito não instala nenhuma.
- Memória para dois nodes kind: medido num M4, cerca de 1,7 GiB para os dois nodes com o perfil
  `mini` e 2,2 GiB com o `full` (tabela abaixo), além do que a própria engine Docker usa. O
  primeiro `up` baixa a imagem do node kind (`kindest/node:v1.37.0`, fixada por digest).
- macOS em Apple silicon ou Linux amd64 para o lab (ver Plataformas testadas).
- Go 1.27 só para compilar do fonte. kind e kubectl são opcionais: o kuberito embute o kind como
  biblioteca.

## Perfis (medidos num M4, imagem do node kind em cache)

| Perfil | Objetos (source / target) | Pods (source / target) | Memória do node (source / target) | `up` do zero |
|---|---|---|---|---|
| `mini` (padrão) | 139 / 71 | 31 / 20 | 0,98 GiB / 0,75 GiB | cerca de 90 s |
| `full` | 324 / 155 | 79 / 44 | 1,28 GiB / 0,96 GiB | 91 s |

## Como o envelhecimento funciona

O API server define `metadata.creationTimestamp` quando o objeto é criado e ignora o valor que o
cliente manda, então não existe API para dar data retroativa a um objeto. O kuberito publica o
etcd de cada cluster numa porta de loopback, conecta com o certificado de cliente etcd do API
server e reescreve o `creationTimestamp` e os horários de `managedFields` de cada objeto do lab:
protobuf nos tipos nativos, JSON nos recursos customizados. O API server observa o etcd, então as
datas novas aparecem na hora. Depois do envelhecimento, o `up` lê cada objeto de volta pela API e
avisa se alguma data difere do plano.

Cada `up` grava o inventário esperado em `~/.kuberito/truth/<side>.json` (ID, data de criação e de
mudança, manager, onda), a verdade-base para testes ponta a ponta de ferramentas de inventário.

O `kuberito age` roda o mesmo código num objeto que você mesmo criou, mais os ReplicaSets,
ReplicationControllers, Jobs, Pods, claims e volumes que os controllers dele criaram. Antes de
escrever, ele confere que o etcd alcançado e a API são do mesmo cluster do lab.

## Cenário

O cenário padrão vem embutido (`internal/scenario/scenarios/migration.yaml`): cinco times, seis
namespaces, Helm, Argo CD, Flux, `kubectl` e um operator. Use `--scenario arquivo.yaml` para o seu.
Para quem vem do OpenShift, [docs/openshift-to-kubernetes.pt-BR.md](docs/openshift-to-kubernetes.pt-BR.md)
relaciona cada objeto OpenShift do lab ao equivalente no Kubernetes.

## Testes

```sh
make check              # testes unitários, sem cluster
make up && make lab-test          # lab rodando conferido contra a verdade-base, mais o `age` num namespace descartável
make lab-test-restart             # o mesmo, mais um stop e start dos dois nodes
```

O teste de lab do `age` cria o namespace `kuberito-age-test`, envelhece um deployment nele e apaga
o namespace no fim.

## Limitações

- Os tipos do OpenShift e da Gateway API são **simulados** com CRDs mínimas e sem controllers:
  não há router, deployer nem registry do OpenShift. O kuberito cria o ReplicationController que o
  deployer do OpenShift criaria.
- Os Ingresses não têm ingress controller, e os Gateways não têm gateway controller.
- Um node por cluster. Só clusters kind, nunca os seus clusters reais.
- Testado no macOS arm64 com OrbStack e no Linux amd64 no CI. Colima e Docker Desktop ainda não
  foram testados ([issue #1](https://github.com/kuberito/kuberito/issues/1)).

## Segurança

- Um lab local: o etcd e os API servers só escutam em `127.0.0.1`, o kubeconfig e os certificados
  do etcd do lab ficam em `~/.kuberito` com permissão só do dono, o `~/.kube/config` nunca é lido
  nem escrito, e os segredos do cenário são valores falsos ([SECURITY.md](SECURITY.md)).
- Em toda mudança e toda semana: `govulncheck` e `zizmor`; Dependabot para módulos e actions.
- Análise mais recente, 2026-12-31: nenhuma vulnerabilidade conhecida alcançável pelo código com
  Go 1.27.5 e `golang.org/x/net` v0.64.0 (v0.2.2). A v0.2.1 e as anteriores carregam
  vulnerabilidades da biblioteca padrão e do `golang.org/x/net` corrigidas nela: atualize. Antes de
  ficar público (2026-11-27), o gitleaks não achou nenhum segredo no histórico do git.

Verificações, achados e como repeti-los numa release:
[docs/security-analysis.pt-BR.md](docs/security-analysis.pt-BR.md).

Veja também [CONTRIBUTING.pt-BR.md](CONTRIBUTING.pt-BR.md), [SECURITY.md](SECURITY.md) e
[CHANGELOG.md](CHANGELOG.md).

## Licença

[MIT](LICENSE)
