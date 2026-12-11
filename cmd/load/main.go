package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/GusMartins499/sqlite-wal-lab/internal/report"
	"github.com/GusMartins499/sqlite-wal-lab/internal/store"
)

type sample struct {
	op       string
	duration time.Duration
	status   int
}

type loader struct {
	baseURL string
	client  *http.Client
	maxID   atomic.Int64
}

func main() {
	baseURL := flag.String("url", "http://127.0.0.1:8080", "API base URL")
	requests := flag.Int("requests", 20000, "requests to send in the measured phase")
	concurrency := flag.Int("concurrency", 50, "concurrent clients")
	seed := flag.Int("seed", 1000, "products created before measuring")
	label := flag.String("label", "run", "name of this run in the report")
	out := flag.String("out", "", "write the JSON result to this file")
	flag.Parse()

	l := &loader{
		baseURL: strings.TrimRight(*baseURL, "/"),
		client: &http.Client{
			Timeout: 30 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        *concurrency,
				MaxIdleConnsPerHost: *concurrency,
				MaxConnsPerHost:     *concurrency,
			},
		},
	}
	if err := l.waitHealthy(10 * time.Second); err != nil {
		log.Fatal(err)
	}

	log.Printf("seeding %d products", *seed)
	l.runWorkers(*seed, *concurrency, func(*rand.Rand) string { return "create" })

	log.Printf("sending %d requests with %d concurrent clients", *requests, *concurrency)
	start := time.Now()
	samples := l.runWorkers(*requests, *concurrency, pickOperation)
	elapsed := time.Since(start)

	result := report.Result{
		Label:          *label,
		Requests:       *requests,
		Concurrency:    *concurrency,
		Duration:       elapsed,
		RequestsPerSec: float64(*requests) / elapsed.Seconds(),
		Ops:            map[string]report.OpStats{},
	}
	byOp := map[string][]time.Duration{}
	for _, s := range samples {
		byOp[s.op] = append(byOp[s.op], s.duration)
	}
	for op, durations := range byOp {
		result.Ops[op] = report.Summarize(durations)
	}
	for _, s := range samples {
		st := result.Ops[s.op]
		switch {
		case s.status == http.StatusNotFound:
			st.NotFound++
		case s.status == 0 || s.status >= 500:
			st.Errors++
			result.Errors++
		}
		result.Ops[s.op] = st
	}

	if err := l.getJSON("/stats", &result.DB); err != nil {
		log.Fatal(err)
	}

	if *out != "" {
		if err := report.Save(*out, result); err != nil {
			log.Fatal(err)
		}
	}
	fmt.Println()
	report.Print(os.Stdout, result)
}

func pickOperation(rng *rand.Rand) string {
	switch n := rng.IntN(100); {
	case n < 60:
		return "read"
	case n < 70:
		return "list"
	case n < 85:
		return "create"
	case n < 95:
		return "update"
	default:
		return "delete"
	}
}

func (l *loader) runWorkers(total, concurrency int, pick func(*rand.Rand) string) []sample {
	var next atomic.Int64
	results := make([][]sample, concurrency)
	var wg sync.WaitGroup
	for w := range concurrency {
		wg.Go(func() {
			rng := rand.New(rand.NewPCG(uint64(w), 42))
			for next.Add(1) <= int64(total) {
				op := pick(rng)
				start := time.Now()
				status := l.do(op, rng)
				results[w] = append(results[w], sample{op: op, duration: time.Since(start), status: status})
			}
		})
	}
	wg.Wait()

	var all []sample
	for _, r := range results {
		all = append(all, r...)
	}
	return all
}

func (l *loader) do(op string, rng *rand.Rand) int {
	switch op {
	case "read":
		return l.send("GET", fmt.Sprintf("/products/%d", l.randomID(rng)), nil, nil)
	case "list":
		return l.send("GET", fmt.Sprintf("/products?limit=20&after=%d", l.randomID(rng)), nil, nil)
	case "create":
		var created store.Product
		status := l.send("POST", "/products", randomProduct(rng), &created)
		for {
			current := l.maxID.Load()
			if created.ID <= current || l.maxID.CompareAndSwap(current, created.ID) {
				break
			}
		}
		return status
	case "update":
		return l.send("PUT", fmt.Sprintf("/products/%d", l.randomID(rng)), randomProduct(rng), nil)
	case "delete":
		return l.send("DELETE", fmt.Sprintf("/products/%d", l.randomID(rng)), nil, nil)
	}
	panic("unknown operation " + op)
}

func (l *loader) randomID(rng *rand.Rand) int64 {
	return rng.Int64N(max(l.maxID.Load(), 1)) + 1
}

func randomProduct(rng *rand.Rand) store.Product {
	return store.Product{
		Name:        fmt.Sprintf("product %d", rng.IntN(1_000_000)),
		Description: strings.Repeat("lorem ipsum ", 15),
		PriceCents:  rng.Int64N(100_000),
		Stock:       rng.Int64N(500),
	}
}

func (l *loader) send(method, path string, body, out any) int {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return 0
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, l.baseURL+path, reader)
	if err != nil {
		return 0
	}
	resp, err := l.client.Do(req)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	if out != nil && resp.StatusCode < 300 {
		json.NewDecoder(resp.Body).Decode(out)
	}
	io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func (l *loader) getJSON(path string, out any) error {
	if status := l.send("GET", path, nil, out); status != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", path, status)
	}
	return nil
}

func (l *loader) waitHealthy(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if l.send("GET", "/health", nil, nil) == http.StatusNoContent {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("API at %s did not become healthy in %s", l.baseURL, timeout)
}
