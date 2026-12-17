# Changelog

All notable changes to the remittance v1 public API contract.

The versioning policy is direction-based: response-side additions and enum
expansions are non-breaking (clients must tolerate unknown response enum
values), while new required inputs, tighter constraints, input enum
additions, and auth tightening are breaking and move to a new major version.
See `../README.md`.

## Unreleased — 2026-12-17

- Add optional `Transfer.consent` with `contentHash`, `hashAlgorithm` and
  ordered `fields`; specify `sha256-canonical-v1` serialization and provide
  a reproducible transfer example and Go SHA-256 test vector.
- Add optional `Recipient.verification` with capability, stored result and
  optional check timestamp. Registration does not imply verification.
- Response-only additions: existing v1 requests and required fields remain
  unchanged.

## 1.1.0 — 2026-12-17

Round-2 revision aligned with the implemented product behaviour. Breaking
changes from the 1.0.0 draft are expected: the contract is re-frozen here.

- Approval is channel-specific and exclusive: `{pin}` (6 digits) for merchant
  and branch-supervisor sessions, `{consentToken}` for the app backend.
- Branch customer consent is its own step before approval:
  `POST /v1/remittance/transfers/{id}/customer-consent` (start) and
  `/customer-consent/verify`, bound to the transfer content hash.
- Session authentication documents the service signature headers
  (`X-CLIENT-KEY`, `X-SIGNATURE`, `X-TIMESTAMP` and the canonical
  `METHOD:path:token:sha256hex(compact(body)):timestamp` recipe). The app
  backend sends `X-Consumer-Subject` and ownership rules are described.
- Branch operations carry `customerPartyId` and distinguish sender, payer,
  funding account (branch float), and acting staff.
- `clientReference`: optional per-account-unique business reference on create,
  usable for timeout recovery via the list/get endpoints.
- The eight user statuses are kept; a `funding` object (HELD/CAPTURED/
  RELEASED/REFUND_TO_CUSTOMER_PENDING/REFUNDED_TO_CUSTOMER) and an
  exhaustive status precedence table are added.
- Transfer detail projection (M5–M8/B2): corridor, service, routing, masked
  sender/recipient, quote snapshot, limits snapshot, statusReason, timeline,
  createdBy/approvedBy, partnerReference, and proof fields.
- `GET /v1/remittance/summary` returns merchant available/held/remaining
  limits and branch float/owed refunds/customer limits.
- Rates and quotes: `routingChannel` selection, arrival estimate, min/max per
  corridor, and quote accept of EITHER `sourceAmount` OR `destinationAmount`.
- Recipients: service-specific required fields, relationship/purpose/
  lastUsedAt, `GET /v1/remittance/reference-data`, corridor
  `accountVerificationSupported`, new version `id`, and initial
  `PENDING_REGISTRATION`.
- KYC: evidence lifecycle for branch registration, per-check results with
  thresholds (liveness ≥ 95, face match ≥ 70), supervisor KYC decision, and
  the B1 read model.
- Cash receipts require `transferId`; receipt retrieval is a separate GET.
- Refunds owed: proposal → supervisor approval → settlement with proof, and
  B3 summaries (cash in drawer, total owed, reasons).
- Payment intents: receipts list, exceptions (late/duplicate/excess/
  unmatched), customer liability and repayment progress, verified repayment
  destination, and multiple receipts.
- Till close: opening cash + receipts − deposits − cash refunds, business
  date, components, and signed discrepancy.
- Event payload schemas per event type; money stays decimal strings.
- Webhook signing: exact canonical string
  `METHOD:PATH:SERVICE_ID:sha256hex(compact(body)):TIMESTAMP`, Base64 HMAC,
  replay window, and event-`id` deduplication (the documented exception from
  `Idempotency-Key`).
- Operation-specific error codes including `CONSENT_EXPIRED`,
  `CONSENT_REUSED`, and `CONSENT_MISMATCH`.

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
