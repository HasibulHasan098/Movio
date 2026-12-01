package sources

import (
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/dop251/goja"
	"github.com/dop251/goja_nodejs/buffer"
	"github.com/dop251/goja_nodejs/eventloop"
	"github.com/dop251/goja_nodejs/require"
	urlmod "github.com/dop251/goja_nodejs/url"
	"io"
	"movio/assets"
	"movio/internal/catalog"
	"movio/internal/proxy"
	"movio/internal/util"
	"net/http"
	"net/url"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

var shimsJS = assets.ShimsJS

var preludeJS = assets.PreludeJS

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
	req.Header.Set("User-Agent", util.UserAgent)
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

type nuvioScraper struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Filename       string   `json:"filename"`
	Enabled        *bool    `json:"enabled"`
	SupportedTypes []string `json:"supportedTypes"`
}

type NuvioManifest struct {
	Name     string         `json:"name"`
	Scrapers []nuvioScraper `json:"scrapers"`
}

var (
	nmu     sync.Mutex
	mfCache = map[string]struct {
		t time.Time
		m NuvioManifest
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

func fetchManifest(u string) (NuvioManifest, error) {
	if err := safeURL(u); err != nil {
		return NuvioManifest{}, err
	}
	nmu.Lock()
	if c, ok := mfCache[u]; ok && time.Since(c.t) < 5*time.Minute {
		nmu.Unlock()
		return c.m, nil
	}
	nmu.Unlock()
	var m NuvioManifest
	if err := catalog.GetJSON(u, &m, 0); err != nil {
		return m, err
	}
	if len(m.Scrapers) == 0 {
		return m, errors.New("Not a Nuvio provider manifest")
	}
	nmu.Lock()
	mfCache[u] = struct {
		t time.Time
		m NuvioManifest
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
	headers := proxy.SafeHeaders(hdr)
	hash := asString(firstAny(raw["infoHash"], raw["hash"]))
	x := &Src{Name: util.FirstNonEmpty(asString(firstAny(raw["name"], raw["provider"])), util.FirstNonEmpty(sc.Name, sc.ID)), Source: util.FirstNonEmpty(sc.Name, sc.ID), Repo: repo, Key: rawURL, Headers: headers}
	title := asString(firstAny(raw["title"], raw["name"]))
	var detail []string
	for _, k := range []string{"title", "quality", "size"} {
		if v := asString(raw[k]); v != "" {
			detail = append(detail, v)
		}
	}
	x.Title = strings.Join(detail, " • ")
	if x.Title == "" {
		x.Title = util.FirstNonEmpty(sc.Name, sc.ID) + " stream"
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
		x.URL = proxy.StoreProxy(rawURL, headers)
	}
	resText := asString(raw["title"]) + " " + asString(raw["quality"]) + " " + asString(raw["resolution"])
	x.Quality = util.FirstNonEmpty(asString(firstAny(raw["resolutionLabel"], raw["resolution"], raw["quality"])), func() string {
		if m := resRe.FindStringSubmatch(resText); m != nil {
			return strings.ToUpper(m[1])
		}
		return ""
	}())
	if n, ok := asNum(firstAny(raw["seeders"], raw["seeds"])); ok {
		x.Seeders = int(n)
	}
	typ := strings.ToLower(asString(firstAny(raw["type"], raw["format"])))
	x.Hls = proxy.M3uURLRe.MatchString(rawURL) || strings.Contains(typ, "hls") || strings.Contains(typ, "mpegurl")
	if subs, ok := raw["subtitles"].([]any); ok {
		for _, sv := range subs {
			if sm, ok := sv.(map[string]any); ok && asString(sm["url"]) != "" {
				lang := util.FirstNonEmpty(asString(firstAny(sm["language"], sm["lang"], sm["name"])), "Unknown")
				x.Subs = append(x.Subs, SubTrack{URL: proxy.StoreProxy(asString(sm["url"]), proxy.SafeHeaders(hdr)), Lang: lang})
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
	if err := catalog.GetJSON(fmt.Sprintf("%s/meta/%s/%s.json", catalog.Cine, typ, url.PathEscape(imdb)), &r, 30*time.Minute); err != nil {
		return "", err
	}
	id := util.FirstNonEmpty(r.Meta.MovieDB.String(), r.Meta.TMDB.String())
	if id == "" || id == "0" {
		return "", errors.New("No TMDB ID for this title")
	}
	return id, nil
}

// ScrapeNuvio runs every enabled provider of one repo and emits each provider's streams as it finishes.
func ScrapeNuvio(source, typ, imdb, s, e string, onBatch func([]*Src)) {
	mf, err := fetchManifest(source)
	if err != nil {
		util.Dbg("nuvio manifest: " + err.Error())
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
		util.Dbg("nuvio tmdb: " + err.Error())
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
				util.Dbg("provider " + sc.ID + ": " + err.Error())
				return
			}
			eng, _ := getEngine()
			out, err := eng.Run(purl, tmdb, pt, s, e, 12*time.Second)
			if err != nil {
				util.Dbg("provider " + sc.ID + ": " + err.Error())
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
				list = append(list, normalizeStream(rw, sc, util.FirstNonEmpty(mf.Name, "Nuvio"), s, e))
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
func ResetEngine() {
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
