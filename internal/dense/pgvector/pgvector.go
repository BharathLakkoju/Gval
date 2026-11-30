package pgvector

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgvec "github.com/pgvector/pgvector-go"

	"gval/internal/types"
)

var _ types.DenseIndex = (*Index)(nil)

// Index searches the embedding column on chunks. Tenant filter is in SQL.
type Index struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Index {
	return &Index{pool: pool}
}

func (idx *Index) Upsert(ctx context.Context, ids []types.ChunkID, vecs [][]float32, tenants []types.TenantID) error {
	if len(ids) != len(vecs) || len(ids) != len(tenants) {
		return fmt.Errorf("pgvector: ids, vecs, and tenants must have the same length")
	}
	if len(ids) == 0 {
		return nil
	}
	batch := &pgx.Batch{}
	for i, id := range ids {
		batch.Queue(`UPDATE chunks SET embedding = $1 WHERE id = $2 AND tenant_id = $3`,
			pgvec.NewVector(vecs[i]), string(id), string(tenants[i]))
	}
	br := idx.pool.SendBatch(ctx, batch)
	defer br.Close()
	for range ids {
		if _, err := br.Exec(); err != nil {
			return err
		}
	}
	return nil
}

func (idx *Index) Search(ctx context.Context, tenant types.TenantID, q []float32, k int) ([]types.Hit, error) {
	k = types.DefaultK(k)
	rows, err := idx.pool.Query(ctx, `
		SELECT id, doc_id, start_offset, end_offset,
		       1 - (embedding <=> $1) AS score
		FROM chunks
		WHERE tenant_id = $2 AND embedding IS NOT NULL
		ORDER BY embedding <=> $1
		LIMIT $3
	`, pgvec.NewVector(q), string(tenant), k)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var hits []types.Hit
	rank := 1
	for rows.Next() {
		var h types.Hit
		var id, doc string
		if err := rows.Scan(&id, &doc, &h.Span.Start, &h.Span.End, &h.Score); err != nil {
			return nil, err
		}
		h.ChunkID = types.ChunkID(id)
		h.DocID = types.DocID(doc)
		h.Rank = rank
		rank++
		hits = append(hits, h)
	}
	return hits, rows.Err()
}
