// Package p2p streams torrent sources through a pure-Go engine; cache.go keeps the on-disk cache under 1 GB and wipes it on exit.
package p2p

import (
	"context"
	"errors"
	"fmt"
	"github.com/anacrolix/torrent"
	"movio/internal/proxy"
	"movio/internal/sources"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Torrent streaming engine: pure Go (anacrolix/torrent), served to mpv over loopback HTTP.
var (
	tmu           sync.Mutex
	tclient       *torrent.Client
	tserver       net.Addr
	tactive       = map[string]*torrent.Torrent{}
	tfile         = map[string]*torrent.File{}
	tpos          = map[string]*atomic.Int64{}
	tjan          = map[string]*janitor{}
	tbusy         int // TorrentURL calls in flight (cache must not be purged while one is adding)
	TorrentStatus = struct {
		sync.Mutex
		Text string
	}{}
)

func setTStatus(s string) { TorrentStatus.Lock(); TorrentStatus.Text = s; TorrentStatus.Unlock() }

func GetTStatus() string {
	TorrentStatus.Lock()
	defer TorrentStatus.Unlock()
	return TorrentStatus.Text
}

func ensureTorrent() error {
	tmu.Lock()
	defer tmu.Unlock()
	if tclient != nil {
		return nil
	}
	cfg := torrent.NewDefaultClientConfig()
	PurgeCache() // leftovers from a crash or kill
	os.MkdirAll(CacheDir, 0o755)
	cfg.DataDir = CacheDir
	cfg.NoUpload = true
	cfg.Seed = false
	cfg.ListenPort = 0
	cfg.DefaultStorage = newCacheStorage()
	c, err := torrent.NewClient(cfg)
	if err != nil {
		return err
	}
	tclient = c
	proxy.EnsureServer()
	tserver = proxy.SrvListener()
	proxy.SrvMux.HandleFunc("/t/", serveTorrent)
	return nil
}

var epRe = func(s, e int) *regexp.Regexp {
	return regexp.MustCompile(fmt.Sprintf(`(?i)(s0*%d[ ._-]?e0*%d\b|\b0*%dx0*%d\b)`, s, e, s, e))
}

func isVideo(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".mkv", ".mp4", ".avi", ".mov", ".webm", ".m4v", ".ts", ".wmv":
		return true
	}
	return false
}

// TorrentURL adds the torrent and returns a loopback URL for the chosen file.
func TorrentURL(st *sources.Src, season, episode int) (string, error) {
	tmu.Lock()
	tbusy++
	tmu.Unlock()
	defer func() { tmu.Lock(); tbusy--; tmu.Unlock() }()
	if err := ensureTorrent(); err != nil {
		return "", err
	}
	mag := "magnet:?xt=urn:btih:" + st.InfoHash
	for _, tr := range defaultTrackers {
		mag += "&tr=" + url.QueryEscape(tr)
	}
	setTStatus("Connecting to peers…")
	t, err := tclient.AddMagnet(mag)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	select {
	case <-t.GotInfo():
	case <-ctx.Done():
		t.Drop()
		return "", errors.New("no peers found for this source — try another")
	}
	files := t.Files()
	var pick *torrent.File
	if st.FileIdx != nil && *st.FileIdx >= 0 && *st.FileIdx < len(files) {
		pick = files[*st.FileIdx]
	}
	if pick == nil && season > 0 {
		re := epRe(season, episode)
		for _, f := range files {
			if isVideo(f.Path()) && re.MatchString(f.Path()) {
				pick = f
				break
			}
		}
	}
	if pick == nil {
		for _, f := range files {
			if isVideo(f.Path()) && (pick == nil || f.Length() > pick.Length()) {
				pick = f
			}
		}
	}
	if pick == nil {
		t.Drop()
		return "", errors.New("no video file in torrent")
	}
	for _, f := range files {
		if f != pick {
			f.SetPriority(0)
		}
	}
	key := fmt.Sprintf("%s-%d", t.InfoHash().HexString(), pick.Length())
	tmu.Lock()
	tactive[key] = t
	tfile[key] = pick
	pos := new(atomic.Int64)
	tpos[key] = pos
	tjan[key] = startJanitor(t, pick, pos)
	tmu.Unlock()
	setTStatus("Buffering…")
	return "http://" + tserver.String() + "/t/" + key + "/" + url.PathEscape(filepath.Base(pick.Path())), nil
}

func serveTorrent(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/t/"), "/")
	tmu.Lock()
	f := tfile[parts[0]]
	pos := tpos[parts[0]]
	tmu.Unlock()
	if f == nil {
		http.NotFound(w, r)
		return
	}
	rd := f.NewReader()
	rd.SetResponsive()
	rd.SetReadahead(24 << 20)
	defer rd.Close()
	if pos == nil {
		pos = new(atomic.Int64)
	}
	http.ServeContent(w, r, f.Path(), time.Time{}, &posReader{Reader: rd, pos: pos})
}

// TorrentStats returns a one-line progress string and the bytes downloaded so far.
func TorrentStats() (string, int64) {
	tmu.Lock()
	defer tmu.Unlock()
	for _, t := range tactive {
		st := t.Stats()
		done := t.BytesCompleted()
		return fmt.Sprintf("%d peers · %.1f MB downloaded", st.ActivePeers, float64(done)/1e6), done
	}
	return "", 0
}

// StopTorrents drops every active torrent and deletes the cached data.
func StopTorrents() {
	tmu.Lock()
	for k, t := range tactive {
		if j := tjan[k]; j != nil {
			j.halt()
		}
		t.Drop()
		delete(tactive, k)
		delete(tfile, k)
		delete(tpos, k)
		delete(tjan, k)
	}
	idle := tbusy == 0
	tmu.Unlock()
	if idle { // never purge while a new stream is being added (e.g. switching episodes)
		go func() {
			time.Sleep(500 * time.Millisecond)
			tmu.Lock()
			still := len(tactive) == 0 && tbusy == 0
			tmu.Unlock()
			if still {
				PurgeCache()
			}
		}()
	}
}

// CloseTorrentClient is called on exit: stop everything and remove the cache completely.
func CloseTorrentClient() {
	tmu.Lock()
	for k, t := range tactive {
		if j := tjan[k]; j != nil {
			j.halt()
		}
		t.Drop()
		delete(tactive, k)
	}
	tmu.Unlock()
	if tclient != nil {
		tclient.Close()
	}
	PurgeCache()
}

var defaultTrackers = []string{
	"udp://tracker.opentrackers.org:8191/announce",
	"udp://open.stealth.si:80/announce",
	"udp://tracker.torrent.eu.org:451/announce",
	"udp://exodus.desync.com:6969/announce",
	"udp://tracker.openbittorrent.com:6969/announce",
	"udp://open.demonii.com:1337/announce",
}
