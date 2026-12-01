package embed

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHTTPVoyageSendsInputType(t *testing.T) {
	var got embeddingRequest
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(body, &got); err != nil {
			t.Errorf("decode request: %v", err)
		}
		_ = json.NewEncoder(w).Encode(embeddingResponse{Data: []struct {
			Embedding []float32 `json:"embedding"`
			Index     int       `json:"index"`
		}{{Embedding: []float32{0.1, 0.2}, Index: 0}}})
	}))
	t.Cleanup(srv.Close)

	h := NewVoyage(Config{Endpoint: srv.URL, Model: "voyage-3.5", APIKey: "vk", Dim: 2})
	if _, err := h.Embed(context.Background(), []string{"clause text"}); err != nil {
		t.Fatal(err)
	}
	if got.InputType != "document" {
		t.Fatalf("document input_type=%q", got.InputType)
	}
	q, err := h.EmbedQuery(context.Background(), "minimum necessary")
	if err != nil {
		t.Fatal(err)
	}
	if got.InputType != "query" {
		t.Fatalf("query input_type=%q", got.InputType)
	}
	if len(q) != 2 {
		t.Fatalf("query dim=%d", len(q))
	}
	if gotAuth != "Bearer vk" {
		t.Fatalf("auth=%q", gotAuth)
	}
}

func TestHTTPOpenAIOmitsInputTypeAndAllowsCompatWithoutKey(t *testing.T) {
	var got embeddingRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("compat should work without a key, got %q", r.Header.Get("Authorization"))
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		_ = json.NewEncoder(w).Encode(embeddingResponse{Data: []struct {
			Embedding []float32 `json:"embedding"`
			Index     int       `json:"index"`
		}{{Embedding: []float32{1, 0}, Index: 0}}})
	}))
	t.Cleanup(srv.Close)

	h := NewOllama(Config{Endpoint: srv.URL, Model: "nomic-embed-text", Dim: 2})
	vecs, err := h.Embed(context.Background(), []string{"hello"})
	if err != nil {
		t.Fatal(err)
	}
	if got.InputType != "" {
		t.Fatalf("openai-compat should not send input_type, got %q", got.InputType)
	}
	if len(vecs) != 1 || vecs[0][0] != 1 {
		t.Fatalf("vecs=%v", vecs)
	}
}

func TestFromEnvHashAndUnknown(t *testing.T) {
	t.Setenv("GVAL_EMBEDDER", "hash")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("VOYAGE_API_KEY", "")
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("GOOGLE_API_KEY", "")
	e, err := FromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if e.Name() != "hash" {
		t.Fatalf("name=%s", e.Name())
	}
	t.Setenv("GVAL_EMBEDDER", "nope")
	if _, err := FromEnv(); err == nil {
		t.Fatal("expected unknown provider error")
	}
}

func TestFromEnvOpenAIRequiresKey(t *testing.T) {
	t.Setenv("GVAL_EMBEDDER", "openai")
	t.Setenv("OPENAI_API_KEY", "")
	t.Setenv("GVAL_EMBED_API_KEY", "")
	if _, err := FromEnv(); err == nil {
		t.Fatal("expected missing key")
	}
}

func TestFromEnvCompatRequiresURL(t *testing.T) {
	t.Setenv("GVAL_EMBEDDER", "compat")
	t.Setenv("GVAL_EMBED_URL", "")
	t.Setenv("GVAL_EMBED_MODEL", "foo")
	if _, err := FromEnv(); err == nil {
		t.Fatal("expected missing url")
	}
}

func TestDimForModel(t *testing.T) {
	if dimForModel("voyage-3.5") != 1024 {
		t.Fatal("voyage")
	}
	if dimForModel("nomic-embed-text") != 768 {
		t.Fatal("nomic")
	}
	if dimForModel("text-embedding-3-small") != 1536 {
		t.Fatal("openai small")
	}
	if dimForModel("gemini-embedding-001") != 768 {
		t.Fatal("gemini")
	}
}
