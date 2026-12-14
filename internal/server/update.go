package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultUpdateRepo      = "shiyebushihua/reader-go"
	defaultUpdateCacheTTL  = 6 * time.Hour
	defaultUpdateCooldown  = 30 * time.Second
	defaultUpdateAPIBase   = "https://api.github.com"
	maxReleaseNotesRunes   = 600
)

type UpdateInfo struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	HasUpdate      bool   `json:"hasUpdate"`
	ReleaseURL     string `json:"releaseUrl"`
	ReleaseName    string `json:"releaseName"`
	ReleaseNotes   string `json:"releaseNotes"`
	PublishedAt    string `json:"publishedAt"`
	CheckedAt      string `json:"checkedAt"`
	Disabled       bool   `json:"disabled,omitempty"`
	Error          string `json:"error,omitempty"`
}

type updateChecker struct {
	client   *http.Client
	apiBase  string
	repo     string
	disabled bool
	ttl      time.Duration
	cooldown time.Duration

	mu          sync.Mutex
	cached      UpdateInfo
	hasCached   bool
	expiresAt   time.Time
	lastAttempt time.Time
}

func newUpdateChecker() *updateChecker {
	repo := strings.TrimSpace(os.Getenv("READER_UPDATE_REPO"))
	if repo == "" {
		repo = defaultUpdateRepo
	}
	disabled := strings.EqualFold(strings.TrimSpace(os.Getenv("READER_UPDATE_CHECK")), "false") ||
		strings.TrimSpace(os.Getenv("READER_UPDATE_CHECK")) == "0"
	return &updateChecker{
		client:   &http.Client{Timeout: 5 * time.Second},
		apiBase:  defaultUpdateAPIBase,
		repo:     repo,
		disabled: disabled,
		ttl:      defaultUpdateCacheTTL,
		cooldown: defaultUpdateCooldown,
	}
}

func normalizeVersion(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	return v
}

// compareSemver compares two semantic versions (ignoring leading 'v').
// Returns 1 if a > b, -1 if a < b, 0 if equal.
func compareSemver(a, b string) int {
	aNorm := normalizeVersion(a)
	bNorm := normalizeVersion(b)
	if aNorm == bNorm {
		return 0
	}
	aMain, aPre, _ := strings.Cut(aNorm, "-")
	bMain, bPre, _ := strings.Cut(bNorm, "-")
	aMain, _, _ = strings.Cut(aMain, "+")
	bMain, _, _ = strings.Cut(bMain, "+")

	aParts := strings.Split(aMain, ".")
	bParts := strings.Split(bMain, ".")
	maxLen := len(aParts)
	if len(bParts) > maxLen {
		maxLen = len(bParts)
	}
	for i := 0; i < maxLen; i++ {
		var ai, bi int
		if i < len(aParts) {
			ai, _ = strconv.Atoi(aParts[i])
		}
		if i < len(bParts) {
			bi, _ = strconv.Atoi(bParts[i])
		}
		if ai > bi {
			return 1
		}
		if ai < bi {
			return -1
		}
	}
	// Stable release > pre-release for the same numeric version.
	if aPre == "" && bPre != "" {
		return 1
	}
	if aPre != "" && bPre == "" {
		return -1
	}
	return strings.Compare(aPre, bPre)
}

func truncateRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return strings.TrimSpace(string(runes[:max])) + "…"
}

func (u *updateChecker) check(ctx context.Context, currentVersion string, forceRefresh bool) UpdateInfo {
	cur := normalizeVersion(currentVersion)
	now := time.Now().UTC()
	if u.disabled {
		return UpdateInfo{
			CurrentVersion: cur,
			Disabled:       true,
			CheckedAt:      now.Format(time.RFC3339),
		}
	}

	u.mu.Lock()
	if u.hasCached {
		if !forceRefresh && now.Before(u.expiresAt) {
			res := u.cached
			res.CurrentVersion = cur
			res.HasUpdate = res.LatestVersion != "" && compareSemver(res.LatestVersion, cur) > 0
			u.mu.Unlock()
			return res
		}
		if forceRefresh && now.Sub(u.lastAttempt) < u.cooldown {
			res := u.cached
			res.CurrentVersion = cur
			res.HasUpdate = res.LatestVersion != "" && compareSemver(res.LatestVersion, cur) > 0
			u.mu.Unlock()
			return res
		}
	}
	u.lastAttempt = now
	u.mu.Unlock()

	latest, relURL, relName, relNotes, pubAt, err := u.fetchLatestRelease(ctx)
	info := UpdateInfo{
		CurrentVersion: cur,
		LatestVersion:  latest,
		HasUpdate:      latest != "" && compareSemver(latest, cur) > 0,
		ReleaseURL:     relURL,
		ReleaseName:    relName,
		ReleaseNotes:   truncateRunes(relNotes, maxReleaseNotesRunes),
		PublishedAt:    pubAt,
		CheckedAt:      now.Format(time.RFC3339),
	}

	u.mu.Lock()
	defer u.mu.Unlock()
	if err != nil {
		if u.hasCached && u.cached.LatestVersion != "" {
			res := u.cached
			res.CurrentVersion = cur
			res.HasUpdate = compareSemver(res.LatestVersion, cur) > 0
			res.Error = "本次刷新失败，已显示上次缓存结果"
			return res
		}
		info.Error = "暂无法连接版本仓库，不影响正常使用"
		// Short backoff cache on initial failure so page loads never hammer GitHub.
		u.cached = info
		u.hasCached = true
		u.expiresAt = now.Add(10 * time.Minute)
		return info
	}

	u.cached = info
	u.hasCached = true
	u.expiresAt = now.Add(u.ttl)
	return info
}

func (u *updateChecker) fetchLatestRelease(ctx context.Context) (version, releaseURL, releaseName, notes, publishedAt string, err error) {
	endpoint := strings.TrimRight(u.apiBase, "/") + "/repos/" + u.repo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", "", "", "", "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "reader-go/"+Version)
	resp, err := u.client.Do(req)
	if err != nil {
		return "", "", "", "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return u.fetchLatestTag(ctx)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", "", "", "", fmt.Errorf("github status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil {
		return "", "", "", "", "", err
	}
	var payload struct {
		TagName     string `json:"tag_name"`
		Name        string `json:"name"`
		HTMLURL     string `json:"html_url"`
		Body        string `json:"body"`
		PublishedAt string `json:"published_at"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", "", "", "", "", err
	}
	ver := normalizeVersion(payload.TagName)
	if ver == "" {
		return "", "", "", "", "", fmt.Errorf("empty tag_name")
	}
	name := strings.TrimSpace(payload.Name)
	if name == "" {
		name = payload.TagName
	}
	return ver, strings.TrimSpace(payload.HTMLURL), name, payload.Body, strings.TrimSpace(payload.PublishedAt), nil
}

func (u *updateChecker) fetchLatestTag(ctx context.Context) (version, releaseURL, releaseName, notes, publishedAt string, err error) {
	endpoint := strings.TrimRight(u.apiBase, "/") + "/repos/" + u.repo + "/tags?per_page=1"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", "", "", "", "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "reader-go/"+Version)
	resp, err := u.client.Do(req)
	if err != nil {
		return "", "", "", "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", "", "", "", fmt.Errorf("github tags status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", "", "", "", "", err
	}
	var tags []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(body, &tags); err != nil {
		return "", "", "", "", "", err
	}
	if len(tags) == 0 {
		return "", "", "", "", "", fmt.Errorf("no tags found")
	}
	tag := strings.TrimSpace(tags[0].Name)
	ver := normalizeVersion(tag)
	return ver, "https://github.com/" + u.repo + "/releases/tag/" + tag, tag, "", "", nil
}

func (s *Server) systemUpdate(w http.ResponseWriter, r *http.Request) error {
	force := r.URL.Query().Get("refresh") == "1" || r.URL.Query().Get("refresh") == "true"
	info := s.updater.check(r.Context(), s.cfg.AppVersion, force)
	respond(w, info)
	return nil
}
