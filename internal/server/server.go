package server

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	gvalv1 "gval/api/gval/v1"
	"gval/internal/ingest"
	"gval/internal/types"
)

type Engine struct {
	gvalv1.UnimplementedEngineServer
	Pipeline  *ingest.Pipeline
	Retriever types.Retriever
	Store     types.ChunkStore
}

func (e *Engine) Ingest(ctx context.Context, req *gvalv1.IngestRequest) (*gvalv1.IngestResponse, error) {
	if e.Pipeline == nil {
		return nil, status.Error(codes.FailedPrecondition, "ingest is not configured")
	}
	docs := make([]types.Document, 0, len(req.GetDocuments()))
	for _, d := range req.GetDocuments() {
		docs = append(docs, types.Document{
			ID:       types.DocID(d.GetDocId()),
			TenantID: types.TenantID(d.GetTenantId()),
			Text:     d.GetText(),
			Filename: d.GetFilename(),
		})
	}
	n, err := e.Pipeline.Ingest(ctx, docs)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "ingest: %v", err)
	}
	return &gvalv1.IngestResponse{ChunksWritten: int32(n)}, nil
}

func (e *Engine) Search(ctx context.Context, req *gvalv1.SearchRequest) (*gvalv1.SearchResponse, error) {
	if e.Retriever == nil {
		return nil, status.Error(codes.FailedPrecondition, "retriever is not configured")
	}
	q := types.Query{
		TenantID: types.TenantID(req.GetTenantId()),
		Text:     req.GetQuery(),
		K:        int(req.GetK()),
		Mode:     protoMode(req.GetMode()),
	}
	rs, err := e.Retriever.Search(ctx, q)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "%v", err)
	}
	hits, err := e.hydrate(ctx, rs.Hits)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "hydrate: %v", err)
	}
	return &gvalv1.SearchResponse{
		Hits:   hits,
		TookMs: rs.Took.Milliseconds(),
	}, nil
}

func (e *Engine) GetChunks(ctx context.Context, req *gvalv1.GetChunksRequest) (*gvalv1.GetChunksResponse, error) {
	if e.Store == nil {
		return nil, status.Error(codes.FailedPrecondition, "store is not configured")
	}
	ids := make([]types.ChunkID, len(req.GetChunkIds()))
	for i, id := range req.GetChunkIds() {
		ids[i] = types.ChunkID(id)
	}
	chunks, err := e.Store.Get(ctx, ids)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	out := make([]*gvalv1.Hit, 0, len(chunks))
	for _, c := range chunks {
		out = append(out, chunkToHit(c, 0))
	}
	return &gvalv1.GetChunksResponse{Chunks: out}, nil
}

func (e *Engine) hydrate(ctx context.Context, hits []types.Hit) ([]*gvalv1.Hit, error) {
	if e.Store == nil {
		out := make([]*gvalv1.Hit, len(hits))
		for i, h := range hits {
			out[i] = hitToProto(h, "")
		}
		return out, nil
	}
	ids := make([]types.ChunkID, len(hits))
	for i, h := range hits {
		ids[i] = h.ChunkID
	}
	chunks, err := e.Store.Get(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[types.ChunkID]types.Chunk, len(chunks))
	for _, c := range chunks {
		byID[c.ID] = c
	}
	out := make([]*gvalv1.Hit, len(hits))
	for i, h := range hits {
		text := ""
		path := []string(nil)
		if c, ok := byID[h.ChunkID]; ok {
			text = c.Text
			path = c.HeadingPath
			if h.DocID == "" {
				h.DocID = c.DocID
			}
			if h.Span.End == 0 {
				h.Span = c.Span
			}
		}
		p := hitToProto(h, text)
		p.HeadingPath = path
		out[i] = p
	}
	return out, nil
}

func hitToProto(h types.Hit, text string) *gvalv1.Hit {
	return &gvalv1.Hit{
		ChunkId:     string(h.ChunkID),
		DocId:       string(h.DocID),
		Text:        text,
		StartOffset: int32(h.Span.Start),
		EndOffset:   int32(h.Span.End),
		Score:       h.Score,
	}
}

func chunkToHit(c types.Chunk, score float64) *gvalv1.Hit {
	return &gvalv1.Hit{
		ChunkId:     string(c.ID),
		DocId:       string(c.DocID),
		Text:        c.Text,
		StartOffset: int32(c.Span.Start),
		EndOffset:   int32(c.Span.End),
		HeadingPath: c.HeadingPath,
		Score:       score,
	}
}

func protoMode(m gvalv1.Mode) types.Mode {
	switch m {
	case gvalv1.Mode_MODE_DENSE:
		return types.ModeDense
	case gvalv1.Mode_MODE_LEXICAL:
		return types.ModeLexical
	default:
		return types.ModeHybrid
	}
}
