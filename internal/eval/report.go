package eval

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"gval/internal/types"
)

type QueryScore struct {
	ID     string   `json:"id"`
	Query  string   `json:"query"`
	Mode   string   `json:"mode"`
	Recall float64  `json:"recall"`
	MRR    float64  `json:"mrr"`
	NDCG   float64  `json:"ndcg"`
	TookMS float64  `json:"took_ms"`
	HitIDs []string `json:"hit_ids"`
}

type ModeSummary struct {
	Mode          string  `json:"mode"`
	Queries       int     `json:"queries"`
	Recall        float64 `json:"recall"`
	MRR           float64 `json:"mrr"`
	NDCG          float64 `json:"ndcg"`
	P50MS         float64 `json:"p50_ms"`
	P99MS         float64 `json:"p99_ms"`
	ThroughputQPS float64 `json:"throughput_qps"`
}

type Report struct {
	K           int           `json:"k"`
	Generated   time.Time     `json:"generated"`
	Embedder    string        `json:"embedder,omitempty"`
	PeakRSSKB   int64         `json:"peak_rss_kb,omitempty"`
	Modes       []ModeSummary `json:"modes"`
	Queries     []QueryScore  `json:"queries"`
	FailedGates []string      `json:"failed_gates,omitempty"`
}

func (r Report) WriteFile(path string) error {
	if path == "" {
		return nil
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

type Gates struct {
	K         int     `yaml:"k" json:"k"`
	MinRecall float64 `yaml:"min_recall" json:"min_recall"`
	MinMRR    float64 `yaml:"min_mrr" json:"min_mrr"`
	MinNDCG   float64 `yaml:"min_ndcg" json:"min_ndcg"`
	Mode      string  `yaml:"mode" json:"mode"`
}

func (g Gates) Check(sum ModeSummary) []string {
	var failed []string
	label := sum.Mode
	if g.MinRecall > 0 && sum.Recall < g.MinRecall {
		failed = append(failed, fmt.Sprintf("%s recall %.3f < %.3f", label, sum.Recall, g.MinRecall))
	}
	if g.MinMRR > 0 && sum.MRR < g.MinMRR {
		failed = append(failed, fmt.Sprintf("%s mrr %.3f < %.3f", label, sum.MRR, g.MinMRR))
	}
	if g.MinNDCG > 0 && sum.NDCG < g.MinNDCG {
		failed = append(failed, fmt.Sprintf("%s ndcg %.3f < %.3f", label, sum.NDCG, g.MinNDCG))
	}
	return failed
}

func hitIDs(hits []types.Hit) []string {
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = string(h.ChunkID)
	}
	return out
}
