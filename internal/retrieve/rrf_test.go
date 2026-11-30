package retrieve

import (
	"testing"

	"gval/internal/types"
)

func TestRRFUsesRanksNotScores(t *testing.T) {
	dense := []types.Hit{
		{ChunkID: "a", Rank: 1, Score: 0.99},
		{ChunkID: "b", Rank: 2, Score: 0.98},
	}
	lex := []types.Hit{
		{ChunkID: "b", Rank: 1, Score: 12},
		{ChunkID: "c", Rank: 2, Score: 11},
		{ChunkID: "a", Rank: 3, Score: 1},
	}
	got := RRF([][]types.Hit{dense, lex}, 60)
	if len(got) < 2 {
		t.Fatalf("got %v", got)
	}
	// b: 1/(60+2)+1/(60+1) = 1/62+1/61
	// a: 1/(60+1)+1/(60+3) = 1/61+1/63
	if got[0].ChunkID != "b" {
		t.Fatalf("expected b first, got %v", got)
	}
	if got[1].ChunkID != "a" {
		t.Fatalf("expected a second, got %v", got)
	}
	// RRF score must not equal either source score.
	if got[0].Score == 12 || got[0].Score == 0.98 {
		t.Fatalf("rrf leaked source score %v", got[0].Score)
	}
}

func TestRRFEmpty(t *testing.T) {
	if got := RRF(nil, 60); len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}
