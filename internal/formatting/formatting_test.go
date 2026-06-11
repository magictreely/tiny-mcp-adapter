package formatting

import (
	"strings"
	"testing"

	"tiny-rag-mcp-adapter/internal/tinyrag"
)

func TestNormalizeCapsTextAndKeepsTableEvidence(t *testing.T) {
	title := "表 1 热处理要求"
	md := "|项目|要求|\n|---|---|\n|A|B|"
	resp := tinyrag.SearchResponse{
		Query:         "热处理",
		KBID:          "kb",
		IndexID:       "idx",
		RetrievalMode: "auto",
		Results: []tinyrag.SearchResult{{
			Rank:           1,
			Score:          0.9,
			DocID:          "doc",
			LogicalChunkID: "chunk",
			PDFPageStart:   10,
			PDFPageEnd:     11,
			TableTitle:     &title,
			TableMarkdown:  &md,
			Text:           strings.Repeat("一", 20),
		}},
	}

	out := Normalize("spec", resp, Limits{ResultTextMaxChars: 5})
	if out.Results[0].Text != "一一一一一" {
		t.Fatalf("text = %q", out.Results[0].Text)
	}
	if !out.Results[0].TextTruncated {
		t.Fatalf("expected text truncated")
	}
	if out.Results[0].TableTitle == nil || *out.Results[0].TableTitle != title {
		t.Fatalf("table title not preserved")
	}
	if out.Results[0].TableMarkdown == nil || *out.Results[0].TableMarkdown != md {
		t.Fatalf("table markdown not preserved")
	}
}

func TestFallbackIsBoundedAndNotAnswer(t *testing.T) {
	md := "|项目|要求|\n|---|---|\n|A|B|"
	out := Output{
		Query:          "热处理",
		KnowledgeScope: "spec",
		KBID:           "kb",
		IndexID:        "idx",
		RetrievalMode:  "auto",
		ResultCount:    1,
		Results: []Result{{
			Rank:           1,
			Score:          0.9,
			LogicalChunkID: "chunk",
			PDFPageStart:   1,
			PDFPageEnd:     1,
			TableMarkdown:  &md,
			Text:           strings.Repeat("很长", 100),
		}},
	}

	text := FallbackText(out, Limits{FallbackMaxTotalChars: 180, FallbackMaxCharsPerResult: 30})
	if !strings.HasPrefix(text, "以下内容是知识库检索证据") {
		t.Fatalf("missing warning: %q", text)
	}
	if len([]rune(text)) > 180 {
		t.Fatalf("fallback too long: %d", len([]rune(text)))
	}
	if strings.Contains(text, "|项目|要求|") {
		t.Fatalf("fallback included table markdown: %q", text)
	}
}

func TestFallbackIncludesClauseTableAndPages(t *testing.T) {
	clause := "1.2.3"
	tableID := "表1"
	out := Output{
		Query:          "热处理",
		KnowledgeScope: "spec",
		KBID:           "kb",
		IndexID:        "idx",
		RetrievalMode:  "auto",
		ResultCount:    1,
		Results: []Result{{
			Rank:           1,
			Score:          0.876,
			LogicalChunkID: "chunk",
			Clause:         &clause,
			TableID:        &tableID,
			PDFPageStart:   3,
			PDFPageEnd:     4,
			Text:           "热处理要求正文",
		}},
	}

	text := FallbackText(out, Limits{FallbackMaxTotalChars: 1000, FallbackMaxCharsPerResult: 100})
	for _, want := range []string{"scope=spec", "index=idx", "rank=1", "score=0.876", "clause=1.2.3", "table=表1", "pdf_pages=3-4"} {
		if !strings.Contains(text, want) {
			t.Fatalf("fallback missing %q: %s", want, text)
		}
	}
}
