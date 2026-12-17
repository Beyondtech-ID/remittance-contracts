# SERVER-GAPS — round 2

Server behaviour is the reference implementation at
`/Users/lewi/Projects/Playground/adisena/work/core-api-remv2`. The contract
(`remittance.yaml`) is the source of truth; where the server is wrong or
missing a capability, the contract describes the intended behaviour and this
file lists the server change required. One line per gap.

## Gaps to close in core-api-remv2

- `POST /v1/remittance/transfers/{id}/approve` must accept exclusive `{pin}` for merchant/branch-supervisor sessions and reject `{consentToken}` — `internal/remittance/http/handler.go`, `internal/remittance/http/branch.go`, `internal/remittance/http/contract.go`.
- Branch approve must validate a 6-digit supervisor PIN (not parse `consentToken` as a UUID) — `internal/remittance/http/branch.go`.
- App backend must resolve `X-Consumer-Subject` to a party via identity links and enforce per-party ownership on me/recipients/quotes/transfers — `internal/init/remittance.go` auth middleware (subject-to-party lookup).
- Branch sessions must be allowed into corridors, rates, quotes, recipients, and transfer list/get/cancel (currently `403 CHANNEL_NOT_ALLOWED`) — `internal/remittance/http/branch.go`.
- Quote, recipient, and transfer create for branch must accept and bind `customerPartyId` — `internal/remittance/http/branch.go`, `internal/remittance/http/contract.go`.
- Transfer create must persist an optional per-account-unique `clientReference` and allow lookup by it in list/get (today it is the UUID and lookup parses UUIDs only) — `internal/remittance/http/contract.go`, `internal/remittance/http/handler.go`.
- Transfer responses must expose the `funding` object and derive the eight statuses from the documented precedence table — `internal/remittance/http/contract.go`.
- Transfer detail must return corridor, service, routing, masked sender/recipient, quote snapshot, limits snapshot, statusReason, timeline, createdBy/approvedBy, partnerReference, and proofs (today only id/reference/status/channel/amounts/timestamps) — `internal/remittance/http/contract.go` `transferView`.
- Add `GET /v1/remittance/summary` for merchant balances/held/limits and branch float/owed refunds/customer limits — new handler in `internal/remittance/http` + store query.
- Rates and quotes must support `routingChannel` selection, corridor arrival estimate and min/max, and quote receive-mode (`destinationAmount`) — `internal/remittance/http/handler.go`, `internal/remittance/http/contract.go`.
- Recipients must expose relationship/purposeCode/lastUsedAt, enforce service-specific `creditParty` fields, return a NEW version `id` on update, and start `PENDING_REGISTRATION` — `internal/remittance/http/handler.go`, `internal/remittance/store/portal.go`.
- Add `GET /v1/remittance/reference-data?type=purpose|relationship|bank` and corridor `accountVerificationSupported` — `internal/remittance/http/handler.go`, `internal/remittance/store/portal.go`.
- Branch customer registration must require DOB + ID_CARD_PHOTO + FACE_PHOTO, answer `otpChallengeId`, and verify the OTP against that challenge in a second stage — `internal/remittance/http/branch.go`, `internal/remittance/store/branch_kyc.go`.
- Add supervisor KYC decision (`POST /v1/branch/customers/{id}/kyc-decision`) and the B1 read model (name, kycLevel, kycExpiresAt, checks with thresholds, kycDecision) — `internal/remittance/http/branch.go`, `internal/remittance/store/branch_kyc.go`.
- Cash receipts: `transferId` must be REQUIRED and its total must equal the transfer total; drop the ignored `customerConfirmation` field — `internal/remittance/http/branch.go`.
- Add refund proposal → supervisor approval → settlement-with-proof operations and B3 summaries (cashInDrawer, totalOwed, reasonTotals) — `internal/remittance/http/branch.go`, `internal/remittance/store/branch_cash.go`.
- Payment intents must model multiple receipts, exceptions (late/duplicate/excess/unmatched), customer liability with repayment progress, and a verified repayment destination — `internal/remittance/store/portal.go`, `internal/remittance/http/handler.go`.
- Till close must compute openingCash + receiptsTotal − bankDeposit − cashRefunds, return business date and components, and expose a SIGNED discrepancy — `internal/remittance/http/branch.go`, `internal/remittance/store/branch_cash.go`.
- Webhook signing must use the canonical `METHOD:PATH:SERVICE_ID:sha256hex(compact(body)):TIMESTAMP` with Base64 HMAC headers and deduplicate by event `id` (today it signs `callersign` headers and lacks event-id dedupe) — `internal/remittance/store/webhook.go`, `internal/init/remittance.go`.
- Distinguish `CONSENT_EXPIRED` / `CONSENT_REUSED` / `CONSENT_MISMATCH` (today collapsed into `CONSENT_INVALID`) and return the operation-specific error codes the contract lists — `internal/remittance/http/handler.go`, `internal/remittance/http/branch.go`.
- Merchant sessions already receive `GET /v1/events` — keep it; no server change (contract now documents merchant access) — `internal/remittance/http/routes.go`.
