package memory

import (
	"context"
	"math"
	"sort"
	"sync"

	"gval/internal/types"
)

type entry struct {
	id     types.ChunkID
	tenant types.TenantID
	vec    []float32
}

var _ types.DenseIndex = (*Index)(nil)

// Index is a brute-force cosine index. Tenant filtering happens inside Search,
// never after a merge.
type Index struct {
	mu      sync.RWMutex
	entries []entry
	byID    map[types.ChunkID]int
}

func New() *Index {
	return &Index{byID: make(map[types.ChunkID]int)}
}

func (idx *Index) Upsert(ctx context.Context, ids []types.ChunkID, vecs [][]float32, tenants []types.TenantID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(ids) != len(vecs) || len(ids) != len(tenants) {
		return errLen
	}
	idx.mu.Lock()
	defer idx.mu.Unlock()
	for i, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		vec := cloneVec(vecs[i])
		e := entry{id: id, tenant: tenants[i], vec: vec}
		if pos, ok := idx.byID[id]; ok {
			idx.entries[pos] = e
			continue
		}
		idx.byID[id] = len(idx.entries)
		idx.entries = append(idx.entries, e)
	}
	return nil
}

type lenError string

func (e lenError) Error() string { return string(e) }

const errLen = lenError("dense: ids, vecs, and tenants must have the same length")

func (idx *Index) Search(ctx context.Context, tenant types.TenantID, q []float32, k int) ([]types.Hit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	k = types.DefaultK(k)
	idx.mu.RLock()
	defer idx.mu.RUnlock()

	type scored struct {
		id    types.ChunkID
		score float64
	}
	var ranked []scored
	for i, e := range idx.entries {
		if i%64 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if e.tenant != tenant {
			continue
		}
		s := cosine(q, e.vec)
		ranked = append(ranked, scored{id: e.id, score: s})
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].score == ranked[j].score {
			return ranked[i].id < ranked[j].id
		}
		return ranked[i].score > ranked[j].score
	})
	if len(ranked) > k {
		ranked = ranked[:k]
	}
	hits := make([]types.Hit, len(ranked))
	for i, r := range ranked {
		hits[i] = types.Hit{ChunkID: r.id, Score: r.score, Rank: i + 1}
	}
	return hits, nil
}

func cosine(a, b []float32) float64 {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	var dot, na, nb float64
	for i := 0; i < n; i++ {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func cloneVec(v []float32) []float32 {
	out := make([]float32, len(v))
	copy(out, v)
	return out
}
