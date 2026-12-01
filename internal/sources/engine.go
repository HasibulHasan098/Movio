package sources

import (
	"crypto/tls"
	"encoding/base64"
	"errors"
	"github.com/dop251/goja"
	"github.com/dop251/goja_nodejs/buffer"
	"github.com/dop251/goja_nodejs/eventloop"
	"github.com/dop251/goja_nodejs/require"
	urlmod "github.com/dop251/goja_nodejs/url"
	"io"
	"movio/assets"
	"movio/internal/util"
	"net/http"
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
	util.NetAcquire()
	defer util.NetRelease()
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
