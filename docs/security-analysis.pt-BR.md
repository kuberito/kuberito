# Análise de segurança

[English](security-analysis.md)

Esta página lista as verificações de segurança que rodam no kuberito, como repeti-las numa release
baixada e todos os achados até agora, com o que foi feito em cada um. O que o kuberito toca e como
reportar uma vulnerabilidade estão no [SECURITY.md](../SECURITY.md).

Os resultados abaixo têm data. As verificações continuam rodando no CI, e a aba **Security** do
repositório mostra os alertas abertos agora.

## Verificações

| Verificação | Encontra | Roda | Bloqueia |
|---|---|---|---|
| [`govulncheck`](https://go.dev/doc/security/vuln/) v1.10.0 ([`security.yml`](../.github/workflows/security.yml)) | vulnerabilidades conhecidas da base de vulnerabilidades do Go, na biblioteca padrão e nos módulos, que o código do kuberito alcança (grafo de chamadas) | todo pull request, todo push na `main`, semanal | sim, em qualquer vulnerabilidade alcançável |
| [`zizmor`](https://docs.zizmor.sh/) 1.33.1 ([`security.yml`](../.github/workflows/security.yml)) | fraquezas de GitHub Actions: permissões, gatilhos perigosos, injeção de template, arquivos de ambiente, actions sem pin | todo pull request, todo push na `main`, semanal | sim, em qualquer achado |
| CodeQL (configuração do repositório, setup padrão) | análise estática do código Go e dos workflows | todo pull request, todo push na `main`, semanal, depois de ligado | alertas no pull request e em **Security** |
| Alertas e security updates do Dependabot | avisos para os módulos do `go.mod` e para as actions | contínuo, depois de ligado | abre um pull request com a correção |
| Atualizações de versão do Dependabot ([`dependabot.yml`](../.github/dependabot.yml)) | módulos mais novos (Kubernetes e `golang.org/x` agrupados) e actions | semanal | abre um pull request |
| Secret scanning e push protection | credenciais commitadas no repositório | em todo push, depois de ligado | push com segredo detectado é recusado |
| `go vet`, `staticcheck` ([`ci.yml`](../.github/workflows/ci.yml)) | padrões de bug | todo pull request, todo push na `main` | sim |
| [`install-smoke.yml`](../.github/workflows/install-smoke.yml) | o binário instalado informa a versão e mantém seus arquivos sob o diretório do lab, nunca em `~/.kube` | depois de toda release, semanal | sim |
| [gitleaks](https://github.com/gitleaks/gitleaks) v8.30.1, à mão | segredos em todo o histórico do git | antes de o repositório ficar público | — |

CodeQL, alertas do Dependabot e secret scanning são configurações do repositório: são ligados
quando o repositório fica público.

Os achados da biblioteca padrão dependem da versão do Go que gera o binário, que é a linha `go` do
[`go.mod`](../go.mod) (o workflow de release lê essa linha). Um aviso novo do Go faz o `govulncheck`
semanal falhar mesmo sem mudança aqui; a correção é subir o toolchain e publicar uma release.

## Cadeia de suprimentos

- Toda action é fixada por SHA de commit. Os workflows usam `contents: read` por padrão; só o job
  de release (`contents: write`, `id-token: write`) e o job que dispara o install smoke
  (`actions: write`) recebem mais.
- Os pacotes da release são gerados com `CGO_ENABLED=0`, `-trimpath` e metadados de arquivo fixos.
  O `checksums.txt` é assinado com cosign keyless (Sigstore, OIDC do GitHub); o README mostra como
  verificar um pacote. Enquanto o repositório era privado a assinatura era pulada, porque o log de
  transparência do Sigstore é público: a v0.1.0 não tem assinatura. Agora o workflow de release
  falha num repositório privado em vez de publicar uma release sem assinatura.
- Os wheels do PyPI (a partir da v0.2.1) trazem o binário do pacote assinado e são
  publicados por Trusted Publishing com attestations PEP 740, depois que o workflow confere a
  assinatura cosign: `uvx pypi-attestations verify pypi --repository https://github.com/kuberito/kuberito
  pypi:<nome do wheel>` confere um.
- A fórmula do Homebrew fixa cada pacote pelo `sha256`. O workflow de release atualiza o
  [kuberito/homebrew-tap](https://github.com/kuberito/homebrew-tap) com uma deploy key que só pode
  escrever naquele repositório.
- A imagem do node do kind é fixada por digest no código (`internal/lab`).

## Repetir as verificações numa release

```sh
v=0.2.1
gh release download "v${v}" -R kuberito/kuberito -p "kuberito_${v}_linux_amd64.tar.gz"
tar -xzf "kuberito_${v}_linux_amd64.tar.gz" kuberito
go version kuberito                                     # toolchain Go que gerou o binário
go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 -mode binary ./kuberito
```

A partir de um clone, `go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 -show verbose ./...`
também lista vulnerabilidades em módulos que o código não chama, e
`go run github.com/zricethezav/gitleaks/v8@v8.30.1 git --redact .` varre o histórico.

## Achados

### 2026-12-31, `main` em `e384815` (depois da v0.2.1)

| Ferramenta | Achado | Resultado |
|---|---|---|
| `govulncheck` | 4 vulnerabilidades alcançáveis com Go 1.27.4 e `golang.org/x/net` v0.62.0, publicadas em 2026-12-08: GO-2026-7052 (CVE-2026-97047, cliente HTTP/2 na biblioteca padrão e no `golang.org/x/net/http2`, alcançado a partir de `internal/seed` pelo cliente dinâmico do client-go), GO-2026-7051 (CVE-2026-97044, processamento de IDNA em `net/http` e `golang.org/x/net`), GO-2026-7049 (CVE-2026-97053, pool de conexões HTTP/2 via proxy HTTPS em `net/http`), GO-2026-7038 (CVE-2026-97050, erros de decodificação do `encoding/json`). A execução semanal falha a partir de 2026-12-15 | corrigido para a v0.2.2: gerada com Go 1.27.5 e `golang.org/x/net` v0.64.0. Só o Go 1.27.5 ainda deixa a GO-2026-7051 alcançável pelo `golang.org/x/net` v0.62.0, então as duas mudanças são necessárias |
| `govulncheck` | mais 2 na biblioteca padrão, que o código não alcança: GO-2026-7039 (CVE-2026-97049, `mime/multipart`), GO-2026-7037 (CVE-2026-97048, parsing de media type) | corrigido para a v0.2.2 pelo Go 1.27.5; o `-show verbose` não mostra nenhuma |

A v0.2.1 e as anteriores foram geradas com Go 1.27.4 ou mais antigo e carregam as vulnerabilidades
alcançáveis acima. Atualize para a v0.2.2.

### 2026-11-27, `main` em `05604cb` (depois da v0.1.0), antes de ficar público

| Ferramenta | Achado | Resultado |
|---|---|---|
| `govulncheck` | 10 vulnerabilidades da biblioteca padrão alcançáveis com Go 1.27.1, em `net/http`, no cliente HTTP/2, `crypto/tls`, `crypto/x509` e `net/textproto`: GO-2026-6859, GO-2026-6809, GO-2026-6617, GO-2026-6613, GO-2026-6611, GO-2026-6610, GO-2026-6608, GO-2026-6607, GO-2026-6605, GO-2026-6603. Corrigidas do Go 1.27.2 ao 1.27.4 | corrigido para a próxima release: gerada com Go 1.27.4 |
| `govulncheck` | mais 5 na biblioteca padrão e 2 no `golang.org/x/net` v0.61.0 (GO-2026-6866, GO-2026-6860), que o código não alcança | corrigido para a próxima release: Go 1.27.4, `golang.org/x/net` v0.62.0; o `-show verbose` não mostra nenhuma |
| gitleaks v8.30.1 (`git --redact`, todas as refs) | nenhum segredo nos 6 commits | — |
| revisão do histórico (endereços de e-mail, hosts, URLs, kubeconfigs, chaves, tokens) | um endereço de autor, o público do mantenedor; só URLs públicas (`github.com`, `orbstack.dev`) e literais de teste (`127.0.0.1`, `10.0.0.1`, `example.com`); nenhum kubeconfig nem material de chave. O `AGENTS.md` cita o caminho local do mantenedor para o repositório de planejamento do projeto | mantido: o mesmo ponteiro está no repositório público do kubestrata |
| `zizmor` | nenhum achado nos workflows da próxima release | — |

A v0.1.0 foi gerada com Go 1.27.1 e carrega as vulnerabilidades da biblioteca padrão acima; também
não tem assinatura. Atualize para a próxima release.
