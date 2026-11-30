package eval

import (
	"math"

	"gval/internal/types"
)

const defaultGain = 1.0

func relevantSet(ids []types.ChunkID) map[types.ChunkID]struct{} {
	out := make(map[types.ChunkID]struct{}, len(ids))
	for _, id := range ids {
		out[id] = struct{}{}
	}
	return out
}

func gainOf(gains map[string]float64, id types.ChunkID) float64 {
	if gains != nil {
		if g, ok := gains[string(id)]; ok {
			return g
		}
	}
	return defaultGain
}

// RecallAtK is |retrieved ∩ relevant| / |relevant|. Empty gold yields 0.
func RecallAtK(hits []types.Hit, relevant []types.ChunkID, k int) float64 {
	if len(relevant) == 0 {
		return 0
	}
	gold := relevantSet(relevant)
	if k <= 0 || k > len(hits) {
		k = len(hits)
	}
	var tp int
	seen := make(map[types.ChunkID]struct{})
	for i := 0; i < k; i++ {
		id := hits[i].ChunkID
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		if _, ok := gold[id]; ok {
			tp++
		}
	}
	return float64(tp) / float64(len(relevant))
}

// PrecisionAtK is |retrieved ∩ relevant| / k, using min(k, |hits|) as the
// denominator when fewer than k hits were returned.
func PrecisionAtK(hits []types.Hit, relevant []types.ChunkID, k int) float64 {
	if k <= 0 {
		k = len(hits)
	}
	if k == 0 {
		return 0
	}
	denom := k
	if len(hits) < k {
		denom = len(hits)
	}
	if denom == 0 {
		return 0
	}
	gold := relevantSet(relevant)
	var tp int
	limit := denom
	for i := 0; i < limit; i++ {
		if _, ok := gold[hits[i].ChunkID]; ok {
			tp++
		}
	}
	return float64(tp) / float64(denom)
}

// MRR is 1/rank of the first relevant hit (1-based). Zero if none appear.
func MRR(hits []types.Hit, relevant []types.ChunkID) float64 {
	gold := relevantSet(relevant)
	for i, h := range hits {
		if _, ok := gold[h.ChunkID]; ok {
			return 1.0 / float64(i+1)
		}
	}
	return 0
}

func dcg(hits []types.Hit, gains map[string]float64, relevant map[types.ChunkID]struct{}, k int) float64 {
	if k <= 0 || k > len(hits) {
		k = len(hits)
	}
	var sum float64
	for i := 0; i < k; i++ {
		id := hits[i].ChunkID
		if _, ok := relevant[id]; !ok {
			continue
		}
		rel := gainOf(gains, id)
		sum += rel / math.Log2(float64(i+2))
	}
	return sum
}

func idealDCG(relevant []types.ChunkID, gains map[string]float64, k int) float64 {
	if len(relevant) == 0 {
		return 0
	}
	if k <= 0 || k > len(relevant) {
		k = len(relevant)
	}
	type pair struct {
		id   types.ChunkID
		gain float64
	}
	items := make([]pair, len(relevant))
	for i, id := range relevant {
		items[i] = pair{id: id, gain: gainOf(gains, id)}
	}
	// Sort by gain descending; insertion sort is enough for tiny gold lists.
	for i := 1; i < len(items); i++ {
		j := i
		for j > 0 && items[j].gain > items[j-1].gain {
			items[j], items[j-1] = items[j-1], items[j]
			j--
		}
	}
	var sum float64
	for i := 0; i < k; i++ {
		sum += items[i].gain / math.Log2(float64(i+2))
	}
	return sum
}

// NDCGAtK is DCG@k / IDCG@k. Zero when there is no relevant gold.
func NDCGAtK(hits []types.Hit, relevant []types.ChunkID, gains map[string]float64, k int) float64 {
	gold := relevantSet(relevant)
	idcg := idealDCG(relevant, gains, k)
	if idcg == 0 {
		return 0
	}
	return dcg(hits, gains, gold, k) / idcg
}
