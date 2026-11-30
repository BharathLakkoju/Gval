package retrieve

import (
	"sort"

	"gval/internal/types"
)

const DefaultRRFK = 60

// RRF merges ranked lists with Reciprocal Rank Fusion. Scores from the source
// retrievers are ignored; only ranks count.
func RRF(lists [][]types.Hit, k int) []types.Hit {
	if k <= 0 {
		k = DefaultRRFK
	}
	type acc struct {
		hit   types.Hit
		score float64
	}
	merged := make(map[types.ChunkID]*acc)
	for _, list := range lists {
		for _, h := range list {
			rank := h.Rank
			if rank <= 0 {
				continue
			}
			a, ok := merged[h.ChunkID]
			if !ok {
				cp := h
				a = &acc{hit: cp}
				merged[h.ChunkID] = a
			} else if a.hit.DocID == "" && h.DocID != "" {
				a.hit.DocID = h.DocID
				a.hit.Span = h.Span
			}
			a.score += 1.0 / (float64(k) + float64(rank))
		}
	}
	ranked := make([]acc, 0, len(merged))
	for _, a := range merged {
		ranked = append(ranked, *a)
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].score == ranked[j].score {
			return ranked[i].hit.ChunkID < ranked[j].hit.ChunkID
		}
		return ranked[i].score > ranked[j].score
	})
	out := make([]types.Hit, len(ranked))
	for i, a := range ranked {
		h := a.hit
		h.Score = a.score
		h.Rank = i + 1
		out[i] = h
	}
	return out
}
