// Package track keeps Movio in step with Trakt and Simkl: sign in with a code on the service's own page (no password
// ever touches Movio), push finished titles and My List changes, and pull My List back.
package track

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"movio/internal/catalog"
	"movio/internal/util"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Service int

const (
	Trakt Service = iota
	Simkl
)

func (s Service) Name() string {
	if s == Simkl {
		return "Simkl"
	}
	return "Trakt"
}

// Keys baked into a release build. Anyone can register a free app at trakt.tv/oauth/applications or
// simkl.com/settings/developer and paste the keys in Settings instead.
var (
	DefaultTraktID     = "mqcF2yHDzahs5gO2k8v7cx_GsXQj36UHPG6_HlRrM5w" // Movio's Trakt app (signs in with PKCE: no secret, the ID is public)
	DefaultTraktSecret string
	DefaultSimklID     = "d8a53e7e2040ed11b1bf0885f74bcf0fe4d856160c8554798dd171eb33294872" // Movio's Simkl app (public ID, no secret needed)
)

// Link is the sign-in page with the code already filled in, so the person only has to approve:
// https://auth.trakt.tv/activate?user_code=XXXX (Trakt) or https://simkl.com/pin/XXXX (Simkl).
func (d *Device) Link() string {
	if d == nil || d.Code == "" || strings.Contains(d.URL, d.Code) {
		if d == nil {
			return ""
		}
		return d.URL
	}
	if strings.Contains(d.URL, "simkl") {
		return strings.TrimRight(d.URL, "/") + "/" + url.PathEscape(d.Code)
	}
	u := strings.Replace(d.URL, "://trakt.tv/", "://auth.trakt.tv/", 1)
	return u + "?user_code=" + url.QueryEscape(d.Code)
}

func keys(s Service) (id, secret string) {
	catalog.DB.Mu.Lock()
	defer catalog.DB.Mu.Unlock()
	if s == Simkl {
		return util.FirstNonEmpty(catalog.DB.SimklID, DefaultSimklID), ""
	}
	return util.FirstNonEmpty(catalog.DB.TraktID, DefaultTraktID), util.FirstNonEmpty(catalog.DB.TraktSecret, DefaultTraktSecret)
}

// Configured says whether this build/profile has the app keys the service needs.
func Configured(s Service) bool {
	id, sec := keys(s)
	_ = sec
	return id != "" // a Trakt app made with PKCE has no secret; an older one adds it in Settings
}

// link returns the active profile's link for s. The caller must hold catalog.DB.Mu.
func link(s Service) *catalog.Link {
	pd := catalog.DB.Pd()
	if s == Simkl {
		return &pd.Simkl
	}
	return &pd.Trakt
}

func Connected(s Service) bool {
	catalog.DB.Mu.Lock()
	defer catalog.DB.Mu.Unlock()
	return link(s).Access != ""
}

func User(s Service) string {
	catalog.DB.Mu.Lock()
	defer catalog.DB.Mu.Unlock()
	return link(s).User
}

func Disconnect(s Service) {
	catalog.DB.Set(func() { *link(s) = catalog.Link{} })
}

var client = &http.Client{Timeout: 20 * time.Second}

func base(s Service) string {
	if s == Simkl {
		return "https://api.simkl.com"
	}
	return "https://api.trakt.tv"
}

// call sends one API request as the signed-in user (refreshing a Trakt token that is about to expire).
func call(s Service, method, path string, body, out any) error {
	id, _ := keys(s)
	if s == Trakt {
		refresh()
	}
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	if s == Simkl { // Simkl wants these three on every request
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		path += sep + "client_id=" + url.QueryEscape(id) + "&app-name=movio&app-version=" + url.QueryEscape(util.Version)
	}
	req, _ := http.NewRequest(method, base(s)+path, rd)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", util.UserAgent)
	catalog.DB.Mu.Lock()
	tok := link(s).Access
	catalog.DB.Mu.Unlock()
	req.Header.Set("Authorization", "Bearer "+tok)
	if s == Trakt {
		req.Header.Set("trakt-api-version", "2")
		req.Header.Set("trakt-api-key", id)
	} else {
		req.Header.Set("simkl-api-key", id)
	}
	r, err := client.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	if r.StatusCode == 403 && s == Simkl {
		return fmt.Errorf("Simkl access is read-only: Disconnect and Connect again to allow writing")
	}
	if r.StatusCode == 401 {
		Disconnect(s) // the user revoked access on the service's side
		return fmt.Errorf("%s access was revoked", s.Name())
	}
	if r.StatusCode >= 300 {
		msg := strings.Join(strings.Fields(string(b[:min(len(b), 120)])), " ")
		return fmt.Errorf("%s: HTTP %d %s", s.Name(), r.StatusCode, msg)
	}
	if out != nil {
		return json.Unmarshal(b, out)
	}
	return nil
}

func postJSON(u string, body, out any) (int, error) {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", u, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", util.UserAgent)
	r, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	defer r.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if out != nil && r.StatusCode < 300 {
		json.Unmarshal(rb, out)
	}
	return r.StatusCode, nil
}

// ---- sign in with a code ----

// Device is a pending sign-in: the user opens URL and types Code, Movio polls until it is approved.
type Device struct {
	Code, URL string
	Interval  int
	Until     time.Time
	device    string
	v2        bool // Simkl OAuth 2 device flow (newer apps) instead of the old PIN
}

func StartLogin(s Service) (*Device, error) {
	id, _ := keys(s)
	if !Configured(s) {
		return nil, fmt.Errorf("add the %s app keys first", s.Name())
	}
	if s == Simkl {
		var v2 struct {
			Device   string `json:"device_code"`
			UserCode string `json:"user_code"`
			URL      string `json:"verification_uri_complete"`
			Base     string `json:"verification_uri"`
			Expires  int    `json:"expires_in"`
			Interval int    `json:"interval"`
		}
		if c, err := postJSON("https://api.simkl.com/oauth2/device", map[string]string{"client_id": id, "scope": "media:read media:write"}, &v2); err == nil && c == 200 && v2.UserCode != "" {
			return &Device{Code: v2.UserCode, URL: util.FirstNonEmpty(v2.URL, util.FirstNonEmpty(v2.Base, "https://simkl.com/pin")), Interval: max(v2.Interval, 5), Until: time.Now().Add(time.Duration(v2.Expires) * time.Second), device: v2.Device, v2: true}, nil
		}
		var r struct {
			UserCode string `json:"user_code"`
			URL      string `json:"verification_url"`
			Expires  int    `json:"expires_in"`
			Interval int    `json:"interval"`
		}
		req, _ := http.NewRequest("GET", "https://api.simkl.com/oauth/pin?client_id="+url.QueryEscape(id), nil)
		req.Header.Set("User-Agent", util.UserAgent)
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || r.UserCode == "" {
			return nil, fmt.Errorf("Simkl did not give a code")
		}
		return &Device{Code: r.UserCode, URL: util.FirstNonEmpty(r.URL, "https://simkl.com/pin"), Interval: max(r.Interval, 5), Until: time.Now().Add(time.Duration(r.Expires) * time.Second), device: r.UserCode}, nil
	}
	var r struct {
		Device   string `json:"device_code"`
		UserCode string `json:"user_code"`
		URL      string `json:"verification_url"`
		Expires  int    `json:"expires_in"`
		Interval int    `json:"interval"`
	}
	code, err := postJSON("https://api.trakt.tv/oauth/device/code", map[string]string{"client_id": id}, &r)
	if err != nil {
		return nil, err
	}
	if code != 200 || r.UserCode == "" {
		return nil, fmt.Errorf("Trakt refused the app key (HTTP %d)", code)
	}
	return &Device{Code: r.UserCode, URL: util.FirstNonEmpty(r.URL, "https://trakt.tv/activate"), Interval: max(r.Interval, 5), Until: time.Now().Add(time.Duration(r.Expires) * time.Second), device: r.Device}, nil
}

// Poll asks once whether the code was approved. done is true when the account is now linked; a non-nil error
// that is not "keep waiting" means the sign-in is over (expired, denied).
func Poll(s Service, d *Device) (done bool, err error) {
	if time.Now().After(d.Until) {
		return false, fmt.Errorf("the code expired")
	}
	id, secret := keys(s)
	if s == Simkl && d.v2 {
		var r struct {
			Token string `json:"access_token"`
			Scope string `json:"scope"`
			Error string `json:"error"`
		}
		c, e := postJSON("https://api.simkl.com/oauth2/token", map[string]string{"client_id": id, "device_code": d.device, "grant_type": "urn:ietf:params:oauth:grant-type:device_code"}, &r)
		if e != nil {
			return false, nil
		}
		if c == 200 && r.Token != "" {
			if !strings.Contains(r.Scope, "media:write") { // a token that cannot write would fail silently later
				return false, fmt.Errorf("Simkl gave read-only access (scope %q)", r.Scope)
			}
			catalog.DB.Set(func() { l := link(Simkl); *l = catalog.Link{Access: r.Token, User: l.User} })
			who(Simkl)
			return true, nil
		}
		return false, nil
	}
	if s == Simkl {
		var r struct {
			Result string `json:"result"`
			Token  string `json:"access_token"`
		}
		req, _ := http.NewRequest("GET", "https://api.simkl.com/oauth/pin/"+url.PathEscape(d.device)+"?client_id="+url.QueryEscape(id), nil)
		req.Header.Set("User-Agent", util.UserAgent)
		resp, e := client.Do(req)
		if e != nil {
			return false, nil
		}
		defer resp.Body.Close()
		json.NewDecoder(resp.Body).Decode(&r)
		if r.Token == "" {
			return false, nil
		}
		catalog.DB.Set(func() { l := link(Simkl); *l = catalog.Link{Access: r.Token, User: l.User} })
		who(Simkl)
		return true, nil
	}
	var r tokenResp
	code, e := postJSON("https://api.trakt.tv/oauth/device/token", withSecret(map[string]string{"code": d.device, "client_id": id}, secret), &r)
	if e != nil {
		return false, nil
	}
	switch code {
	case 200:
		saveTrakt(r)
		who(Trakt)
		return true, nil
	case 400, 429:
		return false, nil
	case 404, 409:
		return false, fmt.Errorf("the code is not valid any more")
	case 410:
		return false, fmt.Errorf("the code expired")
	case 418:
		return false, fmt.Errorf("sign-in was denied")
	}
	return false, nil
}

func withSecret(m map[string]string, secret string) map[string]string {
	if secret != "" {
		m["client_secret"] = secret
	}
	return m
}

type tokenResp struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	Expires int64  `json:"expires_in"`
	Created int64  `json:"created_at"`
}

func saveTrakt(r tokenResp) {
	catalog.DB.Set(func() {
		l := link(Trakt)
		*l = catalog.Link{Access: r.Access, Refresh: r.Refresh, Expires: r.Created + r.Expires, User: l.User}
	})
}

var refreshMu sync.Mutex

// refresh renews the Trakt token when it has less than a week left.
func refresh() {
	refreshMu.Lock()
	defer refreshMu.Unlock()
	catalog.DB.Mu.Lock()
	l := *link(Trakt)
	catalog.DB.Mu.Unlock()
	if l.Refresh == "" || l.Expires == 0 || time.Until(time.Unix(l.Expires, 0)) > 7*24*time.Hour {
		return
	}
	id, secret := keys(Trakt)
	var r tokenResp
	code, err := postJSON("https://api.trakt.tv/oauth/token", withSecret(map[string]string{"refresh_token": l.Refresh, "client_id": id, "redirect_uri": "urn:ietf:wg:oauth:2.0:oob", "grant_type": "refresh_token"}, secret), &r)
	if err == nil && code == 200 && r.Access != "" {
		saveTrakt(r)
	}
}

// who stores the account name shown in Settings.
func who(s Service) {
	name := ""
	if s == Trakt {
		var r struct {
			User struct {
				Username string `json:"username"`
				Name     string `json:"name"`
			} `json:"user"`
		}
		if call(Trakt, "GET", "/users/settings", nil, &r) == nil {
			name = util.FirstNonEmpty(r.User.Name, r.User.Username)
		}
	} else {
		var r struct {
			User struct {
				Name string `json:"name"`
			} `json:"user"`
		}
		if call(Simkl, "GET", "/users/settings", nil, &r) == nil {
			name = r.User.Name
		}
	}
	if name == "" {
		name = "Connected"
	}
	catalog.DB.Set(func() { link(s).User = name })
}

// ---- pushing ----

func ids(m catalog.Mini) map[string]any {
	return map[string]any{"ids": map[string]string{"imdb": m.ID}}
}

func each(f func(Service)) {
	for _, s := range []Service{Trakt, Simkl} {
		if Connected(s) {
			go f(s)
		}
	}
}

// MarkWatched tells the connected services that a film or an episode was finished.
func MarkWatched(m catalog.Mini, season, episode int) {
	catalog.DB.Mu.Lock()
	off := catalog.DB.Pd().NoMark
	catalog.DB.Mu.Unlock()
	if off || !strings.HasPrefix(m.ID, "tt") {
		return
	}
	each(func(s Service) {
		var body map[string]any
		if m.Type == "series" || season > 0 {
			sh := ids(m)
			sh["seasons"] = []map[string]any{{"number": season, "episodes": []map[string]any{{"number": episode}}}}
			body = map[string]any{"shows": []any{sh}}
		} else {
			body = map[string]any{"movies": []any{ids(m)}}
		}
		call(s, "POST", "/sync/history", body, nil)
	})
}

// ListChanged mirrors adding or removing a title on My List.
func ListChanged(m catalog.Mini, added bool) {
	catalog.DB.Mu.Lock()
	off := catalog.DB.Pd().NoList
	catalog.DB.Mu.Unlock()
	if off || !strings.HasPrefix(m.ID, "tt") {
		return
	}
	key := "movies"
	if m.Type == "series" {
		key = "shows"
	}
	each(func(s Service) {
		switch {
		case s == Trakt && added:
			call(s, "POST", "/sync/watchlist", map[string]any{key: []any{ids(m)}}, nil)
		case s == Trakt:
			call(s, "POST", "/sync/watchlist/remove", map[string]any{key: []any{ids(m)}}, nil)
		case added: // Simkl has no call to take a title off its plan-to-watch list, so removals stay local
			it := ids(m)
			it["to"] = "plantowatch"
			call(s, "POST", "/sync/add-to-list", map[string]any{key: []any{it}}, nil)
		}
	})
}

// ---- pulling ----

type entry struct {
	Title string `json:"title"`
	Year  int    `json:"year"`
	IDs   struct {
		IMDb string `json:"imdb"`
	} `json:"ids"`
}

func (e entry) mini(typ string) (catalog.Mini, bool) {
	if !strings.HasPrefix(e.IDs.IMDb, "tt") {
		return catalog.Mini{}, false
	}
	y := ""
	if e.Year > 0 {
		y = fmt.Sprint(e.Year)
	}
	return catalog.Mini{ID: e.IDs.IMDb, Type: typ, Name: e.Title, Year: y}, true
}

// PullList merges each connected service's watchlist into My List (nothing is ever removed here) and returns how
// many titles were new.
func PullList(want func(Service) bool) (int, error) {
	var found []catalog.Mini
	var firstErr error
	if Connected(Trakt) && want(Trakt) {
		var r []struct {
			Movie *entry `json:"movie"`
			Show  *entry `json:"show"`
		}
		// the documented form is /sync/watchlist/{type}/{sort_by}/{sort_how}
		for _, typ := range []string{"movies", "shows"} {
			var part []struct {
				Movie *entry `json:"movie"`
				Show  *entry `json:"show"`
			}
			if err := call(Trakt, "GET", "/sync/watchlist/"+typ+"/added/desc?limit=1000", nil, &part); err != nil && firstErr == nil {
				firstErr = err
			}
			r = append(r, part...)
		}
		for _, x := range r {
			if x.Movie != nil {
				if m, ok := x.Movie.mini("movie"); ok {
					found = append(found, m)
				}
			}
			if x.Show != nil {
				if m, ok := x.Show.mini("series"); ok {
					found = append(found, m)
				}
			}
		}
	}
	if Connected(Simkl) && want(Simkl) {
		var r struct {
			Movies []struct {
				Movie entry `json:"movie"`
			} `json:"movies"`
			Shows []struct {
				Show entry `json:"show"`
			} `json:"shows"`
		}
		for _, kind := range []string{"movies", "shows"} {
			if err := call(Simkl, "GET", "/sync/all-items/"+kind+"/plantowatch"+dateFrom(Simkl, false, "?"), nil, &r); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		for _, x := range r.Movies {
			if m, ok := x.Movie.mini("movie"); ok {
				found = append(found, m)
			}
		}
		for _, x := range r.Shows {
			if m, ok := x.Show.mini("series"); ok {
				found = append(found, m)
			}
		}
	}
	n := 0
	catalog.DB.Mu.Lock()
	d := catalog.DB.Pd()
	have := map[string]bool{}
	for _, m := range d.Watchlist {
		have[m.ID] = true
	}
	for id := range d.Gone {
		have[id] = true // taken off on purpose here: the service may still list it, but it must not come back
	}
	for _, m := range found {
		if !have[m.ID] {
			have[m.ID] = true
			d.Watchlist = append(d.Watchlist, m)
			n++
		}
	}
	catalog.DB.LastSync = time.Now().Unix()
	catalog.DB.Save()
	catalog.DB.Mu.Unlock()
	return n, firstErr
}

// PushList sends every My List title to the connected services (the first sync after signing in).
func PushList() {
	pushRemovals()
	var movies, shows []any
	for _, m := range catalog.DB.Watchlist() {
		if !strings.HasPrefix(m.ID, "tt") {
			continue
		}
		if m.Type == "series" {
			shows = append(shows, ids(m))
		} else {
			movies = append(movies, ids(m))
		}
	}
	if len(movies)+len(shows) == 0 {
		return
	}
	if Connected(Trakt) {
		call(Trakt, "POST", "/sync/watchlist", map[string]any{"movies": movies, "shows": shows}, nil)
	}
	if Connected(Simkl) {
		tag := func(l []any) []any {
			for _, x := range l {
				x.(map[string]any)["to"] = "plantowatch"
			}
			return l
		}
		call(Simkl, "POST", "/sync/add-to-list", map[string]any{"movies": tag(movies), "shows": tag(shows)}, nil)
	}
}

// pushRemovals repeats the removals made here that a service may not have received (offline at the time, or made
// before signing in). Trakt can drop titles from its watchlist; Simkl has no such call, so for Simkl the note only
// keeps the title from coming back on this PC. Notes older than 30 days are forgotten.
func pushRemovals() {
	catalog.DB.Mu.Lock()
	off := catalog.DB.NoList
	catalog.DB.Mu.Unlock()
	if off {
		return
	}
	gone := catalog.DB.Gone()
	var stale, ids2 []string
	var list []any
	for id, at := range gone {
		if time.Since(time.Unix(at, 0)) > 30*24*time.Hour {
			stale = append(stale, id)
		} else if strings.HasPrefix(id, "tt") {
			ids2 = append(ids2, id)
			list = append(list, map[string]any{"ids": map[string]string{"imdb": id}})
		}
	}
	if len(list) > 0 && Connected(Trakt) {
		if call(Trakt, "POST", "/sync/watchlist/remove", map[string]any{"movies": list, "shows": list}, nil) == nil && !Connected(Simkl) {
			stale = append(stale, ids2...)
		}
	}
	if len(stale) > 0 {
		catalog.DB.ForgetGone(stale...)
	}
}

// Scrobble reports playback to Trakt and Simkl: action is "start" (playing: shows as "watching now"), "pause" (the
// resume point is saved) or "stop" (closed: Simkl marks it watched from 80%). Both services want one call per
// real action by the person (play, pause, close), never a timer.
func Scrobble(action string, m catalog.Mini, season, episode int, pct float64) {
	catalog.DB.Mu.Lock()
	off := catalog.DB.Pd().NoMark
	catalog.DB.Mu.Unlock()
	if off || !strings.HasPrefix(m.ID, "tt") || pct < 0 || pct > 100 {
		return
	}
	body := map[string]any{"progress": float64(int(pct*100)) / 100}
	if m.Type == "series" || season > 0 {
		body["show"] = ids(m)
		body["episode"] = map[string]any{"season": season, "number": episode}
	} else {
		body["movie"] = ids(m)
	}
	if Connected(Trakt) {
		switch {
		case action == "start":
			go call(Trakt, "POST", "/scrobble/start", body, nil)
		case pct >= 3 && pct < 90: // a resume point only makes sense in the middle
			go call(Trakt, "POST", "/scrobble/pause", body, nil)
		}
	}
	if Connected(Simkl) && (action == "start" || pct >= 1) {
		go call(Simkl, "POST", "/scrobble/"+action, body, nil)
	}
}

// NowWatching tells the services that a title started (or resumed) playing.
func NowWatching(m catalog.Mini, season, episode int, pct float64) { Scrobble("start", m, season, episode, pct) }
