# kuberito

[![CI](https://github.com/kuberito/kuberito/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/kuberito/kuberito/actions/workflows/ci.yml?query=branch%3Amain)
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

## Início rápido

```sh
git clone https://github.com/kuberito/kuberito && cd kuberito
make build && export PATH="$PWD/bin:$PATH"   # ou descompacte o pacote da v0.1.0 da página de releases
kuberito up                                   # dois clusters, cenário criado e envelhecido (~90 s, imagem do node em cache)
eval "$(kuberito env)"                        # KUBECONFIG=~/.kuberito/kubeconfig neste shell
kubectl --context kuberito-source -n legacy-portal get dc,rc,pods,route   # AGE em anos, não em segundos
```

Próximo passo: [dê data retroativa ao seu próprio deployment](docs/tutorial-backdate.pt-BR.md),
passo a passo (pede um build da `main`: o `kuberito age` não está na v0.1.0).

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

- macOS em Apple silicon (outras plataformas ainda não foram testadas)
- Uma engine Docker: [OrbStack](https://orbstack.dev), [Colima](https://github.com/abiosoft/colima)
  ou Docker Desktop. O OrbStack é grátis só para uso pessoal; uso comercial pede licença paga. O
  Colima é MIT.
- Go 1.27 para compilar. kind e kubectl são opcionais: o kuberito embute o kind como biblioteca.

## Instalação

Baixe o pacote da sua plataforma na [página de releases](https://github.com/kuberito/kuberito/releases)
e confira com `sha256sum -c --ignore-missing checksums.txt`, ou compile do fonte com `make build`.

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

Veja também [CONTRIBUTING.pt-BR.md](CONTRIBUTING.pt-BR.md), [SECURITY.md](SECURITY.md) e
[CHANGELOG.md](CHANGELOG.md).

## Licença

[MIT](LICENSE)
