package ui

import (
	"movio/internal/catalog"
	"strings"
	"sync"
)

// bannerPick remembers which backdrop was shown for a title, so the title page opens with the very same picture the
// home billboard or card already loaded (no second download, no switching to another picture a moment later).
var (
	bannerMu   sync.Mutex
	bannerPick = map[string]string{}
)

func bannerPickGet(id string) string {
	bannerMu.Lock()
	defer bannerMu.Unlock()
	return bannerPick[id]
}

func pickBanner(m catalog.Meta, art catalog.Art) (backdrop, logo string) {
	backdrop, logo = art.Backdrop, art.Logo
	if strings.Contains(m.Background, "image.tmdb.org") && (backdrop == "" || art.Small == "") { // titles from the TMDB lists already carry theirs
		backdrop = m.Background
	}
	if backdrop == "" {
		backdrop = catalog.BackdropURL(m.ID, m.Background)
	}
	if logo == "" {
		logo = m.Logo
	}
	return
}

var warmed = map[string]bool{}

// warm gets a title ready while the pointer rests on its card: details, art and the banner picture land in the caches
// (the banner on disk only), so the page opens at once.
func (a *App) warm(m catalog.Meta) {
	if m.ID == "" || warmed[m.ID] {
		return
	}
	warmed[m.ID] = true
	typ := m.Type
	if typ == "" {
		typ = "movie"
	}
	go func() {
		mm, err := catalog.GetMeta(typ, m.ID)
		if err != nil {
			return
		}
		art := catalog.ArtNow(m.ID, typ, m.TMDB)
		bd, logo := pickBanner(mm, art)
		if p := bannerPickGet(m.ID); p != "" {
			bd = p
		}
		catalog.Prefetch(bd)
		catalog.Prefetch(logo)
	}()
}
