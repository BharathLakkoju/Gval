package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgxvec "github.com/pgvector/pgvector-go/pgx"

	"gval/internal/types"
)

var _ types.ChunkStore = (*Store)(nil)

// Store persists chunks (identity, text, offsets, tenant) in Postgres.
// Embeddings live in the same row so the dense index can project from them,
// but this type never searches vectors.
type Store struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		return pgxvec.RegisterTypes(ctx, conn)
	}
	return pgxpool.NewWithConfig(ctx, cfg)
}

func Migrate(ctx context.Context, pool *pgxpool.Pool, dim int) error {
	if dim <= 0 {
		return fmt.Errorf("postgres migrate: embedding dim must be > 0")
	}
	stmts := []string{
		`CREATE EXTENSION IF NOT EXISTS vector`,
		fmt.Sprintf(`CREATE TABLE IF NOT EXISTS chunks (
			id TEXT PRIMARY KEY,
			doc_id TEXT NOT NULL,
			tenant_id TEXT NOT NULL,
			text TEXT NOT NULL,
			start_offset INT NOT NULL,
			end_offset INT NOT NULL,
			heading_path TEXT[] NOT NULL DEFAULT '{}',
			embedding vector(%d)
		)`, dim),
		`CREATE INDEX IF NOT EXISTS chunks_tenant_idx ON chunks (tenant_id)`,
	}
	for _, s := range stmts {
		if _, err := pool.Exec(ctx, s); err != nil {
			return fmt.Errorf("postgres migrate: %w", err)
		}
	}
	return nil
}

func (s *Store) Upsert(ctx context.Context, chunks []types.Chunk) error {
	if len(chunks) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for _, c := range chunks {
		path := c.HeadingPath
		if path == nil {
			path = []string{}
		}
		batch.Queue(`
			INSERT INTO chunks (id, doc_id, tenant_id, text, start_offset, end_offset, heading_path)
			VALUES ($1,$2,$3,$4,$5,$6,$7)
			ON CONFLICT (id) DO UPDATE SET
				doc_id = EXCLUDED.doc_id,
				tenant_id = EXCLUDED.tenant_id,
				text = EXCLUDED.text,
				start_offset = EXCLUDED.start_offset,
				end_offset = EXCLUDED.end_offset,
				heading_path = EXCLUDED.heading_path
		`, string(c.ID), string(c.DocID), string(c.TenantID), c.Text, c.Span.Start, c.Span.End, path)
	}
	br := s.pool.SendBatch(ctx, batch)
	defer br.Close()
	for range chunks {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) Get(ctx context.Context, ids []types.ChunkID) ([]types.Chunk, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	raw := make([]string, len(ids))
	for i, id := range ids {
		raw[i] = string(id)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, doc_id, tenant_id, text, start_offset, end_offset, heading_path
		FROM chunks WHERE id = ANY($1)
	`, raw)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanChunks(rows)
}

func (s *Store) ByTenant(ctx context.Context, t types.TenantID) ([]types.Chunk, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, doc_id, tenant_id, text, start_offset, end_offset, heading_path
		FROM chunks WHERE tenant_id = $1
	`, string(t))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanChunks(rows)
}

func (s *Store) All(ctx context.Context) ([]types.Chunk, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, doc_id, tenant_id, text, start_offset, end_offset, heading_path
		FROM chunks
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanChunks(rows)
}

func scanChunks(rows pgx.Rows) ([]types.Chunk, error) {
	var out []types.Chunk
	for rows.Next() {
		var c types.Chunk
		var id, doc, tenant string
		if err := rows.Scan(&id, &doc, &tenant, &c.Text, &c.Span.Start, &c.Span.End, &c.HeadingPath); err != nil {
			return nil, err
		}
		c.ID = types.ChunkID(id)
		c.DocID = types.DocID(doc)
		c.TenantID = types.TenantID(tenant)
		out = append(out, c)
	}
	return out, rows.Err()
}
