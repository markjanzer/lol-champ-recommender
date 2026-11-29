package crawler

import (
	"testing"
	"time"

	"lol-champ-recommender/db"

	"github.com/jackc/pgx/v5/pgtype"
)

func row(major, minor int32, started time.Time) db.RecentPatchStartsRow {
	return db.RecentPatchStartsRow{Major: major, Minor: minor, Started: pgtype.Timestamp{Time: started, Valid: true}}
}

func TestComputePatchWindow(t *testing.T) {
	now := time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC)

	if w := computePatchWindow(nil); !w.Start.IsZero() || w.HasMin {
		t.Errorf("no data: %+v, want no filter", w)
	}

	w := computePatchWindow([]db.RecentPatchStartsRow{row(16, 23, now)})
	if !w.Start.Equal(now.Add(-fallbackWindow)) || w.HasMin {
		t.Errorf("one patch: %+v", w)
	}

	prevStart := now.Add(-14 * 24 * time.Hour)
	w = computePatchWindow([]db.RecentPatchStartsRow{row(16, 23, now), row(16, 22, prevStart)})
	if !w.Start.Equal(prevStart) || !w.HasMin || w.MinMajor != 16 || w.MinMinor != 22 {
		t.Errorf("two patches: %+v", w)
	}

	// An old straggler as the "previous" patch is capped to maxWindow.
	w = computePatchWindow([]db.RecentPatchStartsRow{row(16, 23, now), row(16, 15, now.Add(-120*24*time.Hour))})
	if !w.Start.Equal(now.Add(-maxWindow)) {
		t.Errorf("straggler: start %s, want %s", w.Start, now.Add(-maxWindow))
	}
}

func TestPatchWindowAllows(t *testing.T) {
	w := patchWindow{MinMajor: 16, MinMinor: 22, HasMin: true}
	cases := map[string]bool{
		"16.23.841.8428": true,
		"16.22.1.1":      true,
		"16.21.9.9":      false,
		"15.24.1.1":      false,
		"17.1.1.1":       true,
		"garbage":        true,
	}
	for v, want := range cases {
		if got := w.allows(v); got != want {
			t.Errorf("allows(%s) = %v, want %v", v, got, want)
		}
	}
	if !(patchWindow{}).allows("10.1.1.1") {
		t.Error("empty window should allow everything")
	}
}
