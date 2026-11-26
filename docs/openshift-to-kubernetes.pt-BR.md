# OpenShift para Kubernetes: no que cada objeto do lab se transforma

[English](openshift-to-kubernetes.md)

O `kuberito-source` simula os objetos OpenShift que a maioria dos times encontra ao sair do
OpenShift. Esta página relaciona cada um ao equivalente usual no Kubernetes e mostra onde olhar no
lab. Os tipos OpenShift do lab são CRDs sem schema com o grupo, a versão e o kind reais, sem os
controllers do OpenShift.

| OpenShift | Equivalente no Kubernetes | O que muda | No lab |
|---|---|---|---|
| Project (namespace + `openshift.io/requester`, `openshift.io/display-name`) | Namespace com labels de dono (`team`) | a annotation de requester deixa de ser o registro de dono; use labels que suas ferramentas leem | `kubectl get ns -o yaml` no source |
| DeploymentConfig (`apps.openshift.io/v1`, deprecado desde o OpenShift 4.14) | Deployment | os rollouts viram ReplicaSets em vez de ReplicationControllers; lifecycle hooks viram init containers, Jobs ou hooks de rollout | `legacy-portal/portal`, `legacy-portal/batch-legacy` |
| ReplicationController `<dc>-<n>` criado pelo deployer | ReplicaSet criado pelo controller do Deployment | o histórico de revisões passa para o Deployment | `kubectl -n legacy-portal get rc,pods` |
| Trigger `ConfigChange` do DeploymentConfig | rollout nativo do Deployment ao mudar o template | nada a configurar | `spec.triggers` dos DCs |
| Trigger `ImageChange` + ImageStream | tag ou digest da imagem no Git, atualizado por CI ou image updater | os rollouts seguem o Git, não o registry | ImageStream `legacy-portal/portal` |
| Route (`route.openshift.io/v1`) | Ingress, ou HTTPRoute da Gateway API | `spec.host` vira hostname da rota; a terminação TLS `edge` passa para o Ingress ou para o listener do Gateway; certificados embutidos em `spec.tls` passam para Secrets | `auth/sso`, `legacy-portal/portal` (source) e os HTTPRoutes (target) |
| Registry interno (`image-registry.openshift-image-registry.svc:5000`) | registry externo (ECR, Harbor, GHCR) | as imagens são publicadas e baixadas pela referência completa | imagem de `legacy-portal/portal` |
| Secret de token de service account | tokens projetados de curta duração; identidade de nuvem (IRSA, Pod Identity) | Secrets de token de longa duração viram débito de migração | `legacy-portal/portal-token` |

## Experimente

```sh
eval "$(kuberito env)"
kubectl --context kuberito-source -n legacy-portal get dc,rc,pods,route,imagestream
kubectl --context kuberito-source -n auth get route sso -o yaml
kubectl --context kuberito-target -n auth get httproute sso -o yaml
```

Com o [kubestrata](https://github.com/kubestrata/kubestrata), `kubestrata collect -c kuberito-source`
mostra o source como `openshift` (sinais `group route.openshift.io`, `providerID kind://`) e marca
os DeploymentConfigs e os Ingresses `nginx` como fim de vida.
