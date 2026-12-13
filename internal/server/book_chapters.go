package server

import (
	"database/sql"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"readergo/internal/engine"
	"regexp"
	"strings"
)

type Chapter struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Index  int    `json:"index"`
	Cached bool   `json:"cached"`
}

func (s *Server) chapters(w http.ResponseWriter, r *http.Request) error {
	b, e := s.book(r.Context(), current(r).ID, r.PathValue("id"))
	if e != nil {
		return e
	}
	rows, e := s.db.QueryContext(r.Context(), "SELECT id,title,ordinal FROM chapters WHERE book_id=? ORDER BY ordinal", b.ID)
	if e != nil {
		return e
	}
	defer rows.Close()
	cachedMap := make(map[string]bool)
	targetDir := filepath.Join(s.cfg.DataDir, "cache", "books", b.ID)
	if b.Kind != "online" {
		targetDir = filepath.Join(s.cfg.DataDir, "books", b.ID)
	}
	if entries, err := os.ReadDir(targetDir); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".txt") {
				cid := strings.TrimSuffix(entry.Name(), ".txt")
				cachedMap[cid] = true
			}
		}
	}
	list := []Chapter{}
	for rows.Next() {
		var c Chapter
		if e = rows.Scan(&c.ID, &c.Title, &c.Index); e != nil {
			return e
		}
		if cachedMap[c.ID] {
			c.Cached = true
		}
		list = append(list, c)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	respond(w, list)
	return nil
}

func (s *Server) content(w http.ResponseWriter, r *http.Request) error {
	b, e := s.book(r.Context(), current(r).ID, r.PathValue("id"))
	if e != nil {
		return e
	}
	var ch Chapter
	var url string
	e = s.db.QueryRowContext(r.Context(), "SELECT id,title,ordinal,url FROM chapters WHERE id=? AND book_id=?", r.PathValue("chapterId"), b.ID).Scan(&ch.ID, &ch.Title, &ch.Index, &url)
	if errors.Is(e, sql.ErrNoRows) {
		return fail(404, "CHAPTER_NOT_FOUND", "章节不存在")
	}
	if e != nil {
		return e
	}
	var content string
	if b.Kind == "online" {
		cacheFile := filepath.Join(s.cfg.DataDir, "cache", "books", b.ID, ch.ID+".txt")
		cachedData, readErr := os.ReadFile(cacheFile)
		hasIncomplete := readErr == nil && len(cachedData) > 0 && isIncompleteChapterText(string(cachedData))
		if readErr == nil && len(cachedData) > 0 && !hasIncomplete {
			content = string(cachedData)
		} else {
			src, e := s.source(r.Context(), current(r).ID, b.SourceID, true)
			if e != nil {
				if len(cachedData) > 0 {
					content = string(cachedData)
				} else {
					return e
				}
			} else {
				var nextChapterURL string
				_ = s.db.QueryRowContext(r.Context(), "SELECT url FROM chapters WHERE book_id=? AND ordinal > ? ORDER BY ordinal ASC LIMIT 1", b.ID, ch.Index).Scan(&nextChapterURL)
				content, e = s.engine.Content(r.Context(), engine.Source{ID: src.ID, Rule: src.Rule}, url, nextChapterURL)
				if e != nil {
					if len(cachedData) > 0 {
						content = string(cachedData)
					} else {
						return fail(422, "CONTENT", "正文抓取失败，书源可能已失效或使用不支持的规则")
					}
				} else {
					_ = os.MkdirAll(filepath.Dir(cacheFile), 0700)
					_ = os.WriteFile(cacheFile, []byte(content), 0600)
				}
			}
		}
		content = engine.PurifyContent(content)
		go s.preloadUpcomingChapters(b.ID, b.SourceID, ch.Index, 3)
	} else {
		f, e := os.Open(filepath.Join(s.cfg.DataDir, "books", b.ID, ch.ID+".txt"))
		if e != nil {
			return fail(404, "FILE_NOT_FOUND", "章节文件不存在，请重新导入")
		}
		defer f.Close()
		data, e := io.ReadAll(io.LimitReader(f, 10<<20))
		if e != nil {
			return e
		}
		content = string(data)
	}
	respond(w, map[string]any{"id": ch.ID, "title": ch.Title, "content": content, "format": "text"})
	return nil
}

var incompletePageRegex = regexp.MustCompile(`(?:\([第\s]*1\s*[/／]\s*[2-9]\d*页?\)|（[第\s]*1\s*[/／]\s*[2-9]\d*页?）|本章未完|点击下一页)`)

func isIncompleteChapterText(s string) bool {
	checkHead := s
	if len(checkHead) > 500 {
		checkHead = checkHead[:500]
	}
	checkTail := s
	if len(checkTail) > 500 {
		checkTail = checkTail[len(checkTail)-500:]
	}
	return incompletePageRegex.MatchString(checkHead) || incompletePageRegex.MatchString(checkTail)
}
