package eval

import (
	"context"
	"time"

	"gval/internal/types"
)

var _ types.Retriever = (*FakeRetriever)(nil)

// FakeRetriever returns predetermined hits keyed by query text.
// Used to prove metric math before any index exists.
type FakeRetriever struct {
	Results map[string][]types.Hit
	Delay   time.Duration
}

func (f *FakeRetriever) Search(ctx context.Context, q types.Query) (types.ResultSet, error) {
	start := time.Now()
	if err := ctx.Err(); err != nil {
		return types.ResultSet{}, err
	}
	if f.Delay > 0 {
		select {
		case <-ctx.Done():
			return types.ResultSet{}, ctx.Err()
		case <-time.After(f.Delay):
		}
	}
	src := f.Results[q.Text]
	k := types.DefaultK(q.K)
	if k > len(src) {
		k = len(src)
	}
	hits := make([]types.Hit, k)
	copy(hits, src[:k])
	for i := range hits {
		hits[i].Rank = i + 1
	}
	return types.ResultSet{Hits: hits, Took: time.Since(start)}, nil
}
