package eval

import (
	"math"
	"testing"

	"gval/internal/types"
)

func hits(ids ...string) []types.Hit {
	out := make([]types.Hit, len(ids))
	for i, id := range ids {
		out[i] = types.Hit{ChunkID: types.ChunkID(id), Rank: i + 1}
	}
	return out
}

func ids(ss ...string) []types.ChunkID {
	out := make([]types.ChunkID, len(ss))
	for i, s := range ss {
		out[i] = types.ChunkID(s)
	}
	return out
}

func TestRecallPrecisionMRR(t *testing.T) {
	h := hits("a", "x", "b")
	rel := ids("a", "b", "c")
	if got := RecallAtK(h, rel, 3); math.Abs(got-2.0/3.0) > 1e-9 {
		t.Fatalf("recall=%v", got)
	}
	if got := PrecisionAtK(h, rel, 3); math.Abs(got-2.0/3.0) > 1e-9 {
		t.Fatalf("precision=%v", got)
	}
	if got := MRR(h, rel); math.Abs(got-1.0) > 1e-9 {
		t.Fatalf("mrr=%v want 1", got)
	}
	h2 := hits("x", "a")
	if got := MRR(h2, rel); math.Abs(got-0.5) > 1e-9 {
		t.Fatalf("mrr=%v want 0.5", got)
	}
	if got := MRR(hits("z"), rel); got != 0 {
		t.Fatalf("mrr=%v want 0", got)
	}
}

func TestNDCGKnownExample(t *testing.T) {
	// Two relevant docs, first and third positions, unit gains.
	// DCG = 1/log2(2) + 1/log2(4) = 1 + 0.5 = 1.5
	// IDCG = 1/log2(2) + 1/log2(3) = 1 + 1/log2(3)
	h := hits("a", "x", "b")
	rel := ids("a", "b")
	got := NDCGAtK(h, rel, nil, 3)
	idcg := 1.0 + 1.0/math.Log2(3)
	want := 1.5 / idcg
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("ndcg=%v want %v", got, want)
	}
}

func TestRecallEmptyGold(t *testing.T) {
	if RecallAtK(hits("a"), nil, 1) != 0 {
		t.Fatal("empty gold should be 0")
	}
}
