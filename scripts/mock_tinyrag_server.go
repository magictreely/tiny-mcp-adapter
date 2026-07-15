//go:build ignore

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"time"

	"tiny-rag-mcp-adapter/internal/tinyrag"
)

func main() {
	addr := flag.String("addr", ":18090", "listen address")
	delay := flag.Duration("delay", 0, "fixed response delay")
	jitter := flag.Duration("jitter", 0, "additional random response delay, from 0 to this value")
	results := flag.Int("results", 3, "number of search results to return")
	failEvery := flag.Int64("fail-every", 0, "return an error every N search requests; 0 disables failures")
	failStatus := flag.Int("fail-status", http.StatusServiceUnavailable, "HTTP status used for configured failures")
	flag.Parse()

	if *results < 0 {
		log.Fatal("-results must be >= 0")
	}
	if *failStatus < 400 || *failStatus > 599 {
		log.Fatal("-fail-status must be between 400 and 599")
	}

	var requestCount atomic.Int64
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("/api/v1/search", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		n := requestCount.Add(1)
		sleepFor(*delay, *jitter)

		if *failEvery > 0 && n%*failEvery == 0 {
			writeJSON(w, *failStatus, map[string]any{
				"error": map[string]any{
					"code":    "MOCK_UPSTREAM_ERROR",
					"message": "mock tiny_rag configured failure",
					"details": map[string]any{"request_number": n},
				},
			})
			return
		}

		var req tinyrag.SearchRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": map[string]string{
					"code":    "BAD_REQUEST",
					"message": "invalid JSON request",
				},
			})
			return
		}
		if req.Query == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": map[string]string{
					"code":    "BAD_REQUEST",
					"message": "query is required",
				},
			})
			return
		}

		resp := tinyrag.SearchResponse{
			Query:         req.Query,
			KBID:          req.KBID,
			IndexID:       req.IndexID,
			RetrievalMode: req.RetrievalMode,
			ResultCount:   *results,
			Results:       makeResults(req, *results),
		}
		writeJSON(w, http.StatusOK, resp)
	})

	server := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		_ = server.Close()
	}()

	log.Printf("mock tiny_rag listening on %s", *addr)
	log.Printf("search endpoint: http://127.0.0.1%s/api/v1/search", *addr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func makeResults(req tinyrag.SearchRequest, count int) []tinyrag.SearchResult {
	results := make([]tinyrag.SearchResult, 0, count)
	for i := 1; i <= count; i++ {
		score := 0.92 - float64(i-1)*0.03
		clause := fmt.Sprintf("mock-clause-%02d", i)
		printedPage := fmt.Sprintf("%d", i)
		results = append(results, tinyrag.SearchResult{
			Rank:             i,
			Score:            score,
			Scores:           map[string]any{"mock_score": score},
			DocID:            fmt.Sprintf("mock-doc-%02d", i),
			Document:         "mock-spec.pdf",
			LogicalChunkID:   fmt.Sprintf("mock-chunk-%02d", i),
			Clause:           &clause,
			SectionPath:      []string{"mock", "load-test"},
			PDFPageStart:     i,
			PDFPageEnd:       i,
			PrintedPageStart: &printedPage,
			PrintedPageEnd:   &printedPage,
			Text:             fmt.Sprintf("Mock result %d for query %q in kb=%q index=%q.", i, req.Query, req.KBID, req.IndexID),
			TextTruncated:    false,
			Metadata: map[string]any{
				"mock":           true,
				"retrieval_mode": req.RetrievalMode,
			},
		})
	}
	return results
}

func sleepFor(delay time.Duration, jitter time.Duration) {
	total := delay
	if jitter > 0 {
		total += time.Duration(rand.Int63n(int64(jitter) + 1))
	}
	if total > 0 {
		time.Sleep(total)
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write response: %v", err)
	}
}
