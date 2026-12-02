package main

import (
	"context"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	gvalv1 "gval/api/gval/v1"
	densemem "gval/internal/dense/memory"
	"gval/internal/embed"
	"gval/internal/ingest"
	"gval/internal/lexical"
	"gval/internal/retrieve"
	"gval/internal/server"
	storemem "gval/internal/store/memory"
	"gval/internal/types"
)

func TestIngestViaClientSearchable(t *testing.T) {
	store := storemem.New()
	lex := lexical.New()
	dense := densemem.New()
	emb := embed.NewHash(32)
	eng := &server.Engine{
		Pipeline:  ingest.New(store, emb, dense, lex),
		Retriever: retrieve.New(dense, lex, emb, store),
		Store:     store,
	}

	lis := bufconn.Listen(1024 * 1024)
	s := grpc.NewServer()
	gvalv1.RegisterEngineServer(s, eng)
	go s.Serve(lis)
	t.Cleanup(s.Stop)

	ctx := context.Background()
	conn, err := grpc.DialContext(ctx, "bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return lis.Dial() }),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	n, err := ingestViaClient(ctx, gvalv1.NewEngineClient(conn), []types.Document{{
		ID:       "p.md",
		TenantID: "public",
		Text:     "## Minimum Necessary\n\nLimit protected health information to the minimum necessary.\n",
		Filename: "p.md",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("expected chunks")
	}

	res, err := gvalv1.NewEngineClient(conn).Search(ctx, &gvalv1.SearchRequest{
		TenantId: "public",
		Query:    "minimum necessary PHI",
		K:        3,
		Mode:     gvalv1.Mode_MODE_HYBRID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Hits) == 0 {
		t.Fatal("expected hits after remote ingest")
	}
}
