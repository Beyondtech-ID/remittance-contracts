package openapi_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestConsentCanonicalVector(t *testing.T) {
	raw, err := os.ReadFile("examples/remittance.transfers.consent.response.json")
	if err != nil {
		t.Fatal(err)
	}
	var vector struct {
		Value struct {
			Consent struct {
				ContentHash   string   `json:"contentHash"`
				HashAlgorithm string   `json:"hashAlgorithm"`
				Fields        []string `json:"fields"`
			} `json:"consent"`
		} `json:"value"`
		Snapshot  map[string]string `json:"x-consent-snapshot"`
		Canonical string            `json:"x-canonical-serialization"`
	}
	if err := json.Unmarshal(raw, &vector); err != nil {
		t.Fatal(err)
	}
	fields := []string{"accountId", "partyId", "senderId", "recipientId", "quoteId", "destinationCountry", "destinationCurrency", "service", "routingChannel", "purposeCode", "fundSource", "payer", "senderName", "recipientName", "bankCode", "accountNumber", "principal", "transferFee", "adminFee", "total", "destinationAmount", "approveBy", "sendBy"}
	if !reflect.DeepEqual(fields, vector.Value.Consent.Fields) {
		t.Fatal("canonical field order differs")
	}
	canonical := func(snapshot map[string]string) []byte {
		var out bytes.Buffer
		out.WriteByte('{')
		for i, field := range fields {
			value, ok := snapshot[field]
			if !ok {
				t.Fatalf("missing snapshot field %s", field)
			}
			if i > 0 {
				out.WriteByte(',')
			}
			key, _ := json.Marshal(field)
			text, _ := json.Marshal(value)
			out.Write(key)
			out.WriteByte(':')
			out.Write(text)
		}
		out.WriteByte('}')
		return out.Bytes()
	}
	serialized := canonical(vector.Snapshot)
	if string(serialized) != vector.Canonical {
		t.Fatalf("serialization differs: %s", serialized)
	}
	sum := sha256.Sum256(serialized)
	if hex.EncodeToString(sum[:]) != vector.Value.Consent.ContentHash {
		t.Fatal("SHA-256 differs from example")
	}
	if vector.Value.Consent.HashAlgorithm != "sha256-canonical-v1" {
		t.Fatal("wrong algorithm")
	}
	vector.Snapshot["principal"] = "2450000.0"
	if sha256.Sum256(canonical(vector.Snapshot)) == sum {
		t.Fatal("decimal spelling must be preserved")
	}
	doc := loadSpec(t)
	var example map[string]any
	if err := json.Unmarshal(raw, &example); err != nil {
		t.Fatal(err)
	}
	if err := doc.Components.Schemas["Transfer"].Value.VisitJSON(example["value"]); err != nil {
		t.Fatal(err)
	}
}

func TestConsentAndVerificationAreAdditive(t *testing.T) {
	doc := loadSpec(t)
	for name, property := range map[string]string{"Transfer": "consent", "Recipient": "verification"} {
		schema := doc.Components.Schemas[name].Value
		if schema.Properties[property] == nil {
			t.Fatalf("missing %s.%s", name, property)
		}
		for _, required := range schema.Required {
			if required == property {
				t.Fatalf("%s must remain optional", property)
			}
		}
	}
	schema := doc.Components.Schemas["RecipientVerification"].Value
	for _, result := range []string{"VERIFIED", "NAME_MISMATCH", "NOT_FOUND", "NOT_SUPPORTED", "PENDING"} {
		if err := schema.VisitJSON(map[string]any{"supported": true, "result": result}); err != nil {
			t.Fatal(err)
		}
	}
	if err := schema.VisitJSON(map[string]any{"supported": true, "result": "ACTIVE"}); err == nil {
		t.Fatal("registration status is not verification")
	}
}
