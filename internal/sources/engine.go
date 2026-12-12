package sources

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"fmt"
	"github.com/dop251/goja"
	"github.com/dop251/goja_nodejs/buffer"
	"github.com/dop251/goja_nodejs/eventloop"
	"github.com/dop251/goja_nodejs/require"
	urlmod "github.com/dop251/goja_nodejs/url"
	"io"
	"movio/assets"
	"movio/internal/util"
	"net/http"
	"net/url"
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
	engineAt   time.Time // when the warm engine was built (see ResetEngine)
)

func getEngine() (*Engine, error) {
	engineOnce.Do(func() {
		engine, engineErr = newEngine()
		engineAt = time.Now()
	})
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
		var sp, pp *goja.Program
		if sp, pp, err = shimPrograms(); err == nil {
			if _, err = vm.RunProgram(sp); err == nil {
				_, err = vm.RunProgram(pp)
			}
		}
		ready <- err
	})
	return e, <-ready
}

var scrapeClient = &http.Client{Transport: &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	DialContext:           util.DialContext,
	// No ForceAttemptHTTP2: several provider CDNs (vidly.pro, promox.vidnest.fun, api.videasy.net) stall on h2
	// with "timeout awaiting response headers" while HTTP/1.1 answers fine, which emptied Bingr and FMovies.
	TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
	ResponseHeaderTimeout: 20 * time.Second,
	MaxIdleConnsPerHost:   16,
	IdleConnTimeout:       60 * time.Second,
}}

// Vidbolt's embed API (used by Bingr and 7Movies) now sits behind a Cloudflare rule that rejects requests without
// browser fetch metadata: without Origin + Sec-Fetch-* it answers 403 and those providers came back empty. Add what
// the site's own player sends. The phone does the same in JsEngine.doFetch.
func addFetchMetadata(req *http.Request) {
	switch strings.ToLower(req.URL.Hostname()) {
	case "vidbolt.xyz", "vidbolt.pro":
		if req.Header.Get("Origin") == "" {
			req.Header.Set("Origin", "https://"+req.URL.Host)
		}
		if req.Header.Get("Sec-Fetch-Dest") == "" {
			req.Header.Set("Sec-Fetch-Dest", "empty")
		}
		if req.Header.Get("Sec-Fetch-Mode") == "" {
			req.Header.Set("Sec-Fetch-Mode", "cors")
		}
		if req.Header.Get("Sec-Fetch-Site") == "" {
			req.Header.Set("Sec-Fetch-Site", "same-origin")
		}
	}
}

func jsFetchNet(u, method string, hdrs map[string]interface{}, body, redirect string) (map[string]interface{}, error) {	var rd io.Reader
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
			// Never forward the provider's own Accept-Encoding. Many scripts ask for "gzip, deflate, br, zstd";
			// Go then cannot decode the answer (it only auto-decompresses when it chose gzip itself) and the
			// provider parses raw compressed bytes as JSON — the reason Vidnest and others returned nothing.
			if strings.EqualFold(k, "Accept-Encoding") {
				continue
			}
			req.Header.Set(k, s)
		}
	}
	addFetchMetadata(req)
	c := *scrapeClient
	c.Timeout = 25 * time.Second
	if redirect == "manual" || redirect == "error" {
		c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	}
	t0 := time.Now()
	resp, err := c.Do(req)
	if err != nil {
		util.Dbg(fmt.Sprintf("fetch failed after %.1fs: %s %.110s: %v", time.Since(t0).Seconds(), method, u, err))
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil && len(b) == 0 {
		return nil, err
	}
	// Belt and braces: a server or proxy can still answer in gzip/deflate even when we did not ask for it.
	if !resp.Uncompressed {
		b = decodeBody(b, resp.Header.Get("Content-Encoding"))
	}
	if d := time.Since(t0); d > 6*time.Second {
		util.Dbg(fmt.Sprintf("slow fetch %.1fs: %s %.110s -> %d", d.Seconds(), method, u, resp.StatusCode))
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

// decodeBody un-compresses a gzip/deflate answer when the transport did not do it for us.
func decodeBody(b []byte, encoding string) []byte {
	if len(b) < 2 {
		return b
	}
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "gzip", "x-gzip":
		if b[0] != 0x1f || b[1] != 0x8b {
			return b
		}
		if r, err := gzip.NewReader(bytes.NewReader(b)); err == nil {
			if out, err := io.ReadAll(io.LimitReader(r, 8<<20)); err == nil {
				r.Close()
				return out
			}
			r.Close()
		}
	case "deflate":
		for _, mk := range []func(io.Reader) (io.ReadCloser, error){
			func(r io.Reader) (io.ReadCloser, error) { return zlib.NewReader(r) },
			func(r io.Reader) (io.ReadCloser, error) { return gzip.NewReader(r) },
			func(r io.Reader) (io.ReadCloser, error) {
				if len(b) < 2 || b[0] != 0x78 {
					return nil, errors.New("not zlib")
				}
				return zlib.NewReader(r)
			},
		} {
			if r, err := mk(bytes.NewReader(b)); err == nil {
				if out, err := io.ReadAll(io.LimitReader(r, 8<<20)); err == nil {
					r.Close()
					return out
				}
				r.Close()
			}
		}
	}
	return b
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

// Dozens of providers ask the same metadata services (TMDB and friends) for the same title at the same moment.
// Those identical GET requests are sent once and the answer is shared for a few minutes.
var (
	sharedMu     sync.Mutex
	sharedCache  = map[string]sharedEntry{}
	sharedFlight = map[string]chan struct{}{}
	sharedHosts  = []string{"api.themoviedb.org", "v3-cinemeta.strem.io", "api.jikan.moe", "kitsu.io", "api.tvmaze.com", "api.ani.zip", "anime-skip.com"}
)

type sharedEntry struct {
	res map[string]interface{}
	exp time.Time
}

func shareable(u, method string, hdrs map[string]interface{}) bool {
	if !strings.EqualFold(method, "GET") {
		return false
	}
	pu, err := url.Parse(u)
	if err != nil {
		return false
	}
	ok := false
	for _, h := range sharedHosts {
		if strings.EqualFold(pu.Hostname(), h) {
			ok = true
		}
	}
	if !ok {
		return false
	}
	for k := range hdrs {
		if lk := strings.ToLower(k); lk == "cookie" || lk == "authorization" {
			return false
		}
	}
	return true
}

func copyRes(m map[string]interface{}) map[string]interface{} {
	o := make(map[string]interface{}, len(m))
	for k, v := range m {
		o[k] = v
	}
	return o
}

func jsFetch(u, method string, hdrs map[string]interface{}, body, redirect string) (map[string]interface{}, error) {
	if !shareable(u, method, hdrs) {
		return jsFetchNet(u, method, hdrs, body, redirect)
	}
	for {
		sharedMu.Lock()
		if e, ok := sharedCache[u]; ok && time.Now().Before(e.exp) {
			sharedMu.Unlock()
			return copyRes(e.res), nil
		}
		if ch, busy := sharedFlight[u]; busy { // the same request is already on its way
			sharedMu.Unlock()
			<-ch
			continue
		}
		ch := make(chan struct{})
		sharedFlight[u] = ch
		sharedMu.Unlock()
		res, err := jsFetchNet(u, method, hdrs, body, redirect)
		sharedMu.Lock()
		delete(sharedFlight, u)
		if err == nil {
			if st, _ := res["status"].(int); st == 200 {
				if len(sharedCache) > 300 {
					sharedCache = map[string]sharedEntry{}
				}
				sharedCache[u] = sharedEntry{res: res, exp: time.Now().Add(5 * time.Minute)}
			}
		}
		sharedMu.Unlock()
		close(ch)
		return res, err
	}
}

// The helper bundle (cheerio, crypto-js, polyfills) is parsed once; every new engine just runs the compiled program.
var (
	progOnce          sync.Once
	shimProg, preProg *goja.Program
	progErr           error
)

func shimPrograms() (*goja.Program, *goja.Program, error) {
	progOnce.Do(func() {
		if shimProg, progErr = goja.Compile("shims.js", shimsJS, false); progErr != nil {
			return
		}
		preProg, progErr = goja.Compile("prelude.js", preludeJS, false)
	})
	return shimProg, preProg, progErr
}
