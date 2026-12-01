// Package proxy is the local loopback server: it proxies stream URLs with custom headers (and YouTube range stitching) for the player.
package proxy

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"io"
	"movio/internal/util"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

type proxyEntry struct {
	url     string
	headers map[string]string
	t       time.Time
}

func SrvListener() net.Addr { a, _ := net.ResolveTCPAddr("tcp", srvAddr); return a }

var (
	pxmu    sync.Mutex
	pxStore = map[string]*proxyEntry{}
	srvOnce sync.Once
	srvAddr string
	SrvMux  = http.NewServeMux()
)

func EnsureServer() string {
	srvOnce.Do(func() {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return
		}
		srvAddr = ln.Addr().String()
		SrvMux.HandleFunc("/p/", serveProxy)
		go http.Serve(ln, SrvMux)
	})
	return srvAddr
}

var transient = map[string]bool{"user-agent": true, "referer": true, "origin": true, "accept": true, "authorization": true, "cookie": true}

func SafeHeaders(h map[string]any) map[string]string {
	out := map[string]string{}
	for k, v := range h {
		lk := strings.ToLower(k)
		if transient[lk] || strings.HasPrefix(lk, "x-") {
			out[lk] = fmt.Sprint(v)
		}
	}
	if out["user-agent"] == "" {
		out["user-agent"] = util.UserAgent
	}
	return out
}

func StoreProxy(u string, headers map[string]string) string {
	b := make([]byte, 16)
	rand.Read(b)
	tok := hex.EncodeToString(b)
	pxmu.Lock()
	pxStore[tok] = &proxyEntry{url: u, headers: headers, t: time.Now()}
	if len(pxStore) > 5000 {
		cut := time.Now().Add(-30 * time.Minute)
		for k, v := range pxStore {
			if v.t.Before(cut) {
				delete(pxStore, k)
			}
		}
	}
	pxmu.Unlock()
	return "http://" + EnsureServer() + "/p/" + tok
}

func getEntry(tok string) *proxyEntry {
	pxmu.Lock()
	defer pxmu.Unlock()
	e := pxStore[tok]
	if e != nil {
		e.t = time.Now()
	}
	return e
}

var streamClient = &http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	DialContext:           util.DialContext,
	ForceAttemptHTTP2:     true,
	TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
	ResponseHeaderTimeout: 30 * time.Second,
	MaxIdleConnsPerHost:   8,
	IdleConnTimeout:       60 * time.Second,
}}

func upstreamGet(u string, headers map[string]string, rng string) (*http.Response, error) {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if rng != "" {
		req.Header.Set("Range", rng)
	}
	return streamClient.Do(req)
}

var htmlRe = regexp.MustCompile(`(?i)html|json|text/plain`)

var m3uRe = regexp.MustCompile(`(?i)mpegurl|m3u8`)

var M3uURLRe = regexp.MustCompile(`(?i)\.m3u8(\?|$)`)

func serveProxy(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimPrefix(r.URL.Path, "/p/")
	ent := getEntry(tok)
	if ent == nil {
		http.Error(w, `{"error":"Unknown or expired stream"}`, 404)
		return
	}
	rng := r.Header.Get("Range")
	if strings.Contains(ent.url, "googlevideo.com") {
		serveYouTube(w, ent, rng)
		return
	}
	up, err := upstreamGet(ent.url, ent.headers, rng)
	if err != nil {
		util.Dbg("proxy error: " + err.Error())
		http.Error(w, err.Error(), 502)
		return
	}
	if up.StatusCode >= 400 {
		util.Dbg(fmt.Sprintf("proxy upstream %d range=%q url=%.80s", up.StatusCode, rng, ent.url))
		up.Body.Close()
		http.Error(w, fmt.Sprintf(`{"error":"Upstream HTTP %d"}`, up.StatusCode), 502)
		return
	}
	ct := up.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/octet-stream"
	}
	isPl := m3uRe.MatchString(ct) || M3uURLRe.MatchString(ent.url)
	// HubCloud-style link generators end on a page whose final URL has the media in ?link=
	if !isPl && strings.Contains(strings.ToLower(ct), "html") {
		if direct := up.Request.URL.Query().Get("link"); strings.HasPrefix(strings.ToLower(direct), "http") {
			up.Body.Close()
			if up, err = upstreamGet(direct, ent.headers, r.Header.Get("Range")); err != nil || up.StatusCode >= 400 {
				http.Error(w, `{"error":"Resolved link failed"}`, 502)
				return
			}
			ct = up.Header.Get("Content-Type")
			isPl = m3uRe.MatchString(ct) || M3uURLRe.MatchString(direct)
		}
	}
	defer up.Body.Close()
	if !isPl && htmlRe.MatchString(ct) {
		http.Error(w, `{"error":"Source returned a web page, not a playable stream"}`, 415)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Accept-Ranges", util.FirstNonEmpty(up.Header.Get("Accept-Ranges"), "bytes"))
	if cr := up.Header.Get("Content-Range"); cr != "" {
		w.Header().Set("Content-Range", cr)
	}
	if isPl {
		b, _ := io.ReadAll(io.LimitReader(up.Body, 8<<20))
		out := rewritePlaylist(string(b), up.Request.URL.String(), ent)
		w.Header().Set("Content-Length", fmt.Sprint(len(out)))
		w.WriteHeader(up.StatusCode)
		io.WriteString(w, out)
		return
	}
	if cl := up.Header.Get("Content-Length"); cl != "" {
		w.Header().Set("Content-Length", cl)
	}
	w.WriteHeader(up.StatusCode)
	io.Copy(w, up.Body)
}

var uriRe = regexp.MustCompile(`URI="([^"]+)"`)

func rewritePlaylist(body, base string, ent *proxyEntry) string {
	bu, _ := url.Parse(base)
	prox := func(u string) string {
		ref, err := url.Parse(u)
		if err != nil || bu == nil {
			return u
		}
		return StoreProxy(bu.ResolveReference(ref).String(), ent.headers)
	}
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	for i, line := range lines {
		t := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(t, "#"):
			lines[i] = uriRe.ReplaceAllStringFunc(line, func(m string) string {
				return `URI="` + prox(uriRe.FindStringSubmatch(m)[1]) + `"`
			})
		case t != "":
			lines[i] = prox(t)
		}
	}
	return strings.Join(lines, "\n")
}

// ProbeURL range-probes a proxied source (port of the adapter's /api/probe).
func ProbeURL(u string) (ms int, health string, ok bool) {
	tok := u[strings.LastIndex(u, "/")+1:]
	ent := getEntry(tok)
	if ent == nil {
		return 0, "UNWATCHABLE", false
	}
	start := time.Now()
	c := &http.Client{Transport: streamClient.Transport, Timeout: 6 * time.Second}
	req, _ := http.NewRequest("GET", ent.url, nil)
	for k, v := range ent.headers {
		req.Header.Set(k, v)
	}
	req.Header.Set("Range", "bytes=0-255")
	resp, err := c.Do(req)
	if err != nil { // a slow answer is not a dead link: try once more with more time before giving up
		c.Timeout = 12 * time.Second
		resp, err = c.Do(req.Clone(req.Context()))
	}
	if err != nil {
		return int(time.Since(start).Milliseconds()), "UNWATCHABLE", false
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	status := resp.StatusCode
	if strings.Contains(ct, "html") {
		if d := resp.Request.URL.Query().Get("link"); strings.HasPrefix(strings.ToLower(d), "http") {
			resp.Body.Close()
			req2, _ := http.NewRequest("GET", d, nil)
			for k, v := range ent.headers {
				req2.Header.Set(k, v)
			}
			req2.Header.Set("Range", "bytes=0-255")
			if resp, err = c.Do(req2); err != nil {
				return int(time.Since(start).Milliseconds()), "UNWATCHABLE", false
			}
			ct = strings.ToLower(resp.Header.Get("Content-Type"))
			status = resp.StatusCode
		}
	}
	resp.Body.Close()
	ms = int(time.Since(start).Milliseconds())
	isPl := m3uRe.MatchString(ct) || M3uURLRe.MatchString(ent.url)
	// anything that is not a web page, JSON or text can be a video (matroska, x-msvideo, binary/octet-stream, download…)
	isMedia := !regexp.MustCompile(`html|json|text/|xml|javascript`).MatchString(ct)
	ok = (status == 200 || status == 206) && (isPl || isMedia)
	switch {
	case !ok:
		health = "UNWATCHABLE"
	case ms <= 150:
		health = "EXCELLENT"
	case ms <= 350:
		health = "AVERAGE"
	default:
		health = "POOR"
	}
	return
}

var ytRangeRe = regexp.MustCompile(`^bytes=(\d*)-(\d*)$`)

// serveYouTube answers any Range request for a googlevideo stream by stitching bounded upstream
// chunks (googlevideo 403s big or open-ended ranges) into one normal 206 response, so mpv sees a plain file.
func serveYouTube(w http.ResponseWriter, ent *proxyEntry, rng string) {
	var start, end int64 = 0, -1
	if m := ytRangeRe.FindStringSubmatch(rng); m != nil {
		if m[1] != "" {
			fmt.Sscan(m[1], &start)
		}
		if m[2] != "" {
			fmt.Sscan(m[2], &end)
		}
	}
	const chunk = 1 << 20
	get := func(a, b int64) (*http.Response, error) {
		for _, sz := range []int64{chunk, 256 << 10, 64 << 10} {
			bb := b
			if bb < 0 || bb-a+1 > sz {
				bb = a + sz - 1
			}
			up, err := upstreamGet(ent.url, ent.headers, fmt.Sprintf("bytes=%d-%d", a, bb))
			if err != nil {
				return nil, err
			}
			if up.StatusCode != 403 {
				return up, nil
			}
			up.Body.Close()
			util.Dbg(fmt.Sprintf("proxy 403 bytes=%d-%d", a, bb))
		}
		return nil, fmt.Errorf("upstream 403")
	}
	up, err := get(start, end)
	if err != nil || up.StatusCode >= 400 {
		http.Error(w, "upstream error", 502)
		if up != nil {
			up.Body.Close()
		}
		return
	}
	total := int64(-1)
	if cr := up.Header.Get("Content-Range"); cr != "" {
		if i := strings.LastIndex(cr, "/"); i >= 0 {
			fmt.Sscan(cr[i+1:], &total)
		}
	}
	if total <= 0 {
		up.Body.Close()
		http.Error(w, "unknown length", 502)
		return
	}
	last := total - 1
	if end >= 0 && end < last {
		last = end
	}
	w.Header().Set("Content-Type", up.Header.Get("Content-Type"))
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, last, total))
	w.Header().Set("Content-Length", fmt.Sprint(last-start+1))
	w.WriteHeader(206)
	pos := start
	for {
		n, _ := io.Copy(w, up.Body)
		up.Body.Close()
		pos += n
		if n == 0 || pos > last {
			return
		}
		if up, err = get(pos, last); err != nil || up.StatusCode >= 400 {
			return
		}
	}
}
