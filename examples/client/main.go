package main

import (
	"context"
	"fmt"
	"os"
	"time"

	gvalv1 "gval/api/gval/v1"
	"gval/internal/client"
)

func main() {
	addr := os.Getenv("GVAL_ADDR")
	if addr == "" {
		fmt.Fprintln(os.Stderr, "GVAL_ADDR is required")
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	conn, err := client.Dial(ctx, addr, client.InsecureFromEnv())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer conn.Close()

	cli := gvalv1.NewEngineClient(conn)
	res, err := cli.Search(ctx, &gvalv1.SearchRequest{
		TenantId: "public",
		Query:    "minimum necessary protected health information",
		K:        5,
		Mode:     gvalv1.Mode_MODE_HYBRID,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, h := range res.Hits {
		fmt.Printf("%s\t%s\t%.4f\n", h.ChunkId, h.DocId, h.Score)
	}
}
