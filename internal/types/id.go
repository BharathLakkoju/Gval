package types

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// NewChunkID returns a stable identifier derived from tenant, document, and span.
// Re-ingesting the same text at the same offsets yields the same ID, so gold
// labels remain valid.
func NewChunkID(tenant TenantID, doc DocID, span Span) ChunkID {
	h := sha256.New()
	_, _ = h.Write([]byte(tenant))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(doc))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strconv.Itoa(span.Start)))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write([]byte(strconv.Itoa(span.End)))
	sum := hex.EncodeToString(h.Sum(nil))
	return ChunkID("chk_" + sum[:16])
}

func (id ChunkID) String() string { return string(id) }

func JoinHeading(path []string) string {
	return strings.Join(path, " > ")
}

func CloneHeading(path []string) []string {
	if len(path) == 0 {
		return nil
	}
	out := make([]string, len(path))
	copy(out, path)
	return out
}

func DefaultK(k int) int {
	if k <= 0 {
		return 10
	}
	return k
}

func ValidateQuery(q Query) error {
	if q.TenantID == "" {
		return fmt.Errorf("query tenant_id is required")
	}
	if strings.TrimSpace(q.Text) == "" {
		return fmt.Errorf("query text is required")
	}
	return nil
}
