package sources

import "testing"

// Direct links must come before torrents, however good the torrent is.
func TestDirectBeforeTorrent(t *testing.T) {
	h := &Hints{Titles: []string{"Inception"}, Type: "movie", Year: 2010}
	in := []*Src{
		{ID: "t1", Name: "Inception 2010 1080p BluRay x264", Title: "Inception 2010 1080p BluRay x264", Quality: "1080p", InfoHash: "abc", Seeders: 900, Torrent: true, Source: "Torrentio"},
		{ID: "d1", Name: "Inception (2010) 480p", Title: "Inception (2010) 480p", Quality: "480p", URL: "http://x/1.m3u8", Key: "http://x/1.m3u8", Source: "Site"},
		{ID: "t2", Name: "Inception 2010 2160p", Title: "Inception 2010 2160p", Quality: "2160p", InfoHash: "def", Seeders: 50, Torrent: true, Source: "Torrentio"},
		{ID: "d2", Name: "Inception (2010) 720p", Title: "Inception (2010) 720p", Quality: "720p", URL: "http://x/2.mp4", Key: "http://x/2.mp4", Source: "Site"},
	}
	out := RankSources(in, 1080, h, map[string]bool{})
	seenTorrent := false
	for _, x := range out {
		if x.IsTorrent() {
			seenTorrent = true
		} else if seenTorrent {
			t.Fatalf("a direct source (%s) is ranked below a torrent: %v", x.ID, ids(out))
		}
	}
	if len(out) != 4 {
		t.Fatalf("expected 4 sources, got %d", len(out))
	}
}

func ids(l []*Src) []string {
	var o []string
	for _, x := range l {
		o = append(o, x.ID)
	}
	return o
}
