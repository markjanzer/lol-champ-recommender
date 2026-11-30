// Draft helper: reads champ select from the League client on this PC and shows
// our win rate and first-item stats for every pick in a local browser page.
//
// Runs on the PC that runs League (the client API is localhost-only). Build
// for Windows from anywhere with:
//
//	GOOS=windows GOARCH=amd64 go build -o draft_helper.exe ./cmd/draft_helper
//
// Flags: --stats-url, --addr, --lockfile, --no-browser, and --lcu-url /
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
	"net/http"
	"os/exec"
	"runtime"
	"sync"
	"time"

	"lol-champ-recommender/internal/draftstats"
	"lol-champ-recommender/internal/draftview"
	"lol-champ-recommender/internal/lcu"
)

//go:embed index.html
var indexHTML []byte

func main() {
	statsURL := flag.String("stats-url", "http://192.99.71.205:8080/draft_stats.json", "where to fetch our stats JSON")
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
		json.NewEncoder(w).Encode(app.state(r.Context()))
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
}

type state struct {
	// Status: "no_client", "idle" (client open, not in champ select),
	// "champ_select" or "error".
	Status  string          `json:"status"`
	Message string          `json:"message,omitempty"`
	Stats   *statsInfo      `json:"stats,omitempty"`
	View    *draftview.View `json:"view,omitempty"`
}

type statsInfo struct {
	Patch       string    `json:"patch,omitempty"`
	GeneratedAt time.Time `json:"generated_at,omitempty"`
	Matches     int64     `json:"matches,omitempty"`
	Error       string    `json:"error,omitempty"`
}

func (a *app) state(ctx context.Context) state {
	a.mu.Lock()
	stats, statsErr := a.stats, a.statsErr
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
	v := draftview.Build(session, stats)
	st.Status, st.View = "champ_select", &v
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
	httpc := &http.Client{Timeout: 20 * time.Second}
	for {
		f, err := fetchStats(httpc, url)
		a.mu.Lock()
		if err != nil {
			a.statsErr = err.Error()
			log.Printf("loading stats: %v", err)
		} else {
			a.stats, a.statsErr = draftstats.NewIndex(f), ""
			log.Printf("loaded stats for patch %s (%d champion/role rows)", f.Patch, len(f.ChampRoles))
		}
		loaded := a.stats != nil
		a.mu.Unlock()
		if loaded {
			time.Sleep(30 * time.Minute)
		} else {
			time.Sleep(time.Minute)
		}
	}
}

func fetchStats(c *http.Client, url string) (draftstats.File, error) {
	var f draftstats.File
	res, err := c.Get(url)
	if err != nil {
		return f, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return f, fmt.Errorf("%s: %s", url, res.Status)
	}
	err = json.NewDecoder(res.Body).Decode(&f)
	return f, err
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
