package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/anacrolix/torrent"
	"github.com/anacrolix/torrent/storage"
)

// Torrent streaming engine: pure Go (anacrolix/torrent), served to mpv over loopback HTTP.
var (
	tmu           sync.Mutex
	tclient       *torrent.Client
	tserver       net.Addr
	tactive       = map[string]*torrent.Torrent{}
	tfile         = map[string]*torrent.File{}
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
	cfg.DataDir = filepath.Join(os.TempDir(), "movio-torrents")
	cfg.NoUpload = true
	cfg.Seed = false
	cfg.ListenPort = 0
	cfg.DefaultStorage = storage.NewFile(cfg.DataDir)
	c, err := torrent.NewClient(cfg)
	if err != nil {
		return err
	}
	tclient = c
	ensureServer()
	tserver = srvListener()
	srvMux.HandleFunc("/t/", serveTorrent)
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
func TorrentURL(st *Src, season, episode int) (string, error) {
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
	tmu.Unlock()
	setTStatus("Buffering…")
	return "http://" + tserver.String() + "/t/" + key + "/" + url.PathEscape(filepath.Base(pick.Path())), nil
}

func serveTorrent(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/t/"), "/")
	tmu.Lock()
	f := tfile[parts[0]]
	tmu.Unlock()
	if f == nil {
		http.NotFound(w, r)
		return
	}
	rd := f.NewReader()
	rd.SetResponsive()
	rd.SetReadahead(24 << 20)
	defer rd.Close()
	http.ServeContent(w, r, f.Path(), time.Time{}, rd)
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

func StopTorrents() {
	tmu.Lock()
	for k, t := range tactive {
		t.Drop()
		delete(tactive, k)
		delete(tfile, k)
	}
	tmu.Unlock()
}

func CloseTorrentClient() {
	StopTorrents()
	if tclient != nil {
		tclient.Close()
	}
	os.RemoveAll(filepath.Join(os.TempDir(), "movio-torrents"))
}

var defaultTrackers = []string{
	"udp://tracker.opentrackers.org:8191/announce",
	"udp://open.stealth.si:80/announce",
	"udp://tracker.torrent.eu.org:451/announce",
	"udp://exodus.desync.com:6969/announce",
	"udp://tracker.openbittorrent.com:6969/announce",
	"udp://open.demonii.com:1337/announce",
}
