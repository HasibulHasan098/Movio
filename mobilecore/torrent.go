package mobilecore

import (
	"context"
	"encoding/json"
	"fmt"
	"movio/internal/p2p"
	"movio/internal/sources"
	"net"
	"os"
	"path/filepath"
	"time"
)

// Torrent streaming for the phone: the desktop's own engine (internal/p2p, anacrolix/torrent) serving the chosen file over loopback HTTP.
// Every entry point recovers from a panic: on a phone a panic in the engine would take the whole app down.

// TorrentSetup points the cache at the app's private folder and gives Go a DNS server (Android has no /etc/resolv.conf,
// so Go's own resolver would otherwise look for one on localhost and fail to find any tracker).
func TorrentSetup(cacheDir string) {
	defer func() { recover() }()
	p2p.CacheDir = filepath.Join(cacheDir, "movio-torrent")
	os.MkdirAll(p2p.CacheDir, 0o755)
	net.DefaultResolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		d := net.Dialer{Timeout: 4 * time.Second}
		for _, s := range []string{"1.1.1.1:53", "8.8.8.8:53", "9.9.9.9:53"} {
			if c, err := d.DialContext(ctx, network, s); err == nil {
				return c, nil
			}
		}
		return d.DialContext(ctx, network, "1.1.1.1:53")
	}}
}

// TorrentStart adds the torrent and returns {"url":...} for the file to play, or {"err":...}. It blocks until the torrent's file list is known (at most 45 s).
func TorrentStart(infoHash string, fileIdx, season, episode int) (out string) {
	defer func() {
		if r := recover(); r != nil {
			b, _ := json.Marshal(map[string]string{"err": fmt.Sprint("torrent engine error: ", r)})
			out = string(b)
		}
	}()
	s := &sources.Src{InfoHash: infoHash, Torrent: true}
	if fileIdx >= 0 {
		s.FileIdx = &fileIdx
	}
	u, err := p2p.TorrentURL(s, season, episode)
	if err != nil {
		b, _ := json.Marshal(map[string]string{"err": err.Error()})
		return string(b)
	}
	b, _ := json.Marshal(map[string]string{"url": u})
	return string(b)
}

// TorrentStats is a one-line progress text ("12 peers · 34.5 MB downloaded").
func TorrentStats() (out string) {
	defer func() { recover() }()
	s, _ := p2p.TorrentStats()
	return s
}

// TorrentStop drops every torrent and removes the downloaded data.
func TorrentStop() {
	defer func() { recover() }()
	p2p.StopTorrents()
}
