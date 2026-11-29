package items

import (
	"os"
	"testing"
)

// A trimmed item.json covering each completed-item rule.
const fixture = `{"data": {
  "1036": {"name": "Long Sword", "gold": {"total": 350, "purchasable": true}, "maps": {"11": true}, "into": ["3004"], "tags": ["Damage"]},
  "3070": {"name": "Tear of the Goddess", "gold": {"total": 400, "purchasable": true}, "maps": {"11": true}, "into": ["3004"], "tags": ["Mana"]},
  "3004": {"name": "Manamune", "gold": {"total": 2900, "purchasable": true}, "maps": {"11": true}, "from": ["3070", "1036"], "into": ["3042"], "tags": ["Damage"]},
  "3042": {"name": "Muramana", "gold": {"total": 2900, "purchasable": false}, "maps": {"11": true}, "from": ["3004"], "inStore": false},
  "2510": {"name": "Dusk and Dawn", "gold": {"total": 3100, "purchasable": true}, "maps": {"11": true}, "from": ["1036"], "into": ["7099"]},
  "7099": {"name": "Masterwork", "gold": {"total": 3100, "purchasable": false}, "maps": {"11": true}, "from": ["2510"], "requiredAlly": "Ornn"},
  "1055": {"name": "Doran's Blade", "gold": {"total": 450, "purchasable": true}, "maps": {"11": true}},
  "3865": {"name": "World Atlas", "gold": {"total": 400, "purchasable": true}, "maps": {"11": true}, "into": ["3866"]},
  "3867": {"name": "Support Upgrade", "gold": {"total": 400, "purchasable": true}, "maps": {"11": true}, "from": ["3866"]},
  "3006": {"name": "Berserker's Greaves", "gold": {"total": 1100, "purchasable": true}, "maps": {"11": true}, "from": ["1001"], "tags": ["Boots"]},
  "3009": {"name": "Pricey Boots", "gold": {"total": 1800, "purchasable": true}, "maps": {"11": true}, "from": ["1001"], "tags": ["Boots"]},
  "3600": {"name": "Kalista Thing", "gold": {"total": 2000, "purchasable": true}, "maps": {"11": true}, "from": ["1036"], "requiredChampion": "Kalista"},
  "773004": {"name": "Arena Manamune", "gold": {"total": 2900, "purchasable": true}, "maps": {"11": false, "30": true}, "from": ["1036"]},
  "3001": {"name": "Hidden Item", "gold": {"total": 2900, "purchasable": true}, "maps": {"11": true}, "from": ["1036"], "inStore": false}
}}`

func TestIsCompleted(t *testing.T) {
	c, err := Parse([]byte(fixture), "test")
	if err != nil {
		t.Fatal(err)
	}
	cases := map[int]bool{
		1036:   false, // component
		3070:   false, // component
		3004:   true,  // upgrades into Muramana, which isn't purchasable
		3042:   false, // not purchasable
		2510:   true,  // Ornn upgrade isn't purchasable
		7099:   false, // masterwork
		1055:   false, // starter
		3865:   false, // support item
		3867:   false, // cheap support upgrade
		3006:   false, // boots
		3009:   false, // boots, even if expensive
		3600:   false, // champion-specific
		773004: false, // not on Summoner's Rift
		3001:   false, // not in store
		999999: false, // unknown
	}
	for id, want := range cases {
		if got := c.IsCompleted(id); got != want {
			t.Errorf("IsCompleted(%d %s) = %v, want %v", id, c.Name(id), got, want)
		}
	}
}

func TestDDragonVersion(t *testing.T) {
	got, err := DDragonVersion("16.23.725.1234")
	if err != nil || got != "16.23.1" {
		t.Fatalf("DDragonVersion = %q, %v", got, err)
	}
	if _, err := DDragonVersion("garbage"); err == nil {
		t.Fatal("expected error for bad version")
	}
}

// Spot-check against real Data Dragon data. Run with ITEMS_LIVE=1 go test ./internal/items
func TestLiveCatalog(t *testing.T) {
	if os.Getenv("ITEMS_LIVE") == "" {
		t.Skip("set ITEMS_LIVE=1 to hit Data Dragon")
	}
	cache := NewCatalogCache()
	latest, err := cache.latestVersion()
	if err != nil {
		t.Fatal(err)
	}
	c, err := cache.fetch(latest)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Data Dragon %s", c.Version)

	want := map[string]bool{
		"Dusk and Dawn": true, "Malignance": true, "Sunfire Aegis": true, "Heartsteel": true, "Manamune": true,
		"Long Sword": false, "Doran's Blade": false, "World Atlas": false, "Berserker's Greaves": false,
	}
	for name, wantCompleted := range want {
		found := false
		for id, item := range c.Items {
			// Only check the standard Summoner's Rift IDs (4 digits).
			if item.Name != name || id >= 10000 {
				continue
			}
			found = true
			if c.IsCompleted(id) != wantCompleted {
				t.Errorf("%s (%d): IsCompleted = %v, want %v", name, id, !wantCompleted, wantCompleted)
			}
		}
		if !found {
			t.Errorf("%s not found", name)
		}
	}
}
