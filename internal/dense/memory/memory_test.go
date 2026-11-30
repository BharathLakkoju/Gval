package memory

import (
	"context"
	"testing"

	"gval/internal/embed"
	"gval/internal/types"
)

func TestDenseTenantAndRank(t *testing.T) {
	idx := New()
	h := embed.NewHash(32)
	texts := []string{
		"minimum necessary protected health information",
		"firewalls and intrusion detection",
		"minimum necessary protected health information",
	}
	ids := []types.ChunkID{"chk_min", "chk_fw", "chk_other_tenant"}
	tenants := []types.TenantID{"public", "public", "other"}
	vecs, err := h.Embed(context.Background(), texts)
	if err != nil {
		t.Fatal(err)
	}
	if err := idx.Upsert(context.Background(), ids, vecs, tenants); err != nil {
		t.Fatal(err)
	}
	q, err := h.Embed(context.Background(), []string{"minimum necessary PHI"})
	if err != nil {
		t.Fatal(err)
	}
	hits, err := idx.Search(context.Background(), "public", q[0], 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 || hits[0].ChunkID != "chk_min" {
		t.Fatalf("expected chk_min first, got %v", hits)
	}
	for _, hit := range hits {
		if hit.ChunkID == "chk_other_tenant" {
			t.Fatal("tenant leaked")
		}
	}
}
