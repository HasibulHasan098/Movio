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

func TestPrioritySourceOrder(t *testing.T) {
	h := &Hints{Titles: []string{"Inception"}, Type: "movie", Year: 2010}
	in := []*Src{
		{ID: "other", Name: "Inception (2010) 2160p", Title: "Inception (2010) 2160p", Quality: "2160p", URL: "http://x/other.m3u8", Key: "http://x/other.m3u8", Source: "4KHDHub"},
		{ID: "fm", Name: "Inception (2010) 720p", Title: "Inception (2010) 720p", Quality: "720p", URL: "http://x/fm.m3u8", Key: "http://x/fm.m3u8", Source: "FMovies"},
		{ID: "ca", Name: "Inception (2010) 1080p", Title: "Inception (2010) 1080p", Quality: "1080p", URL: "http://x/ca.m3u8", Key: "http://x/ca.m3u8", Source: "Castle"},
		{ID: "ctg", Name: "Inception (2010) 1080p", Title: "Inception (2010) 1080p", Quality: "1080p", URL: "http://x/ctg.m3u8", Key: "http://x/ctg.m3u8", Source: "CTGMovies"},
		{ID: "mv", Name: "Inception (2010) 1080p", Title: "Inception (2010) 1080p", Quality: "1080p", URL: "http://x/mv.m3u8", Key: "http://x/mv.m3u8", Source: "Movy"},
		{ID: "bg", Name: "Inception (2010) 1080p", Title: "Inception (2010) 1080p", Quality: "1080p", URL: "http://x/bg.m3u8", Key: "http://x/bg.m3u8", Source: "Bingr"},
		{ID: "7m", Name: "Inception (2010) 1080p", Title: "Inception (2010) 1080p", Quality: "1080p", URL: "http://x/7m.m3u8", Key: "http://x/7m.m3u8", Source: "7Movies"},
		{ID: "mb", Name: "Inception (2010) 720p", Title: "Inception (2010) 720p", Quality: "720p", URL: "http://x/mb.mp4", Key: "http://x/mb.mp4", Source: "MovieBox"},
		{ID: "mbl", Name: "Inception (2010) 1080p", Title: "Inception (2010) 1080p", Quality: "1080p", URL: "http://x/mbl.mp4", Key: "http://x/mbl.mp4", Source: "MovieBlast"},
		{ID: "df", Name: "Inception (2010) 1080p", Title: "Inception (2010) 1080p", Quality: "1080p", URL: "http://x/df.mp4", Key: "http://x/df.mp4", Source: "DesiFlix"},
	}
	out := RankSources(in, 1080, h, map[string]bool{})
	got := ids(out)
	// Picture quality comes first (a 720p MovieBox link sits below every 1080p link); the priority order decides
	// inside one quality, so Bingr still heads the 1080p rows.
	want := []string{"bg", "7m", "ctg", "ca", "df", "mv", "mbl", "other", "mb", "fm"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("expected order %v, got %v", want, got)
		}
	}
}

func ids(l []*Src) []string {
	var o []string
	for _, x := range l {
		o = append(o, x.ID)
	}
	return o
}
