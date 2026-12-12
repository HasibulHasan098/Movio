package sources

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestLocalScript runs a provider script from disk (before it is pushed) against a TV episode and a movie.
//
//	DIAG_SCRIPT=../../../GOAT_SOURCE/vidbolt.js go test ./internal/sources/ -run TestLocalScript -v
func TestLocalScript(t *testing.T) {
	path := os.Getenv("DIAG_SCRIPT")
	if path == "" {
		t.Skip("set DIAG_SCRIPT to a provider .js path")
	}
	code, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	eng, err := getEngine()
	if err != nil {
		t.Fatal(err)
	}
	key := "local://" + filepath.Base(path)
	if err := eng.Load(key, patchProvider(string(code))); err != nil {
		t.Fatalf("load: %v", err)
	}
	capture := `globalThis.__provLogs=[];
globalThis.console={log:function(){globalThis.__provLogs.push('log '+Array.from(arguments).join(' '))},info:function(){globalThis.__provLogs.push('info '+Array.from(arguments).join(' '))},debug:function(){},warn:function(){globalThis.__provLogs.push('warn '+Array.from(arguments).join(' '))},error:function(){globalThis.__provLogs.push('ERR '+Array.from(arguments).join(' '))}};
if(!globalThis.__origFetch){globalThis.__origFetch=globalThis.fetch;globalThis.fetch=function(){var u=arguments[0]&&(arguments[0].url||arguments[0])||'';return globalThis.__origFetch.apply(this,arguments).then(function(r){globalThis.__provLogs.push('HTTP '+(r&&r.status)+' '+String(u).slice(0,180));return r})}}
module.exports={};`
	_ = eng.Load("local://capture", capture)
	readLogs := `module.exports.getStreams=function(){return (globalThis.__provLogs||[]).slice(-60)};`
	_ = eng.Load("local://readlogs", readLogs)
	for _, tt := range []struct {
		typ, tmdb, s, e string
	}{{"tv", "1396", "1", "1"}, {"movie", "27205", "", ""}} {
		t0 := time.Now()
		out, err := eng.Run(key, tt.tmdb, tt.typ, tt.s, tt.e, 25*time.Second)
		ms := time.Since(t0).Milliseconds()
		if err != nil {
			t.Logf("== %s %s ERROR %dms: %v", filepath.Base(path), tt.typ, ms, err)
			continue
		}
		var raws []map[string]any
		_ = json.Unmarshal([]byte(out), &raws)
		first := ""
		if len(raws) > 0 {
			first = asString(raws[0]["url"])
		}
		t.Logf("== %s %s %d streams %dms %s", filepath.Base(path), tt.typ, len(raws), ms, first)
		for i := 0; i < len(raws) && i < 4; i++ {
			t.Logf("   name[%d]=%q", i, asString(raws[i]["name"]))
		}
		if logs, _ := eng.Run("local://readlogs", "", "tv", "", "", 3*time.Second); logs != "" && logs != "[]" {
			t.Logf("   console: %s", logs)
		}
	}
}

// TestManifestProviders runs every enabled scraper in a manifest by its exact filename URL, so a pass means that
// specific hosted script works (not merely some other repo's copy of the same provider id).
//
//	DIAG_MANIFEST=../../manifest.json go test ./internal/sources/ -run TestManifestProviders -v
//
// DIAG_LOCAL_ROOT=<repo root> serves scripts that live in this repository from disk, so a new provider can be verified
// before it is pushed (its manifest entry still names the raw GitHub URL).
func TestManifestProviders(t *testing.T) {
	path := os.Getenv("DIAG_MANIFEST")
	if path == "" {
		t.Skip("set DIAG_MANIFEST to a manifest.json path")
	}
	const movioRaw = "https://raw.githubusercontent.com/HasibulHasan098/Movio/refs/heads/main/"
	root := os.Getenv("DIAG_LOCAL_ROOT")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var mf NuvioManifest
	if err := json.Unmarshal(raw, &mf); err != nil {
		t.Fatal(err)
	}
	all := os.Getenv("DIAG_MANIFEST_ALL") != ""
	for _, sc := range mf.Scrapers {
		if !all && sc.Enabled != nil && !*sc.Enabled {
			continue
		}
		id := sc.ID
		filename := sc.Filename
		if !strings.HasPrefix(filename, "http://") && !strings.HasPrefix(filename, "https://") {
			// The manifest is ours: a repo-relative filename resolves against the raw GitHub root.
			filename = movioRaw + strings.TrimPrefix(filename, "/")
		}
		if root != "" {
			if rel, ok := strings.CutPrefix(filename, movioRaw); ok {
				if code, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
					key := "local://" + id + ".js"
					eng, _ := getEngine()
					if err := eng.Load(key, patchProvider(string(code))); err != nil {
						t.Fatalf("%s local load: %v", id, err)
					}
					filename = key
				}
			}
		}
		for _, tt := range []struct {
			typ, tmdb, s, e string
		}{{"tv", "1396", "1", "1"}, {"movie", "27205", "", ""}} {
			t0 := time.Now()
			if !strings.HasPrefix(filename, "local://") {
				if err := loadProvider(filename); err != nil {
					t.Logf("== %s %s LOAD ERROR %.0fms: %v", id, tt.typ, float64(time.Since(t0).Milliseconds()), err)
					continue
				}
			}
			out, err := getEngineRun(filename, tt.tmdb, tt.typ, tt.s, tt.e)
			ms := time.Since(t0).Milliseconds()
			if err != nil {
				t.Logf("== %s %s ERROR %dms: %v", id, tt.typ, ms, err)
				continue
			}
			var raws []map[string]any
			_ = json.Unmarshal([]byte(out), &raws)
			first := ""
			if len(raws) > 0 {
				first = asString(raws[0]["url"])
			}
			t.Logf("== %s %s %d streams %dms %s", id, tt.typ, len(raws), ms, first)
		}
	}
}

func getEngineRun(u, tmdb, typ, s, e string) (string, error) {
	eng, err := getEngine()
	if err != nil {
		return "", err
	}
	return eng.Run(u, tmdb, typ, s, e, 25*time.Second)
}

// TestDiagProviders runs selected providers one at a time so the MOVIO_LOG fetch trace can be attributed to them.
//
//	DIAG_IDS=videasy,vidlink,vidrock MOVIO_LOG=/tmp/diag.log go test ./internal/sources/ -run TestDiagProviders -v
func TestDiagProviders(t *testing.T) {
	idsEnv := os.Getenv("DIAG_IDS")
	if idsEnv == "" {
		t.Skip("set DIAG_IDS to run provider diagnostics")
	}
	t.Logf("MOVIO_LOG=%q", os.Getenv("MOVIO_LOG"))
	want := map[string]bool{}
	for _, id := range strings.Split(idsEnv, ",") {
		want[strings.ToLower(strings.TrimSpace(id))] = true
	}
	repos := []string{
		"https://raw.githubusercontent.com/TheARCreactorGUY/Plugins/main/manifest.json",
		"https://raw.githubusercontent.com/yoruix/nuvio-providers/refs/heads/main/manifest.json",
		"https://raw.githubusercontent.com/D3adlyRocket/All-in-One-Nuvio/refs/heads/main/manifest.json",
		"https://raw.githubusercontent.com/michat88/nuvio-providers/refs/heads/main/manifest.json",
		"https://raw.githubusercontent.com/Abinanthankv/NuvioRepo/refs/heads/master/manifest.json",
		"https://raw.githubusercontent.com/KennethJYS/Nuvio-Providers-Latino/refs/heads/main/manifest.json",
		"https://raw.githubusercontent.com/saimuelbr/saimuel-nuvio-repo/refs/heads/main/manifest.json",
		"https://raw.githubusercontent.com/HasibulHasan098/Movio/refs/heads/main/manifest.json",
	}
	done := map[string]bool{}
	seq := 0
	repoFilter := strings.ToLower(os.Getenv("DIAG_REPO"))
	for _, repo := range repos {
		if repoFilter != "" && !strings.Contains(strings.ToLower(repo), repoFilter) {
			continue
		}
		mf, err := fetchManifestOpt(repo, true)
		if err != nil {
			t.Logf("manifest %s: %v", repo, err)
			continue
		}
		base := strings.TrimRight(strings.TrimSuffix(repo, "/manifest.json"), "/")
		for _, sc := range mf.Scrapers {
			id := strings.ToLower(sc.ID)
			if !want[id] || sc.Filename == "" {
				continue
			}
			purl := providerURL(base, sc.Filename)
			eng, _ := getEngine()
			diagInit := `globalThis.__provLogs=[];
globalThis.__quiet={log:function(){globalThis.__provLogs.push('log '+Array.from(arguments).join(' '))},info:function(){globalThis.__provLogs.push('info '+Array.from(arguments).join(' '))},debug:function(){},warn:function(){globalThis.__provLogs.push('warn '+Array.from(arguments).join(' '))},error:function(){globalThis.__provLogs.push('ERR '+Array.from(arguments).join(' '))}};
if(!globalThis.__origFetch){globalThis.__origFetch=globalThis.fetch;globalThis.fetch=function(){var u=arguments[0]&&(arguments[0].url||arguments[0])||'';return globalThis.__origFetch.apply(this,arguments).then(function(r){if(r&&!r.ok)globalThis.__provLogs.push('HTTP '+(r.status)+' '+String(u).slice(0,180));return r})}}
module.exports={};`
			for _, tt := range []struct {
				typ, tmdb, s, e string
			}{{"tv", "1396", "1", "1"}, {"movie", "27205", "", ""}} {
				if done[id+"|"+tt.typ] {
					continue
				}
				seq++
				initKey := fmt.Sprintf("__diaginit%d", seq)
				_ = eng.Load(initKey, diagInit)
				t0 := time.Now()
				err := loadProvider(purl)
				if err != nil {
					t.Logf("== %s %s LOAD ERROR %.0fms: %v", id, tt.typ, float64(time.Since(t0).Milliseconds()), err)
					break
				}
				out, err := eng.Run(purl, tt.tmdb, tt.typ, tt.s, tt.e, 20*time.Second)
				ms := time.Since(t0).Milliseconds()
				diagRead := `module.exports.getStreams=function(){return (globalThis.__provLogs||[]).slice(-60)};`
				readKey := fmt.Sprintf("__diagread%d", seq)
				_ = eng.Load(readKey, diagRead)
				logs, _ := eng.Run(readKey, "", "tv", "", "", 3*time.Second)
				if logs != "" && logs != "[]" {
					t.Logf("   console: %s", logs)
				}
				if err != nil {
					t.Logf("== %s %s ERROR %dms: %v", id, tt.typ, ms, err)
					continue
				}
				var raws []map[string]any
				_ = json.Unmarshal([]byte(out), &raws)
				first := ""
				if len(raws) > 0 {
					first = asString(raws[0]["url"])
					done[id+"|"+tt.typ] = true
				}
				t.Logf("== %s %s %d streams %dms %s", id, tt.typ, len(raws), ms, first)
			}
		}
	}
}
