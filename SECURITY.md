# Security

## Scope

kuberito is a local lab. It creates kind clusters on your Docker engine and is not meant for shared
or production environments.

| Area | What kuberito does |
|---|---|
| etcd | published only on `127.0.0.1`, on a free port per cluster; the client certificate is copied to `~/.kuberito/etcd/<side>/` with mode `0600` |
| kubeconfig | written to `~/.kuberito/kubeconfig` (`0600`); `~/.kube/config` is never read or written |
| Secrets in the scenario | fake values only (`kuberito-demo-not-a-secret`, AWS account `000000000000`) |
| Other clusters | kuberito talks only to the clusters it created (`kuberito-source`, `kuberito-target`) |

## Reporting a vulnerability

Use GitHub's private vulnerability reporting on this repository (**Security** → **Report a
vulnerability**). Do not open a public issue for a security problem. You will get an answer within
7 days.
