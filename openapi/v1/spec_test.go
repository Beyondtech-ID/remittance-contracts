package openapi_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
)

// loadSpec loads and validates the OpenAPI 3.1 document next to this test.
func loadSpec(t *testing.T) *openapi3.T {
	t.Helper()
	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = true
	doc, err := loader.LoadFromFile("remittance.yaml")
	if err != nil {
		t.Fatalf("load remittance.yaml: %v", err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("validate remittance.yaml: %v", err)
	}
	return doc
}

// forEachOperation calls fn for every operation under paths and webhooks.
func forEachOperation(t *testing.T, doc *openapi3.T, fn func(where, method string, op *openapi3.Operation)) {
	t.Helper()
	for _, path := range sortedKeys(doc.Paths.Map()) {
		item := doc.Paths.Value(path)
		for method, op := range operations(item) {
			if op == nil {
				continue
			}
			fn("path "+path, method, op)
		}
	}
	for name, item := range doc.Webhooks {
		for method, op := range operations(item) {
			if op == nil {
				continue
			}
			fn("webhook "+name, method, op)
		}
	}
}

func operations(item *openapi3.PathItem) map[string]*openapi3.Operation {
	return map[string]*openapi3.Operation{
		"GET":     item.Get,
		"POST":    item.Post,
		"PUT":     item.Put,
		"PATCH":   item.Patch,
		"DELETE":  item.Delete,
		"HEAD":    item.Head,
		"OPTIONS": item.Options,
		"TRACE":   item.Trace,
		"CONNECT": item.Connect,
	}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}

// TestDocumentLoadsAndValidates ensures the document is valid OpenAPI 3.1.
func TestDocumentLoadsAndValidates(t *testing.T) {
	doc := loadSpec(t)
	if doc.OpenAPI != "3.1.0" {
		t.Fatalf("openapi version = %q, want 3.1.0", doc.OpenAPI)
	}
}

// TestExamplesValidateAgainstSchemas validates every request/response and
// parameter example against its schema.
func TestExamplesValidateAgainstSchemas(t *testing.T) {
	doc := loadSpec(t)
	validated := 0

	checkMediaType := func(where string, mt *openapi3.MediaType) int {
		if mt == nil || mt.Schema == nil || mt.Schema.Value == nil {
			return 0
		}
		schema := mt.Schema.Value
		count := 0
		if mt.Example != nil {
			count++
			if err := schema.VisitJSON(mt.Example); err != nil {
				t.Errorf("%s: example fails schema validation: %v", where, err)
			}
		}
		for name, ex := range mt.Examples {
			if ex == nil || ex.Value == nil {
				t.Errorf("%s: example %q did not resolve (missing $ref target?)", where, name)
				continue
			}
			count++
			if err := schema.VisitJSON(ex.Value.Value); err != nil {
				t.Errorf("%s: example %q fails schema validation: %v", where, name, err)
			}
		}
		return count
	}

	hasExample := func(mt *openapi3.MediaType) bool {
		if mt == nil {
			return false
		}
		if mt.Example != nil {
			return true
		}
		for _, ex := range mt.Examples {
			if ex != nil && ex.Value != nil {
				return true
			}
		}
		return false
	}

	forEachOperation(t, doc, func(where, method string, op *openapi3.Operation) {
		if op.RequestBody != nil && op.RequestBody.Value != nil && len(op.RequestBody.Value.Content) > 0 {
			any := false
			for ct, mt := range op.RequestBody.Value.Content {
				validated += checkMediaType(where+" "+method+" request body "+ct, mt)
				any = any || hasExample(mt)
			}
			if !any {
				t.Errorf("%s %s has a request body but no example", method, where)
			}
		}
		for code, resp := range op.Responses.Map() {
			if resp == nil || resp.Value == nil {
				continue
			}
			for ct, mt := range resp.Value.Content {
				validated += checkMediaType(where+" "+method+" response "+code+" "+ct, mt)
			}
			if strings.HasPrefix(code, "2") || strings.HasPrefix(code, "3") {
				if len(resp.Value.Content) > 0 {
					any := false
					for _, mt := range resp.Value.Content {
						any = any || hasExample(mt)
					}
					if !any {
						t.Errorf("%s %s response %s has content but no example", method, where, code)
					}
				}
			}
		}
		for _, p := range op.Parameters {
			if p == nil || p.Value == nil || p.Value.Schema == nil || p.Value.Schema.Value == nil {
				continue
			}
			pv := p.Value
			pschema := pv.Schema.Value
			if pv.Example != nil {
				validated++
				if err := pschema.VisitJSON(pv.Example); err != nil {
					t.Errorf("%s %s parameter %s: example fails schema validation: %v", where, method, pv.Name, err)
				}
			}
			for name, ex := range pv.Examples {
				if ex == nil || ex.Value == nil {
					t.Errorf("%s %s parameter %s: example %q did not resolve", where, method, pv.Name, name)
					continue
				}
				validated++
				if err := pschema.VisitJSON(ex.Value.Value); err != nil {
					t.Errorf("%s %s parameter %s: example %q fails schema validation: %v", where, method, pv.Name, name, err)
				}
			}
		}
	})

	if validated == 0 {
		t.Fatalf("no examples were validated; the spec's examples are not wired up")
	}
	t.Logf("validated %d examples against their schemas", validated)
}

// TestMutatingOperationsRequireIdempotencyKey ensures every POST/PUT/PATCH/
// DELETE under /paths declares a required Idempotency-Key header. The inbound
// transfer.updated webhook is the single documented exception: it is
// deduplicated by its event `id`, so it deliberately carries no
// Idempotency-Key header (asserted explicitly below).
func TestMutatingOperationsRequireIdempotencyKey(t *testing.T) {
	doc := loadSpec(t)
	mutating := []string{"POST", "PUT", "PATCH", "DELETE"}

	for _, path := range sortedKeys(doc.Paths.Map()) {
		item := doc.Paths.Value(path)
		for _, method := range mutating {
			op := operations(item)[method]
			if op == nil {
				continue
			}
			found := false
			for _, p := range op.Parameters {
				if p == nil || p.Value == nil {
					continue
				}
				if p.Value.Name == "Idempotency-Key" && p.Value.In == "header" {
					found = true
					if !p.Value.Required {
						t.Errorf("%s %s declares Idempotency-Key but it is not required", method, path)
					}
				}
			}
			if !found {
				t.Errorf("%s %s is mutating but declares no Idempotency-Key header parameter", method, path)
			}
		}
	}

	item, ok := doc.Webhooks["transfer.updated"]
	if !ok || item == nil {
		t.Fatalf("webhook transfer.updated is missing")
	}
	op := item.Post
	if op == nil {
		t.Fatalf("webhook transfer.updated has no POST")
	}
	for _, p := range op.Parameters {
		if p == nil || p.Value == nil {
			continue
		}
		if p.Value.Name == "Idempotency-Key" {
			t.Errorf("webhook transfer.updated declares Idempotency-Key, but webhooks are deduplicated by event id (the documented exception)")
		}
	}
}

// TestCountryCodeParameters ensures the origin/destination country query
// parameters reference the two-letter CountryCode schema, never Currency.
func TestCountryCodeParameters(t *testing.T) {
	doc := loadSpec(t)
	for _, name := range []string{"OriginCountry", "DestinationCountry"} {
		ref := doc.Components.Parameters[name]
		if ref == nil || ref.Value == nil || ref.Value.Schema == nil {
			t.Errorf("parameter %s is missing or has no schema", name)
			continue
		}
		schema := ref.Value.Schema
		if schema.Ref != "#/components/schemas/CountryCode" {
			t.Errorf("parameter %s schema ref = %q, want #/components/schemas/CountryCode", name, schema.Ref)
		}
		if schema.Value != nil {
			if !schema.Value.Type.Is("string") || schema.Value.Pattern != "^[A-Z]{2}$" {
				t.Errorf("parameter %s must be a string with pattern ^[A-Z]{2}$", name)
			}
		}
	}
}

// moneySchemaNames is the exhaustive set of schemas that carry money.
var moneySchemaNames = map[string]bool{
	"Amount":            true,
	"SignedAmount":      true,
	"RateValue":         true,
	"MoneyAmount":       true,
	"SignedMoneyAmount": true,
}

// decimalStringSchemas are the leaf money schemas that must stay decimal
// strings with their exact patterns.
var decimalStringSchemas = map[string]string{
	"Amount":       `^\d{1,17}(\.\d{1,2})?$`,
	"SignedAmount": `^-?\d{1,17}(\.\d{1,2})?$`,
	"RateValue":    `^\d+(\.\d+)?$`,
}

var moneyKeywords = []string{
	"amount", "fee", "margin", "principal", "total", "balance", "refund",
	"debit", "credit", "net", "gross", "subtotal", "charge",
	"price", "limit", "remaining", "cap", "deposit", "cash", "discrepancy",
	"float", "denomination", "owed", "repaid", "payout",
}

// moneyFieldNames pins the exact limit/balance field names whose meaning is
// monetary but that no keyword substring catches (perTransaction, perDay,
// perMonth, remainingDay, remainingMonth, firstRecipientCap).
var moneyFieldNames = map[string]bool{
	"perTransaction":    true,
	"perDay":            true,
	"perMonth":          true,
	"remainingDay":      true,
	"remainingMonth":    true,
	"firstRecipientCap": true,
}

func isMoneyFieldName(name string) bool {
	lower := strings.ToLower(name)
	if moneyFieldNames[lower] {
		return true
	}
	for _, kw := range moneyKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func schemaRefName(ref *openapi3.SchemaRef) string {
	if ref == nil || ref.Ref == "" {
		return ""
	}
	return strings.TrimPrefix(ref.Ref, "#/components/schemas/")
}

// resolveValue returns the concrete schema for a SchemaRef, following the
// components table when kin-openapi has not already inlined the target.
func resolveValue(doc *openapi3.T, ref *openapi3.SchemaRef) *openapi3.Schema {
	if ref == nil {
		return nil
	}
	if ref.Value != nil {
		return ref.Value
	}
	name := schemaRefName(ref)
	if name == "" {
		return nil
	}
	if target := doc.Components.Schemas[name]; target != nil {
		return target.Value
	}
	return nil
}

func isNumericType(schema *openapi3.Schema) bool {
	if schema == nil || schema.Type == nil {
		return false
	}
	for _, typ := range schema.Type.Slice() {
		if typ == "number" || typ == "integer" {
			return true
		}
	}
	return false
}

// TestMoneySchemasAreDecimalStrings asserts the leaf money schemas are
// string-typed with decimal patterns, and the MoneyAmount wrappers expose a
// string `amount`.
func TestMoneySchemasAreDecimalStrings(t *testing.T) {
	doc := loadSpec(t)
	for name, pattern := range decimalStringSchemas {
		ref := doc.Components.Schemas[name]
		if ref == nil || ref.Value == nil {
			t.Errorf("money schema %q is missing", name)
			continue
		}
		schema := ref.Value
		if !schema.Type.Is("string") {
			t.Errorf("%s must be a string type, got %v", name, schema.Type)
		}
		if schema.Pattern != pattern {
			t.Errorf("%s pattern = %q, want %q", name, schema.Pattern, pattern)
		}
	}
	for _, wrapper := range []string{"MoneyAmount", "SignedMoneyAmount"} {
		ref := doc.Components.Schemas[wrapper]
		if ref == nil || ref.Value == nil {
			t.Errorf("money wrapper schema %q is missing", wrapper)
			continue
		}
		amount := ref.Value.Properties["amount"]
		concrete := resolveValue(doc, amount)
		if concrete == nil || !concrete.Type.Is("string") {
			t.Errorf("%s.amount must be a string type, got %v", wrapper, concrete.Type)
			continue
		}
		wantPattern := decimalStringSchemas["Amount"]
		if wrapper == "SignedMoneyAmount" {
			wantPattern = decimalStringSchemas["SignedAmount"]
		}
		if concrete.Pattern != wantPattern {
			t.Errorf("%s.amount pattern = %q, want %q", wrapper, concrete.Pattern, wantPattern)
		}
	}
}

// TestNoMoneyFieldIsNumeric walks every component schema and every inline
// operation request/response schema, then asserts that no field that is
// money (by name or by reference to a money schema) resolves to a numeric
// type, and that string money fields carry a decimal pattern.
func TestNoMoneyFieldIsNumeric(t *testing.T) {
	doc := loadSpec(t)

	var walk func(path string, ref *openapi3.SchemaRef)
	walk = func(path string, ref *openapi3.SchemaRef) {
		if ref == nil {
			return
		}
		schema := resolveValue(doc, ref)
		if schema == nil {
			return
		}
		for name, prop := range schema.Properties {
			child := path + "." + name
			propConcrete := resolveValue(doc, prop)
			isMoney := isMoneyFieldName(name) || moneySchemaNames[schemaRefName(prop)]
			if !isMoney {
				continue
			}
			if isNumericType(propConcrete) {
				t.Errorf("money field %s is numeric (%v); money amounts must be decimal strings", child, propConcrete.Type)
				continue
			}
			if propConcrete != nil && propConcrete.Type.Is("string") && !strings.Contains(propConcrete.Pattern, `\d`) {
				t.Errorf("money field %s is a string but lacks a decimal pattern: %q", child, propConcrete.Pattern)
			}
		}
		if schema.Items != nil {
			walk(path+".items", schema.Items)
		}
		for _, sub := range schema.AllOf {
			walk(path+".allOf", sub)
		}
		for _, sub := range schema.AnyOf {
			walk(path+".anyOf", sub)
		}
		for _, sub := range schema.OneOf {
			walk(path+".oneOf", sub)
		}
		if schema.AdditionalProperties.Schema != nil {
			walk(path+".additionalProperties", schema.AdditionalProperties.Schema)
		}
		// Recurse into inline (non-$ref) object properties so nested inline
		// structures are covered; $ref properties are walked via the
		// components loop below.
		for name, prop := range schema.Properties {
			if prop != nil && prop.Ref == "" {
				walk(path+"."+name, prop)
			}
		}
	}

	for name, ref := range doc.Components.Schemas {
		walk("#/components/schemas/"+name, ref)
	}

	// Inline operation schemas (non-$ref) are not part of the components
	// table; walk them explicitly.
	forEachOperation(t, doc, func(where, method string, op *openapi3.Operation) {
		if op.RequestBody != nil && op.RequestBody.Value != nil {
			for ct, mt := range op.RequestBody.Value.Content {
				if mt == nil || mt.Schema == nil || mt.Schema.Ref != "" {
					continue
				}
				walk(fmt.Sprintf("%s %s request %s", where, method, ct), mt.Schema)
			}
		}
		for code, resp := range op.Responses.Map() {
			if resp == nil || resp.Value == nil {
				continue
			}
			for ct, mt := range resp.Value.Content {
				if mt == nil || mt.Schema == nil || mt.Schema.Ref != "" {
					continue
				}
				walk(fmt.Sprintf("%s %s response %s %s", where, method, code, ct), mt.Schema)
			}
		}
	})
}

// TestWebhookSignatureVector pins the inbound webhook signing recipe with a
// worked example. It builds the canonical string
// `METHOD:PATH:SERVICE_ID:sha256hex(compact(body)):TIMESTAMP`, HMAC-SHA512s it
// with the shared secret, and Base64-encodes the digest.
func TestWebhookSignatureVector(t *testing.T) {
	secret := "test-webhook-secret"
	method := "POST"
	path := "/v1/webhooks/remittance/transfer.updated"
	serviceID := "core-api"
	timestamp := "2026-12-17T12:40:01+07:00"
	body := `{"id":"00000000-0000-4000-8000-000000000024","transferId":"00000000-0000-4000-8000-000000000004","status":"TERKIRIM","sequence":"45","version":2,"occurredAt":"2026-12-17T12:40:00+07:00"}`

	bodyHash := sha256.Sum256([]byte(body))
	canonical := method + ":" + path + ":" + serviceID + ":" + fmt.Sprintf("%x", bodyHash) + ":" + timestamp

	mac := hmac.New(sha512.New, []byte(secret))
	mac.Write([]byte(canonical))
	got := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	const want = "LfH9iHZ06QfJTZxOvWB+z0DXSPIFSVWsCwdy2oxc8pAE5CaZJ7f6l5tIX7vghN9g2yANixEzjq1XdNX3wiNgHw=="
	if got != want {
		t.Errorf("webhook signature mismatch\ngot  %s\nwant %s\ncanonical: %s", got, want, canonical)
	}
}
