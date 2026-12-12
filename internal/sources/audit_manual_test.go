package sources

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestAuditAllProviders is a manual harness (not part of the normal suite) that runs every provider from every
// configured Nuvio repository against real titles and writes a machine-readable report.
//
//	go test ./internal/sources/ -run TestAuditAllProviders -v -timeout 90m
//
// Set AUDIT_OUT to the report path (defaults to the OS temp dir).
func TestAuditAllProviders(t *testing.T) {
	if os.Getenv("AUDIT_ALL") == "" {
		t.Skip("set AUDIT_ALL=1 to run the provider audit")
	}
	repos := []string{
		"https://raw.githubusercontent.com/HasibulHasan098/Movio/refs/heads/main/manifest.json",
		"https://raw.githubusercontent.com/yoruix/nuvio-providers/refs/heads/main/manifest.json",
		"https://raw.githubusercontent.com/D3adlyRocket/All-in-One-Nuvio/refs/heads/main/manifest.json",
		"https://raw.githubusercontent.com/TheARCreactorGUY/Plugins/main/manifest.json",
		"https://raw.githubusercontent.com/michat88/nuvio-providers/refs/heads/main/manifest.json",
		"https://raw.githubusercontent.com/Abinanthankv/NuvioRepo/refs/heads/master/manifest.json",
		"https://raw.githubusercontent.com/KennethJYS/Nuvio-Providers-Latino/refs/heads/main/manifest.json",
		"https://raw.githubusercontent.com/saimuelbr/saimuel-nuvio-repo/refs/heads/main/manifest.json",
	}

	type job struct {
		repo, purl, id, name, typ string
		tmdb, season, episode     string
	}

	var jobs []job
	seen := map[string]bool{}
	for _, repo := range repos {
		mf, err := fetchManifestOpt(repo, true)
		if err != nil {
			t.Logf("manifest %s: %v", repo, err)
			continue
		}
		base := strings.TrimRight(strings.TrimSuffix(repo, "/manifest.json"), "/")
		for _, sc := range mf.Scrapers {
			if sc.Enabled != nil && !*sc.Enabled {
				continue
			}
			if sc.ID == "" || sc.Filename == "" || isBlocked(sc.ID, sc.Name) {
				continue
			}
			purl := providerURL(base, sc.Filename)
			label := providerLabel(sc.ID, strings.TrimSpace(firstNonEmpty(sc.Name, sc.ID)))
			hasMovie, hasTV := false, false
			for _, st := range sc.SupportedTypes {
				switch st {
				case "movie":
					hasMovie = true
				case "tv", "series", "anime":
					hasTV = true
				}
			}
			// Several repos carry the same provider under the same id and script name. Test each repo's own copy
			// once, but do not re-run an identical URL.
			if seen[purl] {
				continue
			}
			seen[purl] = true
			if hasTV {
				jobs = append(jobs, job{repo: repo, purl: purl, id: sc.ID, name: label, typ: "tv", tmdb: "1396", season: "1", episode: "1"})
			}
			if hasMovie {
				jobs = append(jobs, job{repo: repo, purl: purl, id: sc.ID, name: label, typ: "movie", tmdb: "27205"})
			}
		}
	}
	t.Logf("auditing %d provider runs", len(jobs))

	type result struct {
		Repo    string `json:"repo"`
		ID      string `json:"id"`
		Name    string `json:"name"`
		Type    string `json:"type"`
		URL     string `json:"url"`
		Status  string `json:"status"`
		Streams int    `json:"streams"`
		MS      int64  `json:"ms"`
		Error   string `json:"error,omitempty"`
		First   string `json:"first,omitempty"`
	}
	results := make([]result, len(jobs))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i := range jobs {
		i := i
		j := jobs[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			r := result{Repo: repoName(j.repo), ID: j.id, Name: j.name, Type: j.typ, URL: j.purl}
			t0 := time.Now()
			if err := loadProvider(j.purl); err != nil {
				r.Status = "load-error"
				r.Error = err.Error()
				r.MS = time.Since(t0).Milliseconds()
				results[i] = r
				return
			}
			eng, err := getEngine()
			if err != nil {
				r.Status = "engine-error"
				r.Error = err.Error()
				results[i] = r
				return
			}
			out, err := eng.Run(j.purl, j.tmdb, j.typ, j.season, j.episode, 15*time.Second)
			r.MS = time.Since(t0).Milliseconds()
			if err != nil {
				r.Status = "error"
				r.Error = strings.TrimSpace(err.Error())
				if len(r.Error) > 220 {
					r.Error = r.Error[:220]
				}
				results[i] = r
				return
			}
			var raws []map[string]any
			if err := json.Unmarshal([]byte(out), &raws); err != nil {
				r.Status = "bad-json"
				r.Error = err.Error()
				results[i] = r
				return
			}
			r.Streams = len(raws)
			for _, rw := range raws {
				if u := asString(rw["url"]); u != "" && !isAdStream(u) {
					r.First = hostOf(u)
					break
				}
			}
			if r.Streams > 0 {
				r.Status = "ok"
			} else {
				r.Status = "empty"
			}
			results[i] = r
		}()
	}
	wg.Wait()

	sum := map[string]int{}
	for _, r := range results {
		sum[r.Status]++
	}
	t.Logf("status counts: %+v", sum)

	sort.Slice(results, func(i, j int) bool {
		if results[i].Status != results[j].Status {
			return results[i].Status < results[j].Status
		}
		return results[i].ID < results[j].ID
	})
	outPath := os.Getenv("AUDIT_OUT")
	if outPath == "" {
		outPath = filepath.Join(os.TempDir(), "movio_provider_audit.json")
	}
	b, _ := json.MarshalIndent(results, "", "  ")
	_ = os.WriteFile(outPath, b, 0o644)
	t.Logf("report written to %s", outPath)

	// A compact table for the console.
	for _, r := range results {
		if r.Status != "ok" {
			t.Logf("%-9s %-24s %-7s %5dms %s", r.Status, r.ID, r.Type, r.MS, r.Error)
		}
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func repoName(repo string) string {
	s := strings.TrimPrefix(repo, "https://raw.githubusercontent.com/")
	if i := strings.Index(s, "/refs/heads/"); i >= 0 {
		s = s[:i]
	}
	if i := strings.Index(s, "/main/"); i >= 0 {
		s = s[:i]
	}
	return s
}

func hostOf(raw string) string {
	u := raw
	if i := strings.Index(u, "://"); i >= 0 {
		u = u[i+3:]
	}
	if i := strings.IndexAny(u, "/?#"); i >= 0 {
		u = u[:i]
	}
	return fmt.Sprintf("%s", u)
}
