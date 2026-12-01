package util

// DNS over HTTPS. Many sources sit behind hosts that some internet providers block or poison at the DNS
// level, which shows up as "timed out" or "no such host". Names are resolved by asking Cloudflare and Google
// over HTTPS at the same time (first answer wins), cached for a while, and only fall back to the system
// resolver when neither answers.

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type dohEntry struct {
	ips []string
	exp time.Time
}

var (
	dohMu     sync.Mutex
	dohCache  = map[string]dohEntry{}
	dohFlight = map[string]chan struct{}{}
	dohClient = &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     5 * time.Minute,
		TLSHandshakeTimeout: 3 * time.Second,
	}}
	dohEndpoints = []struct{ url, accept string }{
		{"https://1.1.1.1/dns-query?name=%s&type=A", "application/dns-json"},
		{"https://8.8.8.8/resolve?name=%s&type=A", "application/json"},
		{"https://1.0.0.1/dns-query?name=%s&type=A", "application/dns-json"},
	}
)

func dohQuery(ctx context.Context, urlFmt, accept, host string) []string {
	req, err := http.NewRequestWithContext(ctx, "GET", strings.Replace(urlFmt, "%s", host, 1), nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Accept", accept)
	resp, err := dohClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var r struct {
		Status int `json:"Status"`
		Answer []struct {
			Type int    `json:"type"`
			Data string `json:"data"`
		} `json:"Answer"`
	}
	if json.Unmarshal(b, &r) != nil || r.Status != 0 {
		return nil
	}
	var ips []string
	for _, a := range r.Answer {
		if a.Type == 1 && net.ParseIP(a.Data) != nil {
			ips = append(ips, a.Data)
		}
	}
	return ips
}

// raceDoH asks every endpoint at once and returns the first non-empty answer.
func raceDoH(host string) []string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out := make(chan []string, len(dohEndpoints))
	for _, e := range dohEndpoints {
		e := e
		go func() { out <- dohQuery(ctx, e.url, e.accept, host) }()
	}
	for range dohEndpoints {
		if ips := <-out; len(ips) > 0 {
			return ips
		}
	}
	return nil
}

// LookupHost resolves a name: cache, then DoH (one lookup shared by everyone asking at the same time), then the system resolver.
func LookupHost(ctx context.Context, host string) ([]string, error) {
	dohMu.Lock()
	if e, ok := dohCache[host]; ok && time.Now().Before(e.exp) {
		dohMu.Unlock()
		return e.ips, nil
	}
	if ch, ok := dohFlight[host]; ok { // someone is already resolving this name
		dohMu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		dohMu.Lock()
		e, ok := dohCache[host]
		dohMu.Unlock()
		if ok && len(e.ips) > 0 {
			return e.ips, nil
		}
		return net.DefaultResolver.LookupHost(ctx, host)
	}
	ch := make(chan struct{})
	dohFlight[host] = ch
	dohMu.Unlock()

	ips := raceDoH(host)
	if len(ips) > 0 {
		dohMu.Lock()
		dohCache[host] = dohEntry{ips: ips, exp: time.Now().Add(15 * time.Minute)}
		dohMu.Unlock()
	}
	dohMu.Lock()
	delete(dohFlight, host)
	dohMu.Unlock()
	close(ch)
	if len(ips) > 0 {
		return ips, nil
	}
	return net.DefaultResolver.LookupHost(ctx, host) // neither answered: use the system's DNS
}

var dialer = &net.Dialer{Timeout: 7 * time.Second, KeepAlive: 30 * time.Second}

// DialContext is a drop-in for http.Transport.DialContext that resolves names with DoH.
func DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || net.ParseIP(host) != nil || host == "localhost" || host == "" {
		return dialer.DialContext(ctx, network, addr)
	}
	ips, err := LookupHost(ctx, host)
	if err != nil || len(ips) == 0 {
		return dialer.DialContext(ctx, network, addr)
	}
	if len(ips) > 4 {
		ips = ips[:4]
	}
	// try the addresses nearly in parallel (each one starts 250 ms after the previous), first connection wins
	type res struct {
		c   net.Conn
		err error
	}
	ctx2, cancel := context.WithCancel(ctx)
	defer cancel()
	ch := make(chan res, len(ips))
	for i, ip := range ips {
		i, ip := i, ip
		go func() {
			if i > 0 {
				select {
				case <-time.After(time.Duration(i) * 250 * time.Millisecond):
				case <-ctx2.Done():
					ch <- res{err: ctx2.Err()}
					return
				}
			}
			c, err := dialer.DialContext(ctx2, network, net.JoinHostPort(ip, port))
			ch <- res{c, err}
		}()
	}
	var lastErr error
	for got := 1; got <= len(ips); got++ {
		r := <-ch
		if r.err == nil {
			cancel()
			left := len(ips) - got
			go func() { // close the losers
				for k := 0; k < left; k++ {
					if x := <-ch; x.c != nil {
						x.c.Close()
					}
				}
			}()
			return r.c, nil
		}
		lastErr = r.err
	}
	return nil, lastErr
}

// Prefetch resolves hosts in the background so the first request to them does not wait for DNS.
func Prefetch(hosts ...string) {
	for _, h := range hosts {
		h := h
		go LookupHost(context.Background(), h)
	}
}
