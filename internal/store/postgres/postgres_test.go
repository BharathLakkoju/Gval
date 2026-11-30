package postgres

import (
	"context"
	"os"
	"testing"

	"gval/internal/types"
)

func TestUpsertGetSkipWithoutDSN(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := Migrate(ctx, pool, 4); err != nil {
		t.Fatal(err)
	}
	s := New(pool)
	ch := types.Chunk{
		ID:          "chk_test_pg",
		DocID:       "d.md",
		TenantID:    "public",
		Text:        "hello pg",
		Span:        types.Span{Start: 0, End: 8},
		HeadingPath: []string{"Hello"},
	}
	if err := s.Upsert(ctx, []types.Chunk{ch}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Get(ctx, []types.ChunkID{ch.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Text != "hello pg" {
		t.Fatalf("got %+v", got)
	}
}
