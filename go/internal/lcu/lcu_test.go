package lcu

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseCommandLine(t *testing.T) {
	cmd := `"C:/Riot Games/League of Legends/LeagueClientUx.exe" "--riotclient-auth-token=abc" "--app-port=51234" "--remoting-auth-token=Xy_z-09" "--region=EUNE"`
	c, ok := ParseCommandLine(cmd)
	if !ok || c.Port != 51234 || c.Password != "Xy_z-09" {
		t.Fatalf("got %+v %v", c, ok)
	}
	if _, ok := ParseCommandLine("no league here"); ok {
		t.Fatal("expected no match")
	}
}

func TestParseLockfile(t *testing.T) {
	c, ok := ParseLockfile("LeagueClient:1234:51234:s3cret:https\r\n")
	if !ok || c.Port != 51234 || c.Password != "s3cret" {
		t.Fatalf("got %+v %v", c, ok)
	}
	for _, bad := range []string{"", "LeagueClient:1:x:p:https", "a:b:c"} {
		if _, ok := ParseLockfile(bad); ok {
			t.Errorf("ParseLockfile(%q) should fail", bad)
		}
	}
}

func fakeClient(t *testing.T, h http.HandlerFunc) *Client {
	srv := httptest.NewTLSServer(h)
	t.Cleanup(srv.Close)
	c := NewClient(Creds{Password: "pw"})
	c.BaseURL = srv.URL // self-signed, like the real client
	return c
}

func TestSession(t *testing.T) {
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) {
		if u, p, _ := r.BasicAuth(); u != "riot" || p != "pw" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/lol-champ-select/v1/session" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"localPlayerCellId":2,"myTeam":[{"cellId":2,"championId":54,"assignedPosition":"jungle"}],"timer":{"phase":"FINALIZATION"}}`))
	})
	s, err := c.Session(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s == nil || s.LocalPlayerCellID != 2 || s.MyTeam[0].ChampionID != 54 || s.Timer.Phase != "FINALIZATION" {
		t.Fatalf("got %+v", s)
	}
}

func TestSessionNotInChampSelect(t *testing.T) {
	for _, code := range []int{http.StatusNotFound, http.StatusForbidden} {
		c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(code) })
		s, err := c.Session(context.Background())
		if err != nil || s != nil {
			t.Errorf("status %d: got %+v, %v; want nil, nil", code, s, err)
		}
	}
}

func TestSessionError(t *testing.T) {
	c := fakeClient(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnauthorized) })
	if _, err := c.Session(context.Background()); err == nil {
		t.Fatal("expected error on 401")
	}
}
