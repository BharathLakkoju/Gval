package eval

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"

	densemem "gval/internal/dense/memory"
	"gval/internal/embed"
	"gval/internal/ingest"
	"gval/internal/lexical"
	"gval/internal/retrieve"
	storemem "gval/internal/store/memory"
	"gval/internal/types"
)

func TestFixtureCorpusMeetsGates(t *testing.T) {
	root := repoRoot()
	docs, err := ingest.LoadDir(filepath.Join(root, "testdata", "corpus"), "public")
	if err != nil {
		t.Fatal(err)
	}
	store := storemem.New()
	lex := lexical.New()
	dense := densemem.New()
	emb := embed.NewHash(64)
	pipe := ingest.New(store, emb, dense, lex)
	ctx := context.Background()
	if _, err := pipe.Ingest(ctx, docs); err != nil {
		t.Fatal(err)
	}
	gold, err := LoadGold(filepath.Join(root, "testdata", "eval", "gold.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if gold[0].Relevant[0] == "PLACEHOLDER" {
		t.Fatal("gold.jsonl still has PLACEHOLDER ids; generate with: go run ./cmd/gval chunks")
	}
	r := &Runner{
		Retriever: retrieve.New(dense, lex, emb, store),
		K:         5,
		Modes:     []types.Mode{types.ModeHybrid, types.ModeLexical},
		Workers:   2,
		Embedder:  emb.Name(),
	}
	rep, err := r.Run(ctx, gold)
	if err != nil {
		t.Fatal(err)
	}
	gates, err := LoadGates(filepath.Join(root, "eval", "gates.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	ApplyGates(&rep, gates)
	if len(rep.FailedGates) > 0 {
		t.Fatalf("gates failed: %v\nmodes=%+v", rep.FailedGates, rep.Modes)
	}
}

func repoRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..")
}
