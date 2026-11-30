package memory

import (
	"context"
	"sync"

	"gval/internal/types"
)

var _ types.ChunkStore = (*Store)(nil)

// Store is an in-process ChunkStore. It is the source of truth for chunk
// identity and text in tests and the memory backend.
type Store struct {
	mu     sync.RWMutex
	chunks map[types.ChunkID]types.Chunk
}

func New() *Store {
	return &Store{chunks: make(map[types.ChunkID]types.Chunk)}
}

func (s *Store) Upsert(ctx context.Context, chunks []types.Chunk) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range chunks {
		cp := c
		cp.HeadingPath = types.CloneHeading(c.HeadingPath)
		s.chunks[c.ID] = cp
	}
	return nil
}

func (s *Store) Get(ctx context.Context, ids []types.ChunkID) ([]types.Chunk, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]types.Chunk, 0, len(ids))
	for _, id := range ids {
		if c, ok := s.chunks[id]; ok {
			cp := c
			cp.HeadingPath = types.CloneHeading(c.HeadingPath)
			out = append(out, cp)
		}
	}
	return out, nil
}

func (s *Store) ByTenant(ctx context.Context, t types.TenantID) ([]types.Chunk, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []types.Chunk
	for _, c := range s.chunks {
		if c.TenantID == t {
			cp := c
			cp.HeadingPath = types.CloneHeading(c.HeadingPath)
			out = append(out, cp)
		}
	}
	return out, nil
}

func (s *Store) All(ctx context.Context) ([]types.Chunk, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]types.Chunk, 0, len(s.chunks))
	for _, c := range s.chunks {
		cp := c
		cp.HeadingPath = types.CloneHeading(c.HeadingPath)
		out = append(out, cp)
	}
	return out, nil
}

func (s *Store) Len() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.chunks)
}
