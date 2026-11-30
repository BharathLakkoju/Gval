package ingest

import (
	"context"
	"fmt"
	"time"

	"golang.org/x/sync/errgroup"

	"gval/internal/chunker"
	"gval/internal/types"
)

type Pipeline struct {
	Chunker     *chunker.Chunker
	Store       types.ChunkStore
	Embed       types.Embedder
	Dense       types.DenseIndex
	Lex         types.LexicalIndex
	Concurrency int
	BatchSize   int
	MaxRetries  int
}

func New(store types.ChunkStore, emb types.Embedder, dense types.DenseIndex, lex types.LexicalIndex) *Pipeline {
	return &Pipeline{
		Chunker:     chunker.New(chunker.Options{}),
		Store:       store,
		Embed:       emb,
		Dense:       dense,
		Lex:         lex,
		Concurrency: 4,
		BatchSize:   32,
		MaxRetries:  3,
	}
}

func (p *Pipeline) Ingest(ctx context.Context, docs []types.Document) (int, error) {
	if p.Chunker == nil {
		p.Chunker = chunker.New(chunker.Options{})
	}
	var chunks []types.Chunk
	for _, d := range docs {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if d.ID == "" {
			return 0, fmt.Errorf("ingest: document missing id")
		}
		if d.TenantID == "" {
			return 0, fmt.Errorf("ingest: document %s missing tenant_id", d.ID)
		}
		chunks = append(chunks, p.Chunker.Split(d)...)
	}
	if len(chunks) == 0 {
		return 0, nil
	}
	if err := p.Store.Upsert(ctx, chunks); err != nil {
		return 0, fmt.Errorf("ingest: store: %w", err)
	}

	conc := p.Concurrency
	if conc <= 0 {
		conc = 4
	}
	batch := p.BatchSize
	if batch <= 0 {
		batch = 32
	}

	g, ctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		if err := p.Lex.Upsert(ctx, chunks); err != nil {
			return fmt.Errorf("ingest: lexical: %w", err)
		}
		return nil
	})
	g.Go(func() error {
		return p.embedAndIndex(ctx, chunks, conc, batch)
	})
	if err := g.Wait(); err != nil {
		return 0, err
	}
	return len(chunks), nil
}

func (p *Pipeline) embedAndIndex(ctx context.Context, chunks []types.Chunk, conc, batch int) error {
	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(conc)
	for i := 0; i < len(chunks); i += batch {
		i := i
		end := i + batch
		if end > len(chunks) {
			end = len(chunks)
		}
		part := chunks[i:end]
		g.Go(func() error {
			texts := make([]string, len(part))
			ids := make([]types.ChunkID, len(part))
			tenants := make([]types.TenantID, len(part))
			for j, c := range part {
				texts[j] = c.Text
				ids[j] = c.ID
				tenants[j] = c.TenantID
			}
			vecs, err := p.embedWithRetry(ctx, texts)
			if err != nil {
				return err
			}
			if err := p.Dense.Upsert(ctx, ids, vecs, tenants); err != nil {
				return fmt.Errorf("ingest: dense: %w", err)
			}
			return nil
		})
	}
	return g.Wait()
}

func (p *Pipeline) embedWithRetry(ctx context.Context, texts []string) ([][]float32, error) {
	tries := p.MaxRetries
	if tries <= 0 {
		tries = 1
	}
	var last error
	for i := 0; i < tries; i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		vecs, err := p.Embed.Embed(ctx, texts)
		if err == nil {
			return vecs, nil
		}
		last = err
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(1<<i) * 50 * time.Millisecond):
		}
	}
	return nil, fmt.Errorf("ingest: embed: %w", last)
}
