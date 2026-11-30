package eval

import (
	"context"
	"path/filepath"
	"runtime"
	"testing"

	"gval/internal/types"
)

func TestRunnerFakeRetriever(t *testing.T) {
	goldPath := testdata("eval", "gold.jsonl")
	gold, err := LoadGold(goldPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(gold) == 0 {
		t.Fatal("expected gold items")
	}

	results := map[string][]types.Hit{}
	for _, g := range gold {
		h := make([]types.Hit, len(g.Relevant))
		for i, id := range g.Relevant {
			h[i] = types.Hit{ChunkID: id, Rank: i + 1, Score: float64(len(g.Relevant) - i)}
		}
		results[g.Query] = h
	}
	r := &Runner{
		Retriever: &FakeRetriever{Results: results},
		K:         5,
		Modes:     []types.Mode{types.ModeHybrid},
		Workers:   2,
	}
	rep, err := r.Run(context.Background(), gold)
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Modes) != 1 {
		t.Fatalf("modes=%d", len(rep.Modes))
	}
	if rep.Modes[0].Recall != 1 {
		t.Fatalf("perfect fake should have recall 1, got %v", rep.Modes[0].Recall)
	}
	if rep.Modes[0].MRR != 1 {
		t.Fatalf("perfect fake should have mrr 1, got %v", rep.Modes[0].MRR)
	}

	gates := Gates{K: 5, MinRecall: 0.99, MinMRR: 0.99, MinNDCG: 0.99, Mode: "hybrid"}
	ApplyGates(&rep, gates)
	if len(rep.FailedGates) != 0 {
		t.Fatalf("unexpected failures: %v", rep.FailedGates)
	}
}

func TestLoadGoldFile(t *testing.T) {
	if _, err := LoadGold(testdata("eval", "gold.jsonl")); err != nil {
		t.Fatal(err)
	}
}

func testdata(elem ...string) string {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Join(filepath.Dir(file), "..", "..")
	parts := append([]string{root, "testdata"}, elem...)
	return filepath.Join(parts...)
}
