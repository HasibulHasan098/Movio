package ui

import (
	"fmt"
	"movio/internal/catalog"
	"strings"
	"sync"
)

// countries the welcome questions offer: the label people know and the original-language code TMDB filters on.
var countries = []struct{ code, label string }{
	{"en", "Hollywood"}, {"hi", "Bollywood"}, {"ko", "Korea"}, {"ja", "Japan"}, {"zh", "China"}, {"es", "Spain & Latin America"},
	{"fr", "France"}, {"tr", "Turkey"}, {"de", "Germany"}, {"it", "Italy"}, {"th", "Thailand"}, {"ta", "Tamil"},
	{"te", "Telugu"}, {"ml", "Malayalam"}, {"kn", "Kannada"}, {"bn", "Bengali"}, {"ur", "Pakistan (Urdu)"}, {"pt", "Brazil & Portugal"},
	{"ru", "Russia"}, {"ar", "Arabic world"}, {"fa", "Iran"}, {"he", "Israel"}, {"id", "Indonesia"}, {"vi", "Vietnam"},
	{"tl", "Philippines"}, {"pl", "Poland"}, {"sv", "Sweden"}, {"da", "Denmark"}, {"no", "Norway"}, {"fi", "Finland"},
	{"nl", "Netherlands"}, {"el", "Greece"}, {"uk", "Ukraine"}, {"cs", "Czech Republic"}, {"hu", "Hungary"}, {"ro", "Romania"},
}

func countryLabel(code string) string {
	for _, c := range countries {
		if c.code == code {
			return c.label
		}
	}
	return code
}

func countryCode(label string) string {
	for _, c := range countries {
		if c.label == label {
			return c.code
		}
	}
	return ""
}

func kindType(k string) string {
	switch k {
	case "Movies":
		return "movie"
	case "Series":
		return "series"
	case "Anime":
		return "anime"
	}
	return ""
}

// interleave takes one title from each list in turn, so a mixed row alternates between genres, kinds and countries.
func interleave(lists [][]catalog.Meta, skip func(catalog.Meta) bool, limit int) []catalog.Meta {
	var out []catalog.Meta
	seen := map[string]bool{}
	for k := 0; len(out) < limit; k++ {
		more := false
		for _, l := range lists {
			if k >= len(l) {
				continue
			}
			more = true
			m := l[k]
			if m.ID == "" || seen[m.ID] || (skip != nil && skip(m)) {
				continue
			}
			seen[m.ID] = true
			out = append(out, m)
			if len(out) >= limit {
				break
			}
		}
		if !more {
			break
		}
	}
	return uniq(out)
}

// loadForYou builds the "Picked for you" rows on Home from what the person chose in the welcome questions: their
// genres, the kinds of titles (movies, series, anime) and the countries. Titles already watched are left out.
func (a *App) loadForYou() {
	t := catalog.DB.Me()
	likes, kinds, langs := t.Likes, t.Kinds, t.Langs
	finish := func(rows []row) {
		a.mu.Lock()
		a.home.fy = rows
		a.ob.ready = true
		a.mu.Unlock()
		a.inv()
	}
	if len(likes) == 0 && len(kinds) == 0 && len(langs) == 0 {
		finish(nil)
		return
	}
	var typs []string
	wantAnime := false
	for _, k := range kinds {
		switch t := kindType(k); t {
		case "anime":
			wantAnime = true
		case "":
		default:
			typs = append(typs, t)
		}
	}
	if len(typs) == 0 && !wantAnime {
		typs = []string{"movie", "series"}
	}
	if len(likes) > 5 {
		likes = likes[:5]
	}
	genres := likes
	if len(genres) == 0 {
		genres = []string{""}
	}
	langList := langs
	if len(langList) > 3 {
		langList = langList[:3]
	}
	if len(langList) == 0 {
		langList = []string{""}
	}
	type job struct{ typ, genre, lang string }
	var jobs []job
	for _, g := range genres {
		for _, t := range typs {
			for _, l := range langList {
				jobs = append(jobs, job{t, g, l})
			}
		}
	}
	if len(jobs) > 28 {
		jobs = jobs[:28]
	}
	if wantAnime {
		jobs = append(jobs, job{"anime", "", ""})
	}
	go func() {
		res := make([][]catalog.Meta, len(jobs))
		sem := make(chan struct{}, 4)
		var wg sync.WaitGroup
		for i, j := range jobs {
			i, j := i, j
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				res[i], _ = catalog.TMDBBrowseLang(j.typ, j.genre, "", j.lang, 1)
			}()
		}
		wg.Wait()
		watched := func(m catalog.Meta) bool { _, ok := catalog.DB.Get(m.ID); return ok }
		var all [][]catalog.Meta
		byGenre := map[string][][]catalog.Meta{}
		byLang := map[string][][]catalog.Meta{}
		var anime []catalog.Meta
		for i, j := range jobs {
			if j.typ == "anime" {
				anime = res[i]
				continue
			}
			all = append(all, res[i])
			byGenre[j.genre] = append(byGenre[j.genre], res[i])
			byLang[j.lang] = append(byLang[j.lang], res[i])
		}
		var rows []row
		if mix := interleave(all, watched, 20); len(mix) > 0 {
			rows = append(rows, row{title: "Picked for you", items: mix})
		}
		for _, g := range likes {
			if len(rows) > 3 {
				break
			}
			if it := interleave(byGenre[g], watched, 18); len(it) >= 4 {
				rows = append(rows, row{title: fmt.Sprintf("Because you like %s", g), items: it})
			}
		}
		for _, l := range langs {
			if len(rows) > 5 || l == "" {
				continue
			}
			if it := interleave(byLang[l], watched, 18); len(it) >= 4 {
				rows = append(rows, row{title: fmt.Sprintf("%s picks", countryLabel(l)), items: it})
			}
		}
		if it := interleave([][]catalog.Meta{anime}, watched, 18); len(it) >= 4 {
			rows = append(rows, row{title: "Anime for you", items: it})
		}
		finish(rows)
	}()
}

// joinWords is "a, b and c".
func joinWords(l []string) string {
	switch len(l) {
	case 0:
		return ""
	case 1:
		return l[0]
	}
	return strings.Join(l[:len(l)-1], ", ") + " and " + l[len(l)-1]
}
