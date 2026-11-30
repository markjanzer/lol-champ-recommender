// Package lcu reads the League client's local API (the "LCU"): a localhost
// HTTPS server with basic auth that the client exposes while it runs.
//
// The port and password come from the LeagueClientUx process's command line
// (--app-port, --remoting-auth-token) or from the lockfile in the League
// install folder. The client uses a self-signed certificate, so TLS
// verification is skipped; the connection never leaves 127.0.0.1.
package lcu

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// ErrClientNotFound means the League client doesn't seem to be running.
var ErrClientNotFound = errors.New("league client not found")

type Creds struct {
	Port     int
	Password string
}

var (
	portRe  = regexp.MustCompile(`--app-port=([0-9]+)`)
	tokenRe = regexp.MustCompile(`--remoting-auth-token=([a-zA-Z0-9_-]+)`)
)

// ParseCommandLine pulls credentials from a LeagueClientUx command line.
func ParseCommandLine(cmdline string) (Creds, bool) {
	p := portRe.FindStringSubmatch(cmdline)
	t := tokenRe.FindStringSubmatch(cmdline)
	if p == nil || t == nil {
		return Creds{}, false
	}
	port, err := strconv.Atoi(p[1])
	if err != nil {
		return Creds{}, false
	}
	return Creds{Port: port, Password: t[1]}, true
}

// ParseLockfile parses "LeagueClient:<pid>:<port>:<password>:https".
func ParseLockfile(content string) (Creds, bool) {
	parts := strings.Split(strings.TrimSpace(content), ":")
	if len(parts) != 5 {
		return Creds{}, false
	}
	port, err := strconv.Atoi(parts[2])
	if err != nil || parts[3] == "" {
		return Creds{}, false
	}
	return Creds{Port: port, Password: parts[3]}, true
}

// DefaultLockfiles are the usual install locations.
var DefaultLockfiles = []string{
	`C:\Riot Games\League of Legends\lockfile`,
	`D:\Riot Games\League of Legends\lockfile`,
	"/Applications/League of Legends.app/Contents/LoL/lockfile",
}

// FindCreds locates a running client. It tries the process command line
// first (works for any install folder), then lockfile, then DefaultLockfiles.
func FindCreds(lockfile string) (Creds, error) {
	if out, err := processCommandLine(); err == nil {
		if c, ok := ParseCommandLine(out); ok {
			return c, nil
		}
	}
	paths := DefaultLockfiles
	if lockfile != "" {
		paths = append([]string{lockfile}, paths...)
	}
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if c, ok := ParseLockfile(string(b)); ok {
			return c, nil
		}
	}
	return Creds{}, ErrClientNotFound
}

func processCommandLine() (string, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("powershell", "-NoProfile", "-Command",
			`Get-CimInstance -Query "SELECT CommandLine FROM Win32_Process WHERE Name LIKE 'LeagueClientUx.exe'" | Select-Object -ExpandProperty CommandLine`)
	} else {
		cmd = exec.Command("sh", "-c", "ps axww -o args | grep -F 'LeagueClientUx ' | grep -v grep | head -n 1")
	}
	hideWindow(cmd)
	out, err := cmd.Output()
	return string(out), err
}

// Client talks to one running client. Call FindCreds again if requests start
// failing: the port and password change every time the client restarts.
type Client struct {
	BaseURL  string // https://127.0.0.1:<port>
	Password string
	HTTP     *http.Client
}

func NewClient(c Creds) *Client {
	return &Client{
		BaseURL:  fmt.Sprintf("https://127.0.0.1:%d", c.Port),
		Password: c.Password,
		HTTP: &http.Client{
			Timeout: 3 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
			},
		},
	}
}

// Session returns the current champ select, or nil when not in one.
func (c *Client) Session(ctx context.Context) (*Session, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/lol-champ-select/v1/session", nil)
	if err != nil {
		return nil, err
	}
	req.SetBasicAuth("riot", c.Password)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	switch {
	// 404 outside champ select; 403 has been seen there too.
	case res.StatusCode == http.StatusNotFound, res.StatusCode == http.StatusForbidden:
		return nil, nil
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("lcu: %s: %.200s", res.Status, body)
	}
	var s Session
	if err := json.Unmarshal(body, &s); err != nil {
		return nil, fmt.Errorf("lcu: decoding session: %w", err)
	}
	return &s, nil
}

// Session is the part of /lol-champ-select/v1/session we use.
type Session struct {
	LocalPlayerCellID int        `json:"localPlayerCellId"`
	MyTeam            []Member   `json:"myTeam"`
	TheirTeam         []Member   `json:"theirTeam"`
	Actions           [][]Action `json:"actions"`
	Timer             struct {
		Phase string `json:"phase"`
	} `json:"timer"`
}

type Member struct {
	CellID             int    `json:"cellId"`
	ChampionID         int32  `json:"championId"`
	ChampionPickIntent int32  `json:"championPickIntent"` // hover, allies only
	AssignedPosition   string `json:"assignedPosition"`   // "top", "jungle", "middle", "bottom", "utility" or ""
}

type Action struct {
	ActorCellID  int    `json:"actorCellId"`
	ChampionID   int32  `json:"championId"`
	Completed    bool   `json:"completed"`
	IsInProgress bool   `json:"isInProgress"`
	Type         string `json:"type"` // "pick", "ban", ...
}
