package tinyrag

// SearchRequest 是发送给 tiny_rag /api/v1/search 的内部请求。
type SearchRequest struct {
	KBID              string         `json:"kb_id"`
	IndexID           string         `json:"index_id"`
	Query             string         `json:"query"`
	RetrievalMode     string         `json:"retrieval_mode"`
	MaxResults        int            `json:"max_results"`
	MaxCharsPerResult int            `json:"max_chars_per_result"`
	IncludeFullText   bool           `json:"include_full_text"`
	IncludeNeighbors  string         `json:"include_neighbors"`
	Filters           map[string]any `json:"filters"`
}

// SearchResponse 表示 tiny_rag 搜索响应中 adapter 需要保留的字段。
type SearchResponse struct {
	Query         string         `json:"query"`
	KBID          string         `json:"kb_id"`
	IndexID       string         `json:"index_id"`
	RetrievalMode string         `json:"retrieval_mode"`
	ResultCount   int            `json:"result_count"`
	Results       []SearchResult `json:"results"`
}

// SearchResult 是一个检索候选证据，字段保持和 tiny_rag HTTP contract 对齐。
type SearchResult struct {
	Rank             int            `json:"rank"`
	Score            float64        `json:"score"`
	Scores           map[string]any `json:"scores,omitempty"`
	DocID            string         `json:"doc_id"`
	Document         string         `json:"document,omitempty"`
	LogicalChunkID   string         `json:"logical_chunk_id"`
	Clause           *string        `json:"clause,omitempty"`
	SectionPath      []string       `json:"section_path,omitempty"`
	PDFPageStart     int            `json:"pdf_page_start"`
	PDFPageEnd       int            `json:"pdf_page_end"`
	PrintedPageStart *string        `json:"printed_page_start,omitempty"`
	PrintedPageEnd   *string        `json:"printed_page_end,omitempty"`
	TableID          *string        `json:"table_id,omitempty"`
	TableTitle       *string        `json:"table_title,omitempty"`
	TableMarkdown    *string        `json:"table_markdown,omitempty"`
	TableCSV         *string        `json:"table_csv,omitempty"`
	TableTruncated   bool           `json:"table_truncated"`
	Text             string         `json:"text"`
	TextTruncated    bool           `json:"text_truncated"`
	Metadata         map[string]any `json:"metadata,omitempty"`
}
