package lexical

import (
	"context"
	"testing"

	"gval/internal/types"
)

func TestBM25RanksRelevantChunk(t *testing.T) {
	idx := New()
	chunks := []types.Chunk{
		{
			ID: "chk_min", DocID: "hipaa", TenantID: "public",
			Text: "a covered entity must limit protected health information to the minimum necessary to accomplish the purpose",
			Span: types.Span{End: 10},
		},
		{
			ID: "chk_access", DocID: "hipaa", TenantID: "public",
			Text: "an individual has a right of access to inspect and obtain a copy of phi in a designated record set",
			Span: types.Span{Start: 20, End: 40},
		},
		{
			ID: "chk_other", DocID: "soc2", TenantID: "public",
			Text: "the entity implements firewalls and intrusion detection at system boundaries",
			Span: types.Span{Start: 40, End: 60},
		},
		{
			ID: "chk_secret", DocID: "hipaa", TenantID: "other",
			Text: "minimum necessary protected health information disclosure",
			Span: types.Span{End: 10},
		},
	}
	if err := idx.Upsert(context.Background(), chunks); err != nil {
		t.Fatal(err)
	}
	hits, err := idx.Search(context.Background(), "public", "minimum necessary PHI disclosure", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 || hits[0].ChunkID != "chk_min" {
		t.Fatalf("expected chk_min first, got %v", hits)
	}
	for _, h := range hits {
		if h.ChunkID == "chk_secret" {
			t.Fatal("tenant leaked")
		}
	}
}

func TestBM25UpsertReplaces(t *testing.T) {
	idx := New()
	c := types.Chunk{ID: "chk_a", DocID: "d", TenantID: "t", Text: "alpha beta", Span: types.Span{End: 10}}
	if err := idx.Upsert(context.Background(), []types.Chunk{c}); err != nil {
		t.Fatal(err)
	}
	c.Text = "gamma delta"
	if err := idx.Upsert(context.Background(), []types.Chunk{c}); err != nil {
		t.Fatal(err)
	}
	hits, _ := idx.Search(context.Background(), "t", "alpha", 5)
	if len(hits) != 0 {
		t.Fatalf("old terms should be gone, got %v", hits)
	}
	hits, _ = idx.Search(context.Background(), "t", "gamma", 5)
	if len(hits) != 1 {
		t.Fatalf("expected gamma, got %v", hits)
	}
}

func TestTokenizeStops(t *testing.T) {
	toks := Tokenize("The Minimum Necessary of PHI")
	joined := ""
	for _, t := range toks {
		joined += t + ","
	}
	if joined != "minimum,necessary,phi," {
		t.Fatalf("tokens=%v", toks)
	}
}
