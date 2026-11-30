package server

import (
	"context"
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
	storemem "gval/internal/store/memory"
	"net"
)

func TestSearchRoundTrip(t *testing.T) {
	store := storemem.New()
	lex := lexical.New()
	dense := densemem.New()
	emb := embed.NewHash(32)
	pipe := ingest.New(store, emb, dense, lex)
	retr := retrieve.New(dense, lex, emb, store)
	eng := &Engine{Pipeline: pipe, Retriever: retr, Store: store}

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
	t.Cleanup(func() { conn.Close() })
	cli := gvalv1.NewEngineClient(conn)

	_, err = cli.Ingest(ctx, &gvalv1.IngestRequest{Documents: []*gvalv1.Document{{
		DocId:    "p.md",
		TenantId: "public",
		Text:     "## Minimum Necessary\n\nLimit protected health information to the minimum necessary.\n",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	res, err := cli.Search(ctx, &gvalv1.SearchRequest{
		TenantId: "public",
		Query:    "minimum necessary PHI",
		K:        3,
		Mode:     gvalv1.Mode_MODE_HYBRID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Hits) == 0 {
		t.Fatal("expected hits")
	}
	if res.Hits[0].Text == "" {
		t.Fatal("expected hydrated text")
	}
	got, err := cli.GetChunks(ctx, &gvalv1.GetChunksRequest{ChunkIds: []string{res.Hits[0].ChunkId}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Chunks) != 1 {
		t.Fatalf("get chunks: %v", got.Chunks)
	}
}
