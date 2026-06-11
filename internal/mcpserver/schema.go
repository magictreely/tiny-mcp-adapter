package mcpserver

// RagSearchInputSchema 返回公开给 MCP 客户端的最小输入 schema。
func RagSearchInputSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"query": map[string]any{
				"type":      "string",
				"minLength": 1,
				"maxLength": 2000,
			},
			"knowledge_scope": map[string]any{
				"type":        "string",
				"default":     "spec",
				"description": "Short configured knowledge scope alias.",
			},
		},
		"required":             []string{"query"},
		"additionalProperties": false,
	}
}

// RagSearchOutputSchema 返回 structuredContent 的稳定输出 schema。
func RagSearchOutputSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"query":           map[string]any{"type": "string"},
			"knowledge_scope": map[string]any{"type": "string"},
			"kb_id":           map[string]any{"type": "string"},
			"index_id":        map[string]any{"type": "string"},
			"retrieval_mode":  map[string]any{"type": "string"},
			"result_count":    map[string]any{"type": "integer"},
			"results": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"rank":               map[string]any{"type": "integer"},
						"score":              map[string]any{"type": "number"},
						"scores":             map[string]any{"type": "object"},
						"doc_id":             map[string]any{"type": "string"},
						"document":           map[string]any{"type": "string"},
						"logical_chunk_id":   map[string]any{"type": "string"},
						"clause":             map[string]any{"type": []string{"string", "null"}},
						"section_path":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
						"pdf_page_start":     map[string]any{"type": "integer"},
						"pdf_page_end":       map[string]any{"type": "integer"},
						"printed_page_start": map[string]any{"type": []string{"string", "null"}},
						"printed_page_end":   map[string]any{"type": []string{"string", "null"}},
						"table_id":           map[string]any{"type": []string{"string", "null"}},
						"table_title":        map[string]any{"type": []string{"string", "null"}},
						"table_markdown":     map[string]any{"type": []string{"string", "null"}},
						"table_csv":          map[string]any{"type": []string{"string", "null"}},
						"table_truncated":    map[string]any{"type": "boolean"},
						"text":               map[string]any{"type": "string"},
						"text_truncated":     map[string]any{"type": "boolean"},
						"metadata":           map[string]any{"type": "object"},
					},
					"required": []string{"rank", "score", "doc_id", "logical_chunk_id", "pdf_page_start", "pdf_page_end", "text"},
				},
			},
		},
		"required": []string{
			"query", "knowledge_scope", "kb_id", "index_id", "retrieval_mode", "result_count", "results",
		},
	}
}

// RagHealthOutputSchema 返回 rag_health 的 structuredContent schema。
func RagHealthOutputSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"adapter_status":    map[string]any{"type": "string"},
			"upstream_status":   map[string]any{"type": "string"},
			"tiny_rag_base_url": map[string]any{"type": "string"},
			"configured_scopes": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"default_scope":     map[string]any{"type": "string"},
		},
		"required": []string{"adapter_status", "upstream_status", "tiny_rag_base_url", "configured_scopes", "default_scope"},
	}
}
