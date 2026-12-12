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

var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

func isBlocked(vals ...string) bool {
	for _, v := range vals {
		s := strings.ToLower(nonAlnum.ReplaceAllString(v, ""))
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

// RefreshManifests downloads every enabled provider manifest and every provider script at start (and again every
// 30 minutes), then parses them into the JS engine. This warm-up is what makes the first Play fast: the search finds
// the lists, the scripts and the patched provider code already ready instead of downloading and parsing them.
func RefreshManifests() {
	go func() {
		time.Sleep(300 * time.Millisecond) // let the first screen draw
		for {
			var repos []catalog.Addon
			for _, ad := range catalog.DB.AddonList() {
				if ad.Off || ad.Kind != "nuvio" {
					continue
				}
				repos = append(repos, ad)
			}
			var mu sync.Mutex
			var scripts []string
			var wg sync.WaitGroup
			for _, r := range repos {
				r := r
				wg.Add(1)
				go func() {
					defer wg.Done()
					mf, err := fetchManifestOpt(r.URL, true)
					if err != nil {
						util.Dbg("manifest refresh " + r.Name + ": " + err.Error())
						return
					}
					util.Dbg("manifest refreshed: " + r.Name)
					base := strings.TrimRight(mfPathRe.ReplaceAllString(r.URL, ""), "/")
					var mine []string
					for _, sc := range mf.Scrapers {
						if sc.Enabled != nil && !*sc.Enabled || isBlocked(sc.ID, sc.Name) {
							continue
						}
						mine = append(mine, providerURL(base, sc.Filename))
					}
					mu.Lock()
					scripts = append(scripts, mine...)
					mu.Unlock()
				}()
			}
			wg.Wait()
			// Download them together (the disk copy from the last run is used when it is fresh), then load each
			// script into the engine now, so pressing Play does not wait for any of this.
			for _, u := range scripts {
				u := u
				wg.Add(1)
				go func() { defer wg.Done(); fetchScript(u, 12*time.Hour) }()
			}
			wg.Wait()
			for _, u := range scripts {
				if err := loadProvider(u); err != nil {
					util.Dbg("provider warm-up " + u + ": " + err.Error())
				}
			}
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

// LoadAllProviders downloads every plugin manifest (switched on or off) once, so the Priority list can show every
// provider the person knows about even before the first search. A manifest already in the cache is not fetched again.
func LoadAllProviders() {
	var wg sync.WaitGroup
	for _, ad := range catalog.DB.AddonList() {
		ad := ad
		if ad.Kind != "nuvio" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := fetchManifest(ad.URL); err != nil {
				util.Dbg("providers for " + ad.Name + ": " + err.Error())
			}
		}()
	}
	wg.Wait()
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
