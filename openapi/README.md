# OpenAPI contracts

Versioned public API contracts for remittance. These are the contracts the
merchant portal, branch portal, mobile-app backend (thin BFF) and, later,
open-API clients build against. Money only ever moves inside core-api; every
path here is a doorway into it.

## Layout

| Path | What |
|---|---|
| `v1/remittance.yaml` | OpenAPI 3.1 contract for remittance v1 |
| `v1/examples/` | Realistic request/response examples referenced from the spec |
| `v1/CHANGELOG.md` | What changed, and when |
| `v1/spec_test.go` | Loads the spec and asserts the invariants below |

## Versioning rules

- **Additive only within v1.** Adding a new optional field, a new endpoint,
  a new enum value, or a new error code is allowed and is not a breaking
  change.
- **Breaking = v2.** Removing a field, renaming a field, changing a field's
  type, changing what a status/error code means, or dropping an endpoint is
  never allowed in v1 — that goes in a new `openapi/v2/` contract so existing
  clients keep building against v1 until they choose to migrate.
- Money amounts stay decimal strings, never floats. Currencies stay ISO 4217.
  Timestamps stay RFC 3339 with an explicit offset. These invariants are
  checked by `v1/spec_test.go`.

## How a change is approved

1. Open a PR against this repo (`remittance-contracts`) targeting `dev`.
2. The change must keep the versioning rules above; `go test ./...` must pass.
3. Both teams (platform and mobile) review the PR.
4. The product owner approves and merges. Only a merged contract may be
   built against — nobody builds against a branch.

## Mock server (for the mobile team)

Prism serves the contract and its examples without a backend:

```bash
npx @stoplight/prism-cli mock openapi/v1/remittance.yaml
```

The mobile team builds screens against this mock first, then points at the
real dev environment once the endpoints exist. (Documented only; nothing
here starts the server as part of a build or test.)
