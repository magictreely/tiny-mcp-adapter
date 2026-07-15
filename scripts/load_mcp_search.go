//go:build ignore

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"os/signal"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type latencyRecorder struct {
	mu     sync.Mutex
	values []time.Duration
}

func (r *latencyRecorder) add(value time.Duration) {
	r.mu.Lock()
	r.values = append(r.values, value)
	r.mu.Unlock()
}

func (r *latencyRecorder) snapshot() []time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := append([]time.Duration(nil), r.values...)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func main() {
	endpoint := flag.String("endpoint", "http://127.0.0.1:8080/mcp", "adapter MCP endpoint")
	duration := flag.Duration("duration", 30*time.Second, "test duration")
	workers := flag.Int("workers", 10, "number of concurrent MCP sessions")
	qps := flag.Float64("qps", 50, "target total calls per second; 0 means no throttle")
	timeout := flag.Duration("timeout", 5*time.Second, "per tool call timeout")
	query := flag.String("query", "heat treatment requirements", "rag_search query")
	scope := flag.String("scope", "spec", "rag_search knowledge_scope; empty omits the field")
	verbose := flag.Bool("v", false, "log individual failures")
	flag.Parse()

	if *duration <= 0 {
		log.Fatal("-duration must be > 0")
	}
	if *workers <= 0 {
		log.Fatal("-workers must be > 0")
	}
	if *qps < 0 {
		log.Fatal("-qps must be >= 0")
	}
	if *timeout <= 0 {
		log.Fatal("-timeout must be > 0")
	}
	if *query == "" {
		log.Fatal("-query must not be empty")
	}

	args := map[string]string{"query": *query}
	if *scope != "" {
		args["knowledge_scope"] = *scope
	}
	rawArgs, err := json.Marshal(args)
	if err != nil {
		log.Fatalf("marshal tool arguments: %v", err)
	}

	parentCtx, cancel := context.WithTimeout(context.Background(), *duration)
	defer cancel()
	parentCtx, stop := signal.NotifyContext(parentCtx, os.Interrupt)
	defer stop()

	var (
		success   atomic.Int64
		failure   atomic.Int64
		connFail  atomic.Int64
		latencies latencyRecorder
		wg        sync.WaitGroup
	)

	start := time.Now()
	perWorkerInterval := intervalFor(*qps, *workers)
	for i := 0; i < *workers; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			runWorker(parentCtx, workerID, *endpoint, rawArgs, perWorkerInterval, *timeout, *verbose, &success, &failure, &connFail, &latencies)
		}(i + 1)
	}
	wg.Wait()
	elapsed := time.Since(start)

	printSummary(elapsed, *workers, *qps, success.Load(), failure.Load(), connFail.Load(), latencies.snapshot())
}

func runWorker(
	ctx context.Context,
	workerID int,
	endpoint string,
	rawArgs []byte,
	interval time.Duration,
	timeout time.Duration,
	verbose bool,
	success *atomic.Int64,
	failure *atomic.Int64,
	connFail *atomic.Int64,
	latencies *latencyRecorder,
) {
	client := mcp.NewClient(&mcp.Implementation{Name: "mcp-rag-search-load", Version: "v0.1.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: endpoint}, nil)
	if err != nil {
		connFail.Add(1)
		if verbose {
			log.Printf("worker %d connect failed: %v", workerID, err)
		}
		return
	}
	defer session.Close()

	var ticker *time.Ticker
	var tick <-chan time.Time
	if interval > 0 {
		ticker = time.NewTicker(interval)
		defer ticker.Stop()
		tick = ticker.C
	}

	for {
		if tick != nil {
			select {
			case <-ctx.Done():
				return
			case <-tick:
			}
		} else {
			select {
			case <-ctx.Done():
				return
			default:
			}
		}

		callCtx, cancel := context.WithTimeout(ctx, timeout)
		start := time.Now()
		_, err := session.CallTool(callCtx, &mcp.CallToolParams{
			Name:      "rag_search",
			Arguments: json.RawMessage(rawArgs),
		})
		elapsed := time.Since(start)
		cancel()

		if err != nil {
			if ctx.Err() != nil {
				return
			}
			latencies.add(elapsed)
			failure.Add(1)
			if verbose {
				log.Printf("worker %d call failed: %v", workerID, err)
			}
			continue
		}
		latencies.add(elapsed)
		success.Add(1)
	}
}

func intervalFor(totalQPS float64, workers int) time.Duration {
	if totalQPS <= 0 {
		return 0
	}
	perWorkerQPS := totalQPS / float64(workers)
	if perWorkerQPS <= 0 {
		return 0
	}
	return time.Duration(float64(time.Second) / perWorkerQPS)
}

func printSummary(elapsed time.Duration, workers int, targetQPS float64, success int64, failure int64, connFail int64, latencies []time.Duration) {
	total := success + failure
	actualQPS := float64(total) / elapsed.Seconds()

	fmt.Printf("Results in %s\n", elapsed.Round(time.Millisecond))
	fmt.Printf("  workers:       %d\n", workers)
	fmt.Printf("  target qps:    %.2f\n", targetQPS)
	fmt.Printf("  actual qps:    %.2f\n", actualQPS)
	fmt.Printf("  success:       %d\n", success)
	fmt.Printf("  failure:       %d\n", failure)
	fmt.Printf("  connect fail:  %d\n", connFail)

	if len(latencies) == 0 {
		fmt.Fprintln(os.Stdout, "  latency:       no completed calls")
		return
	}

	var sum time.Duration
	for _, value := range latencies {
		sum += value
	}
	avg := time.Duration(int64(sum) / int64(len(latencies)))
	fmt.Printf("  latency avg:   %s\n", avg.Round(time.Millisecond))
	fmt.Printf("  latency min:   %s\n", latencies[0].Round(time.Millisecond))
	fmt.Printf("  latency p50:   %s\n", percentile(latencies, 50).Round(time.Millisecond))
	fmt.Printf("  latency p95:   %s\n", percentile(latencies, 95).Round(time.Millisecond))
	fmt.Printf("  latency p99:   %s\n", percentile(latencies, 99).Round(time.Millisecond))
	fmt.Printf("  latency max:   %s\n", latencies[len(latencies)-1].Round(time.Millisecond))
}

func percentile(sorted []time.Duration, p float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	index := int(math.Ceil((p/100)*float64(len(sorted)))) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(sorted) {
		index = len(sorted) - 1
	}
	return sorted[index]
}
