package main

import (
	"flag"
	"fmt"
	"strings"

	"gval/internal/chunker"
	"gval/internal/ingest"
	"gval/internal/types"
)

func runChunks(args []string) error {
	fs := flag.NewFlagSet("chunks", flag.ContinueOnError)
	dir := fs.String("dir", "testdata/corpus", "corpus directory")
	tenant := fs.String("tenant", "public", "tenant")
	if err := fs.Parse(args); err != nil {
		return err
	}
	docs, err := ingest.LoadDir(*dir, types.TenantID(*tenant))
	if err != nil {
		return err
	}
	ch := chunker.New(chunker.Options{})
	for _, d := range docs {
		for _, c := range ch.Split(d) {
			preview := c.Text
			if len(preview) > 80 {
				preview = preview[:80] + "..."
			}
			preview = strings.ReplaceAll(preview, "\n", " ")
			fmt.Printf("%s\t%s\t%s\t%d-%d\t%s\n",
				c.ID, c.DocID, strings.Join(c.HeadingPath, " > "), c.Span.Start, c.Span.End, preview)
		}
	}
	return nil
}
