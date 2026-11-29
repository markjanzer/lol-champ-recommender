package crawler

import (
	"fmt"
	"os"
	"time"

	"lol-champ-recommender/db"
	"lol-champ-recommender/internal/version"
)

// patchWindow limits crawling to the current and previous patch.
type patchWindow struct {
	// Start is passed to the match list as startTime. Zero means no filter.
	Start time.Time
	// Matches older than this patch are skipped. Only set when two patches are known.
	MinMajor, MinMinor int
	HasMin             bool
}

// maxWindow caps how far back the window reaches, in case the "previous" patch
// in the data is really an old straggler (e.g. a 16.15 game next to 16.23).
// Patches are ~2 weeks apart, so this covers two patches with room to spare.
const maxWindow = 35 * 24 * time.Hour

// fallbackWindow is used when only one patch has been seen: we don't know when
// the previous patch started, so reach back about one patch.
const fallbackWindow = 14 * 24 * time.Hour

const patchWindowRefresh = 10 * time.Minute

// computePatchWindow builds the window from RecentPatchStarts rows (newest first).
func computePatchWindow(rows []db.RecentPatchStartsRow) patchWindow {
	switch len(rows) {
	case 0:
		return patchWindow{}
	case 1:
		return patchWindow{Start: rows[0].Started.Time.Add(-fallbackWindow)}
	}
	newest, previous := rows[0], rows[1]
	start := previous.Started.Time
	if earliest := newest.Started.Time.Add(-maxWindow); start.Before(earliest) {
		start = earliest
	}
	return patchWindow{
		Start:    start,
		MinMajor: int(previous.Major), MinMinor: int(previous.Minor), HasMin: true,
	}
}

// allows reports whether a match's game version is inside the window.
func (w patchWindow) allows(gameVersion string) bool {
	if !w.HasMin {
		return true
	}
	v, err := version.Parse(gameVersion)
	if err != nil {
		return true // don't drop data over an unexpected version format
	}
	if v.Major != w.MinMajor {
		return v.Major > w.MinMajor
	}
	return v.Minor >= w.MinMinor
}

// window returns the cached patch window, refreshing it every few minutes so
// a new patch is picked up without restarting.
func (c *Crawler) window() patchWindow {
	if time.Since(c.windowFetchedAt) < patchWindowRefresh {
		return c.patchWindow
	}
	rows, err := c.Queries.RecentPatchStarts(c.Ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error getting recent patches, keeping previous window: %v\n", err)
		return c.patchWindow
	}
	c.patchWindow = computePatchWindow(rows)
	c.windowFetchedAt = time.Now()
	if c.patchWindow.HasMin {
		fmt.Printf("Patch window: %d.%d+ since %s\n", c.patchWindow.MinMajor, c.patchWindow.MinMinor, c.patchWindow.Start.Format(time.DateOnly))
	}
	return c.patchWindow
}
