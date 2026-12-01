package main

import (
	"crypto/rand"
	"crypto/tls"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
	"github.com/dop251/goja_nodejs/buffer"
	"github.com/dop251/goja_nodejs/eventloop"
	"github.com/dop251/goja_nodejs/require"
	urlmod "github.com/dop251/goja_nodejs/url"
)

//go:embed assets/shims.bundle.js
var shimsJS string

//go:embed assets/prelude.js
var preludeJS string

// ---------- JS engine (runs the same Nuvio provider scripts the web adapter runs) ----------

type Engine struct {
	loop *eventloop.EventLoop
	vm   *goja.Runtime
}

var (
	engine     *Engine
	engineOnce sync.Once
	engineErr  error
)

func getEngine() (*Engine, error) {
	engineOnce.Do(func() { engine, engineErr = newEngine() })
	return engine, engineErr
}

func newEngine() (*Engine, error) {
	e := &Engine{}
	e.loop = eventloop.NewEventLoop(eventloop.EnableConsole(false))
	ready := make(chan error, 1)
	e.loop.Start()
	e.loop.RunOnLoop(func(vm *goja.Runtime) {
		e.vm = vm
		new(require.Registry).Enable(vm)
		buffer.Enable(vm)
		urlmod.Enable(vm)
		vm.Set("__httpFetch", func(call goja.FunctionCall) goja.Value {
			u := call.Argument(0).String()
			method := call.Argument(1).String()
			hdrs, _ := call.Argument(2).Export().(map[string]interface{})
			body := call.Argument(3).String()
			redirect := call.Argument(4).String()
			p, resolve, reject := vm.NewPromise()
			go func() {
				res, err := jsFetch(u, method, hdrs, body, redirect)
				e.loop.RunOnLoop(func(vm *goja.Runtime) {
					if err != nil {
						_ = reject(vm.NewGoError(err))
						return
					}
					_ = resolve(vm.ToValue(res))
				})
			}()
			return vm.ToValue(p)
		})
		var err error
		if _, err = vm.RunString(shimsJS); err == nil {
			_, err = vm.RunString(preludeJS)
		}
		ready <- err
	})
	return e, <-ready
}

var scrapeClient = &http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
	ResponseHeaderTimeout: 20 * time.Second,
	MaxIdleConnsPerHost:   16,
	IdleConnTimeout:       60 * time.Second,
}}

func jsFetch(u, method string, hdrs map[string]interface{}, body, redirect string) (map[string]interface{}, error) {
	var rd io.Reader
	if body != "" && method != "GET" && method != "HEAD" {
		rd = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, u, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	for k, v := range hdrs {
		if s, ok := v.(string); ok {
			req.Header.Set(k, s)
		}
	}
	c := *scrapeClient
	c.Timeout = 25 * time.Second
	if redirect == "manual" || redirect == "error" {
		c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil && len(b) == 0 {
		return nil, err
	}
	h := map[string]interface{}{}
	for k, v := range resp.Header {
		h[strings.ToLower(k)] = strings.Join(v, ", ")
	}
	res := map[string]interface{}{
		"status": resp.StatusCode, "statusText": resp.Status, "url": resp.Request.URL.String(),
		"headers": h, "text": string(b),
	}
	// binary copy only for non-text bodies (keeps memory low)
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if len(b) < 4<<20 && !strings.Contains(ct, "json") && !strings.Contains(ct, "html") && !strings.Contains(ct, "text") {
		res["b64"] = base64.StdEncoding.EncodeToString(b)
	}
	return res, nil
}

func (e *Engine) Load(key, code string) error {
	ch := make(chan error, 1)
	e.loop.RunOnLoop(func(vm *goja.Runtime) {
		f, _ := goja.AssertFunction(vm.Get("__load"))
		_, err := f(goja.Undefined(), vm.ToValue(key), vm.ToValue(code))
		ch <- err
	})
	return <-ch
}

func (e *Engine) Run(key, id, typ, s, ep string, timeout time.Duration) (string, error) {
	type out struct {
		s   string
		err error
	}
	ch := make(chan out, 2)
	e.loop.RunOnLoop(func(vm *goja.Runtime) {
		f, _ := goja.AssertFunction(vm.Get("__run"))
		sv, ev := goja.Null(), goja.Null()
		if s != "" {
			sv = vm.ToValue(s)
		}
		if ep != "" {
			ev = vm.ToValue(ep)
		}
		ok := vm.ToValue(func(r string) { ch <- out{s: r} })
		er := vm.ToValue(func(m string) { ch <- out{err: errors.New(m)} })
		if _, err := f(goja.Undefined(), vm.ToValue(key), vm.ToValue(id), vm.ToValue(typ), sv, ev, ok, er); err != nil {
			ch <- out{err: err}
		}
	})
	select {
	case r := <-ch:
		return r.s, r.err
	case <-time.After(timeout):
		return "", errors.New(key + " timed out")
	}
}

// ---------- local HTTP server: stream proxy + torrent loopback ----------

type proxyEntry struct {
	url     string
	headers map[string]string
	t       time.Time
}

func srvListener() net.Addr { a, _ := net.ResolveTCPAddr("tcp", srvAddr); return a }

var (
	pxmu    sync.Mutex
	pxStore = map[string]*proxyEntry{}
	srvOnce sync.Once
	srvAddr string
	srvMux  = http.NewServeMux()
)

func ensureServer() string {
	srvOnce.Do(func() {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return
		}
		srvAddr = ln.Addr().String()
		srvMux.HandleFunc("/p/", serveProxy)
		go http.Serve(ln, srvMux)
	})
	return srvAddr
}

var blockedProviders = []string{"moviebox"}

func isBlocked(vals ...string) bool {
	for _, v := range vals {
		s := strings.ToLower(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(v, ""))
		for _, b := range blockedProviders {
			if s != "" && strings.Contains(s, b) {
				return true
			}
		}
	}
	return false
}

var transient = map[string]bool{"user-agent": true, "referer": true, "origin": true, "accept": true, "authorization": true, "cookie": true}

func safeHeaders(h map[string]any) map[string]string {
	out := map[string]string{}
	for k, v := range h {
		lk := strings.ToLower(k)
		if transient[lk] || strings.HasPrefix(lk, "x-") {
			out[lk] = fmt.Sprint(v)
		}
	}
	if out["user-agent"] == "" {
		out["user-agent"] = userAgent
	}
	return out
}

func storeProxy(u string, headers map[string]string) string {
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
	return "http://" + ensureServer() + "/p/" + tok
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
var m3uURLRe = regexp.MustCompile(`(?i)\.m3u8(\?|$)`)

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
		dbg("proxy error: " + err.Error())
		http.Error(w, err.Error(), 502)
		return
	}
	if up.StatusCode >= 400 {
		dbg(fmt.Sprintf("proxy upstream %d range=%q url=%.80s", up.StatusCode, rng, ent.url))
		up.Body.Close()
		http.Error(w, fmt.Sprintf(`{"error":"Upstream HTTP %d"}`, up.StatusCode), 502)
		return
	}
	ct := up.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/octet-stream"
	}
	isPl := m3uRe.MatchString(ct) || m3uURLRe.MatchString(ent.url)
	// HubCloud-style link generators end on a page whose final URL has the media in ?link=
	if !isPl && strings.Contains(strings.ToLower(ct), "html") {
		if direct := up.Request.URL.Query().Get("link"); strings.HasPrefix(strings.ToLower(direct), "http") {
			up.Body.Close()
			if up, err = upstreamGet(direct, ent.headers, r.Header.Get("Range")); err != nil || up.StatusCode >= 400 {
				http.Error(w, `{"error":"Resolved link failed"}`, 502)
				return
			}
			ct = up.Header.Get("Content-Type")
			isPl = m3uRe.MatchString(ct) || m3uURLRe.MatchString(direct)
		}
	}
	defer up.Body.Close()
	if !isPl && htmlRe.MatchString(ct) {
		http.Error(w, `{"error":"Source returned a web page, not a playable stream"}`, 415)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Accept-Ranges", firstNonEmpty(up.Header.Get("Accept-Ranges"), "bytes"))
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

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

var uriRe = regexp.MustCompile(`URI="([^"]+)"`)

func rewritePlaylist(body, base string, ent *proxyEntry) string {
	bu, _ := url.Parse(base)
	prox := func(u string) string {
		ref, err := url.Parse(u)
		if err != nil || bu == nil {
			return u
		}
		return storeProxy(bu.ResolveReference(ref).String(), ent.headers)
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
	isPl := m3uRe.MatchString(ct) || m3uURLRe.MatchString(ent.url)
	isMedia := regexp.MustCompile(`video|audio|octet-stream|mp4|mkv|webm|mp2t|mpeg`).MatchString(ct)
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

// ---------- Nuvio pipeline ----------

type nuvioScraper struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Filename       string   `json:"filename"`
	Enabled        *bool    `json:"enabled"`
	SupportedTypes []string `json:"supportedTypes"`
}

type nuvioManifest struct {
	Name     string         `json:"name"`
	Scrapers []nuvioScraper `json:"scrapers"`
}

var (
	nmu     sync.Mutex
	mfCache = map[string]struct {
		t time.Time
		m nuvioManifest
	}{}
	provCache = map[string]bool{}
)

func safeURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" {
		return errors.New("Only HTTPS source URLs are supported")
	}
	h := strings.ToLower(u.Hostname())
	if h == "localhost" || strings.HasPrefix(h, "127.") || strings.HasPrefix(h, "10.") || strings.HasPrefix(h, "192.168.") {
		return errors.New("Private network source URLs are not allowed")
	}
	return nil
}

func fetchManifest(u string) (nuvioManifest, error) {
	if err := safeURL(u); err != nil {
		return nuvioManifest{}, err
	}
	nmu.Lock()
	if c, ok := mfCache[u]; ok && time.Since(c.t) < 5*time.Minute {
		nmu.Unlock()
		return c.m, nil
	}
	nmu.Unlock()
	var m nuvioManifest
	if err := getJSON(u, &m, 0); err != nil {
		return m, err
	}
	if len(m.Scrapers) == 0 {
		return m, errors.New("Not a Nuvio provider manifest")
	}
	nmu.Lock()
	mfCache[u] = struct {
		t time.Time
		m nuvioManifest
	}{time.Now(), m}
	nmu.Unlock()
	return m, nil
}

func loadProvider(u string) error {
	nmu.Lock()
	if provCache[u] {
		nmu.Unlock()
		return nil
	}
	nmu.Unlock()
	if err := safeURL(u); err != nil {
		return err
	}
	c := *scrapeClient
	c.Timeout = 12 * time.Second
	r, err := c.Get(u)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("Provider HTTP %d", r.StatusCode)
	}
	b, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	eng, err := getEngine()
	if err != nil {
		return err
	}
	if err := eng.Load(u, string(b)); err != nil {
		return err
	}
	nmu.Lock()
	provCache[u] = true
	nmu.Unlock()
	return nil
}

var hashRe = regexp.MustCompile(`(?i)^([a-z0-9]{32}|[a-f0-9]{40}|[a-f0-9]{64})$`)

func asString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return fmt.Sprint(x)
	}
	return fmt.Sprint(v)
}

func asNum(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		var f float64
		if _, err := fmt.Sscan(x, &f); err == nil {
			return f, true
		}
	}
	return 0, false
}

var resRe = regexp.MustCompile(`(?i)\b(4k|2160p?|1440p?|2k|1080p?|720p?|480p?|360p?)\b`)

// normalizeStream mirrors the adapter's normalizeStream (proxy HTTP streams, build magnets for torrents).
func normalizeStream(raw map[string]any, sc nuvioScraper, repo string, s, e string) *Src {
	rawURL := asString(raw["url"])
	hdr, _ := raw["headers"].(map[string]any)
	headers := safeHeaders(hdr)
	hash := asString(firstAny(raw["infoHash"], raw["hash"]))
	x := &Src{Name: firstNonEmpty(asString(firstAny(raw["name"], raw["provider"])), firstNonEmpty(sc.Name, sc.ID)), Source: firstNonEmpty(sc.Name, sc.ID), Repo: repo, Key: rawURL, Headers: headers}
	title := asString(firstAny(raw["title"], raw["name"]))
	var detail []string
	for _, k := range []string{"title", "quality", "size"} {
		if v := asString(raw[k]); v != "" {
			detail = append(detail, v)
		}
	}
	x.Title = strings.Join(detail, " • ")
	if x.Title == "" {
		x.Title = firstNonEmpty(sc.Name, sc.ID) + " stream"
	}
	x.Filename = asString(raw["filename"])
	x.Description = asString(raw["description"])
	_ = title
	if strings.HasPrefix(strings.ToLower(rawURL), "magnet:") || hashRe.MatchString(hash) {
		x.Torrent = true
		if strings.HasPrefix(strings.ToLower(rawURL), "magnet:") {
			x.Magnet = rawURL
			if m := regexp.MustCompile(`(?i)btih:([a-z0-9]+)`).FindStringSubmatch(rawURL); m != nil {
				x.InfoHash = strings.ToLower(m[1])
			}
		} else {
			x.InfoHash = strings.ToLower(hash)
			x.Magnet = "magnet:?xt=urn:btih:" + x.InfoHash
		}
		if idx, ok := asNum(firstAny(raw["fileIdx"], raw["index"])); ok && idx >= 0 {
			i := int(idx)
			x.FileIdx = &i
		}
	} else {
		x.URL = storeProxy(rawURL, headers)
	}
	resText := asString(raw["title"]) + " " + asString(raw["quality"]) + " " + asString(raw["resolution"])
	x.Quality = firstNonEmpty(asString(firstAny(raw["resolutionLabel"], raw["resolution"], raw["quality"])), func() string {
		if m := resRe.FindStringSubmatch(resText); m != nil {
			return strings.ToUpper(m[1])
		}
		return ""
	}())
	if n, ok := asNum(firstAny(raw["seeders"], raw["seeds"])); ok {
		x.Seeders = int(n)
	}
	typ := strings.ToLower(asString(firstAny(raw["type"], raw["format"])))
	x.Hls = m3uURLRe.MatchString(rawURL) || strings.Contains(typ, "hls") || strings.Contains(typ, "mpegurl")
	if subs, ok := raw["subtitles"].([]any); ok {
		for _, sv := range subs {
			if sm, ok := sv.(map[string]any); ok && asString(sm["url"]) != "" {
				lang := firstNonEmpty(asString(firstAny(sm["language"], sm["lang"], sm["name"])), "Unknown")
				x.Subs = append(x.Subs, SubTrack{URL: storeProxy(asString(sm["url"]), safeHeaders(hdr)), Lang: lang})
			}
		}
	}
	return x
}

func firstAny(vs ...any) any {
	for _, v := range vs {
		if asString(v) != "" {
			return v
		}
	}
	return nil
}

type SubTrack struct{ URL, Lang string }

func tmdbIDFor(typ, imdb string) (string, error) {
	var r struct {
		Meta struct {
			MovieDB json.Number `json:"moviedb_id"`
			TMDB    json.Number `json:"tmdb_id"`
		} `json:"meta"`
	}
	if err := getJSON(fmt.Sprintf("%s/meta/%s/%s.json", cine, typ, url.PathEscape(imdb)), &r, 30*time.Minute); err != nil {
		return "", err
	}
	id := firstNonEmpty(r.Meta.MovieDB.String(), r.Meta.TMDB.String())
	if id == "" || id == "0" {
		return "", errors.New("No TMDB ID for this title")
	}
	return id, nil
}

// ScrapeNuvio runs every enabled provider of one repo and emits each provider's streams as it finishes.
func ScrapeNuvio(source, typ, imdb, s, e string, onBatch func([]*Src)) {
	mf, err := fetchManifest(source)
	if err != nil {
		dbg("nuvio manifest: " + err.Error())
		return
	}
	pt := "movie"
	if typ == "series" {
		pt = "tv"
	}
	var scs []nuvioScraper
	for _, sc := range mf.Scrapers {
		if sc.Enabled != nil && !*sc.Enabled {
			continue
		}
		okType := false
		for _, t := range sc.SupportedTypes {
			if t == pt {
				okType = true
			}
		}
		if okType && !isBlocked(sc.ID, sc.Name) {
			scs = append(scs, sc)
		}
	}
	if len(scs) == 0 {
		return
	}
	tmdb, err := tmdbIDFor(typ, imdb)
	if err != nil {
		dbg("nuvio tmdb: " + err.Error())
		return
	}
	base := strings.TrimRight(regexp.MustCompile(`/manifest\.json.*$`).ReplaceAllString(source, ""), "/")
	sem := make(chan struct{}, 16)
	var wg sync.WaitGroup
	for _, sc := range scs {
		sc := sc
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			purl := base + "/" + strings.TrimPrefix(sc.Filename, "/")
			if err := loadProvider(purl); err != nil {
				dbg("provider " + sc.ID + ": " + err.Error())
				return
			}
			eng, _ := getEngine()
			out, err := eng.Run(purl, tmdb, pt, s, e, 12*time.Second)
			if err != nil {
				dbg("provider " + sc.ID + ": " + err.Error())
				return
			}
			var raws []map[string]any
			if json.Unmarshal([]byte(out), &raws) != nil {
				return
			}
			var list []*Src
			for _, rw := range raws {
				if asString(rw["url"]) == "" || isBlocked(asString(rw["name"]), asString(rw["provider"]), asString(rw["source"]), asString(rw["title"])) {
					continue
				}
				list = append(list, normalizeStream(rw, sc, firstNonEmpty(mf.Name, "Nuvio"), s, e))
			}
			if len(list) > 0 {
				onBatch(list)
			}
		}()
	}
	wg.Wait()
	debug.FreeOSMemory()
}

// resetEngine frees the JS interpreter (and all loaded provider scripts) once a search is finished.
func resetEngine() {
	engineOnce = sync.Once{}
	if engine != nil {
		engine.loop.Stop()
	}
	engine = nil
	nmu.Lock()
	provCache = map[string]bool{}
	nmu.Unlock()
	debug.FreeOSMemory()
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
			dbg(fmt.Sprintf("proxy 403 bytes=%d-%d", a, bb))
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
