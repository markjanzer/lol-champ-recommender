// Draft helper: reads champ select from the League client on this PC and shows
// our win rate and first-item stats for every pick in a local browser page,
// plus ranked pick suggestions for the local player (internal/suggest).
//
// Runs on the PC that runs League (the client API is localhost-only). Build
// for Windows from anywhere with:
//
//	GOOS=windows GOARCH=amd64 go build -o draft_helper.exe ./cmd/draft_helper
//
// Flags: --stats-url, --matchups-url, --addr, --lockfile, --no-browser, and --lcu-url /
// --lcu-password to point at a fake client for testing.
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"lol-champ-recommender/internal/draftstats"
	"lol-champ-recommender/internal/draftview"
	"lol-champ-recommender/internal/lcu"
	"lol-champ-recommender/internal/suggest"
)

//go:embed index.html
var indexHTML []byte

func main() {
	statsURL := flag.String("stats-url", "http://192.99.71.205:8080/draft_stats.json", "where to fetch our stats JSON")
	matchupsURL := flag.String("matchups-url", "http://192.99.71.205:8080/draft_matchups.json", "where to fetch our matchup/duo JSON (pick suggestions)")
	addr := flag.String("addr", "127.0.0.1:7878", "address for the local page")
	lockfile := flag.String("lockfile", "", "path to League's lockfile, if the client isn't found automatically")
	lcuURL := flag.String("lcu-url", "", "override the client API base URL (testing)")
	lcuPassword := flag.String("lcu-password", "", "password for --lcu-url")
	noBrowser := flag.Bool("no-browser", false, "don't open the page in a browser on start")
	flag.Parse()

	app := &app{lockfile: *lockfile}
	if *lcuURL != "" {
		c := lcu.NewClient(lcu.Creds{Password: *lcuPassword})
		c.BaseURL = *lcuURL
		app.fixed = c
	}
	go app.loadStats(*statsURL)
	go app.loadMatchups(*matchupsURL)

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// ?role= is the role the page asked suggestions for ("" = automatic).
		json.NewEncoder(w).Encode(app.state(r.Context(), draftview.Role(r.URL.Query().Get("role"))))
	})

	url := "http://" + *addr + "/"
	log.Printf("Draft helper running at %s (Ctrl+C to quit)", url)
	if !*noBrowser {
		go openBrowser(url)
	}
	log.Fatal(http.ListenAndServe(*addr, mux))
}

type app struct {
	lockfile string
	fixed    *lcu.Client // set by --lcu-url; never re-discovered

	mu         sync.Mutex
	client     *lcu.Client
	lastLookup time.Time // last failed client lookup; lookups run PowerShell, so throttle them
	stats      *draftstats.Index
	statsErr   string
	matchups   *draftstats.MatchupIndex
	matchErr   string
}

type state struct {
	// Status: "no_client", "idle" (client open, not in champ select),
	// "champ_select" or "error".
	Status  string          `json:"status"`
	Message string          `json:"message,omitempty"`
	Stats   *statsInfo      `json:"stats,omitempty"`
	View    *draftview.View `json:"view,omitempty"`
	// Suggest is the pick suggestions section; nil outside champ select.
	Suggest *suggestInfo `json:"suggest,omitempty"`
}

type suggestInfo struct {
	suggest.Result
	Patches []string `json:"patches,omitempty"`
	Matches int64    `json:"matches,omitempty"`
	Error   string   `json:"error,omitempty"` // matchup file not loaded
}

type statsInfo struct {
	Patch       string    `json:"patch,omitempty"`
	GeneratedAt time.Time `json:"generated_at,omitempty"`
	Matches     int64     `json:"matches,omitempty"`
	Error       string    `json:"error,omitempty"`
}

func (a *app) state(ctx context.Context, chosenRole string) state {
	a.mu.Lock()
	stats, statsErr := a.stats, a.statsErr
	matchups, matchErr := a.matchups, a.matchErr
	a.mu.Unlock()

	st := state{Stats: &statsInfo{Error: statsErr}}
	if stats != nil {
		st.Stats.Patch, st.Stats.GeneratedAt, st.Stats.Matches = stats.File.Patch, stats.File.GeneratedAt, stats.File.Matches
	}

	c, err := a.lcuClient()
	if err != nil {
		st.Status = "no_client"
		return st
	}
	session, err := c.Session(ctx)
	if err != nil {
		// The client restarted or closed: forget the credentials.
		a.mu.Lock()
		a.client = nil
		a.mu.Unlock()
		st.Status, st.Message = "error", err.Error()
		if errors.Is(err, context.Canceled) {
			st.Message = ""
		}
		return st
	}
	if session == nil {
		st.Status = "idle"
		return st
	}
	v := draftview.Build(session, stats, matchups)
	st.Status, st.View = "champ_select", &v
	st.Suggest = &suggestInfo{
		Result: suggest.ForSession(session, matchups, stats, chosenRole, 10, suggest.DefaultOptions),
		Error:  matchErr,
	}
	if matchups != nil {
		st.Suggest.Patches, st.Suggest.Matches = matchups.File.Patches, matchups.File.Matches
	}
	return st
}

func (a *app) lcuClient() (*lcu.Client, error) {
	if a.fixed != nil {
		return a.fixed, nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.client != nil {
		return a.client, nil
	}
	if time.Since(a.lastLookup) < 3*time.Second {
		return nil, lcu.ErrClientNotFound
	}
	creds, err := lcu.FindCreds(a.lockfile)
	if err != nil {
		a.lastLookup = time.Now()
		return nil, err
	}
	a.client = lcu.NewClient(creds)
	return a.client, nil
}

// loadStats fetches the stats now and every 30 minutes (every minute until
// the first success).
func (a *app) loadStats(url string) {
	poll(url, func(f draftstats.File, err error) bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		if err != nil {
			a.statsErr = err.Error()
			log.Printf("loading stats: %v", err)
		} else {
			a.stats, a.statsErr = draftstats.NewIndex(f), ""
			log.Printf("loaded stats for patch %s (%d champion/role rows)", f.Patch, len(f.ChampRoles))
		}
		return a.stats != nil
	})
}

// loadMatchups is loadStats for the matchup/duo file. Each file works without
// the other: without matchups there are no suggestions.
func (a *app) loadMatchups(url string) {
	poll(url, func(f draftstats.Matchups, err error) bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		if err != nil {
			a.matchErr = err.Error()
			log.Printf("loading matchups: %v", err)
		} else {
			a.matchups, a.matchErr = draftstats.NewMatchupIndex(f), ""
			log.Printf("loaded matchups for patches %v (%d champion/role rows)", f.Patches, len(f.Rows))
		}
		return a.matchups != nil
	})
}

// poll fetches url now and then every 30 minutes, or every minute while
// handle reports nothing loaded yet.
func poll[T any](url string, handle func(T, error) bool) {
	httpc := &http.Client{
		Timeout: 60 * time.Second,
		// A firewalled port just hangs; fail fast so the fallback gets a turn.
		Transport: &http.Transport{DialContext: (&net.Dialer{Timeout: 5 * time.Second}).DialContext},
	}
	for {
		var v T
		err := fetchJSON(httpc, url, &v)
		if err != nil {
			if alt := fallbackURL(url); alt != "" {
				var w T
				if altErr := fetchJSON(httpc, alt, &w); altErr == nil {
					v, err = w, nil
				}
			}
		}
		if handle(v, err) {
			time.Sleep(30 * time.Minute)
		} else {
			time.Sleep(time.Minute)
		}
	}
}

// fallbackURL swaps the VPS's public address for its Tailscale address. Port
// 8080 isn't reachable from the internet (the VPS firewall blocks it), so a PC
// on the tailnet gets the stats this way. Returns "" if there's no fallback.
func fallbackURL(url string) string {
	const public, tailnet = "//192.99.71.205:8080/", "//100.106.115.1:8080/"
	if !strings.Contains(url, public) {
		return ""
	}
	return strings.Replace(url, public, tailnet, 1)
}

func fetchJSON(c *http.Client, url string, v any) error {
	res, err := c.Get(url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, res.Status)
	}
	return json.NewDecoder(res.Body).Decode(v)
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		log.Printf("open %s in a browser (couldn't open it: %v)", url, err)
	}
}
