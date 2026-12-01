package embed

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"gval/internal/types"
)

var _ types.Embedder = (*HTTP)(nil)

const (
	defaultOpenAIURL   = "https://api.openai.com/v1/embeddings"
	defaultOpenAIModel = "text-embedding-3-small"
	defaultVoyageURL   = "https://api.voyageai.com/v1/embeddings"
	defaultVoyageModel = "voyage-3.5"
	defaultOllamaURL   = "http://127.0.0.1:11434/v1/embeddings"
	defaultOllamaModel = "nomic-embed-text"
)

// HTTP calls an OpenAI-compatible /v1/embeddings endpoint. OpenAI, Azure
// OpenAI, Ollama, vLLM, and many local servers speak this dialect. Voyage
// is the same JSON with an extra input_type so queries and documents differ.
type HTTP struct {
	provider     string
	endpoint     string
	model        string
	apiKey       string
	dim          int
	useInputType bool
	requireKey   bool
	client       *http.Client
}

type Config struct {
	Provider string
	Endpoint string
	Model    string
	APIKey   string
	Dim      int
}

func NewOpenAI(cfg Config) *HTTP {
	return newHTTP(cfg, "openai", defaultOpenAIURL, defaultOpenAIModel, true, false)
}

func NewVoyage(cfg Config) *HTTP {
	return newHTTP(cfg, "voyage", defaultVoyageURL, defaultVoyageModel, true, true)
}

func NewOllama(cfg Config) *HTTP {
	return newHTTP(cfg, "ollama", defaultOllamaURL, defaultOllamaModel, false, false)
}

func NewCompat(cfg Config) *HTTP {
	return newHTTP(cfg, "compat", "", "", false, false)
}

func newHTTP(cfg Config, provider, defaultURL, defaultModel string, requireKey, useInputType bool) *HTTP {
	if cfg.Endpoint == "" {
		cfg.Endpoint = defaultURL
	}
	if cfg.Model == "" {
		cfg.Model = defaultModel
	}
	if cfg.APIKey == "" {
		cfg.APIKey = firstEnv(providerAPIKeyEnv(provider)...)
	}
	if cfg.Dim <= 0 {
		cfg.Dim = dimForModel(cfg.Model)
	}
	name := provider
	if cfg.Provider != "" {
		name = cfg.Provider
	}
	return &HTTP{
		provider:     name,
		endpoint:     cfg.Endpoint,
		model:        cfg.Model,
		apiKey:       cfg.APIKey,
		dim:          cfg.Dim,
		useInputType: useInputType,
		requireKey:   requireKey,
		client:       &http.Client{Timeout: 30 * time.Second},
	}
}

func (h *HTTP) Name() string {
	if h.model == "" {
		return h.provider
	}
	return h.provider + ":" + h.model
}
func (h *HTTP) Dim() int { return h.dim }

func (h *HTTP) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	return h.embed(ctx, texts, "document")
}

func (h *HTTP) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	vecs, err := h.embed(ctx, []string{text}, "query")
	if err != nil {
		return nil, err
	}
	if len(vecs) != 1 {
		return nil, fmt.Errorf("%s embedder: expected 1 vector, got %d", h.provider, len(vecs))
	}
	return vecs[0], nil
}

type embeddingRequest struct {
	Model     string   `json:"model"`
	Input     []string `json:"input"`
	InputType string   `json:"input_type,omitempty"`
}

type embeddingResponse struct {
	Data []struct {
		Embedding []float32 `json:"embedding"`
		Index     int       `json:"index"`
	} `json:"data"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (h *HTTP) embed(ctx context.Context, texts []string, inputType string) ([][]float32, error) {
	if h.endpoint == "" {
		return nil, fmt.Errorf("%s embedder: missing endpoint (set GVAL_EMBED_URL)", h.provider)
	}
	if h.model == "" {
		return nil, fmt.Errorf("%s embedder: missing model (set GVAL_EMBED_MODEL)", h.provider)
	}
	if h.requireKey && h.apiKey == "" {
		return nil, fmt.Errorf("%s embedder: missing API key", h.provider)
	}
	if len(texts) == 0 {
		return nil, nil
	}
	reqBody := embeddingRequest{Model: h.model, Input: texts}
	if h.useInputType {
		reqBody.InputType = inputType
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if h.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+h.apiKey)
	}
	res, err := h.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	var parsed embeddingResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("%s embedder: decode: %w", h.provider, err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return nil, fmt.Errorf("%s embedder: %s", h.provider, parsed.Error.Message)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("%s embedder: HTTP %d: %s", h.provider, res.StatusCode, truncate(string(raw), 200))
	}
	out := make([][]float32, len(texts))
	for _, d := range parsed.Data {
		if d.Index < 0 || d.Index >= len(out) {
			return nil, fmt.Errorf("%s embedder: unexpected index %d", h.provider, d.Index)
		}
		out[d.Index] = d.Embedding
	}
	for i, v := range out {
		if v == nil {
			return nil, fmt.Errorf("%s embedder: missing vector for input %d", h.provider, i)
		}
	}
	return out, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if k == "" {
			continue
		}
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

func providerAPIKeyEnv(provider string) []string {
	switch provider {
	case "openai":
		return []string{"OPENAI_API_KEY", "GVAL_EMBED_API_KEY"}
	case "voyage":
		return []string{"VOYAGE_API_KEY", "GVAL_EMBED_API_KEY"}
	case "gemini", "google":
		return []string{"GEMINI_API_KEY", "GOOGLE_API_KEY", "GVAL_EMBED_API_KEY"}
	default:
		return []string{"GVAL_EMBED_API_KEY", "OPENAI_API_KEY"}
	}
}

func dimForModel(model string) int {
	switch {
	case strings.Contains(model, "text-embedding-3-large"):
		return 3072
	case strings.Contains(model, "text-embedding-3-small"), strings.Contains(model, "ada-002"):
		return 1536
	case strings.Contains(model, "voyage-3-lite"):
		return 512
	case strings.HasPrefix(model, "voyage-"):
		return 1024
	case strings.Contains(model, "gemini-embedding"), strings.Contains(model, "text-embedding-004"), model == "embedding-001":
		return defaultGeminiDim
	case model == "nomic-embed-text", strings.Contains(model, "nomic"):
		return 768
	case strings.Contains(model, "all-minilm"):
		return 384
	case strings.Contains(model, "mxbai-embed-large"), strings.Contains(model, "bge-m3"):
		return 1024
	default:
		return 1536
	}
}

func envDim() int {
	s := os.Getenv("GVAL_EMBED_DIM")
	if s == "" {
		return 0
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}

func configFromEnv(provider string) Config {
	return Config{
		Provider: provider,
		Endpoint: os.Getenv("GVAL_EMBED_URL"),
		Model:    os.Getenv("GVAL_EMBED_MODEL"),
		APIKey:   firstEnv(providerAPIKeyEnv(provider)...),
		Dim:      envDim(),
	}
}
