# Autocomplete Controller

A dirt simple Kubernetes controller that discovers hostnames from **Services**,
**Ingresses**, and **HTTPRoutes** and serves a browser [OpenSearch] provider for
address-bar autocomplete. Essentially a poor-man's autocomplete for
external-dns.

Not very scalable in its design, but sorta convenient on homelab-scale clusters.

[OpenSearch]: https://developer.mozilla.org/en-US/docs/Web/XML/Guides/OpenSearch

## Developing

```bash
mise trust
mise install
mise exec -- pre-commit install --install-hooks
```

```bash
mise run run -- --kubeconfig=$HOME/.kube/config --public-base-url=http://localhost:8080
```

Pre-commit will yell at you (or your agent) if you do something wrong.

## How to use

**Firefox:** add `/opensearch.xml` as a search engine.

**Brave / Chromium:** do not add the engine manually otherwise suggestions won't
work. Open `/` so the browser can discover OpenSearch (including suggestions),
go to
`Settings > Search Engine > Manage search engines and site search > Inactive shortcuts`
and find your instance. Click `Activate` to enable it as a **site search**
engine (assign a keyword/alias if you like). This allows you to do
`@alias <space>` then type your query to get suggestion in the Omnibox.

Be wary that for the suggestion behaviour to work you also need to enable:

- **Brave:** Settings → Search engine → **Improve search suggestions**
- **Chrome:** Settings → Sync and Google services → **Autocomplete searches and
  URLs** (wording varies by version)
