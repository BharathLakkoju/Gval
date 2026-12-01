package embed

import (
	"context"
	"fmt"
	"hash/fnv"
	"math"

	"gval/internal/lexical"
	"gval/internal/types"
)

var _ types.Embedder = (*Hash)(nil)

const defaultDim = 64

// Hash is a deterministic bag-of-words embedder. Same tokens produce similar
// vectors, so dense search has signal in tests and CI without a network.
type Hash struct {
	dim int
}

func NewHash(dim int) *Hash {
	if dim <= 0 {
		dim = defaultDim
	}
	return &Hash{dim: dim}
}

func (h *Hash) Name() string { return "hash" }
func (h *Hash) Dim() int     { return h.dim }

func (h *Hash) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, text := range texts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		out[i] = h.embedOne(text)
	}
	return out, nil
}

func (h *Hash) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	vecs, err := h.Embed(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	if len(vecs) != 1 {
		return nil, fmt.Errorf("hash embedder: expected 1 vector, got %d", len(vecs))
	}
	return vecs[0], nil
}

func (h *Hash) embedOne(text string) []float32 {
	vec := make([]float32, h.dim)
	toks := lexical.Tokenize(text)
	if len(toks) == 0 {
		return vec
	}
	for _, tok := range toks {
		hs := fnv.New64a()
		_, _ = hs.Write([]byte(tok))
		v := hs.Sum64()
		idx := int(v % uint64(h.dim))
		sign := float32(1)
		if v&1 == 1 {
			sign = -1
		}
		vec[idx] += sign
	}
	var norm float64
	for _, x := range vec {
		norm += float64(x) * float64(x)
	}
	norm = math.Sqrt(norm)
	if norm == 0 {
		return vec
	}
	inv := float32(1 / norm)
	for i := range vec {
		vec[i] *= inv
	}
	return vec
}
