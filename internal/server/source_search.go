package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"readergo/internal/engine"
	"sort"
	"strings"
	"sync"
	"time"
)

func normalizeMatchText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	replacer := strings.NewReplacer(
		"《", "", "》", "", "「", "", "」", "", "『", "", "』", "",
		"（", "", "）", "", "(", "", ")", "", "【", "", "】", "",
		"[", "", "]", "", "：", "", ":", "", "·", "", " ", "", "\t", "",
	)
	return replacer.Replace(s)
}

func scoreSearchResult(res engine.Result, keyword string) int {
	kw := normalizeMatchText(keyword)
	if kw == "" {
		return 0
	}
	title := normalizeMatchText(res.Title)
	author := normalizeMatchText(res.Author)
	if title == "" {
		return 0
	}
	if title == kw {
		return 100
	}
	if strings.HasPrefix(title, kw) {
		return 85
	}
	if strings.Contains(title, kw) {
		return 75
	}
	if author != "" && author == kw {
		return 65
	}
	if author != "" && strings.Contains(author, kw) {
		return 55
	}
	if len([]rune(title)) >= 2 && strings.Contains(kw, title) {
		return 40
	}
	return 0
}

func filterAndRankResults(items []engine.Result, keyword string) []engine.Result {
	type scored struct {
		item  engine.Result
		score int
		tLen  int
	}
	matched := make([]scored, 0, len(items))
	for _, it := range items {
		sc := scoreSearchResult(it, keyword)
		if sc > 0 {
			matched = append(matched, scored{item: it, score: sc, tLen: len([]rune(strings.TrimSpace(it.Title)))})
		}
	}
	sort.SliceStable(matched, func(i, j int) bool {
		if matched[i].score != matched[j].score {
			return matched[i].score > matched[j].score
		}
		return matched[i].tLen < matched[j].tLen
	})
	out := make([]engine.Result, 0, len(matched))
	for _, m := range matched {
		out = append(out, m.item)
	}
	return out
}

func (s *Server) resolveSearchSources(ctx context.Context, uid string, sourceIDs []string, maxLimit int) ([]Source, error) {
	if maxLimit <= 0 || maxLimit > 1000 {
		maxLimit = 1000
	}
	if len(sourceIDs) == 0 {
		rows, err := s.db.QueryContext(ctx, "SELECT id,user_id,name,url,group_name,enabled,rule,updated_at FROM sources WHERE "+accessibleSourcesClause+" AND enabled=TRUE ORDER BY name LIMIT ?", uid, uid, maxLimit)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		list := []Source{}
		for rows.Next() {
			var v Source
			var ownerID string
			var rawRule []byte
			if err := rows.Scan(&v.ID, &ownerID, &v.Name, &v.URL, &v.Group, &v.Enabled, &rawRule, &v.UpdatedAt); err == nil {
				v.Shared = ownerID != uid
				v.Rule = json.RawMessage(rawRule)
				list = append(list, v)
			}
		}
		return list, nil
	}
	sources := []Source{}
	seen := map[string]bool{}
	for _, sid := range sourceIDs {
		if seen[sid] {
			continue
		}
		seen[sid] = true
		v, e := s.source(ctx, uid, sid, true)
		if e == nil {
			sources = append(sources, v)
			if len(sources) >= maxLimit {
				break
			}
		}
	}
	return sources, nil
}

func (s *Server) searchBooks(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Keyword        string
		SourceIDs      []string `json:"sourceIds"`
		TimeoutSeconds int      `json:"timeoutSeconds"`
	}
	if e := decode(w, r, &body); e != nil {
		return e
	}
	body.Keyword = strings.TrimSpace(body.Keyword)
	if len(body.Keyword) == 0 || len(body.Keyword) > 200 || len(body.SourceIDs) > 1000 {
		return fail(400, "SEARCH", "请输入有效搜索关键词")
	}
	select {
	case s.search <- struct{}{}:
		defer func() { <-s.search }()
	default:
		return fail(429, "BUSY", "搜索队列繁忙，请稍后再试")
	}
	perSourceTimeout := 120 * time.Second
	if body.TimeoutSeconds > 0 && body.TimeoutSeconds <= 120 {
		perSourceTimeout = time.Duration(body.TimeoutSeconds) * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	uid := current(r).ID
	sources, err := s.resolveSearchSources(ctx, uid, body.SourceIDs, 1000)
	if err != nil {
		return err
	}
	results := []engine.Result{}
	warnings := []map[string]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for _, src := range sources {
		wg.Add(1)
		go func(v Source) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				mu.Lock()
				warnings = append(warnings, map[string]string{"sourceId": v.ID, "message": "搜索已超时"})
				mu.Unlock()
				return
			}
			srcCtx, srcCancel := context.WithTimeout(ctx, perSourceTimeout)
			items, e := s.engine.Search(srcCtx, engine.Source{ID: v.ID, Rule: v.Rule}, body.Keyword)
			srcCancel()
			mu.Lock()
			defer mu.Unlock()
			if e != nil {
				warnings = append(warnings, map[string]string{"sourceId": v.ID, "message": "书源请求或解析失败"})
				return
			}
			items = filterAndRankResults(items, body.Keyword)
			if len(items) > 100 {
				items = items[:100]
				items = items[:100]
			}
			for i := range items {
				if items[i].SourceName == "" {
					items[i].SourceName = v.Name
				}
			}
			results = append(results, items...)
		}(src)
	}
	wg.Wait()
	results = filterAndRankResults(results, body.Keyword)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	return json.NewEncoder(w).Encode(map[string]any{"data": results, "meta": map[string]any{"warnings": warnings}})
}

func (s *Server) searchBooksStream(w http.ResponseWriter, r *http.Request) error {
	flusher, ok := w.(http.Flusher)
	if !ok {
		return s.searchBooks(w, r)
	}
	var body struct {
		Keyword        string
		SourceIDs      []string `json:"sourceIds"`
		TimeoutSeconds int      `json:"timeoutSeconds"`
	}
	if e := decode(w, r, &body); e != nil {
		return e
	}
	body.Keyword = strings.TrimSpace(body.Keyword)
	if len(body.Keyword) == 0 || len(body.Keyword) > 200 || len(body.SourceIDs) > 1000 {
		return fail(400, "SEARCH", "请输入有效搜索关键词")
	}
	select {
	case s.search <- struct{}{}:
		defer func() { <-s.search }()
	default:
		return fail(429, "BUSY", "搜索队列繁忙，请稍后再试")
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	perSourceTimeout := 120 * time.Second
	if body.TimeoutSeconds > 0 && body.TimeoutSeconds <= 120 {
		perSourceTimeout = time.Duration(body.TimeoutSeconds) * time.Second
	}

	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()

	uid := current(r).ID
	sources, err := s.resolveSearchSources(ctx, uid, body.SourceIDs, 1000)
	if err != nil {
		return err
	}
	total := len(sources)
	sourceNames := make([]string, 0, total)
	for _, src := range sources {
		sourceNames = append(sourceNames, src.Name)
	}
	sendSSE(w, flusher, "start", map[string]any{"total": total, "sources": sourceNames})

	var mu sync.Mutex
	var completedCount int
	var totalFound int
	var wg sync.WaitGroup
	sem := make(chan struct{}, 24)

	for _, src := range sources {
		wg.Add(1)
		go func(v Source) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				mu.Lock()
				completedCount++
				sendSSE(w, flusher, "progress", map[string]any{
					"sourceId":   v.ID,
					"sourceName": v.Name,
					"status":     "timeout",
					"error":      "搜索已超时",
					"results":    []engine.Result{},
					"completed":  completedCount,
					"total":      total,
				})
				mu.Unlock()
				return
			}

			mu.Lock()
			sendSSE(w, flusher, "progress", map[string]any{
				"sourceId":   v.ID,
				"sourceName": v.Name,
				"status":     "searching",
				"completed":  completedCount,
				"total":      total,
				"timestamp":  time.Now().UnixMilli(),
			})
			mu.Unlock()

			srcCtx, srcCancel := context.WithTimeout(ctx, perSourceTimeout)
			items, err := s.engine.Search(srcCtx, engine.Source{ID: v.ID, Rule: v.Rule}, body.Keyword)
			srcCancel()

			mu.Lock()
			defer mu.Unlock()
			completedCount++

			if err != nil {
				rawErr := err.Error()
				errMsg := "请求失败：" + clip(rawErr, 100)
				status := "error"
				if errors.Is(err, context.DeadlineExceeded) || (srcCtx.Err() == context.DeadlineExceeded) {
					errMsg = fmt.Sprintf("响应超时(>%ds)", int(perSourceTimeout.Seconds()))
					status = "timeout"
				} else if strings.Contains(rawErr, "status 403") || strings.Contains(rawErr, "status 429") {
					errMsg = "目标站点拦截访问(" + clip(rawErr, 60) + ")"
				} else if strings.Contains(rawErr, "no such host") || strings.Contains(rawErr, "connection refused") || strings.Contains(rawErr, "EOF") {
					errMsg = "目标站点无法连接或已失效"
				}
				sendSSE(w, flusher, "progress", map[string]any{
					"sourceId":   v.ID,
					"sourceName": v.Name,
					"status":     status,
					"error":      errMsg,
					"results":    []engine.Result{},
					"completed":  completedCount,
					"total":      total,
					"timestamp":  time.Now().UnixMilli(),
				})
				return
			}
			items = filterAndRankResults(items, body.Keyword)
			if len(items) > 100 {
				items = items[:100]
				items = items[:100]
			}
			for i := range items {
				if items[i].SourceName == "" {
					items[i].SourceName = v.Name
				}
			}
			totalFound += len(items)
			sendSSE(w, flusher, "progress", map[string]any{
				"sourceId":   v.ID,
				"sourceName": v.Name,
				"status":     "success",
				"count":      len(items),
				"results":    items,
				"completed":  completedCount,
				"total":      total,
				"timestamp":  time.Now().UnixMilli(),
			})
		}(src)
	}

	wg.Wait()
	sendSSE(w, flusher, "done", map[string]any{
		"total":      total,
		"completed":  completedCount,
		"totalFound": totalFound,
	})
	return nil
}

func sendSSE(w io.Writer, flusher http.Flusher, event string, data any) {
	b, _ := json.Marshal(data)
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, string(b))
	flusher.Flush()
}
