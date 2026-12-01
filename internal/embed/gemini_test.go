package embed

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGeminiTaskTypesAndAuth(t *testing.T) {
	var got geminiBatchRequest
	var gotKey, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("x-goog-api-key")
		gotPath = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("decode: %v", err)
		}
		n := len(got.Requests)
		embs := make([]geminiEmbedding, n)
		for i := 0; i < n; i++ {
			embs[i] = geminiEmbedding{Values: []float32{3, 4}} // L2 -> 0.6, 0.8
		}
		_ = json.NewEncoder(w).Encode(geminiBatchResponse{Embeddings: embs})
	}))
	t.Cleanup(srv.Close)

	g := NewGemini(Config{Endpoint: srv.URL, Model: "gemini-embedding-001", APIKey: "gk", Dim: 2})
	vecs, err := g.Embed(context.Background(), []string{"clause text", "other"})
	if err != nil {
		t.Fatal(err)
	}
	if gotKey != "gk" {
		t.Fatalf("api key header=%q", gotKey)
	}
	if !strings.Contains(gotPath, "models/gemini-embedding-001:batchEmbedContents") {
		t.Fatalf("path=%s", gotPath)
	}
	if len(got.Requests) != 2 || got.Requests[0].TaskType != "RETRIEVAL_DOCUMENT" {
		t.Fatalf("document request=%+v", got.Requests)
	}
	if vecs[0][0] != 0.6 || vecs[0][1] != 0.8 {
		t.Fatalf("expected L2-normalized 3,4 -> 0.6,0.8 got %v", vecs[0])
	}

	if _, err := g.EmbedQuery(context.Background(), "minimum necessary"); err != nil {
		t.Fatal(err)
	}
	if got.Requests[0].TaskType != "RETRIEVAL_QUERY" {
		t.Fatalf("query taskType=%q", got.Requests[0].TaskType)
	}
}

func TestGeminiEmbedding2UsesPrefixes(t *testing.T) {
	var got geminiBatchRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		_ = json.NewEncoder(w).Encode(geminiBatchResponse{Embeddings: []geminiEmbedding{
			{Values: []float32{1, 0}},
		}})
	}))
	t.Cleanup(srv.Close)

	g := NewGemini(Config{Endpoint: srv.URL, Model: "gemini-embedding-2", APIKey: "gk", Dim: 2})
	if _, err := g.Embed(context.Background(), []string{"policy text"}); err != nil {
		t.Fatal(err)
	}
	if got.Requests[0].TaskType != "" {
		t.Fatalf("embedding-2 should omit taskType, got %q", got.Requests[0].TaskType)
	}
	text := got.Requests[0].Content.Parts[0].Text
	if !strings.HasPrefix(text, "title: none | text: ") {
		t.Fatalf("document prefix=%q", text)
	}
	if _, err := g.EmbedQuery(context.Background(), "who can access PHI"); err != nil {
		t.Fatal(err)
	}
	q := got.Requests[0].Content.Parts[0].Text
	if !strings.HasPrefix(q, "task: search result | query: ") {
		t.Fatalf("query prefix=%q", q)
	}
}

func TestFromEnvGeminiRequiresKey(t *testing.T) {
	t.Setenv("GVAL_EMBEDDER", "gemini")
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("GOOGLE_API_KEY", "")
	t.Setenv("GVAL_EMBED_API_KEY", "")
	if _, err := FromEnv(); err == nil {
		t.Fatal("expected missing key")
	}
}

func TestFromEnvGeminiAliasGoogle(t *testing.T) {
	t.Setenv("GVAL_EMBEDDER", "google")
	t.Setenv("GEMINI_API_KEY", "gk")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("VOYAGE_API_KEY", "")
	e, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(e.Name(), "gemini:") {
		t.Fatalf("name=%s", e.Name())
	}
}
