package ui

import (
	"movio/internal/catalog"
	"testing"
)

func TestNextEpisode(t *testing.T) {
	v := []catalog.Video{{Season: 1, Episode: 1}, {Season: 1, Episode: 2}, {Season: 2, Episode: 1}, {Season: 0, Episode: 1}}
	if s, e, ok := nextEpisode(v, 1, 1); !ok || s != 1 || e != 2 {
		t.Fatalf("got %d %d %v", s, e, ok)
	}
	if s, e, ok := nextEpisode(v, 1, 2); !ok || s != 2 || e != 1 {
		t.Fatalf("season roll: got %d %d %v", s, e, ok)
	}
	if _, _, ok := nextEpisode(v, 2, 1); ok {
		t.Fatal("expected no next episode")
	}
}
