package retrieve

import (
	"context"
	"strings"
	"testing"
	"time"

	"gval/internal/chunker"
	densemem "gval/internal/dense/memory"
	"gval/internal/embed"
	"gval/internal/lexical"
	storemem "gval/internal/store/memory"
	"gval/internal/types"
)

func testEngine(t *testing.T) (*Retriever, *storemem.Store) {
	t.Helper()
	store := storemem.New()
	lex := lexical.New()
	dense := densemem.New()
	emb := embed.NewHash(32)
	r := New(dense, lex, emb, store)
	doc := types.Document{
		ID:       "hipaa-privacy.md",
		TenantID: "public",
		Text: `# HIPAA

## Minimum Necessary

When using or disclosing protected health information, a covered entity must make reasonable efforts to limit PHI to the minimum necessary.

## Access Rights

An individual has a right of access to inspect and obtain a copy of PHI in a designated record set.
`,
	}
	chunks := chunker.New(chunker.Options{}).Split(doc)
	if len(chunks) == 0 {
		t.Fatal("no chunks")
	}
	ctx := context.Background()
	if err := store.Upsert(ctx, chunks); err != nil {
		t.Fatal(err)
	}
	if err := lex.Upsert(ctx, chunks); err != nil {
		t.Fatal(err)
	}
	ids := make([]types.ChunkID, len(chunks))
	tenants := make([]types.TenantID, len(chunks))
	texts := make([]string, len(chunks))
	for i, c := range chunks {
		ids[i] = c.ID
		tenants[i] = c.TenantID
		texts[i] = c.Text
	}
	vecs, err := emb.Embed(ctx, texts)
	if err != nil {
		t.Fatal(err)
	}
	if err := dense.Upsert(ctx, ids, vecs, tenants); err != nil {
		t.Fatal(err)
	}
	return r, store
}

func TestAblationsHonorMode(t *testing.T) {
	r, _ := testEngine(t)
	ctx := context.Background()
	q := types.Query{TenantID: "public", Text: "minimum necessary protected health information", K: 5}

	q.Mode = types.ModeLexical
	lex, err := r.Search(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	q.Mode = types.ModeDense
	den, err := r.Search(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	q.Mode = types.ModeHybrid
	hyb, err := r.Search(ctx, q)
	if err != nil {
		t.Fatal(err)
	}
	if len(lex.Hits) == 0 || len(den.Hits) == 0 || len(hyb.Hits) == 0 {
		t.Fatalf("empty results lex=%d dense=%d hybrid=%d", len(lex.Hits), len(den.Hits), len(hyb.Hits))
	}
	if !strings.Contains(strings.ToLower(hitText(t, r, lex.Hits[0])), "minimum") {
		t.Fatalf("lexical top hit should mention minimum, id=%s", lex.Hits[0].ChunkID)
	}
}

func hitText(t *testing.T, r *Retriever, h types.Hit) string {
	t.Helper()
	chunks, err := r.Store.Get(context.Background(), []types.ChunkID{h.ChunkID})
	if err != nil || len(chunks) == 0 {
		return ""
	}
	return chunks[0].Text
}

func TestSearchCanceled(t *testing.T) {
	r, _ := testEngine(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := r.Search(ctx, types.Query{TenantID: "public", Text: "minimum necessary", K: 3})
	if err == nil {
		t.Fatal("expected canceled context to fail")
	}
}

func TestSearchDeadline(t *testing.T) {
	r := New(&slowDense{}, lexical.New(), embed.NewHash(8), storemem.New())
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := r.Search(ctx, types.Query{TenantID: "public", Text: "hello world", K: 3, Mode: types.ModeDense})
	if err == nil {
		t.Fatal("expected deadline error")
	}
}

type slowDense struct{}

func (s *slowDense) Upsert(context.Context, []types.ChunkID, [][]float32, []types.TenantID) error {
	return nil
}

func (s *slowDense) Search(ctx context.Context, _ types.TenantID, _ []float32, _ int) ([]types.Hit, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(2 * time.Second):
		return nil, nil
	}
}
