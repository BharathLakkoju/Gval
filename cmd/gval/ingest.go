package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	gvalv1 "gval/api/gval/v1"
	"gval/internal/client"
	"gval/internal/ingest"
	"gval/internal/types"
)

func runIngest(args []string) error {
	fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
	dir := fs.String("dir", "testdata/corpus", "directory of .md/.txt documents")
	tenant := fs.String("tenant", "public", "tenant id applied to every document")
	backend := fs.String("backend", "memory", "memory|postgres")
	dsn := fs.String("dsn", "", "postgres DSN (default DATABASE_URL)")
	addr := fs.String("addr", "", "Engine gRPC address. When set, ingest goes through Engine.Ingest")
	plain := fs.Bool("insecure", client.InsecureFromEnv(), "plain h2c, no TLS")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *addr == "" {
		*addr = os.Getenv("GVAL_ADDR")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	docs, err := ingest.LoadDir(*dir, types.TenantID(*tenant))
	if err != nil {
		return err
	}
	start := time.Now()
	if *addr != "" {
		n, err := ingestViaEngine(ctx, *addr, *plain, docs)
		if err != nil {
			return err
		}
		fmt.Printf("ingested %d chunks from %d docs in %s (addr=%s)\n",
			n, len(docs), time.Since(start).Truncate(time.Millisecond), *addr)
		return nil
	}
	kind, err := parseBackend(*backend)
	if err != nil {
		return err
	}
	parts, err := wire(ctx, kind, *dsn)
	if err != nil {
		return err
	}
	defer parts.Close()
	n, err := parts.pipeline.Ingest(ctx, docs)
	if err != nil {
		return err
	}
	fmt.Printf("ingested %d chunks from %d docs in %s (embedder=%s backend=%s)\n",
		n, len(docs), time.Since(start).Truncate(time.Millisecond), parts.embed.Name(), kind)
	return nil
}

func ingestViaEngine(ctx context.Context, addr string, plain bool, docs []types.Document) (int32, error) {
	conn, err := client.Dial(ctx, addr, plain)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	return ingestViaClient(ctx, gvalv1.NewEngineClient(conn), docs)
}

func ingestViaClient(ctx context.Context, cli gvalv1.EngineClient, docs []types.Document) (int32, error) {
	pb := make([]*gvalv1.Document, len(docs))
	for i, d := range docs {
		pb[i] = &gvalv1.Document{
			DocId:    string(d.ID),
			TenantId: string(d.TenantID),
			Text:     d.Text,
			Filename: d.Filename,
		}
	}
	res, err := cli.Ingest(ctx, &gvalv1.IngestRequest{Documents: pb})
	if err != nil {
		return 0, err
	}
	return res.GetChunksWritten(), nil
}
