package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	baseURL = "https://%s.api.riotgames.com"
)

type RiotClient struct {
	apiKey     string
	Region     string
	client     *http.Client
	limiter    *rate.Limiter
	ctx        context.Context
	mu         sync.Mutex
	retryAfter time.Time
}

func NewRiotClient(apiKey, region string, ctx context.Context) (*RiotClient, error) {
	if apiKey == "" {
		return nil, fmt.Errorf("API key is required")
	}
	return &RiotClient{
		apiKey: apiKey,
		Region: region,
		ctx:    ctx,
		client: &http.Client{
			Timeout: time.Second * 10,
		},
		limiter: rate.NewLimiter(rate.Every(2*time.Minute/100), 1),
	}, nil
}

const maxAttempts = 3

// errRetryable marks failures worth retrying: rate limits and Riot server errors.
var errRetryable = errors.New("retryable")

// request GETs a Riot API URL, retrying rate limits (429) and server errors (5xx)
// a few times so a transient failure doesn't lose data.
func (c *RiotClient) request(url string) ([]byte, error) {
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		body, err := c.requestOnce(url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !errors.Is(err, errRetryable) {
			return nil, err
		}
	}
	return nil, fmt.Errorf("giving up after %d attempts: %w", maxAttempts, lastErr)
}

func (c *RiotClient) requestOnce(url string) ([]byte, error) {
	// Honor a Retry-After from an earlier 429 (shared across this region's requests).
	c.mu.Lock()
	sleepDur := time.Until(c.retryAfter)
	c.mu.Unlock()
	if sleepDur > 0 {
		select {
		case <-c.ctx.Done():
			return nil, c.ctx.Err()
		case <-time.After(sleepDur):
		}
	}

	if err := c.limiter.Wait(c.ctx); err != nil {
		return nil, fmt.Errorf("rate limiter error: %w", err)
	}

	req, err := http.NewRequestWithContext(c.ctx, "GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("error creating request: %w", err)
	}

	req.Header.Set("X-Riot-Token", c.apiKey)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error making request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("error reading response body: %w", err)
	}

	if resp.StatusCode == http.StatusTooManyRequests {
		c.mu.Lock()
		if seconds, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil {
			c.retryAfter = time.Now().Add(time.Duration(seconds) * time.Second)
		} else {
			c.retryAfter = time.Now().Add(10 * time.Second)
		}
		retryAfter := c.retryAfter
		c.mu.Unlock()
		return nil, fmt.Errorf("rate limited, retry after %s: %w", retryAfter.Format(time.TimeOnly), errRetryable)
	}

	if resp.StatusCode >= 500 {
		c.mu.Lock()
		c.retryAfter = time.Now().Add(5 * time.Second)
		c.mu.Unlock()
		return nil, fmt.Errorf("server error %d: %w", resp.StatusCode, errRetryable)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API request failed with status code: %d, body: %s", resp.StatusCode, string(body))
	}

	return body, nil
}

// RecentMatches returns ranked match IDs for a player, newest first.
// startTime (epoch seconds) limits results to games after it; 0 means no limit.
func (c *RiotClient) RecentMatches(puuid string, count int, startTime int64) ([]byte, error) {
	match_type := "ranked"
	url := fmt.Sprintf("%s/lol/match/v5/matches/by-puuid/%s/ids?count=%d&type=%s",
		fmt.Sprintf(baseURL, c.Region), puuid, count, match_type)
	if startTime > 0 {
		url += fmt.Sprintf("&startTime=%d", startTime)
	}

	body, err := c.request(url)
	if err != nil {
		return nil, fmt.Errorf("error making request: %w", err)
	}

	return body, nil
}

func (c *RiotClient) MatchDetails(matchID string) ([]byte, error) {
	url := fmt.Sprintf("%s/lol/match/v5/matches/%s",
		fmt.Sprintf(baseURL, c.Region), matchID)

	body, err := c.request(url)
	if err != nil {
		return nil, fmt.Errorf("error making request: %w", err)
	}

	return body, nil
}

func (c *RiotClient) MatchTimeline(matchID string) ([]byte, error) {
	url := fmt.Sprintf("%s/lol/match/v5/matches/%s/timeline",
		fmt.Sprintf(baseURL, c.Region), matchID)

	body, err := c.request(url)
	if err != nil {
		return nil, fmt.Errorf("error making request: %w", err)
	}

	return body, nil
}

// AccountByRiotID looks up an account by Riot ID. gameName and tagLine must be path-escaped.
func (c *RiotClient) AccountByRiotID(gameName, tagLine string) ([]byte, error) {
	url := fmt.Sprintf("%s/riot/account/v1/accounts/by-riot-id/%s/%s",
		fmt.Sprintf(baseURL, c.Region), gameName, tagLine)
	return c.request(url)
}

// LeagueEntriesByPUUID returns a player's current ranked entries. Call it on a
// platform client (e.g. "na1"), not a regional one.
func (c *RiotClient) LeagueEntriesByPUUID(puuid string) ([]byte, error) {
	url := fmt.Sprintf("%s/lol/league/v4/entries/by-puuid/%s",
		fmt.Sprintf(baseURL, c.Region), puuid)
	return c.request(url)
}
