package embed

import (
	"context"
	"testing"
)

func TestHashDeterministicAndSimilar(t *testing.T) {
	h := NewHash(32)
	ctx := context.Background()
	a, err := h.Embed(ctx, []string{"minimum necessary PHI", "minimum necessary PHI", "firewalls intrusion"})
	if err != nil {
		t.Fatal(err)
	}
	if !vecClose(a[0], a[1], 1e-6) {
		t.Fatal("same text should embed identically")
	}
	if cosine(a[0], a[1]) < 0.99 {
		t.Fatal("identical embeddings")
	}
	if cosine(a[0], a[2]) > cosine(a[0], a[1]) {
		t.Fatal("unrelated text should not outrank identical text")
	}
}

func vecClose(a, b []float32, eps float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		d := a[i] - b[i]
		if d < 0 {
			d = -d
		}
		if d > eps {
			return false
		}
	}
	return true
}

func cosine(a, b []float32) float64 {
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (sqrt(na) * sqrt(nb))
}

func sqrt(x float64) float64 {
	z := x
	for i := 0; i < 12; i++ {
		z = 0.5 * (z + x/z)
	}
	return z
}
