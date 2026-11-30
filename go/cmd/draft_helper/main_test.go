package main

import "testing"

func TestFallbackURL(t *testing.T) {
	if got := fallbackURL("http://192.99.71.205:8080/draft_stats.json"); got != "http://100.106.115.1:8080/draft_stats.json" {
		t.Errorf("got %q", got)
	}
	if got := fallbackURL("http://localhost:9000/draft_stats.json"); got != "" {
		t.Errorf("custom URLs have no fallback, got %q", got)
	}
}
