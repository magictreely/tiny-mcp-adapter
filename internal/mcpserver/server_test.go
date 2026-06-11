package mcpserver

import "testing"

func TestSearchInputSchemaIsSmall(t *testing.T) {
	schema := RagSearchInputSchema()
	props := schema["properties"].(map[string]any)
	if _, ok := props["query"]; !ok {
		t.Fatalf("query missing")
	}
	if _, ok := props["knowledge_scope"]; !ok {
		t.Fatalf("knowledge_scope missing")
	}
	for _, forbidden := range []string{"kb_id", "index_id", "retrieval_mode", "max_results", "max_chars_per_result"} {
		if _, ok := props[forbidden]; ok {
			t.Fatalf("forbidden field exposed: %s", forbidden)
		}
	}
	if schema["additionalProperties"] != false {
		t.Fatalf("additionalProperties must be false")
	}
}

func TestSearchOutputSchemaIncludesEvidenceFields(t *testing.T) {
	schema := RagSearchOutputSchema()
	props := schema["properties"].(map[string]any)
	results := props["results"].(map[string]any)
	items := results["items"].(map[string]any)
	resultProps := items["properties"].(map[string]any)
	for _, field := range []string{"table_title", "table_markdown", "table_csv", "text_truncated", "pdf_page_start"} {
		if _, ok := resultProps[field]; !ok {
			t.Fatalf("missing result field %s", field)
		}
	}
}
