# OpenShift to Kubernetes: what each lab object becomes

[Português](openshift-to-kubernetes.pt-BR.md)

`kuberito-source` simulates the OpenShift objects most teams find when they leave OpenShift.
This page maps each one to its usual Kubernetes counterpart and shows where to look in the lab.
The OpenShift types in the lab are schemaless CRDs with the real group, version and kind, without
OpenShift controllers.

| OpenShift | Kubernetes counterpart | What changes | In the lab |
|---|---|---|---|
| Project (namespace + `openshift.io/requester`, `openshift.io/display-name`) | Namespace with ownership labels (`team`) | the requester annotation stops being the owner record; use labels your tools read | `kubectl get ns -o yaml` on the source |
| DeploymentConfig (`apps.openshift.io/v1`, deprecated since OpenShift 4.14) | Deployment | rollouts become ReplicaSets instead of ReplicationControllers; lifecycle hooks become init containers, Jobs or rollout hooks | `legacy-portal/portal`, `legacy-portal/batch-legacy` |
| ReplicationController `<dc>-<n>` created by the deployer | ReplicaSet created by the Deployment controller | revision history moves to the Deployment | `kubectl -n legacy-portal get rc,pods` |
| DeploymentConfig trigger `ConfigChange` | built-in Deployment rollout on template change | nothing to configure | `spec.triggers` of the DCs |
| DeploymentConfig trigger `ImageChange` + ImageStream | image tag or digest in Git, updated by CI or an image updater | rollouts follow Git, not the registry | `legacy-portal/portal` ImageStream |
| Route (`route.openshift.io/v1`) | Ingress, or Gateway API HTTPRoute | `spec.host` becomes a hostname of the route; TLS `edge` termination moves to the Ingress or Gateway listener; certificates embedded in `spec.tls` move to Secrets | `auth/sso`, `legacy-portal/portal` (source) and their HTTPRoutes (target) |
| Internal image registry (`image-registry.openshift-image-registry.svc:5000`) | external registry (ECR, Harbor, GHCR) | images are pushed and pulled by full reference | image of `legacy-portal/portal` |
| Service account token Secret | projected, short-lived tokens; cloud identity (IRSA, Pod Identity) | long-lived token Secrets become a migration debt | `legacy-portal/portal-token` |

## Try it

```sh
eval "$(kuberito env)"
kubectl --context kuberito-source -n legacy-portal get dc,rc,pods,route,imagestream
kubectl --context kuberito-source -n auth get route sso -o yaml
kubectl --context kuberito-target -n auth get httproute sso -o yaml
```

With [kubestrata](https://github.com/kubestrata/kubestrata), `kubestrata collect -c kuberito-source`
reports the source as `openshift` (signals `group route.openshift.io`, `providerID kind://`) and
flags DeploymentConfigs and `nginx` Ingresses as end of life.
