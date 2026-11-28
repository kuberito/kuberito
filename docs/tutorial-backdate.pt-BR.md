# Tutorial: dar data retroativa a um deployment

[English](tutorial-backdate.md)

Em uns cinco minutos você cria um deployment no lab, dá a ele uma data de criação de 400 dias
atrás e uma última mudança de 30 dias atrás, e depois vê uma mudança real mover o horário de
"changed". As saídas abaixo vêm de uma execução real no lab, abreviadas; os seus nomes e datas
vão ser outros.

Você precisa de um clone deste repositório, do `kubectl` e do kuberito v0.2.0 ou mais novo (o
`kuberito age` não está na v0.1.0); com Go 1.27 dá para compilar a partir da `main`.

## 1. Subir o lab

```sh
make build && export PATH="$PWD/bin:$PATH"
kuberito up                  # pule se o lab já estiver rodando: confira com `kuberito status`
eval "$(kuberito env)"       # KUBECONFIG=~/.kuberito/kubeconfig neste shell
kubectl config current-context
```

```text
$ kuberito status
│ CONTEXT         │ FLAVOR    │ CLUSTER │ PODS                    │ NODE MEMORY         │
│ kuberito-source │ openshift │ present │ 77 running, 2 succeeded │ 1.361GiB / 11.73GiB │
│ kuberito-target │ eks       │ present │ 42 running, 2 succeeded │ 1.076GiB / 11.73GiB │
$ kubectl config current-context
kuberito-source
```

O contexto atual é `kuberito-source`, então os comandos abaixo rodam nele.

## 2. Criar um deployment

```sh
kubectl create namespace kuberito-tutorial
kubectl -n kuberito-tutorial create deployment demo \
  --image=registry.k8s.io/e2e-test-images/agnhost:2.57 -- /agnhost netexec --http-port=8080
kubectl -n kuberito-tutorial rollout status deployment/demo
```

```text
namespace/kuberito-tutorial created
deployment.apps/demo created
deployment "demo" successfully rolled out
```

## 3. Ver as idades

```sh
COLS=KIND:.kind,NAME:.metadata.name,CREATED:.metadata.creationTimestamp
kubectl -n kuberito-tutorial get deployment,replicaset,pod -o custom-columns=$COLS
```

```text
KIND         NAME                   CREATED
Deployment   demo                   2026-11-18T15:18:24Z
ReplicaSet   demo-74578c4dc         2026-11-18T15:18:24Z
Pod          demo-74578c4dc-kg5hj   2026-11-18T15:18:24Z
```

Tudo foi criado há um segundo, como em qualquer cluster novo.

## 4. Dar a data retroativa

```sh
kuberito age deployment/demo -n kuberito-tutorial --side source --created 400d --changed 30d
```

```text
• aging apps/Deployment/kuberito-tutorial/demo on kuberito-source: 3 objects
✓ aged kuberito-source: 3 objects in etcd, 0 not found, 0 failed, 0 planned dates not visible
kuberito-source · namespace kuberito-tutorial · created 2025-10-14 (400d) · changed 2026-10-19 (30d)
┌───────────────────────────┬────────┬───────────────────┬──────────────────┬───────┐
│ OBJECT                    │ BEFORE │ CREATED           │ CHANGED          │ CHECK │
├───────────────────────────┼────────┼───────────────────┼──────────────────┼───────┤
│ Deployment/demo           │ 0s     │ 2025-10-14 (400d) │ 2026-10-19 (30d) │ ok    │
│ ReplicaSet/demo-74578c4dc │ 0s     │ 2026-10-19 (30d)  │ 2026-10-19 (30d) │ ok    │
│ Pod/demo-74578c4dc-kg5hj  │ 0s     │ 2026-10-19 (29d)  │ 2026-10-19 (29d) │ ok    │
└───────────────────────────┴────────┴───────────────────┴──────────────────┴───────┘
```

O `age` seguiu a cadeia de owners do deployment até o ReplicaSet e o pod. O deployment recebe o
`--created`. Os filhos recebem o horário do rollout, que é o `--changed` quando você informa e o
`--created` quando não. Os pods ficam dois minutos depois do rollout, por isso o pod mostra 29
dias. `BEFORE` é a idade antes do comando, e `CHECK` diz que a data foi relida pela API. O comando
sai com código diferente de zero quando uma data planejada não aparece.

Os horários aceitam `<N>d` e `<N>h` (atrás, até 36500 dias), `YYYY-MM-DD` (meia-noite UTC) e
RFC3339; as datas precisam ser de 1970-01-01 em diante. Use `--no-children` para envelhecer só o
objeto e `--format json` em scripts.

## 5. Ver as idades novas

```sh
kubectl -n kuberito-tutorial get deployment,replicaset,pod -o custom-columns=$COLS
kubectl -n kuberito-tutorial get deployment,replicaset,pod
kubectl -n kuberito-tutorial get deployment demo \
  -o jsonpath='{range .metadata.managedFields[*]}{.manager}{"\t"}{.subresource}{"\t"}{.time}{"\n"}{end}'
```

```text
KIND         NAME                   CREATED
Deployment   demo                   2025-10-14T15:18:24Z
ReplicaSet   demo-74578c4dc         2026-10-19T15:18:24Z
Pod          demo-74578c4dc-kg5hj   2026-10-19T15:20:24Z

NAME                   READY   UP-TO-DATE   AVAILABLE   AGE
deployment.apps/demo   1/1     1            1           400d
NAME                             DESIRED   CURRENT   READY   AGE
replicaset.apps/demo-74578c4dc   1         1         1       30d
NAME                       READY   STATUS    RESTARTS   AGE
pod/demo-74578c4dc-kg5hj   1/1     Running   0          29d

kube-controller-manager   status   2026-11-18T15:18:24Z
kubectl-create                     2026-10-19T15:18:24Z
```

O horário de "changed" é a entrada de `managedFields` mais recente fora do subresource `status`,
a mesma regra do kubestrata: controllers escrevem status o tempo todo, e contar isso faria todo
objeto parecer recente. Aqui `kubectl-create` é a única entrada desse tipo, então ela leva o
horário da mudança, e o `creationTimestamp` guarda a criação.

### Por que isso precisa do etcd

O API server define o `metadata.creationTimestamp` quando cria o objeto e mantém o valor gravado
em todo update, seja qual for o valor que o cliente manda, então nenhuma chamada de `kubectl` ou
da API consegue dar data retroativa a um objeto. O kuberito reescreve o objeto gravado no etcd do
cluster com o certificado de cliente etcd do API server, e o API server pega o valor novo na hora
pelo watch do etcd.

O `age` só funciona nos dois clusters do lab, pelo kubeconfig do lab e pelos certificados do etcd
que o `up` registrou. Ele recusa um API server fora do endereço de loopback e compara o UID do
namespace `kube-system` no etcd e na API antes de escrever qualquer coisa.

## 6. Fazer uma mudança real

```sh
kubectl -n kuberito-tutorial set image deployment/demo agnhost=registry.k8s.io/e2e-test-images/agnhost:2.56
kubectl -n kuberito-tutorial rollout status deployment/demo
kubectl -n kuberito-tutorial get deployment,replicaset,pod -o custom-columns=$COLS
kubectl -n kuberito-tutorial get deployment demo \
  -o jsonpath='{range .metadata.managedFields[*]}{.manager}{"\t"}{.subresource}{"\t"}{.time}{"\n"}{end}'
```

```text
deployment.apps/demo image updated
deployment "demo" successfully rolled out
KIND         NAME                    CREATED
Deployment   demo                    2025-10-14T15:18:24Z
ReplicaSet   demo-74578c4dc          2026-10-19T15:18:24Z
ReplicaSet   demo-7f9bcd978d         2026-11-18T15:18:25Z
Pod          demo-74578c4dc-kg5hj    2026-10-19T15:20:24Z
Pod          demo-7f9bcd978d-xwlh2   2026-11-18T15:18:25Z

kubectl-create                     2026-10-19T15:18:24Z
kube-controller-manager   status   2026-11-18T15:18:25Z
kubectl-set                        2026-11-18T15:18:25Z
```

O deployment mantém a data de criação. A entrada nova do `kubectl-set` move o "changed" para
hoje, e o rollout cria um ReplicaSet e um pod novos com a data de hoje. O ReplicaSet antigo fica,
com 0 réplicas e 30 dias, como histórico de rollout. O pod antigo da lista está terminando.

O `kubectl scale` não move o "changed": ele escreve pelo subresource `scale`, que a regra acima
ignora.

## 7. Opcional: ver no kubestrata

Com o [kubestrata](https://github.com/kubestrata/kubestrata) instalado:

```sh
kubestrata collect -c kuberito-source --force
kubestrata render -c kuberito-source --open
```

```text
│ CONTEXT         │ STATUS    │ CLUSTER      │ DISTRO    │ VERSION │ RESOURCES │ ERRORS │ TIME │
│ kuberito-source │ collected │ d1f6c4078d11 │ openshift │ v1.37.0 │ 407       │ 0      │ 0.1s │
```

A página abre com o eixo `created`: o `demo` fica na borda do setor `kuberito-tutorial`, depois do
anel de 360 dias, e o painel dele mostra created 2025-10-14 (13 meses), changed hoje e os
managers `kubectl-create` e `kubectl-set`. Troque o eixo para `changed` e ele vai para o centro.

## 8. Limpar

```sh
kubectl delete namespace kuberito-tutorial
```

```text
namespace "kuberito-tutorial" deleted
```

## Observações

- O `kuberito up` recalcula as idades só dos objetos do cenário. Objetos que você cria nos seus
  próprios namespaces mantêm as datas que você deu.
- Os filhos são os ReplicaSets, ReplicationControllers, Jobs e Pods cujos `ownerReferences` levam
  ao objeto, mais os claims dos `volumeClaimTemplates` de um StatefulSet (com a data do
  `--created`) e os volumes ligados a eles (um minuto depois). Outros objetos com owner, como o que
  um operator cria para o seu custom resource, precisam de uma chamada de `age` própria.
- Rodar o `age` de novo no deployment depois de um rollout, como o do passo 6, dá a mesma data de
  rollout a todos os ReplicaSets dele, antigos e novos, e a ordem das revisões se perde. Para
  manter a ordem, dê a data ao deployment antes do rollout. Ou rode o `age` do deployment com
  `--no-children` e depois o do ReplicaSet mais novo (o do passo 6) numa chamada própria, que
  também dá data aos pods dele:

  ```sh
  kuberito age deployment/demo -n kuberito-tutorial --side source --created 400d --changed 10d --no-children
  kuberito age replicaset/demo-7f9bcd978d -n kuberito-tutorial --side source --created 10d
  ```

  O ReplicaSet antigo mantém os 30 dias, e o novo mostra 10.
- Criptografia do etcd em repouso não é suportada; clusters kind não a ativam.
