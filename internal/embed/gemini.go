package embed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"

	"gval/internal/types"
)

var _ types.Embedder = (*Gemini)(nil)

const (
	defaultGeminiBase  = "https://generativelanguage.googleapis.com/v1beta"
	defaultGeminiModel = "gemini-embedding-001"
	defaultGeminiDim   = 768
)

// Gemini talks to the Gemini Embeddings REST API (AI Studio), not the
// OpenAI-compatible dialect. gemini-embedding-001 uses taskType;
// gemini-embedding-2 uses retrieval prompt prefixes instead.
type Gemini struct {
	endpoint string
	model    string
	apiKey   string
	dim      int
	client   *http.Client
}

func NewGemini(cfg Config) *Gemini {
	if cfg.Endpoint == "" {
		cfg.Endpoint = defaultGeminiBase
	}
	if cfg.Model == "" {
		cfg.Model = defaultGeminiModel
	}
	if cfg.APIKey == "" {
		cfg.APIKey = firstEnv(providerAPIKeyEnv("gemini")...)
	}
	if cfg.Dim <= 0 {
		cfg.Dim = dimForModel(cfg.Model)
	}
	return &Gemini{
		endpoint: cfg.Endpoint,
		model:    cfg.Model,
		apiKey:   cfg.APIKey,
		dim:      cfg.Dim,
		client:   &http.Client{Timeout: 30 * time.Second},
	}
}

func (g *Gemini) Name() string { return "gemini:" + strings.TrimPrefix(g.model, "models/") }
func (g *Gemini) Dim() int     { return g.dim }

func (g *Gemini) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	return g.embed(ctx, texts, false)
}

func (g *Gemini) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	vecs, err := g.embed(ctx, []string{text}, true)
	if err != nil {
		return nil, err
	}
	if len(vecs) != 1 {
		return nil, fmt.Errorf("gemini embedder: expected 1 vector, got %d", len(vecs))
	}
	return vecs[0], nil
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiContent struct {
	Parts []geminiPart `json:"parts"`
}

type geminiEmbedRequest struct {
	Model                string        `json:"model"`
	Content              geminiContent `json:"content"`
	TaskType             string        `json:"taskType,omitempty"`
	OutputDimensionality int           `json:"outputDimensionality,omitempty"`
}

type geminiBatchRequest struct {
	Requests []geminiEmbedRequest `json:"requests"`
}

type geminiEmbedding struct {
	Values []float32 `json:"values"`
}

type geminiBatchResponse struct {
	Embeddings []geminiEmbedding `json:"embeddings"`
	Error      *struct {
		Message string `json:"message"`
		Code    int    `json:"code"`
	} `json:"error"`
}

func (g *Gemini) embed(ctx context.Context, texts []string, query bool) ([][]float32, error) {
	if g.apiKey == "" {
		return nil, fmt.Errorf("gemini embedder: missing API key")
	}
	if len(texts) == 0 {
		return nil, nil
	}
	modelID := strings.TrimPrefix(g.model, "models/")
	useTaskType := !isGeminiEmbedding2(modelID)
	reqs := make([]geminiEmbedRequest, len(texts))
	for i, text := range texts {
		if !useTaskType {
			text = gemini2Prefix(text, query)
		}
		r := geminiEmbedRequest{
			Model:   "models/" + modelID,
			Content: geminiContent{Parts: []geminiPart{{Text: text}}},
		}
		if useTaskType {
			if query {
				r.TaskType = "RETRIEVAL_QUERY"
			} else {
				r.TaskType = "RETRIEVAL_DOCUMENT"
			}
		}
		if g.dim > 0 {
			r.OutputDimensionality = g.dim
		}
		reqs[i] = r
	}
	body, err := json.Marshal(geminiBatchRequest{Requests: reqs})
	if err != nil {
		return nil, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, g.url(modelID), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", g.apiKey)
	res, err := g.client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	var parsed geminiBatchResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("gemini embedder: decode: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return nil, fmt.Errorf("gemini embedder: %s", parsed.Error.Message)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("gemini embedder: HTTP %d: %s", res.StatusCode, truncate(string(raw), 200))
	}
	if len(parsed.Embeddings) != len(texts) {
		return nil, fmt.Errorf("gemini embedder: expected %d embeddings, got %d", len(texts), len(parsed.Embeddings))
	}
	out := make([][]float32, len(parsed.Embeddings))
	needNorm := !isGeminiEmbedding2(modelID) && g.dim != 3072
	for i, e := range parsed.Embeddings {
		if len(e.Values) == 0 {
			return nil, fmt.Errorf("gemini embedder: missing vector for input %d", i)
		}
		out[i] = e.Values
		if needNorm {
			l2normalize(out[i])
		}
	}
	return out, nil
}

func (g *Gemini) url(modelID string) string {
	ep := g.endpoint
	if strings.Contains(ep, ":embed") || strings.Contains(ep, ":batch") {
		return ep
	}
	return strings.TrimRight(ep, "/") + "/models/" + modelID + ":batchEmbedContents"
}

func isGeminiEmbedding2(model string) bool {
	return strings.Contains(model, "embedding-2")
}

func gemini2Prefix(text string, query bool) string {
	if query {
		return "task: search result | query: " + text
	}
	return "title: none | text: " + text
}

func l2normalize(v []float32) {
	var sum float64
	for _, x := range v {
		sum += float64(x) * float64(x)
	}
	n := math.Sqrt(sum)
	if n == 0 {
		return
	}
	inv := float32(1 / n)
	for i := range v {
		v[i] *= inv
	}
}
