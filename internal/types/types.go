// Package types holds domain types and the interfaces that own them.
// It has no dependencies beyond the standard library.
package types

import (
	"context"
	"time"
)

type TenantID string
type DocID string
type ChunkID string

type Mode int

const (
	ModeHybrid Mode = iota
	ModeDense
	ModeLexical
)

func (m Mode) String() string {
	switch m {
	case ModeDense:
		return "dense"
	case ModeLexical:
		return "lexical"
	default:
		return "hybrid"
	}
}

func ParseMode(s string) (Mode, bool) {
	switch s {
	case "", "hybrid", "rrf":
		return ModeHybrid, true
	case "dense":
		return ModeDense, true
	case "lexical", "bm25":
		return ModeLexical, true
	default:
		return 0, false
	}
}

type Span struct {
	Start int
	End   int
}

type Chunk struct {
	ID          ChunkID
	DocID       DocID
	TenantID    TenantID
	Text        string
	Span        Span
	HeadingPath []string
}

type Query struct {
	TenantID TenantID
	Text     string
	K        int
	Mode     Mode
}

type Hit struct {
	ChunkID ChunkID
	DocID   DocID
	Span    Span
	Score   float64
	Rank    int
}

type ResultSet struct {
	Hits []Hit
	Took time.Duration
}

type Document struct {
	ID       DocID
	TenantID TenantID
	Text     string
	Filename string
}

type ChunkStore interface {
	Upsert(ctx context.Context, chunks []Chunk) error
	Get(ctx context.Context, ids []ChunkID) ([]Chunk, error)
	ByTenant(ctx context.Context, t TenantID) ([]Chunk, error)
	All(ctx context.Context) ([]Chunk, error)
}

type Embedder interface {
	// Embed indexes documents. Voyage-style providers may use a document input type.
	Embed(ctx context.Context, texts []string) ([][]float32, error)
	// EmbedQuery embeds a search query. Same vector space as Embed; some providers
	// apply a query prefix or input_type.
	EmbedQuery(ctx context.Context, text string) ([]float32, error)
	Dim() int
	Name() string
}

type DenseIndex interface {
	Upsert(ctx context.Context, ids []ChunkID, vecs [][]float32, tenants []TenantID) error
	Search(ctx context.Context, tenant TenantID, q []float32, k int) ([]Hit, error)
}

type LexicalIndex interface {
	Upsert(ctx context.Context, chunks []Chunk) error
	Search(ctx context.Context, tenant TenantID, q string, k int) ([]Hit, error)
}

type Retriever interface {
	Search(ctx context.Context, q Query) (ResultSet, error)
}
