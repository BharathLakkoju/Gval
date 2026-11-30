package lexical

import (
	"context"
	"math"
	"runtime"
	"sort"
	"sync"

	"gval/internal/types"
)

const (
	defaultK1 = 1.2
	defaultB  = 0.75
)

var _ types.LexicalIndex = (*Index)(nil)

// Index is a handwritten BM25 inverted index. Postings are the source of
// lexical scores; they are a projection of ChunkStore text and can be rebuilt.
type Index struct {
	k1 float64
	b  float64

	mu sync.RWMutex

	// per-chunk state for incremental upsert
	chunkTokens map[types.ChunkID][]string
	chunkLen    map[types.ChunkID]int
	chunkTenant map[types.ChunkID]types.TenantID
	chunkDoc    map[types.ChunkID]types.DocID
	chunkSpan   map[types.ChunkID]types.Span

	// term -> chunk -> tf
	postings map[string]map[types.ChunkID]int
}

func New() *Index {
	return &Index{
		k1:          defaultK1,
		b:           defaultB,
		chunkTokens: make(map[types.ChunkID][]string),
		chunkLen:    make(map[types.ChunkID]int),
		chunkTenant: make(map[types.ChunkID]types.TenantID),
		chunkDoc:    make(map[types.ChunkID]types.DocID),
		chunkSpan:   make(map[types.ChunkID]types.Span),
		postings:    make(map[string]map[types.ChunkID]int),
	}
}

func (idx *Index) Upsert(ctx context.Context, chunks []types.Chunk) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	idx.mu.Lock()
	defer idx.mu.Unlock()
	for _, c := range chunks {
		if err := ctx.Err(); err != nil {
			return err
		}
		idx.removeLocked(c.ID)
		toks := Tokenize(c.Text)
		idx.chunkTokens[c.ID] = toks
		idx.chunkLen[c.ID] = len(toks)
		idx.chunkTenant[c.ID] = c.TenantID
		idx.chunkDoc[c.ID] = c.DocID
		idx.chunkSpan[c.ID] = c.Span
		tf := make(map[string]int, len(toks))
		for _, t := range toks {
			tf[t]++
		}
		for t, n := range tf {
			m, ok := idx.postings[t]
			if !ok {
				m = make(map[types.ChunkID]int)
				idx.postings[t] = m
			}
			m[c.ID] = n
		}
	}
	return nil
}

func (idx *Index) removeLocked(id types.ChunkID) {
	toks, ok := idx.chunkTokens[id]
	if !ok {
		return
	}
	seen := make(map[string]struct{})
	for _, t := range toks {
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		if m, ok := idx.postings[t]; ok {
			delete(m, id)
			if len(m) == 0 {
				delete(idx.postings, t)
			}
		}
	}
	delete(idx.chunkTokens, id)
	delete(idx.chunkLen, id)
	delete(idx.chunkTenant, id)
	delete(idx.chunkDoc, id)
	delete(idx.chunkSpan, id)
}

func (idx *Index) Search(ctx context.Context, tenant types.TenantID, q string, k int) ([]types.Hit, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	k = types.DefaultK(k)
	qtoks := Tokenize(q)
	if len(qtoks) == 0 {
		return nil, nil
	}

	idx.mu.RLock()
	defer idx.mu.RUnlock()

	N := float64(len(idx.chunkLen))
	if N == 0 {
		return nil, nil
	}
	var sumDL int
	for _, dl := range idx.chunkLen {
		sumDL += dl
	}
	avgdl := float64(sumDL) / N

	type scored struct {
		id    types.ChunkID
		score float64
	}
	scores := make(map[types.ChunkID]float64)
	for i, term := range qtoks {
		if i%32 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		post, ok := idx.postings[term]
		if !ok {
			continue
		}
		df := float64(len(post))
		idf := math.Log((N-df+0.5)/(df+0.5) + 1)
		for id, tf := range post {
			if idx.chunkTenant[id] != tenant {
				continue
			}
			dl := float64(idx.chunkLen[id])
			tfF := float64(tf)
			num := tfF * (idx.k1 + 1)
			den := tfF + idx.k1*(1-idx.b+idx.b*dl/avgdl)
			scores[id] += idf * num / den
		}
	}

	ranked := make([]scored, 0, len(scores))
	for id, sc := range scores {
		ranked = append(ranked, scored{id: id, score: sc})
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
		hits[i] = types.Hit{
			ChunkID: r.id,
			DocID:   idx.chunkDoc[r.id],
			Span:    idx.chunkSpan[r.id],
			Score:   r.score,
			Rank:    i + 1,
		}
	}
	runtime.KeepAlive(avgdl)
	return hits, nil
}

func (idx *Index) Len() int {
	idx.mu.RLock()
	defer idx.mu.RUnlock()
	return len(idx.chunkLen)
}
