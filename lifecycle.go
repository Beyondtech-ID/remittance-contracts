package remittance

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Transaction lifecycle contract between core-api and remittance-core
// (approve, reject, refund, refund/confirm, detail). Ported from
// remittance-core internal/shared/dto/transaction_lifecycle.go so both
// sides bind the same structs. Money movement on merchant_balances stays in
// core-api: core debits before approve and credits before refund/confirm,
// then hands remittance-core the finished references.

// Path* for the lifecycle surface, relative to remittance-core's BaseURL.
// They mirror internal/controller/routes.go in remittance-core.
const (
	PathTransactionApprove       = "/v1.0/transactions/approve"
	PathTransactionReject        = "/v1.0/transactions/reject"
	PathTransactionRefund        = "/v1.0/transactions/refund"
	PathTransactionRefundConfirm = "/v1.0/transactions/refund/confirm"
	PathTransactionDetail        = "/v1.0/transactions/detail"
)

// Lifecycle error codes, in remittance-core's own "RM_*" shape (sent in the
// error body as error_code), not the "RM-1000x" shape of the backbone codes.
const (
	// CodeRequestConflict: the request conflicts with the transaction's
	// current state (already decided, not refund-eligible, refund/confirm
	// before refund, ...). Check status via detail before retrying.
	CodeRequestConflict Code = "RM_REQUEST_CONFLICT"
	// CodeRefundMismatch: refund/confirm carried a balance_id or
	// amount_credited that does not match remittance-core's record. The
	// refund stays CREDITING for an operator to resolve.
	CodeRefundMismatch Code = "RM_REFUND_MISMATCH"
	// CodeAmountMismatch: approve amount_debited != quote.total; never auto-retry, alert an operator.
	CodeAmountMismatch Code = "RM_AMOUNT_MISMATCH"
	// CodeQuoteExpired: approve arrived after the approval deadline or the
	// quote's expiry, so the transaction expired instead of being approved.
	// remittance-core records no debit for it; the debit core-api made
	// before approve is core-api's to reverse.
	CodeQuoteExpired Code = "RM_QUOTE_EXPIRED"
)

// MerchantRefundStatus is remittance-core's merchant_refund_status. It only
// moves forward: NONE -> PENDING -> CREDITING -> SUCCESS. CREDITING never
// goes back to PENDING, otherwise a second refund could credit again.
type MerchantRefundStatus string

const (
	MerchantRefundStatusNone      MerchantRefundStatus = "NONE"
	MerchantRefundStatusPending   MerchantRefundStatus = "PENDING"
	MerchantRefundStatusCrediting MerchantRefundStatus = "CREDITING"
	MerchantRefundStatusSuccess   MerchantRefundStatus = "SUCCESS"
)

// RequesterData is the requester identity core-api appends to every
// internal request body (core-api stays the auth gateway). Same JSON shape
// as remittance-core's dto.RequesterData.
//
// MerchantUUID and UserUUID are only required on transaction endpoints.
// Validate on the requests below does not check the requester:
// remittance-core checks it itself and answers RM_NOT_ALLOWED when the
// identity an endpoint needs is missing.
type RequesterData struct {
	Name  string `json:"name" validate:"required"`
	Email string `json:"email" validate:"required"`
	Role  string `json:"role" validate:"required"`

	MerchantUUID string `json:"merchantUuid,omitempty"`
	UserUUID     string `json:"userUuid,omitempty"`
}

// TransactionDecisionRequest is the body of approve and reject. On approve,
// core-api has already debited the merchant and sends the debit reference:
// BalanceID, DebitedAt and AmountDebited. AmountDebited is a decimal string
// in the same format as quote.total in the detail response (principal +
// transfer fee + admin fee); remittance-core rejects it if it differs from
// quote.total.
type TransactionDecisionRequest struct {
	TransactionID string     `json:"transaction_id"`
	Approve       bool       `json:"approve"`
	Reason        string     `json:"reason"`
	BalanceID     *uint64    `json:"balance_id,omitempty"`
	DebitedAt     *time.Time `json:"debited_at,omitempty"`
	AmountDebited string     `json:"amount_debited,omitempty"`

	Requester RequesterData `json:"requesterData"`
}

// Validate trims Reason in place, then measures it in characters: the
// column is varchar(500), which Postgres also counts in characters.
func (p *TransactionDecisionRequest) Validate() error {
	if p != nil {
		p.Reason = strings.TrimSpace(p.Reason)
	}
	if p == nil || !validUUID(p.TransactionID) || utf8.RuneCountInString(p.Reason) > 500 {
		return errors.New("transaction_id is required; reason maximum is 500 characters")
	}
	if !p.Approve && p.Reason == "" {
		return errors.New("A rejection reason is required")
	}
	if p.Approve && (p.BalanceID == nil || p.DebitedAt == nil) {
		return errors.New("Approved decision requires balance_id and debited_at from core")
	}
	// 0 is never a merchant balance id; remittance-core rejects it too.
	if p.Approve && *p.BalanceID == 0 {
		return errors.New("Approved decision requires a positive balance_id")
	}
	if p.Approve && p.DebitedAt.IsZero() {
		return errors.New("Approved decision requires a non-zero debited_at")
	}
	if p.Approve && !positiveDecimal(p.AmountDebited) {
		return errors.New("Approved decision requires a positive decimal amount_debited")
	}
	return nil
}

// TransactionRefundRequest is the body of refund. remittance-core moves
// merchant_refund_status PENDING -> CREDITING and answers with the amount
// core-api must credit back.
type TransactionRefundRequest struct {
	TransactionID string `json:"transaction_id"`

	Requester RequesterData `json:"requesterData"`
}

func (p *TransactionRefundRequest) Validate() error {
	if p == nil || !validUUID(p.TransactionID) {
		return errors.New("transaction_id is required")
	}
	return nil
}

// TransactionRefundResponse is the subset of remittance-core's transaction
// body that core-api needs back from refund. RefundAmount uses the same
// decimal-string format as quote.total and is what core-api credits and
// later echoes as AmountCredited.
type TransactionRefundResponse struct {
	TransactionID        string               `json:"transaction_id"`
	MerchantRefundStatus MerchantRefundStatus `json:"merchant_refund_status"`
	RefundedAt           *time.Time           `json:"refunded_at,omitempty"`
	RefundAmount         string               `json:"refund_amount"`
}

// TransactionRefundConfirmRequest is the body of refund/confirm, sent after
// core-api has credited the merchant. remittance-core checks BalanceID and
// AmountCredited against its record, then moves CREDITING -> SUCCESS.
type TransactionRefundConfirmRequest struct {
	TransactionID  string     `json:"transaction_id"`
	BalanceID      *uint64    `json:"balance_id"`
	AmountCredited string     `json:"amount_credited"`
	CreditedAt     *time.Time `json:"credited_at"`

	Requester RequesterData `json:"requesterData"`
}

func (p *TransactionRefundConfirmRequest) Validate() error {
	if p == nil || !validUUID(p.TransactionID) {
		return errors.New("transaction_id is required")
	}
	if p.BalanceID == nil || p.CreditedAt == nil {
		return errors.New("Refund confirm requires balance_id and credited_at from core")
	}
	if *p.BalanceID == 0 {
		return errors.New("Refund confirm requires a positive balance_id")
	}
	if p.CreditedAt.IsZero() {
		return errors.New("Refund confirm requires a non-zero credited_at")
	}
	if !positiveDecimal(p.AmountCredited) {
		return errors.New("Refund confirm requires a positive decimal amount_credited")
	}
	return nil
}

var (
	uuidPattern    = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	decimalPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)
)

// validUUID accepts the canonical 36-char form only and rejects the nil UUID.
func validUUID(s string) bool {
	return uuidPattern.MatchString(s) && s != "00000000-0000-0000-0000-000000000000"
}

// positiveDecimal matches what shopspring decimal.Decimal marshals to
// (plain notation, no sign, no exponent) and rejects zero. The length cap
// keeps absurd input out: quote.total is numeric(17,2), 18 characters at most.
func positiveDecimal(s string) bool {
	return len(s) <= 32 && decimalPattern.MatchString(s) && strings.Trim(s, "0.") != ""
}
