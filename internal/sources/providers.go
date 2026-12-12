package sources

import (
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"movio/internal/catalog"
	"movio/internal/util"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Only the old ad-serving provider (aoneroom.com /other/) is blocked.
// Real MovieBox providers from community repos (cloud-mb.xyz backend) are allowed.
var blockedProviders = []string{"aoneroom"}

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

// scriptCache keeps provider scripts on disk, so a search does not have to download dozens of files first
// (that is what made providers time out when many started at once).
var scriptSem = make(chan struct{}, 16)

func scriptPath(u string) string {
	h := sha1.Sum([]byte(u))
	dir := filepath.Join(util.DataDir(), "providers")
	os.MkdirAll(dir, 0o755)
	return filepath.Join(dir, hex.EncodeToString(h[:8])+".js")
}

// fetchScript returns the provider script: from disk when fresh, else downloaded (with one retry),
// and the stale copy when the network fails.
func fetchScript(u string, maxAge time.Duration) (string, error) {
	path := scriptPath(u)
	fi, statErr := os.Stat(path)
	if statErr == nil && time.Since(fi.ModTime()) < maxAge {
		if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
			return string(b), nil
		}
	}
	var lastErr error
	for try := 0; try < 2; try++ {
		scriptSem <- struct{}{}
		c := *scrapeClient
		c.Timeout = 20 * time.Second
		r, err := c.Get(u)
		var b []byte
		if err == nil {
			if r.StatusCode == 200 {
				b, _ = io.ReadAll(io.LimitReader(r.Body, 8<<20))
			} else {
				err = fmt.Errorf("Provider HTTP %d", r.StatusCode)
			}
			r.Body.Close()
		}
		<-scriptSem
		if err == nil && len(b) > 0 {
			os.WriteFile(path, b, 0o644)
			return string(b), nil
		}
		lastErr = err
		time.Sleep(400 * time.Millisecond)
	}
	if b, err := os.ReadFile(path); err == nil && len(b) > 0 { // offline or slow: an older copy still works
		return string(b), nil
	}
	return "", lastErr
}

// providerURL resolves a manifest entry's filename against its repo. An absolute URL is used as-is, so a manifest
// can point at a script hosted elsewhere instead of always being joined onto the repo base.
func providerURL(base, filename string) string {
	f := strings.TrimSpace(filename)
	if strings.HasPrefix(f, "https://") || strings.HasPrefix(f, "http://") {
		return f
	}
	return base + "/" + strings.TrimPrefix(f, "/")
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
	code, err := fetchScript(u, 12*time.Hour)
	if err != nil {
		return err
	}
	eng, err := getEngine()
	if err != nil {
		return err
	}
	if err := eng.Load(u, patchProvider(code)); err != nil {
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
				if ad.Off {
					continue
				}
				wg.Add(1)
				go func() {
					defer wg.Done()
					mf, err := fetchManifestOpt(ad.URL, true)
					if err != nil {
						util.Dbg("manifest refresh " + ad.Name + ": " + err.Error())
						return
					}
					util.Dbg("manifest refreshed: " + ad.Name)
					base := strings.TrimRight(regexp.MustCompile(`/manifest\.json.*$`).ReplaceAllString(ad.URL, ""), "/")
					time.Sleep(8 * time.Second)
					for _, sc := range mf.Scrapers { // fetch the provider scripts ahead of time, one at a time
						if sc.Enabled != nil && !*sc.Enabled || isBlocked(sc.ID, sc.Name) {
							continue
						}
						fetchScript(providerURL(base, sc.Filename), 12*time.Hour)
					}
				}()
			}
			wg.Wait()
			time.Sleep(30 * time.Minute)
		}
	}()
}

// ProviderInfo is one provider of a plugin, for the Settings Sources page.
type ProviderInfo struct {
	ID   string
	Name string
}

// ProvidersForRepo lists the enabled providers of one plugin manifest (in manifest order), so Settings can show
// what a plugin contains and switch each provider on or off.
func ProvidersForRepo(u string) []ProviderInfo {
	mf, err := fetchManifest(u)
	if err != nil {
		util.Dbg("providers for repo " + u + ": " + err.Error())
		return nil
	}
	out := make([]ProviderInfo, 0, len(mf.Scrapers))
	for _, sc := range mf.Scrapers {
		if sc.Enabled != nil && !*sc.Enabled {
			continue
		}
		if isBlocked(sc.ID, sc.Name) {
			continue
		}
		out = append(out, ProviderInfo{ID: strings.ToLower(sc.ID), Name: providerLabel(sc.ID, strings.TrimSpace(util.FirstNonEmpty(sc.Name, sc.ID)))})
	}
	return out
}

// KnownProviders returns a map of provider id -> display name for every provider
// that has been loaded into the manifest cache. Used by the Settings provider-manage page.
func KnownProviders() map[string]string {
	nmu.Lock()
	defer nmu.Unlock()
	out := map[string]string{}
	for _, c := range mfCache {
		for _, sc := range c.m.Scrapers {
			if sc.ID == "" {
				continue
			}
			id := strings.ToLower(sc.ID)
			if _, exists := out[id]; !exists {
				out[id] = providerLabel(sc.ID, strings.TrimSpace(util.FirstNonEmpty(sc.Name, sc.ID)))
			}
		}
	}
	return out
}

// BuiltinRank returns the built-in priority rank for a provider id (lower = higher priority).
// Used to sort providers that have no custom order set by the user.
func BuiltinRank(id string) int {
	return scraperPriority(id)
}
