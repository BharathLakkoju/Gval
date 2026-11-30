package main

import (
	"context"
	"fmt"
	"os"

	densemem "gval/internal/dense/memory"
	densepv "gval/internal/dense/pgvector"
	"gval/internal/embed"
	"gval/internal/ingest"
	"gval/internal/lexical"
	"gval/internal/retrieve"
	storemem "gval/internal/store/memory"
	storepg "gval/internal/store/postgres"
	"gval/internal/types"

	"github.com/jackc/pgx/v5/pgxpool"
)

type backendKind string

const (
	backendMemory   backendKind = "memory"
	backendPostgres backendKind = "postgres"
)

type engineParts struct {
	store     types.ChunkStore
	dense     types.DenseIndex
	lex       *lexical.Index
	embed     types.Embedder
	retriever *retrieve.Retriever
	pipeline  *ingest.Pipeline
	pool      *pgxpool.Pool
}

func parseBackend(s string) (backendKind, error) {
	switch s {
	case "", "memory":
		return backendMemory, nil
	case "postgres", "pg":
		return backendPostgres, nil
	default:
		return "", fmt.Errorf("unknown backend %q (memory|postgres)", s)
	}
}

func chooseEmbedder() types.Embedder {
	if os.Getenv("GVAL_EMBEDDER") == "openai" {
		if o, ok := embed.FromEnv(); ok {
			return o
		}
		fmt.Fprintln(os.Stderr, "warning: GVAL_EMBEDDER=openai but OPENAI_API_KEY is empty; using hash embedder")
	}
	if o, ok := embed.FromEnv(); ok && os.Getenv("GVAL_EMBEDDER") != "hash" {
		return o
	}
	return embed.NewHash(64)
}

func wire(ctx context.Context, kind backendKind, dsn string) (*engineParts, error) {
	emb := chooseEmbedder()
	lex := lexical.New()
	p := &engineParts{lex: lex, embed: emb}

	switch kind {
	case backendPostgres:
		if dsn == "" {
			dsn = os.Getenv("DATABASE_URL")
		}
		if dsn == "" {
			dsn = "postgres://gval:gval@127.0.0.1:5432/gval?sslmode=disable"
		}
		pool, err := storepg.Connect(ctx, dsn)
		if err != nil {
			return nil, err
		}
		if err := storepg.Migrate(ctx, pool, emb.Dim()); err != nil {
			pool.Close()
			return nil, err
		}
		p.pool = pool
		p.store = storepg.New(pool)
		p.dense = densepv.New(pool)
	default:
		p.store = storemem.New()
		p.dense = densemem.New()
	}

	p.retriever = retrieve.New(p.dense, p.lex, p.embed, p.store)
	p.pipeline = ingest.New(p.store, p.embed, p.dense, p.lex)
	if err := rebuildLexical(ctx, p); err != nil {
		p.Close()
		return nil, err
	}
	return p, nil
}

// rebuildLexical projects ChunkStore text into the in-memory BM25 index.
// Dense vectors for postgres already live on the row; lexical postings do not.
func rebuildLexical(ctx context.Context, p *engineParts) error {
	chunks, err := p.store.All(ctx)
	if err != nil {
		return fmt.Errorf("rebuild lexical: %w", err)
	}
	if len(chunks) == 0 {
		return nil
	}
	return p.lex.Upsert(ctx, chunks)
}

func (p *engineParts) Close() {
	if p != nil && p.pool != nil {
		p.pool.Close()
	}
}
