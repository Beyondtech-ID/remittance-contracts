package remittance

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

const testTxID = "6f1c2b7e-3a4d-4e5f-8a9b-0c1d2e3f4a5b"

func ptrUint64(v uint64) *uint64 { return &v }

func ptrTime(v time.Time) *time.Time { return &v }

var testRequester = RequesterData{
	Name: "Checker", Email: "checker@example.com", Role: "MERCHANT_CHECKER",
	MerchantUUID: "a3b0f1d2-1111-4222-8333-944455556666", UserUUID: "b4c1e2f3-7777-4888-9999-aaaabbbbcccc",
}

// assertJSONRoundTrip unmarshals wire into a fresh *T, checks it equals want,
// then marshals want back and checks the exact JSON keys and values.
func assertJSONRoundTrip[T any](t *testing.T, wire string, want T) {
	t.Helper()
	var got T
	if err := json.Unmarshal([]byte(wire), &got); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Unmarshal mismatch:\n got  %+v\n want %+v", got, want)
	}
	out, err := json.Marshal(want)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var gotMap, wantMap map[string]any
	if err := json.Unmarshal(out, &gotMap); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(wire), &wantMap); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotMap, wantMap) {
		t.Fatalf("Marshal mismatch:\n got  %s\n want %s", out, wire)
	}
}

func TestTransactionDecisionRequestJSON(t *testing.T) {
	debitedAt := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	t.Run("approve", func(t *testing.T) {
		assertJSONRoundTrip(t, `{
			"transaction_id": "`+testTxID+`",
			"approve": true,
			"reason": "ok",
			"balance_id": 123,
			"debited_at": "2026-12-01T10:00:00Z",
			"amount_debited": "1525000.5",
			"requesterData": {"name": "Checker", "email": "checker@example.com", "role": "MERCHANT_CHECKER",
				"merchantUuid": "a3b0f1d2-1111-4222-8333-944455556666", "userUuid": "b4c1e2f3-7777-4888-9999-aaaabbbbcccc"}
		}`, TransactionDecisionRequest{
			TransactionID: testTxID, Approve: true, Reason: "ok",
			BalanceID: ptrUint64(123), DebitedAt: ptrTime(debitedAt), AmountDebited: "1525000.5",
			Requester: testRequester,
		})
	})
	t.Run("reject omits debit fields", func(t *testing.T) {
		assertJSONRoundTrip(t, `{
			"transaction_id": "`+testTxID+`",
			"approve": false,
			"reason": "wrong recipient",
			"requesterData": {"name": "n", "email": "e", "role": "r"}
		}`, TransactionDecisionRequest{
			TransactionID: testTxID, Reason: "wrong recipient",
			Requester: RequesterData{Name: "n", Email: "e", Role: "r"},
		})
	})
}

func TestTransactionRefundJSON(t *testing.T) {
	t.Run("request", func(t *testing.T) {
		assertJSONRoundTrip(t, `{
			"transaction_id": "`+testTxID+`",
			"requesterData": {"name": "Admin", "email": "admin@example.com", "role": "BEYONDTECH_SUPER_ADMIN", "userUuid": "b4c1e2f3-7777-4888-9999-aaaabbbbcccc"}
		}`, TransactionRefundRequest{
			TransactionID: testTxID,
			Requester:     RequesterData{Name: "Admin", Email: "admin@example.com", Role: "BEYONDTECH_SUPER_ADMIN", UserUUID: "b4c1e2f3-7777-4888-9999-aaaabbbbcccc"},
		})
	})
	t.Run("response crediting", func(t *testing.T) {
		assertJSONRoundTrip(t, `{
			"transaction_id": "`+testTxID+`",
			"merchant_refund_status": "CREDITING",
			"refund_amount": "1525000.5"
		}`, TransactionRefundResponse{
			TransactionID: testTxID, MerchantRefundStatus: MerchantRefundStatusCrediting, RefundAmount: "1525000.5",
		})
	})
	t.Run("response success", func(t *testing.T) {
		refundedAt := time.Date(2026, 12, 1, 11, 0, 0, 0, time.UTC)
		assertJSONRoundTrip(t, `{
			"transaction_id": "`+testTxID+`",
			"merchant_refund_status": "SUCCESS",
			"refunded_at": "2026-12-01T11:00:00Z",
			"refund_amount": "1525000.5"
		}`, TransactionRefundResponse{
			TransactionID: testTxID, MerchantRefundStatus: MerchantRefundStatusSuccess,
			RefundedAt: ptrTime(refundedAt), RefundAmount: "1525000.5",
		})
	})
	t.Run("response ignores other transaction fields", func(t *testing.T) {
		var got TransactionRefundResponse
		wire := `{"transaction_id":"` + testTxID + `","status":"Failed","status_code":6,"merchant_refund_status":"CREDITING","refund_amount":"10","quote":{"total":"10"}}`
		if err := json.Unmarshal([]byte(wire), &got); err != nil {
			t.Fatalf("Unmarshal: %v", err)
		}
		if got.RefundAmount != "10" || got.MerchantRefundStatus != MerchantRefundStatusCrediting {
			t.Fatalf("got %+v", got)
		}
	})
}

func TestTransactionRefundConfirmRequestJSON(t *testing.T) {
	creditedAt := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	assertJSONRoundTrip(t, `{
		"transaction_id": "`+testTxID+`",
		"balance_id": 123,
		"amount_credited": "1525000.5",
		"credited_at": "2026-12-01T10:00:00Z",
		"requesterData": {"name": "n", "email": "e", "role": "r"}
	}`, TransactionRefundConfirmRequest{
		TransactionID: testTxID, BalanceID: ptrUint64(123), AmountCredited: "1525000.5",
		CreditedAt: ptrTime(creditedAt), Requester: RequesterData{Name: "n", Email: "e", Role: "r"},
	})
}

func TestTransactionDecisionRequestValidate(t *testing.T) {
	now := time.Now()
	approve := func(mod func(*TransactionDecisionRequest)) *TransactionDecisionRequest {
		p := &TransactionDecisionRequest{
			TransactionID: testTxID, Approve: true, Reason: "ok",
			BalanceID: ptrUint64(1), DebitedAt: &now, AmountDebited: "100.25",
		}
		if mod != nil {
			mod(p)
		}
		return p
	}
	cases := []struct {
		name    string
		p       *TransactionDecisionRequest
		wantErr string
	}{
		{"nil request", nil, "transaction_id is required"},
		{"empty transaction_id", approve(func(p *TransactionDecisionRequest) { p.TransactionID = "" }), "transaction_id is required"},
		{"nil uuid", approve(func(p *TransactionDecisionRequest) { p.TransactionID = "00000000-0000-0000-0000-000000000000" }), "transaction_id is required"},
		{"malformed uuid", approve(func(p *TransactionDecisionRequest) { p.TransactionID = "not-a-uuid" }), "transaction_id is required"},
		{"reason too long", approve(func(p *TransactionDecisionRequest) { p.Reason = strings.Repeat("x", 501) }), "reason maximum is 500"},
		{"reason exactly 500", approve(func(p *TransactionDecisionRequest) { p.Reason = strings.Repeat("x", 500) }), ""},
		{"reason 500 plus surrounding spaces", approve(func(p *TransactionDecisionRequest) { p.Reason = " " + strings.Repeat("x", 500) + " " }), ""},
		{"reason 500 multi-byte characters", approve(func(p *TransactionDecisionRequest) { p.Reason = strings.Repeat("é", 500) }), ""},
		{"reason 501 multi-byte characters", approve(func(p *TransactionDecisionRequest) { p.Reason = strings.Repeat("é", 501) }), "reason maximum is 500"},
		{"reject without reason", &TransactionDecisionRequest{TransactionID: testTxID, Reason: "   "}, "A rejection reason is required"},
		{"reject with reason, no debit fields", &TransactionDecisionRequest{TransactionID: testTxID, Reason: "bad"}, ""},
		{"approve without reason", approve(func(p *TransactionDecisionRequest) { p.Reason = "" }), ""},
		{"approve missing balance_id", approve(func(p *TransactionDecisionRequest) { p.BalanceID = nil }), "requires balance_id and debited_at"},
		{"approve missing debited_at", approve(func(p *TransactionDecisionRequest) { p.DebitedAt = nil }), "requires balance_id and debited_at"},
		{"approve zero debited_at", approve(func(p *TransactionDecisionRequest) { p.DebitedAt = ptrTime(time.Time{}) }), "non-zero debited_at"},
		{"approve zero balance_id", approve(func(p *TransactionDecisionRequest) { p.BalanceID = ptrUint64(0) }), "positive balance_id"},
		{"reject with zero balance_id", &TransactionDecisionRequest{TransactionID: testTxID, Reason: "bad", BalanceID: ptrUint64(0)}, ""},
		{"approve missing amount_debited", approve(func(p *TransactionDecisionRequest) { p.AmountDebited = "" }), "amount_debited"},
		{"approve zero amount_debited", approve(func(p *TransactionDecisionRequest) { p.AmountDebited = "0.00" }), "amount_debited"},
		{"approve negative amount_debited", approve(func(p *TransactionDecisionRequest) { p.AmountDebited = "-5" }), "amount_debited"},
		{"approve exponent amount_debited", approve(func(p *TransactionDecisionRequest) { p.AmountDebited = "1e6" }), "amount_debited"},
		{"approve trailing dot amount_debited", approve(func(p *TransactionDecisionRequest) { p.AmountDebited = "5." }), "amount_debited"},
		{"approve padded amount_debited", approve(func(p *TransactionDecisionRequest) { p.AmountDebited = " 5" }), "amount_debited"},
		{"approve oversized amount_debited", approve(func(p *TransactionDecisionRequest) { p.AmountDebited = strings.Repeat("9", 33) }), "amount_debited"},
		{"approve largest quote total", approve(func(p *TransactionDecisionRequest) { p.AmountDebited = "999999999999999.99" }), ""},
		{"approve integer amount_debited", approve(func(p *TransactionDecisionRequest) { p.AmountDebited = "1525000" }), ""},
		{"approve valid", approve(nil), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.p.Validate()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("got %v, want error containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestTransactionDecisionRequestValidateTrimsReason(t *testing.T) {
	p := &TransactionDecisionRequest{TransactionID: testTxID, Reason: "  wrong recipient \n"}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if p.Reason != "wrong recipient" {
		t.Fatalf("Reason = %q, want trimmed", p.Reason)
	}
	// Replaying the same payload stays valid (idempotent retry from core-api).
	if err := p.Validate(); err != nil {
		t.Fatalf("second Validate: %v", err)
	}
}

func TestTransactionRefundRequestValidate(t *testing.T) {
	var nilReq *TransactionRefundRequest
	if err := nilReq.Validate(); err == nil {
		t.Fatal("nil request: expected error")
	}
	if err := (&TransactionRefundRequest{}).Validate(); err == nil {
		t.Fatal("empty transaction_id: expected error")
	}
	if err := (&TransactionRefundRequest{TransactionID: testTxID}).Validate(); err != nil {
		t.Fatalf("valid: %v", err)
	}
}

func TestTransactionRefundConfirmRequestValidate(t *testing.T) {
	now := time.Now()
	confirm := func(mod func(*TransactionRefundConfirmRequest)) *TransactionRefundConfirmRequest {
		p := &TransactionRefundConfirmRequest{
			TransactionID: testTxID, BalanceID: ptrUint64(1), AmountCredited: "100.25", CreditedAt: &now,
		}
		if mod != nil {
			mod(p)
		}
		return p
	}
	cases := []struct {
		name    string
		p       *TransactionRefundConfirmRequest
		wantErr string
	}{
		{"nil request", nil, "transaction_id is required"},
		{"nil uuid", confirm(func(p *TransactionRefundConfirmRequest) { p.TransactionID = "00000000-0000-0000-0000-000000000000" }), "transaction_id is required"},
		{"missing balance_id", confirm(func(p *TransactionRefundConfirmRequest) { p.BalanceID = nil }), "requires balance_id and credited_at"},
		{"missing credited_at", confirm(func(p *TransactionRefundConfirmRequest) { p.CreditedAt = nil }), "requires balance_id and credited_at"},
		{"zero credited_at", confirm(func(p *TransactionRefundConfirmRequest) { p.CreditedAt = ptrTime(time.Time{}) }), "non-zero credited_at"},
		{"zero balance_id", confirm(func(p *TransactionRefundConfirmRequest) { p.BalanceID = ptrUint64(0) }), "positive balance_id"},
		{"missing amount_credited", confirm(func(p *TransactionRefundConfirmRequest) { p.AmountCredited = "" }), "amount_credited"},
		{"zero amount_credited", confirm(func(p *TransactionRefundConfirmRequest) { p.AmountCredited = "0" }), "amount_credited"},
		{"oversized amount_credited", confirm(func(p *TransactionRefundConfirmRequest) { p.AmountCredited = strings.Repeat("9", 33) }), "amount_credited"},
		{"malformed amount_credited", confirm(func(p *TransactionRefundConfirmRequest) { p.AmountCredited = "1,000" }), "amount_credited"},
		{"valid", confirm(nil), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.p.Validate()
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("got %v, want error containing %q", err, tc.wantErr)
			}
		})
	}
}

// Wire values are part of the contract: changing any of them is a breaking change.
func TestLifecycleConstants(t *testing.T) {
	got := map[string]string{
		PathTransactionApprove:                "/v1.0/transactions/approve",
		PathTransactionReject:                 "/v1.0/transactions/reject",
		PathTransactionRefund:                 "/v1.0/transactions/refund",
		PathTransactionRefundConfirm:          "/v1.0/transactions/refund/confirm",
		PathTransactionDetail:                 "/v1.0/transactions/detail",
		string(CodeRequestConflict):           "RM_REQUEST_CONFLICT",
		string(CodeRefundMismatch):            "RM_REFUND_MISMATCH",
		string(CodeAmountMismatch):            "RM_AMOUNT_MISMATCH",
		string(CodeQuoteExpired):              "RM_QUOTE_EXPIRED",
		string(MerchantRefundStatusNone):      "NONE",
		string(MerchantRefundStatusPending):   "PENDING",
		string(MerchantRefundStatusCrediting): "CREDITING",
		string(MerchantRefundStatusSuccess):   "SUCCESS",
	}
	for k, v := range got {
		if k != v {
			t.Errorf("constant = %q, want %q", k, v)
		}
	}
}
