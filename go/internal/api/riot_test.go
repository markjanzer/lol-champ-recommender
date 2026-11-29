package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/time/rate"
)

func testClient(ctx context.Context) *RiotClient {
	return &RiotClient{apiKey: "k", ctx: ctx, client: &http.Client{Timeout: 5 * time.Second}, limiter: rate.NewLimiter(rate.Inf, 1)}
}

func TestRequestRetriesRateLimitThenSucceeds(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		if calls == 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte("ok"))
	}))
	defer srv.Close()

	body, err := testClient(context.Background()).request(srv.URL)
	if err != nil || string(body) != "ok" || calls != 3 {
		t.Fatalf("body=%q err=%v calls=%d", body, err, calls)
	}
}

func TestRequestDoesNotRetryClientErrors(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	if _, err := testClient(context.Background()).request(srv.URL); err == nil || calls != 1 {
		t.Fatalf("err=%v calls=%d, want error after 1 call", err, calls)
	}
}

func TestRequestStopsWaitingOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	c := testClient(ctx)
	c.retryAfter = time.Now().Add(time.Hour)
	cancel()
	start := time.Now()
	if _, err := c.request("http://unused"); err == nil || time.Since(start) > time.Second {
		t.Fatalf("err=%v after %s, want quick cancel", err, time.Since(start))
	}
}
