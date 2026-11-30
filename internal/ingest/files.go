package ingest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gval/internal/types"
)

func LoadDir(dir string, tenant types.TenantID) ([]types.Document, error) {
	if tenant == "" {
		return nil, fmt.Errorf("tenant is required")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var docs []types.Document
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".md" && ext != ".txt" {
			continue
		}
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		docs = append(docs, types.Document{
			ID:       types.DocID(name),
			TenantID: tenant,
			Text:     string(data),
			Filename: name,
		})
	}
	if len(docs) == 0 {
		return nil, fmt.Errorf("no .md or .txt files in %s", dir)
	}
	return docs, nil
}
