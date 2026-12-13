package catalog

import (
	"encoding/json"
	"movio/internal/util"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Mini struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Name   string `json:"name"`
	Year   string `json:"year,omitempty"`
	Rating string `json:"rating,omitempty"`
}

func (m Mini) Meta() Meta {
	return Meta{ID: m.ID, Type: m.Type, Name: m.Name, Year: m.Year, Rating: m.Rating}
}

type Progress struct {
	Mini    Mini    `json:"mini"`
	Season  int     `json:"s,omitempty"`
	Episode int     `json:"e,omitempty"`
	T       float64 `json:"t"`
	D       float64 `json:"d"`
	At      int64   `json:"at"`
	Frac    bool    `json:"frac,omitempty"` // T/D is a fraction of a length that was not known (pulled from a service)
}

// Link is a signed-in Trakt or Simkl account (only the access token is kept, never a password).
type Link struct {
	Access  string `json:"access,omitempty"`
	Refresh string `json:"refresh,omitempty"`
	Expires int64  `json:"expires,omitempty"`
	User    string `json:"user,omitempty"`
}

type Addon struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Kind string `json:"kind,omitempty"` // "nuvio" or "" (Stremio)
	Off  bool   `json:"off,omitempty"`  // switched off in Settings: it stays in the list but is not searched
}

// MovioRepo is the app's own curated provider manifest. Every entry in it is tested against a movie and a TV episode,
// so it starts switched on, together with the two large community packs below; every other repository is listed but
// off. Other repositories can still be added in Settings.
const MovioRepo = "https://raw.githubusercontent.com/HasibulHasan098/Movio/refs/heads/main/manifest.json"

// Community repositories that start on next to the curated manifest, matching the Android app.
const (
	YoruixRepo   = "https://raw.githubusercontent.com/yoruix/nuvio-providers/refs/heads/main/manifest.json"
	AllInOneRepo = "https://raw.githubusercontent.com/D3adlyRocket/All-in-One-Nuvio/refs/heads/main/manifest.json"
)

// Default sources: the curated manifest and the two community packs are on; the rest are listed but off.
var defaultSources = []Addon{
	{Name: "Movio Verified Providers", URL: MovioRepo, Kind: "nuvio"},
	{Name: "Yoru's Repo", URL: YoruixRepo, Kind: "nuvio"},
	{Name: "All-in-One-Nuvio", URL: AllInOneRepo, Kind: "nuvio"},
	{Name: "Providers", URL: "https://raw.githubusercontent.com/TheARCreactorGUY/Plugins/main/manifest.json", Kind: "nuvio", Off: true},
	{Name: "Michat88 Repo", URL: "https://raw.githubusercontent.com/michat88/nuvio-providers/refs/heads/main/manifest.json", Kind: "nuvio", Off: true},
	{Name: "Spidey's Providers", URL: "https://raw.githubusercontent.com/Abinanthankv/NuvioRepo/refs/heads/master/manifest.json", Kind: "nuvio", Off: true},
	{Name: "Latino Providers", URL: "https://raw.githubusercontent.com/KennethJYS/Nuvio-Providers-Latino/refs/heads/main/manifest.json", Kind: "nuvio", Off: true},
	{Name: "Saimuel Repo", URL: "https://raw.githubusercontent.com/saimuelbr/saimuel-nuvio-repo/refs/heads/main/manifest.json", Kind: "nuvio", Off: true},
}

// DefaultSources returns a copy of the built-in source list.
func DefaultSources() []Addon { return append([]Addon(nil), defaultSources...) }

// IsBuiltInRepo says whether the URL is one of the built-in repositories.
func IsBuiltInRepo(u string) bool {
	for _, d := range defaultSources {
		if d.URL == u {
			return true
		}
	}
	return false
}

// PluginsRepo is the community provider repository by TheARCreactorGUY (Movy, Bingr, 4KHDHub, Net77 and more).
const PluginsRepo = "https://raw.githubusercontent.com/TheARCreactorGUY/Plugins/main/manifest.json"

// ProfileData is everything saved per profile (like the web's per-profile localStorage).
type ProfileData struct {
	Watchlist []Mini              `json:"watchlist"`
	Progress  map[string]Progress `json:"progress"`
	Playlists map[string][]Mini   `json:"playlists"`
	Gone      map[string]int64    `json:"gone,omitempty"` // titles taken off My List on purpose (id -> time), so a sync never brings them back
	// the welcome answers belong to the profile, so each profile gets its own recommendations
	Name      string   `json:"name,omitempty"`      // what to call the person
	Likes     []string `json:"likes,omitempty"`     // genres they picked
	Kinds     []string `json:"kinds,omitempty"`     // movie | series | anime
	Langs     []string `json:"langs,omitempty"`     // original-language codes of the countries they like (empty = anywhere)
	Onboarded bool     `json:"onboarded,omitempty"` // the welcome questions were answered or skipped
	// tracking: each profile has its own Trakt / Simkl connection so switching profiles is like a fresh app
	Trakt    Link              `json:"trakt,omitempty"`
	Simkl    Link              `json:"simkl,omitempty"`
	NoMark   bool              `json:"noMark,omitempty"` // do not send watched titles
	NoList   bool              `json:"noList,omitempty"` // do not sync My List
	LastSync int64             `json:"lastSync,omitempty"`
	Acts     map[string]string `json:"acts,omitempty"`
	Synced   map[string]int64  `json:"synced,omitempty"`
}

// Taste is a read-only copy of a profile's welcome answers.
type Taste struct {
	Name                string
	Likes, Kinds, Langs []string
	Onboarded           bool
}

// Me returns the active profile's welcome answers.
func (s *Store) Me() Taste { return s.TasteOf("") }

// TasteOf returns a profile's welcome answers ("" = the active profile).
func (s *Store) TasteOf(profile string) Taste {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if profile == "" {
		profile = s.Profile
	}
	d := s.Data[profile]
	if d == nil {
		return Taste{}
	}
	return Taste{d.Name, append([]string(nil), d.Likes...), append([]string(nil), d.Kinds...), append([]string(nil), d.Langs...), d.Onboarded}
}

type Store struct {
	Mu                sync.Mutex
	Profiles          []string       `json:"profiles"`
	Profile           string         `json:"profile"`
	Size              string         `json:"size"` // compact | balanced | flagship
	Quality           string         `json:"quality"`
	LastSource        string         `json:"lastSource"` // provider of the source picked by hand last
	LastLang          string         `json:"lastLang"`   // and its audio-language tag ("" = English / original)
	SourceHits        map[string]int `json:"sourceHits"` // how many times each provider played: the top one is tried first
	TMDB              string         `json:"tmdbKey"`
	Setup             bool           `json:"setup"`
	OldName           string         `json:"name,omitempty"` // legacy (v2.3.x builds): moved into the active profile on load
	OldLikes          []string       `json:"likes,omitempty"`
	OldKinds          []string       `json:"kinds,omitempty"`
	OldLangs          []string       `json:"langs,omitempty"`
	OldOnboarded      bool           `json:"onboarded,omitempty"`
	SourcesCustomised bool           `json:"sourcesCustomised"`
	Migrated          int            `json:"migrated"`
	Addons            []Addon        `json:"addons"`
	// ProviderOrder is the user's custom provider priority list (provider IDs, first = highest priority).
	// Empty means use the built-in rank.go order.
	ProviderOrder []string `json:"providerOrder,omitempty"`
	// ProviderDisabled is the set of provider IDs the user has switched off.
	ProviderDisabled map[string]bool         `json:"providerDisabled,omitempty"`
	Data             map[string]*ProfileData `json:"data"`
	// Legacy top-level tracking fields (v3.3.5 and earlier) — migrated into the active profile on load.
	Trakt       Link              `json:"trakt,omitempty"`
	Simkl       Link              `json:"simkl,omitempty"`
	TraktID     string            `json:"traktId,omitempty"` // app keys pasted in Settings (a release build can carry its own)
	TraktSecret string            `json:"traktSecret,omitempty"`
	SimklID     string            `json:"simklId,omitempty"`
	NoMark      bool              `json:"noMark,omitempty"`   // legacy
	NoList      bool              `json:"noList,omitempty"`   // legacy
	LastSync    int64             `json:"lastSync,omitempty"` // legacy
	Acts        map[string]string `json:"acts,omitempty"`     // legacy
	Synced      map[string]int64  `json:"synced,omitempty"`   // legacy
}

var DB = &Store{
	Profiles: []string{"Main"}, Profile: "Main", Size: "balanced", Quality: "Auto",
	Addons: append([]Addon(nil), defaultSources...),
	Data:   map[string]*ProfileData{},
}

func storePath() string { return filepath.Join(util.DataDir(), "data.json") }

func (s *Store) Load() {
	s.Addons = nil // a field that is missing from an older file must not keep the pre-filled default
	if b, err := os.ReadFile(storePath()); err == nil {
		json.Unmarshal(b, s)
	}
	if len(s.Profiles) == 0 {
		s.Profiles = []string{"Main"}
	}
	if s.Profile == "" {
		s.Profile = s.Profiles[0]
	}
	if s.Data == nil {
		s.Data = map[string]*ProfileData{}
	}
	if s.OldOnboarded || s.OldName != "" || len(s.OldLikes) > 0 {
		d := s.Pd()
		d.Name, d.Likes, d.Kinds, d.Langs, d.Onboarded = s.OldName, s.OldLikes, s.OldKinds, s.OldLangs, s.OldOnboarded
		s.OldName, s.OldLikes, s.OldKinds, s.OldLangs, s.OldOnboarded = "", nil, nil, nil, false
	}
	if s.Size == "" {
		s.Size = "balanced"
	}
	if s.Quality == "" {
		s.Quality = "Auto"
	}
	// the early build shipped Torrentio by default; the web ships only the two Nuvio repos
	if !s.SourcesCustomised {
		var keep []Addon
		for _, ad := range s.Addons {
			if ad.URL != "https://torrentio.strem.fun" {
				keep = append(keep, ad)
			}
		}
		s.Addons = keep
	}
	// migrate legacy top-level tracking fields (set before v3.3.6) into the active profile
	if s.Migrated < 2 {
		s.Migrated = 2
		if s.Trakt.Access != "" || s.Simkl.Access != "" {
			d := s.Pd()
			if d.Trakt.Access == "" {
				d.Trakt = s.Trakt
			}
			if d.Simkl.Access == "" {
				d.Simkl = s.Simkl
			}
			d.NoMark = s.NoMark
			d.NoList = s.NoList
			d.LastSync = s.LastSync
			d.Acts = s.Acts
			d.Synced = s.Synced
			// clear the top-level copies so they are not read again
			s.Trakt, s.Simkl = Link{}, Link{}
			s.NoMark, s.NoList = false, false
			s.LastSync = 0
			s.Acts, s.Synced = nil, nil
		}
	}
	// like the web: make sure the default sources exist
	for _, d := range defaultSources {
		found := false
		for i := range s.Addons {
			if s.Addons[i].URL == d.URL {
				found = true
				s.Addons[i].Kind = d.Kind
			}
		}
		if !found && !s.SourcesCustomised {
			s.Addons = append(s.Addons, d)
		}
	}
	// one time: the app's own verified manifest becomes the only default repository. Installs that never edited their
	// sources are moved over to it, so a stale default list (old Nuvio repositories, or the removed Goated manifest)
	// cannot keep running dead providers. Anyone with a hand-edited list keeps it.
	if s.Migrated < 4 {
		s.Migrated = 4
		if !s.SourcesCustomised {
			s.Addons = append([]Addon(nil), defaultSources...)
		}
	}
	// the same default list as Android: one on, the community repositories listed and off
	if s.Migrated < 5 {
		s.Migrated = 5
		if !s.SourcesCustomised {
			s.Addons = append([]Addon(nil), defaultSources...)
		}
	}
	// one plugin only: older installs could have every repository on, which made searches slow and unreliable
	if s.Migrated < 6 {
		s.Migrated = 6
		kept := false
		for i := range s.Addons {
			if s.Addons[i].Kind != "nuvio" {
				continue
			}
			if kept {
				s.Addons[i].Off = true
			} else {
				s.Addons[i].Off = false
				kept = true
			}
		}
	}
	// the app's own manifest is always in the list and is the one that starts on, as on Android
	if s.Migrated < 7 {
		s.Migrated = 7
		found := false
		for i := range s.Addons {
			if s.Addons[i].URL == MovioRepo {
				s.Addons[i].Kind = "nuvio"
				found = true
			}
		}
		if !found {
			s.Addons = append([]Addon{{Name: "Movio Verified Providers", URL: MovioRepo, Kind: "nuvio"}}, s.Addons...)
		}
		for i := range s.Addons {
			if s.Addons[i].Kind == "nuvio" {
				s.Addons[i].Off = s.Addons[i].URL != MovioRepo
			}
		}
	}
	// the same three default repositories as Android: the curated manifest and the two large community packs. A list
	// the person edited by hand is never touched.
	if s.Migrated < 8 {
		s.Migrated = 8
		if !s.SourcesCustomised {
			on := map[string]bool{MovioRepo: true, YoruixRepo: true, AllInOneRepo: true}
			for i := range s.Addons {
				if s.Addons[i].Kind == "nuvio" {
					s.Addons[i].Off = !on[s.Addons[i].URL]
				}
			}
		}
	}
}

func (s *Store) Save() {
	b, _ := json.Marshal(s)
	os.WriteFile(storePath(), b, 0o644)
}

// pd returns the active profile's data (caller holds s.mu).
func (s *Store) Pd() *ProfileData {
	d := s.Data[s.Profile]
	if d == nil {
		d = &ProfileData{}
		s.Data[s.Profile] = d
	}
	if d.Progress == nil {
		d.Progress = map[string]Progress{}
	}
	if d.Playlists == nil {
		d.Playlists = map[string][]Mini{}
	}
	return d
}

func (s *Store) CardWidth() int {
	switch s.Size {
	case "compact":
		return 120
	case "flagship":
		return 190
	}
	return 150
}

func (s *Store) Watchlist() []Mini {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return append([]Mini(nil), s.Pd().Watchlist...)
}

func (s *Store) InList(id string) bool {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	for _, m := range s.Pd().Watchlist {
		if m.ID == id {
			return true
		}
	}
	return false
}

func (s *Store) ToggleList(m Mini) bool {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	d := s.Pd()
	for i, x := range d.Watchlist {
		if x.ID == m.ID {
			d.Watchlist = append(d.Watchlist[:i], d.Watchlist[i+1:]...)
			markGone(d, m.ID)
			s.Save()
			return false
		}
	}
	d.Watchlist = append([]Mini{m}, d.Watchlist...)
	delete(d.Gone, m.ID)
	s.Save()
	return true
}

func markGone(d *ProfileData, id string) {
	if d.Gone == nil {
		d.Gone = map[string]int64{}
	}
	d.Gone[id] = time.Now().Unix()
}

// RemoveFromList takes a title off My List and returns it (false when it was not there).
func (s *Store) RemoveFromList(id string) (Mini, bool) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	d := s.Pd()
	for i, x := range d.Watchlist {
		if x.ID == id {
			d.Watchlist = append(d.Watchlist[:i], d.Watchlist[i+1:]...)
			markGone(d, id)
			s.Save()
			return x, true
		}
	}
	return Mini{}, false
}

// Gone lists the titles taken off My List on purpose.
func (s *Store) Gone() map[string]int64 {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	out := map[string]int64{}
	for k, v := range s.Pd().Gone {
		out[k] = v
	}
	return out
}

// ForgetGone drops a note once it was sent (or has gone stale).
func (s *Store) ForgetGone(ids ...string) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	for _, id := range ids {
		delete(s.Pd().Gone, id)
	}
	s.Save()
}

func (s *Store) SetProgress(key string, p Progress) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	p.At = time.Now().Unix()
	s.Pd().Progress[key] = p
	s.Save()
}

// RemoveTitle forgets the watch progress of a film or series (all its episodes).
func (s *Store) RemoveTitle(id string) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	pg := s.Pd().Progress
	for k := range pg {
		if k == id || strings.HasPrefix(k, id+":") {
			delete(pg, k)
		}
	}
	s.Save()
}

func (s *Store) Get(key string) (Progress, bool) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	p, ok := s.Pd().Progress[key]
	return p, ok
}

// Latest returns the most recent progress row for a title (any episode).
func (s *Store) Latest(id string) (Progress, bool) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	var best Progress
	ok := false
	for k, p := range s.Pd().Progress {
		if (k == id || strings.HasPrefix(k, id+":")) && (!ok || p.At > best.At ||
			(p.At == best.At && (p.Season > best.Season || (p.Season == best.Season && p.Episode > best.Episode)))) {
			best, ok = p, true
		}
	}
	return best, ok
}

// History: newest first, one row per title.
func (s *Store) History(onlyUnfinished bool) []Progress {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	var all []Progress
	for _, p := range s.Pd().Progress {
		if p.Mini.ID == "" || p.D <= 0 {
			continue
		}
		if onlyUnfinished && (p.T/p.D >= 0.95 || p.T <= 10) {
			continue
		}
		all = append(all, p)
	}
	// map order is random, so ties (same timestamp) need a fixed tie-break or the rows swap places on every redraw
	sort.Slice(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.At != b.At {
			return a.At > b.At
		}
		if a.Mini.ID != b.Mini.ID {
			return a.Mini.ID < b.Mini.ID
		}
		if a.Season != b.Season {
			return a.Season > b.Season
		}
		return a.Episode > b.Episode
	})
	seen := map[string]bool{}
	var out []Progress
	for _, p := range all {
		if !seen[p.Mini.ID] {
			seen[p.Mini.ID] = true
			out = append(out, p)
		}
	}
	if onlyUnfinished && len(out) > 20 {
		out = out[:20]
	}
	return out
}

func (s *Store) Continue() []Progress { return s.History(true) }

// ---- playlists ----
func (s *Store) PlaylistNames() []string {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	var n []string
	for k := range s.Pd().Playlists {
		n = append(n, k)
	}
	sort.Strings(n)
	return n
}

func (s *Store) Playlist(name string) []Mini {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return append([]Mini(nil), s.Pd().Playlists[name]...)
}

func (s *Store) InPlaylist(name, id string) bool {
	for _, m := range s.Playlist(name) {
		if m.ID == id {
			return true
		}
	}
	return false
}

func (s *Store) TogglePlaylist(name string, m Mini) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	d := s.Pd()
	l := d.Playlists[name]
	for i, x := range l {
		if x.ID == m.ID {
			d.Playlists[name] = append(l[:i], l[i+1:]...)
			s.Save()
			return
		}
	}
	d.Playlists[name] = append(l, m)
	s.Save()
}

func (s *Store) NewPlaylist(name string, m Mini) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	d := s.Pd()
	l := d.Playlists[name]
	for _, x := range l {
		if x.ID == m.ID {
			s.Save()
			return
		}
	}
	d.Playlists[name] = append(l, m)
	s.Save()
}

func (s *Store) DeletePlaylist(name string) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	delete(s.Pd().Playlists, name)
	s.Save()
}

// ---- profiles / settings ----
func (s *Store) AddProfile(n string) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	for _, p := range s.Profiles {
		if p == n {
			return
		}
	}
	s.Profiles = append(s.Profiles, n)
	s.Save()
}

func (s *Store) SwitchProfile(n string) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	s.Profile = n
	s.Save()
}

func (s *Store) DeleteProfile(n string) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if len(s.Profiles) <= 1 {
		return
	}
	var o []string
	for _, p := range s.Profiles {
		if p != n {
			o = append(o, p)
		}
	}
	s.Profiles = o
	delete(s.Data, n)
	if s.Profile == n {
		s.Profile = o[0]
	}
	s.Save()
}

func (s *Store) Set(f func()) {
	s.Mu.Lock()
	f()
	s.Save()
	s.Mu.Unlock()
}

func (s *Store) AddonList() []Addon {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return append([]Addon(nil), s.Addons...)
}

// WatchedTotals counts what was watched in Movio itself: finished films and episodes, and the minutes played
// (finished titles count their whole length, the rest the part that was played).
func (s *Store) WatchedTotals() (movies, episodes, minutes int) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	seen := map[string]bool{}
	var secs float64
	for _, p := range s.Pd().Progress {
		if p.Mini.ID == "" || p.D <= 0 {
			continue
		}
		k := p.Mini.ID + "|" + strconv.Itoa(p.Season) + "|" + strconv.Itoa(p.Episode)
		if seen[k] {
			continue
		}
		seen[k] = true
		done := p.T/p.D >= 0.9
		switch {
		case done && p.Season > 0:
			episodes++
		case done:
			movies++
		}
		if p.Frac { // a position pulled from a service: the length is not known
			continue
		}
		if done {
			secs += p.D
		} else {
			secs += p.T
		}
	}
	return movies, episodes, int(secs / 60)
}

// ---- per-profile tracking helpers (replaces the old top-level Trakt/Simkl/NoMark/NoList fields) ----

// ProfileSynced returns the Synced map for the active profile (caller must NOT hold Mu).
func (s *Store) ProfileSynced() map[string]int64 {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	d := s.Pd()
	if d.Synced == nil {
		d.Synced = map[string]int64{}
	}
	return d.Synced
}

// ProfileAct returns the last-activity stamp for a service on the active profile.
func (s *Store) ProfileAct(svc string) string {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return s.Pd().Acts[svc]
}

// SetProfileAct updates the last-activity stamp for a service on the active profile.
func (s *Store) SetProfileAct(svc, v string) {
	s.Set(func() {
		d := s.Pd()
		if d.Acts == nil {
			d.Acts = map[string]string{}
		}
		d.Acts[svc] = v
	})
}

// ---- provider order / disabled helpers ----

// IsProviderDisabled returns true if the user has switched a provider off.
func (s *Store) IsProviderDisabled(id string) bool {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return s.ProviderDisabled[strings.ToLower(id)]
}

// SetProviderDisabled enables or disables a provider by ID.
func (s *Store) SetProviderDisabled(id string, off bool) {
	s.Set(func() {
		if s.ProviderDisabled == nil {
			s.ProviderDisabled = map[string]bool{}
		}
		if off {
			s.ProviderDisabled[strings.ToLower(id)] = true
		} else {
			delete(s.ProviderDisabled, strings.ToLower(id))
		}
	})
}

// ProviderRank returns the user-defined rank of a provider ID (lower = higher priority).
// Returns -1 if not in the custom order (use the built-in rank).
func (s *Store) ProviderRank(id string) int {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	id = strings.ToLower(id)
	for i, v := range s.ProviderOrder {
		if strings.ToLower(v) == id {
			return i
		}
	}
	return -1
}
