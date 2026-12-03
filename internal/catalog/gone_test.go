package catalog

import "testing"

func TestListRemovalIsRemembered(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir()) // Save() writes data.json: keep it away from the real one
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	s := &Store{Profiles: []string{"Main"}, Profile: "Main", Data: map[string]*ProfileData{}}
	m := Mini{ID: "tt1", Type: "movie", Name: "A"}
	s.Pd().Watchlist = []Mini{m}
	if _, ok := s.RemoveFromList("tt1"); !ok {
		t.Fatal("not removed")
	}
	if _, ok := s.Gone()["tt1"]; !ok {
		t.Fatal("removal not remembered")
	}
	if !s.ToggleList(m) {
		t.Fatal("not added back")
	}
	if _, ok := s.Gone()["tt1"]; ok {
		t.Fatal("note kept after adding again")
	}
}
