package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"gval/internal/eval"
	"gval/internal/ingest"
	"gval/internal/types"
)

func runEval(args []string) error {
	fs := flag.NewFlagSet("eval", flag.ContinueOnError)
	goldPath := fs.String("gold", "testdata/eval/gold.jsonl", "gold JSONL")
	corpus := fs.String("corpus", "testdata/corpus", "corpus directory to ingest before scoring")
	tenant := fs.String("tenant", "public", "tenant for corpus ingest")
	backend := fs.String("backend", "memory", "memory|postgres")
	dsn := fs.String("dsn", "", "postgres DSN")
	gatesPath := fs.String("gates", "eval/gates.yaml", "regression gates YAML")
	out := fs.String("out", "report.json", "report JSON path")
	mode := fs.String("mode", "all", "dense|lexical|hybrid|all")
	k := fs.Int("k", 5, "k for metrics")
	workers := fs.Int("workers", 4, "parallel queries")
	skipIngest := fs.Bool("skip-ingest", false, "do not ingest corpus (indexes already loaded)")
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

	if !*skipIngest {
		docs, err := ingest.LoadDir(*corpus, types.TenantID(*tenant))
		if err != nil {
			return err
		}
		if _, err := parts.pipeline.Ingest(ctx, docs); err != nil {
			return err
		}
	}

	gold, err := eval.LoadGold(*goldPath)
	if err != nil {
		return err
	}
	modes, err := parseModes(*mode)
	if err != nil {
		return err
	}
	runner := &eval.Runner{
		Retriever: parts.retriever,
		K:         *k,
		Modes:     modes,
		Workers:   *workers,
		Embedder:  parts.embed.Name(),
	}
	rep, err := runner.Run(ctx, gold)
	if err != nil {
		return err
	}
	if *gatesPath != "" {
		if _, statErr := os.Stat(*gatesPath); statErr == nil {
			gates, err := eval.LoadGates(*gatesPath)
			if err != nil {
				return err
			}
			if gates.K != 0 {
				// gates.K documents the k the thresholds were calibrated at
			}
			eval.ApplyGates(&rep, gates)
		}
	}
	if err := rep.WriteFile(*out); err != nil {
		return err
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep.Modes); err != nil {
		return err
	}
	if len(rep.FailedGates) > 0 {
		for _, f := range rep.FailedGates {
			fmt.Fprintln(os.Stderr, "gate failed:", f)
		}
		return fmt.Errorf("eval gates failed (%d)", len(rep.FailedGates))
	}
	return nil
}

func parseModes(s string) ([]types.Mode, error) {
	switch s {
	case "all":
		return []types.Mode{types.ModeDense, types.ModeLexical, types.ModeHybrid}, nil
	default:
		m, ok := types.ParseMode(s)
		if !ok {
			return nil, fmt.Errorf("unknown mode %q", s)
		}
		return []types.Mode{m}, nil
	}
}
