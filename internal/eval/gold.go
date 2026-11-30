package eval

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"

	"gval/internal/types"
)

// GoldItem is one labeled query. Gains default to 1 when omitted.
type GoldItem struct {
	ID       string             `json:"id"`
	TenantID types.TenantID     `json:"tenant_id"`
	Query    string             `json:"query"`
	Relevant []types.ChunkID    `json:"relevant"`
	Gains    map[string]float64 `json:"gains,omitempty"`
}

func (g GoldItem) Validate() error {
	if g.ID == "" {
		return fmt.Errorf("gold item missing id")
	}
	if g.TenantID == "" {
		return fmt.Errorf("gold item %s missing tenant_id", g.ID)
	}
	if g.Query == "" {
		return fmt.Errorf("gold item %s missing query", g.ID)
	}
	if len(g.Relevant) == 0 {
		return fmt.Errorf("gold item %s has no relevant chunk ids", g.ID)
	}
	return nil
}

func LoadGold(path string) ([]GoldItem, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var items []GoldItem
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var item GoldItem
		if err := json.Unmarshal(line, &item); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, lineNo, err)
		}
		if err := item.Validate(); err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, lineNo, err)
		}
		items = append(items, item)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("%s: no gold items", path)
	}
	return items, nil
}
