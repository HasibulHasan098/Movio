package catalog

import (
	"encoding/json"
	"testing"
)

func TestLinksPersist(t *testing.T) {
	s := &Store{}
	s.Trakt = Link{Access: "a", Refresh: "r", User: "u"}
	s.Simkl = Link{Access: "b"}
	b, _ := json.Marshal(s)
	var o Store
	if err := json.Unmarshal(b, &o); err != nil || o.Trakt.Access != "a" || o.Trakt.Refresh != "r" || o.Simkl.Access != "b" {
		t.Fatalf("logins lost: %s", b)
	}
}
