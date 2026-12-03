package track

import (
	"fmt"
	"movio/internal/catalog"
	"sort"
	"sync"
	"time"
)

// Soon is an episode that is about to air (Trakt's calendar for the shows you follow).
type Soon struct {
	Mini    catalog.Mini
	Season  int
	Episode int
	At      time.Time
}

// Stats are the lifetime totals Trakt keeps for the account.
type Stats struct {
	Movies, Episodes int
	Minutes          int
	Rated            int
}

// Hours is the total watch time in whole hours.
func (s Stats) Hours() int { return s.Minutes / 60 }

var personal struct {
	mu    sync.Mutex
	at    time.Time
	recs  []catalog.Mini
	soon  []Soon
	stats Stats
	ok    bool
}

// Recommended is what Trakt suggests for this account (empty when not signed in to Trakt).
func Recommended() []catalog.Mini {
	personal.mu.Lock()
	defer personal.mu.Unlock()
	return append([]catalog.Mini(nil), personal.recs...)
}

// Upcoming lists the next episodes of the shows you follow, soonest first.
func Upcoming() []Soon {
	personal.mu.Lock()
	defer personal.mu.Unlock()
	return append([]Soon(nil), personal.soon...)
}

// MyStats returns the Trakt totals and whether they are known yet.
func MyStats() (Stats, bool) {
	personal.mu.Lock()
	defer personal.mu.Unlock()
	return personal.stats, personal.ok
}

// RefreshPersonal reloads recommendations, the calendar and the totals. It does nothing for 30 minutes after a
// successful run unless force is set. It reports whether anything changed.
func RefreshPersonal(force bool) bool {
	personal.mu.Lock()
	fresh := time.Since(personal.at) < 30*time.Minute
	personal.mu.Unlock()
	if !Connected(Trakt) {
		personal.mu.Lock()
		changed := personal.ok || len(personal.recs) > 0 || len(personal.soon) > 0
		personal.recs, personal.soon, personal.stats, personal.ok = nil, nil, Stats{}, false
		personal.mu.Unlock()
		return changed
	}
	if fresh && !force {
		return false
	}
	var recs []catalog.Mini
	var movies, shows []entry
	call(Trakt, "GET", "/recommendations/movies?limit=20&ignore_collected=true", nil, &movies)
	call(Trakt, "GET", "/recommendations/shows?limit=20&ignore_collected=true", nil, &shows)
	// films and series alternate so the row is mixed
	for i := 0; i < len(movies) || i < len(shows); i++ {
		if i < len(shows) {
			if m, ok := shows[i].mini("series"); ok {
				recs = append(recs, m)
			}
		}
		if i < len(movies) {
			if m, ok := movies[i].mini("movie"); ok {
				recs = append(recs, m)
			}
		}
	}

	var cal []struct {
		First   string `json:"first_aired"`
		Episode struct {
			Season int `json:"season"`
			Number int `json:"number"`
		} `json:"episode"`
		Show entry `json:"show"`
	}
	var soon []Soon
	day := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	if call(Trakt, "GET", "/calendars/my/shows/"+day+"/21", nil, &cal) == nil {
		for _, c := range cal {
			t, err := time.Parse(time.RFC3339, c.First)
			if err != nil || t.Before(time.Now().Add(-6*time.Hour)) {
				continue
			}
			if m, ok := c.Show.mini("series"); ok {
				soon = append(soon, Soon{m, c.Episode.Season, c.Episode.Number, t.Local()})
			}
		}
		sort.Slice(soon, func(i, j int) bool { return soon[i].At.Before(soon[j].At) })
	}

	var st struct {
		Movies struct {
			Watched int `json:"watched"`
			Minutes int `json:"minutes"`
		} `json:"movies"`
		Episodes struct {
			Watched int `json:"watched"`
			Minutes int `json:"minutes"`
		} `json:"episodes"`
		Ratings struct {
			Total int `json:"total"`
		} `json:"ratings"`
	}
	got := call(Trakt, "GET", "/users/me/stats", nil, &st) == nil

	personal.mu.Lock()
	personal.at = time.Now()
	personal.recs, personal.soon = recs, soon
	if got {
		personal.stats = Stats{st.Movies.Watched, st.Episodes.Watched, st.Movies.Minutes + st.Episodes.Minutes, st.Ratings.Total}
		personal.ok = true
	}
	personal.mu.Unlock()
	return true
}

// When words an air time the way people say it: "Today 9:00 PM", "Tomorrow 8:30 PM", "Thu 9:00 PM", "12 Dec".
func (s Soon) When() string {
	now := time.Now()
	d := time.Date(s.At.Year(), s.At.Month(), s.At.Day(), 0, 0, 0, 0, now.Location()).Sub(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())).Hours() / 24
	clock := s.At.Format("3:04 PM")
	switch {
	case d < 1:
		return "Today " + clock
	case d < 2:
		return "Tomorrow " + clock
	case d < 7:
		return s.At.Format("Mon") + " " + clock
	}
	return s.At.Format("2 Jan")
}

// Label is "S2 · E5 · Thu 9:00 PM".
func (s Soon) Label() string {
	return fmt.Sprintf("S%d · E%d · %s", s.Season, s.Episode, s.When())
}
