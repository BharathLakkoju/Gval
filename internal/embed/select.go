package embed

import (
	"fmt"
	"os"
	"strings"

	"gval/internal/types"
)

// FromEnv picks an embedder from GVAL_EMBEDDER.
//
//	hash     — in-process bag-of-words (default, no network)
//	openai   — OpenAI or any server at GVAL_EMBED_URL that speaks /v1/embeddings
//	voyage   — Voyage AI (query vs document input_type)
//	ollama   — local Ollama OpenAI-compatible endpoint
//	compat   — explicit OpenAI-compatible URL/model (vLLM, Azure, LM Studio, …)
//
// If GVAL_EMBEDDER is empty, OPENAI_API_KEY selects openai, else VOYAGE_API_KEY
// selects voyage, else hash.
func FromEnv() (types.Embedder, error) {
	kind := strings.ToLower(strings.TrimSpace(os.Getenv("GVAL_EMBEDDER")))
	switch kind {
	case "hash":
		return NewHash(envDim()), nil
	case "openai":
		h := NewOpenAI(configFromEnv("openai"))
		if h.apiKey == "" {
			return nil, fmt.Errorf("embedder openai: set OPENAI_API_KEY or GVAL_EMBED_API_KEY")
		}
		return h, nil
	case "voyage":
		h := NewVoyage(configFromEnv("voyage"))
		if h.apiKey == "" {
			return nil, fmt.Errorf("embedder voyage: set VOYAGE_API_KEY or GVAL_EMBED_API_KEY")
		}
		return h, nil
	case "ollama":
		return NewOllama(configFromEnv("ollama")), nil
	case "compat", "openai-compat", "openai_compatible":
		h := NewCompat(configFromEnv("compat"))
		if h.endpoint == "" || h.model == "" {
			return nil, fmt.Errorf("embedder compat: set GVAL_EMBED_URL and GVAL_EMBED_MODEL")
		}
		return h, nil
	case "":
		if os.Getenv("OPENAI_API_KEY") != "" {
			return NewOpenAI(configFromEnv("openai")), nil
		}
		if os.Getenv("VOYAGE_API_KEY") != "" {
			return NewVoyage(configFromEnv("voyage")), nil
		}
		return NewHash(envDim()), nil
	default:
		return nil, fmt.Errorf("unknown GVAL_EMBEDDER %q (hash|openai|voyage|ollama|compat)", kind)
	}
}
