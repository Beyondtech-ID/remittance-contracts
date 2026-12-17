package openapi_test

import (
	"context"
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
		"GET":    item.Get,
		"POST":   item.Post,
		"PUT":    item.Put,
		"PATCH":  item.Patch,
		"DELETE": item.Delete,
		"HEAD":   item.Head,
		"OPTIONS": item.Options,
		"TRACE":  item.Trace,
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
// DELETE under /paths declares a required Idempotency-Key header. Webhooks
// are excluded: they are deduplicated by event sequence/version.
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
}

var moneyKeywords = []string{
	"amount", "fee", "margin", "principal", "total", "balance", "refund",
	"debit", "credit", "hold", "net", "gross", "subtotal", "charge",
	"price", "limit", "remaining", "cap", "deposit", "cash", "discrepancy",
	"float", "denomination",
}

func isMoneyFieldName(name string) bool {
	lower := strings.ToLower(name)
	for _, kw := range moneyKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func assertNotNumericMoney(t *testing.T, path string, schema *openapi3.Schema) {
	if schema == nil || schema.Type == nil {
		return
	}
	for _, typ := range schema.Type.Slice() {
		if typ == "number" || typ == "integer" {
			t.Errorf("money field %s is a %s; money amounts must be decimal strings", path, typ)
		}
	}
	if schema.Type.Is("array") && schema.Items != nil && schema.Items.Value != nil {
		for _, typ := range schema.Items.Value.Type.Slice() {
			if typ == "number" || typ == "integer" {
				t.Errorf("money field %s is an array of %s; money amounts must be decimal strings", path, typ)
			}
		}
	}
}

func walkSchemas(t *testing.T, path string, schema *openapi3.Schema) {
	if schema == nil {
		return
	}
	for name, prop := range schema.Properties {
		if prop == nil || prop.Value == nil {
			continue
		}
		child := path + "." + name
		if isMoneyFieldName(name) {
			assertNotNumericMoney(t, child, prop.Value)
		}
		walkSchemas(t, child, prop.Value)
	}
	for _, sub := range schema.AllOf {
		walkSchemas(t, path+".allOf", sub.Value)
	}
	for _, sub := range schema.AnyOf {
		walkSchemas(t, path+".anyOf", sub.Value)
	}
	for _, sub := range schema.OneOf {
		walkSchemas(t, path+".oneOf", sub.Value)
	}
	if schema.Items != nil {
		walkSchemas(t, path+".items", schema.Items.Value)
	}
	if schema.AdditionalProperties.Schema != nil {
		walkSchemas(t, path+".additionalProperties", schema.AdditionalProperties.Schema.Value)
	}
}

// TestNoMoneyFieldIsNumeric walks every component schema and asserts that no
// money-named field is typed number/integer.
func TestNoMoneyFieldIsNumeric(t *testing.T) {
	doc := loadSpec(t)
	if doc.Components == nil {
		return
	}
	for name, ref := range doc.Components.Schemas {
		walkSchemas(t, "#/components/schemas/"+name, ref.Value)
	}
}
