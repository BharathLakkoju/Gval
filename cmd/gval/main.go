package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	var err error
	switch cmd {
	case "ingest":
		err = runIngest(args)
	case "eval":
		err = runEval(args)
	case "serve":
		err = runServe(args)
	case "bench":
		err = runBench(args)
	case "chunks":
		err = runChunks(args)
	case "help", "-h", "--help":
		usage()
		return
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `gval — hybrid retrieval engine + eval harness

Usage:
  gval ingest [flags]   chunk, embed, and index a directory
  gval ingest -addr host:port [-insecure]   ingest through a running Engine
  gval eval   [flags]   ingest (optional) and score a gold JSONL file
  gval serve  [flags]   start the gRPC engine
  gval bench  [flags]   report p50/p99 latency for a query set
  gval chunks [flags]   print chunk ids for labeling gold data

Backends: memory (default, CI) | postgres (DATABASE_URL)

`)
}
