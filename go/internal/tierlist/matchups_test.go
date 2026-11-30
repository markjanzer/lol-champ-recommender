package tierlist

import (
	"reflect"
	"testing"
	"time"

	"lol-champ-recommender/db"
	"lol-champ-recommender/internal/draftstats"
)

func TestPoolPatches(t *testing.T) {
	versions := []string{"16.23.1.1", "16.23.2.1", "16.22.5.1", "16.20.1.1", "15.24.1.1", "junk", "16.24.1.1"}
	got, err := PoolPatches(versions, "16.23", 2)
	if err != nil || !reflect.DeepEqual(got, []string{"16.23", "16.22"}) {
		t.Errorf("got %v, %v", got, err)
	}
	got, _ = PoolPatches(versions, "16.23", 4)
	if !reflect.DeepEqual(got, []string{"16.23", "16.22", "16.20", "15.24"}) {
		t.Errorf("pool 4: %v", got)
	}
	got, _ = PoolPatches(versions, "16.23", 1)
	if !reflect.DeepEqual(got, []string{"16.23"}) {
		t.Errorf("pool 1: %v", got)
	}
	got, _ = PoolPatches([]string{"16.1.1.1", "15.24.1.1"}, "16.1", 2)
	if !reflect.DeepEqual(got, []string{"16.1", "15.24"}) {
		t.Errorf("across seasons: %v", got)
	}
}

func TestDraftMatchups(t *testing.T) {
	f := DraftMatchups([]string{"16.23", "16.22"},
		[]db.PooledChampionRoleStatsRow{
			{ChampionID: 54, TeamPosition: "TOP", Games: 600, Wins: 300},
			{ChampionID: 1, TeamPosition: "MIDDLE", Games: 400, Wins: 210},
		},
		[]db.MatchupStatsRow{
			{ChampionID: 1, TeamPosition: "MIDDLE", OtherChampionID: 54, Games: 20, Wins: 12},
			{ChampionID: 1, TeamPosition: "MIDDLE", OtherChampionID: 7, Games: 15, Wins: 5},
			{ChampionID: 99, TeamPosition: "TOP", OtherChampionID: 54, Games: 15, Wins: 5}, // no role row
		},
		[]db.DuoStatsRow{{ChampionID: 54, TeamPosition: "TOP", OtherChampionID: 1, Games: 11, Wins: 6}},
		map[int32]string{54: "Malphite", 1: "Ahri"}, 10, time.Unix(0, 0))

	if f.Matches != 100 || f.MinGames != 10 || len(f.Rows) != 2 {
		t.Fatalf("got %+v", f)
	}
	ahri, mal := f.Rows[0], f.Rows[1]
	if ahri.ChampionID != 1 || mal.ChampionID != 54 {
		t.Fatalf("rows should be sorted by champion: %+v", f.Rows)
	}
	if !reflect.DeepEqual(ahri.Vs, []draftstats.Pair{{7, 15, 5}, {54, 20, 12}}) || ahri.With != nil {
		t.Errorf("Ahri pairs: %+v", ahri)
	}
	if !reflect.DeepEqual(mal.With, []draftstats.Pair{{1, 11, 6}}) {
		t.Errorf("Malphite duos: %+v", mal.With)
	}
	ix := draftstats.NewMatchupIndex(f)
	if r, ok := ix.Vs(1, "MIDDLE", 54); !ok || r.Games != 20 || r.Wins != 12 {
		t.Errorf("index Vs: %+v %v", r, ok)
	}
	if ix.MostPlayedRole(54) != "TOP" || ix.Champion(54).Games != 600 {
		t.Errorf("index champion: %q %+v", ix.MostPlayedRole(54), ix.Champion(54))
	}
}
