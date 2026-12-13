package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"readergo/internal/engine"
	"strings"
	"time"
)

type CacheChaptersReq struct {
	FromOrdinal int      `json:"fromOrdinal"`
	Count       int      `json:"count"`
	ChapterIDs  []string `json:"chapterIds"`
}

func (s *Server) cacheChapters(w http.ResponseWriter, r *http.Request) error {
	b, e := s.book(r.Context(), current(r).ID, r.PathValue("id"))
	if e != nil {
		return e
	}
	if b.Kind != "online" {
		respond(w, map[string]any{"ok": true, "cached": 0, "message": "本地书籍已全部在本地存储"})
		return nil
	}

	var req CacheChaptersReq
	_ = decode(w, r, &req)

	if req.Count <= 0 {
		req.Count = 50
	}
	if req.Count > 200 {
		req.Count = 200
	}

	var rows *sql.Rows
	if len(req.ChapterIDs) > 0 {
		placeholders := make([]string, len(req.ChapterIDs))
		args := make([]any, len(req.ChapterIDs)+1)
		args[0] = b.ID
		for i, cid := range req.ChapterIDs {
			placeholders[i] = "?"
			args[i+1] = cid
		}
		query := fmt.Sprintf("SELECT id,ordinal,title,url FROM chapters WHERE book_id=? AND id IN (%s) ORDER BY ordinal", strings.Join(placeholders, ","))
		rows, e = s.db.QueryContext(r.Context(), query, args...)
	} else {
		rows, e = s.db.QueryContext(r.Context(), "SELECT id,ordinal,title,url FROM chapters WHERE book_id=? AND ordinal >= ? ORDER BY ordinal LIMIT ?", b.ID, req.FromOrdinal, req.Count)
	}
	if e != nil {
		return e
	}
	defer rows.Close()

	type targetChap struct {
		ID, Title, URL string
		Ordinal        int
	}
	targets := []targetChap{}
	for rows.Next() {
		var tc targetChap
		if err := rows.Scan(&tc.ID, &tc.Ordinal, &tc.Title, &tc.URL); err == nil {
			targets = append(targets, tc)
		}
	}

	src, e := s.source(r.Context(), current(r).ID, b.SourceID, true)
	if e != nil {
		return e
	}

	cacheDir := filepath.Join(s.cfg.DataDir, "cache", "books", b.ID)
	_ = os.MkdirAll(cacheDir, 0700)

	cachedCount := 0
	skipCount := 0
	for i, ch := range targets {
		destFile := filepath.Join(cacheDir, ch.ID+".txt")
		if fi, err := os.Stat(destFile); err == nil && fi.Size() > 0 {
			skipCount++
			continue
		}
		var nextURL string
		if i+1 < len(targets) {
			nextURL = targets[i+1].URL
		} else {
			_ = s.db.QueryRowContext(r.Context(), "SELECT url FROM chapters WHERE book_id=? AND ordinal > ? ORDER BY ordinal ASC LIMIT 1", b.ID, ch.Ordinal).Scan(&nextURL)
		}
		content, err := s.engine.Content(r.Context(), engine.Source{ID: src.ID, Rule: src.Rule}, ch.URL, nextURL)
		if err == nil && len(content) > 0 {
			_ = os.WriteFile(destFile, []byte(content), 0600)
			cachedCount++
		}
		time.Sleep(30 * time.Millisecond)
	}

	respond(w, map[string]any{
		"ok":      true,
		"cached":  cachedCount,
		"skipped": skipCount,
		"total":   len(targets),
	})
	return nil
}

func (s *Server) bookCacheStatus(w http.ResponseWriter, r *http.Request) error {
	b, e := s.book(r.Context(), current(r).ID, r.PathValue("id"))
	if e != nil {
		return e
	}
	var total int
	_ = s.db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM chapters WHERE book_id=?", b.ID).Scan(&total)

	cachedCount := 0
	cacheDir := filepath.Join(s.cfg.DataDir, "cache", "books", b.ID)
	if b.Kind != "online" {
		cacheDir = filepath.Join(s.cfg.DataDir, "books", b.ID)
	}
	if entries, err := os.ReadDir(cacheDir); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".txt") {
				cachedCount++
			}
		}
	}

	respond(w, map[string]any{
		"bookId":         b.ID,
		"totalChapters":  total,
		"cachedChapters": cachedCount,
	})
	return nil
}

func (s *Server) preloadUpcomingChapters(bookID, sourceID string, currentOrdinal, count int) {
	if count <= 0 || sourceID == "" || bookID == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, "SELECT id,url FROM chapters WHERE book_id=? AND ordinal>? ORDER BY ordinal ASC LIMIT ?", bookID, currentOrdinal, count)
	if err != nil {
		return
	}
	defer rows.Close()

	type chapItem struct {
		id, url string
	}
	var queue []chapItem
	for rows.Next() {
		var ci chapItem
		if err := rows.Scan(&ci.id, &ci.url); err == nil {
			queue = append(queue, ci)
		}
	}
	if len(queue) == 0 {
		return
	}

	var rule string
	if err := s.db.QueryRowContext(ctx, "SELECT rule FROM sources WHERE id=?", sourceID).Scan(&rule); err != nil {
		return
	}

	cacheDir := filepath.Join(s.cfg.DataDir, "cache", "books", bookID)
	_ = os.MkdirAll(cacheDir, 0700)

	for i, ci := range queue {
		select {
		case <-ctx.Done():
			return
		default:
		}
		destFile := filepath.Join(cacheDir, ci.id+".txt")
		if fi, err := os.Stat(destFile); err == nil && fi.Size() > 0 {
			continue
		}
		var nextURL string
		if i+1 < len(queue) {
			nextURL = queue[i+1].url
		}
		text, err := s.engine.Content(ctx, engine.Source{ID: sourceID, Rule: json.RawMessage(rule)}, ci.url, nextURL)
		if err == nil && len(text) > 0 {
			_ = os.WriteFile(destFile, []byte(text), 0600)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
