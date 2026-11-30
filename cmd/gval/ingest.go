package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"gval/internal/ingest"
	"gval/internal/types"
)

func runIngest(args []string) error {
	fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
	dir := fs.String("dir", "testdata/corpus", "directory of .md/.txt documents")
	tenant := fs.String("tenant", "public", "tenant id applied to every document")
	backend := fs.String("backend", "memory", "memory|postgres")
	dsn := fs.String("dsn", "", "postgres DSN (default DATABASE_URL)")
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
	docs, err := ingest.LoadDir(*dir, types.TenantID(*tenant))
	if err != nil {
		return err
	}
	start := time.Now()
	n, err := parts.pipeline.Ingest(ctx, docs)
	if err != nil {
		return err
	}
	fmt.Printf("ingested %d chunks from %d docs in %s (embedder=%s backend=%s)\n",
		n, len(docs), time.Since(start).Truncate(time.Millisecond), parts.embed.Name(), kind)
	return nil
}
