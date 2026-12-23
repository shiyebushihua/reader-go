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
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultChapterCacheConcurrency = 8
	maxChapterCacheConcurrency     = 16
	preloadChapterConcurrency      = 4
)

type CacheChaptersReq struct {
	FromOrdinal int      `json:"fromOrdinal"`
	Count       int      `json:"count"`
	ChapterIDs  []string `json:"chapterIds"`
	Concurrency int      `json:"concurrency"`
}

func (s *Server) fetchChapterContent(ctx context.Context, src engine.Source, chapURL, nextURL string) (string, error) {
	if s.fetchChapter != nil {
		return s.fetchChapter(ctx, src, chapURL, nextURL)
	}
	return s.engine.Content(ctx, src, chapURL, nextURL)
}

func resolveCacheConcurrency(requested int) int {
	n := requested
	if n <= 0 {
		if raw := strings.TrimSpace(os.Getenv("READER_CACHE_CONCURRENCY")); raw != "" {
			if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
				n = parsed
			}
		}
	}
	if n <= 0 {
		n = defaultChapterCacheConcurrency
	}
	if n > maxChapterCacheConcurrency {
		n = maxChapterCacheConcurrency
	}
	return n
}

func writeFileAtomic(dest string, data []byte) error {
	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".chap-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, dest); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func (s *Server) cacheChapters(w http.ResponseWriter, r *http.Request) error {
	b, e := s.book(r.Context(), current(r).ID, r.PathValue("id"))
	if e != nil {
		return e
	}
	if b.Kind != "online" {
		respond(w, map[string]any{"ok": true, "cached": 0, "skipped": 0, "failed": 0, "total": 0, "message": "本地书籍已全部在本地存储"})
		return nil
	}

	var req CacheChaptersReq
	_ = decode(w, r, &req)

	if req.Count <= 0 {
		req.Count = 50
	}
	if req.Count > 500 {
		req.Count = 500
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
		ID, Title, URL, NextURL string
		Ordinal                 int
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

	// Pre-resolve nextURLs before launching concurrent workers to avoid per-worker DB queries.
	for i := range targets {
		if i+1 < len(targets) {
			targets[i].NextURL = targets[i+1].URL
		} else {
			_ = s.db.QueryRowContext(r.Context(), "SELECT url FROM chapters WHERE book_id=? AND ordinal > ? ORDER BY ordinal ASC LIMIT 1", b.ID, targets[i].Ordinal).Scan(&targets[i].NextURL)
		}
	}

	var cachedCount atomic.Int64
	var skipCount atomic.Int64
	var failedCount atomic.Int64

	pending := make([]targetChap, 0, len(targets))
	for _, ch := range targets {
		destFile := filepath.Join(cacheDir, ch.ID+".txt")
		if fi, err := os.Stat(destFile); err == nil && fi.Size() > 0 {
			skipCount.Add(1)
			continue
		}
		pending = append(pending, ch)
	}

	if len(pending) > 0 {
		workers := resolveCacheConcurrency(req.Concurrency)
		if workers > len(pending) {
			workers = len(pending)
		}
		jobs := make(chan targetChap, len(pending))
		for _, ch := range pending {
			jobs <- ch
		}
		close(jobs)

		engineSrc := engine.Source{ID: src.ID, Rule: src.Rule}
		var wg sync.WaitGroup
		wg.Add(workers)
		for i := 0; i < workers; i++ {
			go func() {
				defer wg.Done()
				for ch := range jobs {
					if r.Context().Err() != nil {
						return
					}
					destFile := filepath.Join(cacheDir, ch.ID+".txt")
					if fi, err := os.Stat(destFile); err == nil && fi.Size() > 0 {
						skipCount.Add(1)
						continue
					}
					inflightKey := b.ID + ":" + ch.ID
					if _, loaded := s.cachingChaps.LoadOrStore(inflightKey, struct{}{}); loaded {
						skipCount.Add(1)
						continue
					}
					content, err := s.fetchChapterContent(r.Context(), engineSrc, ch.URL, ch.NextURL)
					if err == nil && len(content) > 0 {
						if writeErr := writeFileAtomic(destFile, []byte(content)); writeErr == nil {
							cachedCount.Add(1)
						} else {
							failedCount.Add(1)
						}
					} else {
						failedCount.Add(1)
					}
					s.cachingChaps.Delete(inflightKey)
				}
			}()
		}
		wg.Wait()
	}

	respond(w, map[string]any{
		"ok":          true,
		"cached":      cachedCount.Load(),
		"skipped":     skipCount.Load(),
		"failed":      failedCount.Load(),
		"total":       len(targets),
		"concurrency": resolveCacheConcurrency(req.Concurrency),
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
		id, url, nextURL string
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

	pending := make([]chapItem, 0, len(queue))
	for i := range queue {
		if i+1 < len(queue) {
			queue[i].nextURL = queue[i+1].url
		}
		destFile := filepath.Join(cacheDir, queue[i].id+".txt")
		if fi, err := os.Stat(destFile); err == nil && fi.Size() > 0 {
			continue
		}
		pending = append(pending, queue[i])
	}
	if len(pending) == 0 {
		return
	}

	workers := preloadChapterConcurrency
	if workers > len(pending) {
		workers = len(pending)
	}
	jobs := make(chan chapItem, len(pending))
	for _, ci := range pending {
		jobs <- ci
	}
	close(jobs)

	engineSrc := engine.Source{ID: sourceID, Rule: json.RawMessage(rule)}
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for ci := range jobs {
				if ctx.Err() != nil {
					return
				}
				destFile := filepath.Join(cacheDir, ci.id+".txt")
				if fi, err := os.Stat(destFile); err == nil && fi.Size() > 0 {
					continue
				}
				inflightKey := bookID + ":" + ci.id
				if _, loaded := s.cachingChaps.LoadOrStore(inflightKey, struct{}{}); loaded {
					continue
				}
				text, err := s.fetchChapterContent(ctx, engineSrc, ci.url, ci.nextURL)
				if err == nil && len(text) > 0 {
					_ = writeFileAtomic(destFile, []byte(text))
				}
				s.cachingChaps.Delete(inflightKey)
			}
		}()
	}
	wg.Wait()
}
