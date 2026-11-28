# Tutorial: backdate a deployment

[Português](tutorial-backdate.pt-BR.md)

In about five minutes you create a deployment in the lab, give it a creation date 400 days ago
and a last change 30 days ago, and then watch a real change move the "changed" time. The outputs
below come from a real run on the lab, abbreviated; your names and dates will differ.

You need a clone of this repository, `kubectl` and kuberito v0.2.0 or later (`kuberito age` is not
in v0.1.0); with Go 1.27 you can also build it from `main`.

## 1. Start the lab

```sh
make build && export PATH="$PWD/bin:$PATH"
kuberito up                  # skip it if the lab is already running: check with `kuberito status`
eval "$(kuberito env)"       # KUBECONFIG=~/.kuberito/kubeconfig in this shell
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

The current context is `kuberito-source`, so the commands below run there.

## 2. Create a deployment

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

## 3. Look at the ages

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

Everything was created a second ago, as on any new cluster.

## 4. Backdate it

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

`age` followed the owner chain from the deployment to its ReplicaSet and pod. The deployment
gets `--created`. Its children get the rollout time, which is `--changed` when you give it and
`--created` otherwise. Pods are dated two minutes after the rollout, so the pod shows 29 days.
`BEFORE` is the age before the command, and `CHECK` says the date was read back through the API.
The command exits with a non-zero code when a planned date is not visible.

Times accept `<N>d` and `<N>h` (ago, up to 36500 days), `YYYY-MM-DD` (midnight UTC) and
RFC3339; dates must be from 1970-01-01 on. Use `--no-children` to age only the object and
`--format json` for scripts.

## 5. See the new ages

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

The "changed" time is the newest `managedFields` entry outside the `status` subresource, the
same rule kubestrata uses: controllers write status all the time, and counting it would make
every object look recent. Here `kubectl-create` is the only such entry, so it carries the change
time, and `creationTimestamp` keeps the creation.

### Why this needs etcd

The API server sets `metadata.creationTimestamp` when it creates an object and keeps the stored
value on every update, whatever the client sends, so no `kubectl` or API call can backdate an
object. kuberito rewrites the stored object in the cluster's etcd with the API server's etcd
client certificate, and the API server picks up the new value from its etcd watch at once.

`age` works only on the two lab clusters, through the lab kubeconfig and the etcd certificates
that `up` recorded. It refuses an API server outside the loopback address, and it compares the UID
of the `kube-system` namespace in etcd and in the API before writing anything.

## 6. Make a real change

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

The deployment keeps its creation date. The new `kubectl-set` entry moves its "changed" time to
today, and the rollout creates a new ReplicaSet and pod dated today. The old ReplicaSet stays, at 0
replicas and 30 days old, as rollout history. The old pod in the list is shutting down.

`kubectl scale` does not move the "changed" time: it writes through the `scale` subresource,
which the rule above ignores.

## 7. Optional: view it with kubestrata

With [kubestrata](https://github.com/kubestrata/kubestrata) installed:

```sh
kubestrata collect -c kuberito-source --force
kubestrata render -c kuberito-source --open
```

```text
│ CONTEXT         │ STATUS    │ CLUSTER      │ DISTRO    │ VERSION │ RESOURCES │ ERRORS │ TIME │
│ kuberito-source │ collected │ d1f6c4078d11 │ openshift │ v1.37.0 │ 407       │ 0      │ 0.1s │
```

The page opens with the `created` axis: `demo` sits at the edge of the `kuberito-tutorial`
sector, past the 360-day ring, and its panel shows created 2025-10-14 (13 months), changed today,
and the managers `kubectl-create` and `kubectl-set`. Switch the axis to `changed` and it moves to
the center.

## 8. Clean up

```sh
kubectl delete namespace kuberito-tutorial
```

```text
namespace "kuberito-tutorial" deleted
```

## Notes

- `kuberito up` recomputes the ages of the scenario objects only. Objects you create in your own
  namespaces keep the dates you gave them.
- Children are the ReplicaSets, ReplicationControllers, Jobs and Pods whose `ownerReferences`
  lead to the object, plus the claims of a StatefulSet's `volumeClaimTemplates` (dated
  `--created`) and their bound volumes (one minute later). Other owned objects, such as what an
  operator creates for its custom resource, need their own `age` call.
- Running `age` on the deployment again after a rollout, such as the one in step 6, gives all its
  ReplicaSets, old and new, the same rollout date, so the order of the revisions is lost. To keep
  it, age the deployment before you roll it out. Or age the deployment with `--no-children`, then
  age the newest ReplicaSet (the one from step 6) in its own call, which also dates its pods:

  ```sh
  kuberito age deployment/demo -n kuberito-tutorial --side source --created 400d --changed 10d --no-children
  kuberito age replicaset/demo-7f9bcd978d -n kuberito-tutorial --side source --created 10d
  ```

  The old ReplicaSet keeps its 30 days, and the new one shows 10.
- etcd encryption at rest is not supported; kind clusters do not enable it.
