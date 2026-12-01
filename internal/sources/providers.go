package sources

import (
	"errors"
	"fmt"
	"io"
	"movio/internal/catalog"
	"movio/internal/util"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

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

func fetchManifest(u string) (NuvioManifest, error) { return fetchManifestOpt(u, false) }

// fetchManifestOpt returns the repo manifest; force skips the in-memory copy and re-downloads it.
func fetchManifestOpt(u string, force bool) (NuvioManifest, error) {
	if err := safeURL(u); err != nil {
		return NuvioManifest{}, err
	}
	nmu.Lock()
	if c, ok := mfCache[u]; ok && !force && time.Since(c.t) < 30*time.Minute {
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

// RefreshManifests re-downloads every configured provider manifest in the background (they can change
// between releases) at start and then every 30 minutes, so searches never wait for the manifest.
func RefreshManifests() {
	go func() {
		time.Sleep(2 * time.Second) // let the first screen load first
		for {
			var wg sync.WaitGroup
			for _, ad := range catalog.DB.AddonList() {
				ad := ad
				wg.Add(1)
				go func() {
					defer wg.Done()
					if _, err := fetchManifestOpt(ad.URL, true); err != nil {
						util.Dbg("manifest refresh " + ad.Name + ": " + err.Error())
					} else {
						util.Dbg("manifest refreshed: " + ad.Name)
					}
				}()
			}
			wg.Wait()
			time.Sleep(30 * time.Minute)
		}
	}()
}
