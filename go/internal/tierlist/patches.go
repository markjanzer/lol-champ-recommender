package tierlist

import (
	"fmt"
	"strings"

	"lol-champ-recommender/db"
	"lol-champ-recommender/internal/version"
)

// PatchMatches sums matches per patch ("16.23") from per-version counts.
func PatchMatches(rows []db.ParticipantGameVersionsRow) map[string]int64 {
	out := map[string]int64{}
	for _, r := range rows {
		v, err := version.Parse(r.GameVersion)
		if err != nil {
			continue
		}
		out[fmt.Sprintf("%d.%d", v.Major, v.Minor)] += r.Matches
	}
	return out
}

// ReadoutPatches picks the patches the readout covers, newest first.
//
// With n > 0 it pools patch and the n-1 patches before it that have data,
// like the matchup file. With n == 0 it decides by itself: patch alone once
// it has poolBelow matches, otherwise patch plus the one before it, so the
// page isn't nearly empty right after a patch.
func ReadoutPatches(versions []string, counts map[string]int64, patch string, n int, poolBelow int64) ([]string, error) {
	if n <= 0 {
		n = 1
		if counts[patch] < poolBelow {
			n = 2
		}
	}
	return PoolPatches(versions, patch, n)
}

// JoinPatches joins patches for display, e.g. "16.24 + 16.23".
func JoinPatches(patches []string) string {
	return strings.Join(patches, " + ")
}

// PatchLabel is the patches the report covers, e.g. "16.24 + 16.23".
func (r Report) PatchLabel() string {
	if len(r.Patches) == 0 {
		return r.Patch
	}
	return JoinPatches(r.Patches)
}
