package chunker

import (
	"strings"
	"testing"

	"gval/internal/types"
)

func TestSplitHeadingsAndClauses(t *testing.T) {
	doc := types.Document{
		ID:       "hipaa-privacy.md",
		TenantID: "public",
		Text: `# HIPAA Privacy Rule

## Minimum Necessary

When using or disclosing protected health information a covered entity must limit PHI to the minimum necessary.

## Individual Rights

### Access

An individual has a right of access to inspect and obtain a copy of PHI in a designated record set.
`,
	}
	chunks := New(Options{}).Split(doc)
	if len(chunks) < 2 {
		t.Fatalf("got %d chunks: %+v", len(chunks), chunks)
	}
	var sawMin, sawAccess bool
	for _, c := range chunks {
		if c.ID == "" {
			t.Fatal("empty chunk id")
		}
		if c.Span.Start < 0 || c.Span.End > len(doc.Text) || c.Span.Start >= c.Span.End {
			t.Fatalf("bad span %+v", c.Span)
		}
		if doc.Text[c.Span.Start:c.Span.End] != c.Text {
			t.Fatalf("span does not match text: %q vs %q", doc.Text[c.Span.Start:c.Span.End], c.Text)
		}
		joined := strings.Join(c.HeadingPath, " > ")
		if strings.Contains(c.Text, "minimum necessary") {
			sawMin = true
			if !strings.Contains(joined, "Minimum Necessary") {
				t.Fatalf("heading path %q missing Minimum Necessary", joined)
			}
		}
		if strings.Contains(c.Text, "right of access") {
			sawAccess = true
		}
	}
	if !sawMin || !sawAccess {
		t.Fatalf("missing expected sections, chunks=%v", summarize(chunks))
	}
}

func TestChunkIDsStable(t *testing.T) {
	doc := types.Document{ID: "d", TenantID: "t", Text: "## A\n\nhello world clause about privacy.\n"}
	a := New(Options{}).Split(doc)
	b := New(Options{}).Split(doc)
	if len(a) == 0 || len(a) != len(b) {
		t.Fatalf("len %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i].ID != b[i].ID {
			t.Fatalf("id mismatch %s vs %s", a[i].ID, b[i].ID)
		}
	}
}

func summarize(chunks []types.Chunk) []string {
	out := make([]string, len(chunks))
	for i, c := range chunks {
		out[i] = strings.Join(c.HeadingPath, "/") + ": " + c.Text[:min(40, len(c.Text))]
	}
	return out
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
