# Autocomplete Controller

A dirt simple Kubernetes controller that discovers hostnames from **Services**,
**Ingresses**, and **HTTPRoutes** (external-dns-style) and serves a browser
[OpenSearch](https://developer.mozilla.org/en-US/docs/Web/XML/Guides/OpenSearch)
provider for address-bar autocomplete.

Not very scalable, but sorta convenient on homelab-scale clusters.

## Requirements

- [Mise](https://mise.jdx.dev/) (manages Go **1.26.5**, golangci-lint, gofumpt,
  goimports, pre-commit, cocogitto, and Node for Prettier)
- Access to a Kubernetes cluster (kubeconfig or in-cluster)

```bash
mise trust
mise install
mise exec -- pre-commit install --install-hooks
```

## Develop

```bash
mise run build
mise run test
mise run vet
mise run fmt
mise run lint
mise run pre-commit
mise run run -- --kubeconfig=$HOME/.kube/config --public-base-url=http://localhost:8080
```

Commit messages must follow
[Conventional Commits](https://www.conventionalcommits.org/)
(`type(scope): subject`). Hooks also format Markdown with Prettier (`printWidth`
80, `proseWrap` always) and scan for secrets via
[detect-secrets](https://github.com/Yelp/detect-secrets).

## Release

[cocogitto](https://docs.cocogitto.io/) runs on pushes to `main` (after tests)
via GitHub Actions. Versions and GitHub Releases are derived from conventional
commits (`fix` → patch, `feat` → minor, `BREAKING CHANGE` → major). Tags are
`vX.Y.Z`; release notes are generated at publish time (no committed changelog).

Local dry-run (needs commit history / tags):

```bash
mise run release
```

## HTTP API

| Path                   | Description                                          |
| ---------------------- | ---------------------------------------------------- |
| `/`                    | HTML landing page with OpenSearch discovery `<link>` |
| `/opensearch.xml`      | OpenSearch description document                      |
| `/suggest?q=`          | Suggestions JSON (`application/x-suggestions+json`)  |
| `/search?q=`           | Redirect to `https://{matched-host}`                 |
| `/metrics`             | Prometheus metrics (VictoriaMetrics)                 |
| `/healthz` / `/readyz` | Liveness / readiness                                 |

**Firefox:** add `/opensearch.xml` as a search engine.

**Brave / Chromium:** do not add the engine manually (no Suggestions URL in the
UI). Open `/` so the browser can discover OpenSearch (including suggestions),
then enable it as a **site search** engine (assign a keyword/alias if you like).
Omnibox suggestions work in site-search / keyword mode; you do not need to make
it the default search engine.

Also enable search suggestions in the browser:

- **Brave:** Settings → Search engine → **Improve search suggestions**
- **Chrome:** Settings → Sync and Google services → **Autocomplete searches and
  URLs** (wording varies by version)

## Deploy

Helm (recommended):

```bash
helm install autocomplete-controller ./charts/autocomplete-controller \
  --namespace autocomplete-system --create-namespace
```

Security contexts default to Talos-friendly settings that satisfy PSA
`restricted` (Talos enforces `baseline` and warns on `restricted`): non-root
UID/GID `65532`, `seccompProfile: RuntimeDefault`,
`allowPrivilegeEscalation: false`, `capabilities.drop: [ALL]`, and
`readOnlyRootFilesystem: true`.

Raw manifests remain under [deploy/](deploy/) (RBAC, Deployment, Service, and
example Ingress/HTTPRoute). The image is
`ghcr.io/avanier/autocomplete-controller:latest`.
