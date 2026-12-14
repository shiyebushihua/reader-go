package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.0.40", "0.0.39", 1},
		{"v0.0.40", "0.0.39", 1},
		{"0.0.39", "v0.0.39", 0},
		{"0.0.38", "0.0.39", -1},
		{"0.1.0", "0.0.99", 1},
		{"1.0.0", "0.9.9", 1},
		{"0.0.40", "0.0.40-rc.1", 1},
		{"0.0.40-rc.1", "0.0.39", 1},
	}
	for _, tc := range cases {
		if got := compareSemver(tc.a, tc.b); got != tc.want {
			t.Fatalf("compareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestUpdateCheckerCachesAndDetectsUpdate(t *testing.T) {
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"tag_name": "v0.0.40",
			"name": "v0.0.40",
			"html_url": "https://github.com/shiyebushihua/reader-go/releases/tag/v0.0.40",
			"body": "### What's Changed\n- Silent update bell",
			"published_at": "2026-12-14T10:00:00Z"
		}`))
	}))
	defer ts.Close()

	u := &updateChecker{
		client:   ts.Client(),
		apiBase:  ts.URL,
		repo:     "shiyebushihua/reader-go",
		ttl:      time.Hour,
		cooldown: 0,
	}

	info := u.check(context.Background(), "0.0.39", false)
	if !info.HasUpdate || info.LatestVersion != "0.0.40" || info.CurrentVersion != "0.0.39" {
		t.Fatalf("unexpected update info: %+v", info)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 upstream hit, got %d", hits.Load())
	}

	// Second call hits cache without hitting upstream again.
	info2 := u.check(context.Background(), "0.0.40", false)
	if info2.HasUpdate {
		t.Fatalf("expected HasUpdate=false when current==latest: %+v", info2)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected cached call with 1 total hit, got %d", hits.Load())
	}

	// Force refresh hits upstream again when cooldown passed.
	_ = u.check(context.Background(), "0.0.39", true)
	if hits.Load() != 2 {
		t.Fatalf("expected 2 hits after forced refresh, got %d", hits.Load())
	}
}

func TestUpdateCheckerDisabledAndGracefulError(t *testing.T) {
	u := &updateChecker{disabled: true}
	info := u.check(context.Background(), "0.0.39", false)
	if !info.Disabled || info.HasUpdate {
		t.Fatalf("unexpected disabled info: %+v", info)
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer ts.Close()
	u2 := &updateChecker{
		client:  ts.Client(),
		apiBase: ts.URL,
		repo:    "shiyebushihua/reader-go",
		ttl:     time.Hour,
	}
	infoErr := u2.check(context.Background(), "0.0.39", false)
	if infoErr.HasUpdate || infoErr.Error == "" {
		t.Fatalf("expected graceful non-fatal error info: %+v", infoErr)
	}
}
