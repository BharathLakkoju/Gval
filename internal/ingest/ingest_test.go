package ingest

import (
	"context"
	"testing"

	densemem "gval/internal/dense/memory"
	"gval/internal/embed"
	"gval/internal/lexical"
	"gval/internal/retrieve"
	storemem "gval/internal/store/memory"
	"gval/internal/types"
)

func TestIngestThenRetrieve(t *testing.T) {
	store := storemem.New()
	lex := lexical.New()
	dense := densemem.New()
	emb := embed.NewHash(32)
	p := New(store, emb, dense, lex)
	ctx := context.Background()
	n, err := p.Ingest(ctx, []types.Document{{
		ID:       "p.md",
		TenantID: "public",
		Text:     "## Minimum Necessary\n\nLimit protected health information to the minimum necessary for the purpose.\n",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("expected chunks")
	}
	r := retrieve.New(dense, lex, emb, store)
	rs, err := r.Search(ctx, types.Query{TenantID: "public", Text: "minimum necessary PHI", K: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(rs.Hits) == 0 {
		t.Fatal("expected hits")
	}
}
