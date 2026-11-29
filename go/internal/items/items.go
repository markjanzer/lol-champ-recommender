// Package items loads the Data Dragon item catalog and decides which items
// count as "completed" (legendary) for build analysis.
package items

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"lol-champ-recommender/internal/version"
)

const summonersRiftMapID = "11"

// Item is the subset of a Data Dragon item entry we care about.
type Item struct {
	Name string `json:"name"`
	Gold struct {
		Total       int  `json:"total"`
		Purchasable bool `json:"purchasable"`
	} `json:"gold"`
	Maps             map[string]bool `json:"maps"`
	From             []string        `json:"from"`
	Into             []string        `json:"into"`
	Tags             []string        `json:"tags"`
	InStore          *bool           `json:"inStore"`
	RequiredChampion string          `json:"requiredChampion"`
	RequiredAlly     string          `json:"requiredAlly"`
}

// Catalog is the item list for one Data Dragon version.
type Catalog struct {
	Version   string
	Items     map[int]Item
	completed map[int]bool
}

// Parse builds a Catalog from the contents of a Data Dragon item.json file.
func Parse(data []byte, ddragonVersion string) (*Catalog, error) {
	var raw struct {
		Data map[string]Item `json:"data"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("error unmarshalling item data: %w", err)
	}

	c := &Catalog{
		Version:   ddragonVersion,
		Items:     make(map[int]Item, len(raw.Data)),
		completed: make(map[int]bool),
	}
	for key, item := range raw.Data {
		id, err := strconv.Atoi(key)
		if err != nil {
			return nil, fmt.Errorf("invalid item id %q: %w", key, err)
		}
		c.Items[id] = item
	}
	for id := range c.Items {
		if c.computeCompleted(id) {
			c.completed[id] = true
		}
	}
	return c, nil
}

// IsCompleted reports whether the item is a finished (legendary) Summoner's Rift item.
func (c *Catalog) IsCompleted(id int) bool {
	return c.completed[id]
}

// Name returns the item's display name, or "Item <id>" if unknown.
func (c *Catalog) Name(id int) string {
	if item, ok := c.Items[id]; ok {
		return item.Name
	}
	return fmt.Sprintf("Item %d", id)
}

// inSRStore reports whether an item can be bought from the Summoner's Rift shop.
func (c *Catalog) inSRStore(id int) bool {
	item, ok := c.Items[id]
	if !ok {
		return false
	}
	if !item.Maps[summonersRiftMapID] || !item.Gold.Purchasable {
		return false
	}
	return item.InStore == nil || *item.InStore
}

func (c *Catalog) computeCompleted(id int) bool {
	item := c.Items[id]
	if !c.inSRStore(id) {
		return false
	}
	// Built from components: drops starters and basic components.
	if len(item.From) == 0 {
		return false
	}
	// Drops Doran's, support-quest upgrades and other cheap buildable items.
	if item.Gold.Total < 1600 {
		return false
	}
	for _, tag := range item.Tags {
		if tag == "Boots" || tag == "Consumable" || tag == "Trinket" {
			return false
		}
	}
	// Ornn masterworks, Kalista and Gangplank specials.
	if item.RequiredChampion != "" || item.RequiredAlly != "" {
		return false
	}
	// Still a component of something you can buy? Then it isn't finished.
	// Upgrades that aren't sold in the store (Muramana, Ornn masterworks) don't count.
	for _, into := range item.Into {
		intoID, err := strconv.Atoi(into)
		if err != nil {
			continue
		}
		if c.inSRStore(intoID) {
			return false
		}
	}
	return true
}

// DDragonVersion turns a game version like "16.23.725.1234" into the
// Data Dragon version "16.23.1".
func DDragonVersion(gameVersion string) (string, error) {
	v, err := version.Parse(gameVersion)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d.%d.1", v.Major, v.Minor), nil
}

const (
	itemURLFormat = "https://ddragon.leagueoflegends.com/cdn/%s/data/en_US/item.json"
	versionsURL   = "https://ddragon.leagueoflegends.com/api/versions.json"
)

// CatalogCache fetches and caches catalogs per Data Dragon version.
// Safe for concurrent use by the region crawlers.
type CatalogCache struct {
	mu        sync.Mutex
	byVersion map[string]*Catalog
	client    *http.Client
}

func NewCatalogCache() *CatalogCache {
	return &CatalogCache{
		byVersion: make(map[string]*Catalog),
		client:    &http.Client{Timeout: 20 * time.Second},
	}
}

// ForGameVersion returns the catalog for a match's game version. If Data Dragon
// doesn't have that patch yet, it falls back to the newest published version.
func (cc *CatalogCache) ForGameVersion(gameVersion string) (*Catalog, error) {
	ddVersion, err := DDragonVersion(gameVersion)
	if err != nil {
		return nil, err
	}

	// Holding the lock while fetching is fine: it only happens once per patch,
	// and it stops the four regions from downloading the same file at once.
	cc.mu.Lock()
	defer cc.mu.Unlock()

	if catalog, ok := cc.byVersion[ddVersion]; ok {
		return catalog, nil
	}

	catalog, err := cc.fetch(ddVersion)
	if err == errNotFound {
		latest, lerr := cc.latestVersion()
		if lerr != nil {
			return nil, fmt.Errorf("item data for %s not found and couldn't get latest version: %w", ddVersion, lerr)
		}
		fmt.Printf("Item data for %s not found, falling back to %s\n", ddVersion, latest)
		catalog, err = cc.fetch(latest)
	}
	if err != nil {
		return nil, err
	}

	cc.byVersion[ddVersion] = catalog
	return catalog, nil
}

var errNotFound = fmt.Errorf("not found")

func (cc *CatalogCache) get(url string) ([]byte, error) {
	resp, err := cc.client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	// Data Dragon returns 403 (from S3) rather than 404 for missing versions.
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusForbidden {
		return nil, errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: status %d", url, resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func (cc *CatalogCache) fetch(ddVersion string) (*Catalog, error) {
	body, err := cc.get(fmt.Sprintf(itemURLFormat, ddVersion))
	if err != nil {
		return nil, err
	}
	return Parse(body, ddVersion)
}

func (cc *CatalogCache) latestVersion() (string, error) {
	body, err := cc.get(versionsURL)
	if err != nil {
		return "", err
	}
	var versions []string
	if err := json.Unmarshal(body, &versions); err != nil {
		return "", err
	}
	if len(versions) == 0 {
		return "", fmt.Errorf("empty versions list")
	}
	return versions[0], nil
}
