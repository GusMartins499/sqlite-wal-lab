package main

import (
	"fmt"
	"log"
	"os"

	"github.com/GusMartins499/sqlite-wal-lab/internal/report"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: compare <result.json> <result.json> [...]")
		os.Exit(2)
	}
	var results []report.Result
	for _, path := range os.Args[1:] {
		r, err := report.Load(path)
		if err != nil {
			log.Fatalf("%s: %v", path, err)
		}
		results = append(results, r)
	}
	report.Print(os.Stdout, results...)
}
