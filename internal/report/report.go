package report

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"text/tabwriter"
	"time"

	"github.com/GusMartins499/sqlite-wal-lab/internal/store"
)

var Operations = []string{"read", "list", "create", "update", "delete"}

type OpStats struct {
	Count    int           `json:"count"`
	Errors   int           `json:"errors"`
	NotFound int           `json:"not_found"`
	P50      time.Duration `json:"p50_ns"`
	P95      time.Duration `json:"p95_ns"`
	P99      time.Duration `json:"p99_ns"`
	Max      time.Duration `json:"max_ns"`
}

type Result struct {
	Label          string             `json:"label"`
	Requests       int                `json:"requests"`
	Concurrency    int                `json:"concurrency"`
	Duration       time.Duration      `json:"duration_ns"`
	RequestsPerSec float64            `json:"requests_per_sec"`
	Errors         int                `json:"errors"`
	Ops            map[string]OpStats `json:"ops"`
	DB             store.Stats        `json:"db"`
}

func Summarize(durations []time.Duration) OpStats {
	if len(durations) == 0 {
		return OpStats{}
	}
	sorted := slices.Clone(durations)
	slices.Sort(sorted)
	at := func(p float64) time.Duration {
		return sorted[int(p*float64(len(sorted)-1))]
	}
	return OpStats{
		Count: len(sorted),
		P50:   at(0.50),
		P95:   at(0.95),
		P99:   at(0.99),
		Max:   sorted[len(sorted)-1],
	}
}

func Save(path string, r Result) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func Load(path string) (Result, error) {
	var r Result
	data, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	return r, json.Unmarshal(data, &r)
}

func Print(out io.Writer, results ...Result) {
	tw := tabwriter.NewWriter(out, 0, 0, 3, ' ', tabwriter.AlignRight)
	defer tw.Flush()

	row := func(name string, value func(Result) string) {
		fmt.Fprint(tw, name+"\t")
		for _, r := range results {
			fmt.Fprint(tw, value(r)+"\t")
		}
		fmt.Fprintln(tw)
	}

	row("", func(r Result) string { return r.Label })
	row("journal_mode", func(r Result) string { return r.DB.JournalMode })
	row("synchronous", func(r Result) string { return r.DB.Synchronous })
	row("requests", func(r Result) string { return fmt.Sprint(r.Requests) })
	row("concurrency", func(r Result) string { return fmt.Sprint(r.Concurrency) })
	row("", func(Result) string { return "" })
	row("total time", func(r Result) string { return r.Duration.Round(time.Millisecond).String() })
	row("requests/s", func(r Result) string { return fmt.Sprintf("%.0f", r.RequestsPerSec) })
	row("errors (5xx)", func(r Result) string { return fmt.Sprint(r.Errors) })

	for _, op := range Operations {
		row("", func(Result) string { return "" })
		row(op+" count", func(r Result) string { return fmt.Sprint(r.Ops[op].Count) })
		row(op+" p50", func(r Result) string { return ms(r.Ops[op].P50) })
		row(op+" p95", func(r Result) string { return ms(r.Ops[op].P95) })
		row(op+" p99", func(r Result) string { return ms(r.Ops[op].P99) })
		row(op+" max", func(r Result) string { return ms(r.Ops[op].Max) })
		row(op+" errors", func(r Result) string { return fmt.Sprint(r.Ops[op].Errors) })
	}

	row("", func(Result) string { return "" })
	row("rows at the end", func(r Result) string { return fmt.Sprint(r.DB.Rows) })
	row("db file", func(r Result) string { return kb(r.DB.DBFileBytes) })
	row("-wal file", func(r Result) string { return kb(r.DB.WALFileBytes) })
}

func ms(d time.Duration) string {
	return fmt.Sprintf("%.2fms", float64(d)/float64(time.Millisecond))
}

func kb(n int64) string {
	return fmt.Sprintf("%dKB", n/1024)
}
