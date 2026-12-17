# Changelog

All notable changes to the remittance v1 public API contract.

The versioning policy is additive-only within v1: a breaking change moves to
a new major version (`openapi/v2/`). See `../README.md`.

## 1.0.0 — 2026-12-17 (draft)

Initial draft, frozen at checkpoint 1 after review by both teams.

- Consumer: parties, versioned KYC, `GET /v1/consumer/me` (level, limits,
  remaining limits).
- Remittance: corridors, indicative rates, locked quotes (approve-by and
  send-by deadlines, split amounts), versioned recipients, transfer
  create/get/list/approve/cancel.
- Payment intents: one-time virtual accounts bound to a single transfer.
- Events: ordered cursor feed (`GET /v1/events?after=`) to recover lost
  webhooks.
- Webhook: signed `transfer.updated`.
- Branch: masked customer search/register, cash receipts, refunds owed,
  daily till close.
- Cross-cutting: `Idempotency-Key` on every mutating request, decimal-string
  money, ISO 4217 currencies, RFC 3339 timestamps with offset, stable error
  `code` + `retryable`, the eight user-facing transfer statuses.
