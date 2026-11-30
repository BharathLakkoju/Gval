package retrieve

import (
	"context"
	"fmt"
	"time"

	"golang.org/x/sync/errgroup"

	"gval/internal/types"
)

var _ types.Retriever = (*Retriever)(nil)

type Retriever struct {
	Dense  types.DenseIndex
	Lex    types.LexicalIndex
	Embed  types.Embedder
	Store  types.ChunkStore
	RRFK   int
	FetchK int
}

func New(dense types.DenseIndex, lex types.LexicalIndex, embed types.Embedder, store types.ChunkStore) *Retriever {
	return &Retriever{
		Dense:  dense,
		Lex:    lex,
		Embed:  embed,
		Store:  store,
		RRFK:   DefaultRRFK,
		FetchK: 20,
	}
}

func (r *Retriever) Search(ctx context.Context, q types.Query) (types.ResultSet, error) {
	start := time.Now()
	if err := types.ValidateQuery(q); err != nil {
		return types.ResultSet{}, err
	}
	if err := ctx.Err(); err != nil {
		return types.ResultSet{}, err
	}
	k := types.DefaultK(q.K)
	fetch := r.FetchK
	if fetch < k {
		fetch = k
	}

	var hits []types.Hit
	var err error
	switch q.Mode {
	case types.ModeDense:
		hits, err = r.dense(ctx, q.TenantID, q.Text, fetch)
	case types.ModeLexical:
		hits, err = r.lexical(ctx, q.TenantID, q.Text, fetch)
	default:
		hits, err = r.hybrid(ctx, q.TenantID, q.Text, fetch)
	}
	if err != nil {
		return types.ResultSet{}, err
	}
	if len(hits) > k {
		hits = hits[:k]
		for i := range hits {
			hits[i].Rank = i + 1
		}
	}
	hits, err = r.hydrate(ctx, hits)
	if err != nil {
		return types.ResultSet{}, err
	}
	return types.ResultSet{Hits: hits, Took: time.Since(start)}, nil
}

func (r *Retriever) hybrid(ctx context.Context, tenant types.TenantID, text string, k int) ([]types.Hit, error) {
	g, ctx := errgroup.WithContext(ctx)
	var denseHits, lexHits []types.Hit
	g.Go(func() error {
		h, err := r.dense(ctx, tenant, text, k)
		denseHits = h
		return err
	})
	g.Go(func() error {
		h, err := r.lexical(ctx, tenant, text, k)
		lexHits = h
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	rrfk := r.RRFK
	if rrfk <= 0 {
		rrfk = DefaultRRFK
	}
	return RRF([][]types.Hit{denseHits, lexHits}, rrfk), nil
}

func (r *Retriever) dense(ctx context.Context, tenant types.TenantID, text string, k int) ([]types.Hit, error) {
	if r.Dense == nil || r.Embed == nil {
		return nil, fmt.Errorf("retriever: dense index or embedder is not configured")
	}
	vecs, err := r.Embed.Embed(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	if len(vecs) != 1 {
		return nil, fmt.Errorf("retriever: embedder returned %d vectors", len(vecs))
	}
	return r.Dense.Search(ctx, tenant, vecs[0], k)
}

func (r *Retriever) lexical(ctx context.Context, tenant types.TenantID, text string, k int) ([]types.Hit, error) {
	if r.Lex == nil {
		return nil, fmt.Errorf("retriever: lexical index is not configured")
	}
	return r.Lex.Search(ctx, tenant, text, k)
}

func (r *Retriever) hydrate(ctx context.Context, hits []types.Hit) ([]types.Hit, error) {
	if r.Store == nil || len(hits) == 0 {
		return hits, nil
	}
	ids := make([]types.ChunkID, len(hits))
	for i, h := range hits {
		ids[i] = h.ChunkID
	}
	chunks, err := r.Store.Get(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[types.ChunkID]types.Chunk, len(chunks))
	for _, c := range chunks {
		byID[c.ID] = c
	}
	for i, h := range hits {
		c, ok := byID[h.ChunkID]
		if !ok {
			continue
		}
		hits[i].DocID = c.DocID
		hits[i].Span = c.Span
	}
	return hits, nil
}
