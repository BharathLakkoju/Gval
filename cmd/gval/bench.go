package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/HdrHistogram/hdrhistogram-go"

	"gval/internal/eval"
	"gval/internal/ingest"
	"gval/internal/types"
)

func runBench(args []string) error {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	goldPath := fs.String("gold", "testdata/eval/gold.jsonl", "queries (gold JSONL)")
	corpus := fs.String("corpus", "testdata/corpus", "corpus directory")
	tenant := fs.String("tenant", "public", "tenant")
	backend := fs.String("backend", "memory", "memory|postgres")
	dsn := fs.String("dsn", "", "postgres DSN")
	repeat := fs.Int("repeat", 20, "times to run each query")
	k := fs.Int("k", 5, "k")
	if err := fs.Parse(args); err != nil {
		return err
	}
	kind, err := parseBackend(*backend)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	parts, err := wire(ctx, kind, *dsn)
	if err != nil {
		return err
	}
	defer parts.Close()
	docs, err := ingest.LoadDir(*corpus, types.TenantID(*tenant))
	if err != nil {
		return err
	}
	if _, err := parts.pipeline.Ingest(ctx, docs); err != nil {
		return err
	}
	gold, err := eval.LoadGold(*goldPath)
	if err != nil {
		return err
	}
	hist := hdrhistogram.New(1, 10_000_000, 3)
	var n int
	start := time.Now()
	for i := 0; i < *repeat; i++ {
		for _, item := range gold {
			rs, err := parts.retriever.Search(ctx, types.Query{
				TenantID: item.TenantID,
				Text:     item.Query,
				K:        *k,
				Mode:     types.ModeHybrid,
			})
			if err != nil {
				return err
			}
			us := rs.Took.Microseconds()
			if us < 1 {
				us = 1
			}
			_ = hist.RecordValue(us)
			n++
		}
	}
	elapsed := time.Since(start)
	fmt.Printf("queries=%d elapsed=%s qps=%.1f p50_ms=%.3f p99_ms=%.3f embedder=%s\n",
		n, elapsed.Truncate(time.Millisecond), float64(n)/elapsed.Seconds(),
		float64(hist.ValueAtQuantile(50))/1000.0,
		float64(hist.ValueAtQuantile(99))/1000.0,
		parts.embed.Name())
	return nil
}
