package memory

import (
	"context"
	"testing"

	"gval/internal/types"
)

func TestUpsertGetTenant(t *testing.T) {
	s := New()
	a := types.Chunk{ID: "chk_a", DocID: "d", TenantID: "t1", Text: "hello", Span: types.Span{End: 5}}
	b := types.Chunk{ID: "chk_b", DocID: "d", TenantID: "t2", Text: "secret", Span: types.Span{End: 6}}
	if err := s.Upsert(context.Background(), []types.Chunk{a, b}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(context.Background(), []types.ChunkID{"chk_a", "missing"})
	if err != nil || len(got) != 1 || got[0].Text != "hello" {
		t.Fatalf("get=%v err=%v", got, err)
	}
	ten, err := s.ByTenant(context.Background(), "t2")
	if err != nil || len(ten) != 1 || ten[0].ID != "chk_b" {
		t.Fatalf("tenant=%v err=%v", ten, err)
	}
	all, err := s.All(context.Background())
	if err != nil || len(all) != 2 {
		t.Fatalf("all=%v err=%v", all, err)
	}
}

func TestCanceledContext(t *testing.T) {
	s := New()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := s.Upsert(ctx, nil); err == nil {
		t.Fatal("expected ctx error")
	}
}
