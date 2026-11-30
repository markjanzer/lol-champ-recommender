package tierlist

import (
	"bytes"
	"html"
	"reflect"
	"strings"
	"testing"
	"time"

	"lol-champ-recommender/db"
)

func TestReadoutPatches(t *testing.T) {
	rows := []db.ParticipantGameVersionsRow{
		{GameVersion: "16.24.730.1", Matches: 1500},
		{GameVersion: "16.24.731.2", Matches: 500},
		{GameVersion: "16.23.725.1", Matches: 60000},
		{GameVersion: "16.8.700.1", Matches: 8}, // straggler
	}
	versions := make([]string, len(rows))
	for i, r := range rows {
		versions[i] = r.GameVersion
	}
	counts := PatchMatches(rows)
	if counts["16.24"] != 2000 || counts["16.23"] != 60000 {
		t.Fatalf("PatchMatches = %v", counts)
	}

	cases := []struct {
		name      string
		patch     string
		n         int
		poolBelow int64
		want      []string
	}{
		{"new patch under threshold pools the previous one", "16.24", 0, 20000, []string{"16.24", "16.23"}},
		{"new patch over threshold stands alone", "16.24", 0, 2000, []string{"16.24"}},
		{"forced one patch", "16.24", 1, 20000, []string{"16.24"}},
		{"forced three patches", "16.24", 3, 20000, []string{"16.24", "16.23", "16.8"}},
	}
	for _, c := range cases {
		got, err := ReadoutPatches(versions, counts, c.patch, c.n, c.poolBelow)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestHeaderNamesPatches(t *testing.T) {
	r := Report{Patch: "16.24", Patches: []string{"16.24", "16.23"}, PoolNote: "Patch 16.24 only has ~2000 matches so far"}
	var buf bytes.Buffer
	if err := RenderHTML(&buf, r); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Patches 16.24 + 16.23 ·", "only has ~2000 matches"} {
		if !strings.Contains(html.UnescapeString(buf.String()), want) {
			t.Errorf("page is missing %q", want)
		}
	}

	r = Report{Patch: "16.23"}
	buf.Reset()
	if err := RenderHTML(&buf, r); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "Patch 16.23 ·") {
		t.Error("single-patch header should read \"Patch 16.23\"")
	}
	if f := DraftStats(Report{Patch: "16.24", Patches: []string{"16.24", "16.23"}}, nil, time.Unix(0, 0)); f.Patch != "16.24 + 16.23" || len(f.Patches) != 2 {
		t.Errorf("draft stats patch = %q %v", f.Patch, f.Patches)
	}
}
