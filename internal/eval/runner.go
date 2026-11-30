package eval

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/HdrHistogram/hdrhistogram-go"
	"golang.org/x/sync/errgroup"
	"gopkg.in/yaml.v3"

	"gval/internal/types"
)

type Runner struct {
	Retriever types.Retriever
	K         int
	Modes     []types.Mode
	Workers   int
	Embedder  string
}

func (r *Runner) Run(ctx context.Context, gold []GoldItem) (Report, error) {
	if r.Retriever == nil {
		return Report{}, fmt.Errorf("eval runner: retriever is required")
	}
	k := r.K
	if k <= 0 {
		k = 5
	}
	modes := r.Modes
	if len(modes) == 0 {
		modes = []types.Mode{types.ModeDense, types.ModeLexical, types.ModeHybrid}
	}
	workers := r.Workers
	if workers <= 0 {
		workers = 4
	}

	rep := Report{
		K:         k,
		Generated: time.Now().UTC(),
		Embedder:  r.Embedder,
	}

	for _, mode := range modes {
		sum, scores, err := r.runMode(ctx, gold, mode, k, workers)
		if err != nil {
			return Report{}, err
		}
		rep.Modes = append(rep.Modes, sum)
		rep.Queries = append(rep.Queries, scores...)
	}
	rep.PeakRSSKB = rssKB()
	return rep, nil
}

func (r *Runner) runMode(ctx context.Context, gold []GoldItem, mode types.Mode, k, workers int) (ModeSummary, []QueryScore, error) {
	hist := hdrhistogram.New(1, 10_000_000, 3) // microseconds, 1us..10s
	var histMu sync.Mutex
	scores := make([]QueryScore, len(gold))
	var recSum, mrrSum, ndcgSum float64
	var recMu sync.Mutex

	g, ctx := errgroup.WithContext(ctx)
	g.SetLimit(workers)
	started := time.Now()

	for i, item := range gold {
		i, item := i, item
		g.Go(func() error {
			q := types.Query{
				TenantID: item.TenantID,
				Text:     item.Query,
				K:        k,
				Mode:     mode,
			}
			rs, err := r.Retriever.Search(ctx, q)
			if err != nil {
				return fmt.Errorf("query %s: %w", item.ID, err)
			}
			us := rs.Took.Microseconds()
			if us < 1 {
				us = 1
			}
			histMu.Lock()
			_ = hist.RecordValue(us)
			histMu.Unlock()

			recall := RecallAtK(rs.Hits, item.Relevant, k)
			mrr := MRR(rs.Hits, item.Relevant)
			ndcg := NDCGAtK(rs.Hits, item.Relevant, item.Gains, k)
			recMu.Lock()
			recSum += recall
			mrrSum += mrr
			ndcgSum += ndcg
			recMu.Unlock()

			scores[i] = QueryScore{
				ID:     item.ID,
				Query:  item.Query,
				Mode:   mode.String(),
				Recall: recall,
				MRR:    mrr,
				NDCG:   ndcg,
				TookMS: float64(rs.Took.Microseconds()) / 1000.0,
				HitIDs: hitIDs(rs.Hits),
			}
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return ModeSummary{}, nil, err
	}
	n := float64(len(gold))
	elapsed := time.Since(started).Seconds()
	qps := 0.0
	if elapsed > 0 {
		qps = n / elapsed
	}
	sum := ModeSummary{
		Mode:          mode.String(),
		Queries:       len(gold),
		Recall:        recSum / n,
		MRR:           mrrSum / n,
		NDCG:          ndcgSum / n,
		P50MS:         float64(hist.ValueAtQuantile(50)) / 1000.0,
		P99MS:         float64(hist.ValueAtQuantile(99)) / 1000.0,
		ThroughputQPS: qps,
	}
	return sum, scores, nil
}

func LoadGates(path string) (Gates, error) {
	var g Gates
	data, err := os.ReadFile(path)
	if err != nil {
		return g, err
	}
	if err := yaml.Unmarshal(data, &g); err != nil {
		return g, err
	}
	if g.K == 0 {
		g.K = 5
	}
	return g, nil
}

func rssKB() int64 {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return int64(ms.Sys / 1024)
}

func ApplyGates(rep *Report, gates Gates) {
	want := gates.Mode
	for _, m := range rep.Modes {
		if want != "" && want != "all" && m.Mode != want {
			continue
		}
		rep.FailedGates = append(rep.FailedGates, gates.Check(m)...)
	}
}
