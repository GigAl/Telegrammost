package app

import "testing"

func TestFavoritesPersistAndStayAccountScoped(t *testing.T) {
	dir := t.TempDir()
	s := newStorage(dir)
	if _, err := s.FavoritesFor("https://one.example\nalice", "channel1", true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FavoritesFor("https://one.example\nalice", "channel2", true); err != nil {
		t.Fatal(err)
	}
	s = newStorage(dir)
	got, err := s.FavoritesFor("https://one.example\nalice", "", false)
	if err != nil || len(got) != 2 || got[0] != "channel1" {
		t.Fatalf("favorites not restored: %v %v", got, err)
	}
	for _, identity := range []string{"https://one.example\nbob", "https://two.example\nalice"} {
		got, err = s.FavoritesFor(identity, "", false)
		if err != nil || len(got) != 0 {
			t.Fatal("favorites leaked across accounts")
		}
	}
	got, err = s.FavoritesFor("https://one.example\nalice", "channel1", false)
	if err != nil || len(got) != 1 || got[0] != "channel2" {
		t.Fatal("favorite not removed")
	}
}

func TestMembershipReadAPIPermitted(t *testing.T) {
	if !allowedMattermostRequest("GET", "users/me/teams/team123/channels/members") {
		t.Fatal("membership counters blocked")
	}
	if allowedMattermostRequest("POST", "users/me/teams/team123/channels/members") {
		t.Fatal("membership mutation permitted")
	}
}
