package types

import "testing"

func TestNewChunkIDStable(t *testing.T) {
	a := NewChunkID("public", "doc.md", Span{Start: 0, End: 12})
	b := NewChunkID("public", "doc.md", Span{Start: 0, End: 12})
	if a != b {
		t.Fatalf("expected stable IDs, got %s vs %s", a, b)
	}
	if a == "" || a[:4] != "chk_" {
		t.Fatalf("unexpected id %q", a)
	}
	c := NewChunkID("other", "doc.md", Span{Start: 0, End: 12})
	if a == c {
		t.Fatal("tenant must be part of the id")
	}
}

func TestParseMode(t *testing.T) {
	cases := map[string]Mode{
		"":        ModeHybrid,
		"hybrid":  ModeHybrid,
		"dense":   ModeDense,
		"lexical": ModeLexical,
		"bm25":    ModeLexical,
	}
	for in, want := range cases {
		got, ok := ParseMode(in)
		if !ok || got != want {
			t.Fatalf("ParseMode(%q)=%v %v, want %v", in, got, ok, want)
		}
	}
	if _, ok := ParseMode("nope"); ok {
		t.Fatal("expected unknown mode to fail")
	}
}
