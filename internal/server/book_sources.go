package server

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"readergo/internal/engine"
	"sort"
	"strings"
	"sync"
	"time"
)

type changeSourceRequest struct {
	SourceID            string `json:"sourceId"`
	URL                 string `json:"url"`
	CurrentChapterTitle string `json:"currentChapterTitle"`
}

func (s *Server) changeBookSource(w http.ResponseWriter, r *http.Request) error {
	var req changeSourceRequest
	if e := decode(w, r, &req); e != nil {
		return e
	}
	if req.SourceID == "" || req.URL == "" {
		return fail(400, "PARAM", "书源ID与书籍URL不能为空")
	}
	b, e := s.book(r.Context(), current(r).ID, r.PathValue("id"))
	if e != nil {
		return e
	}
	if b.Kind != "online" {
		return fail(400, "LOCAL_BOOK", "本地导入书籍不支持在线换源")
	}
	src, e := s.source(r.Context(), current(r).ID, req.SourceID, true)
	if e != nil {
		return e
	}
	detail, e := s.engine.Details(r.Context(), engine.Source{ID: src.ID, Rule: src.Rule}, req.URL)
	if e != nil {
		return fail(422, "DETAILS", "新书源目录解析失败："+clip(e.Error(), 250))
	}
	if len(detail.Chapters) == 0 || len(detail.Chapters) > 20000 {
		return fail(422, "CHAPTERS", "新书源目录为空或章节过多")
	}
	return s.applyBookSource(w, r, b, src, req, detail)
}

func (s *Server) applyBookSource(w http.ResponseWriter, r *http.Request, b Book, src Source, req changeSourceRequest, detail engine.Detail) error {

	tx, e := s.db.BeginTx(r.Context(), nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()

	var lock string
	if e = tx.QueryRowContext(r.Context(), "SELECT id FROM books WHERE id=? AND user_id=?"+s.forUpdateClause(), b.ID, current(r).ID).Scan(&lock); e != nil {
		return e
	}
	identity := digest(src.ID + "\n" + req.URL)
	var dupID string
	if err := tx.QueryRowContext(r.Context(), "SELECT id FROM books WHERE user_id=? AND identity_hash=? AND id!=?", current(r).ID, identity, b.ID).Scan(&dupID); err == nil {
		return fail(409, "DUPLICATE", "该书源的同一本书已在书架中")
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	// Progress may have changed while fetching the remote catalog.
	var progress Progress
	e = tx.QueryRowContext(r.Context(), `SELECT p.version,p.position,COALESCE(c.title,''),COALESCE(c.ordinal,-1)
		FROM progress p LEFT JOIN chapters c ON c.book_id=p.book_id AND c.id=p.chapter_id WHERE p.book_id=?`, b.ID).
		Scan(&progress.Version, &progress.Position, &progress.ChapterTitle, &progress.ChapterIndex)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	currentTitle := strings.TrimSpace(req.CurrentChapterTitle)
	if currentTitle == "" {
		currentTitle = progress.ChapterTitle
	}
	curOrdinal := progress.ChapterIndex

	if _, e = tx.ExecContext(r.Context(), "DELETE FROM chapters WHERE book_id=?", b.ID); e != nil {
		return e
	}

	records := make([]chapterRecord, len(detail.Chapters))
	for i, c := range detail.Chapters {
		records[i] = chapterRecord{ID: id(), Ordinal: i, Title: c.Title, URL: c.URL}
	}
	if e = batchInsertChapterRecords(r.Context(), tx, b.ID, records); e != nil {
		return e
	}

	newCover := b.Cover
	if newCover == "" {
		newCover = detail.Cover
	}
	newIntro := b.Intro
	if newIntro == "" {
		newIntro = detail.Intro
	}
	if _, e = tx.ExecContext(r.Context(), "UPDATE books SET source_id=?,url=?,identity_hash=?,kind='online',cover=?,intro=? WHERE id=?", src.ID, req.URL, identity, newCover, newIntro, b.ID); e != nil {
		return e
	}

	var targetChapterID string
	cleanTitle := func(t string) string {
		t = strings.TrimSpace(t)
		t = strings.ReplaceAll(t, " ", "")
		t = strings.ReplaceAll(t, "　", "")
		return strings.ToLower(t)
	}
	targetClean := cleanTitle(currentTitle)

	if targetClean != "" {
		for _, rec := range records {
			if cleanTitle(rec.Title) == targetClean {
				targetChapterID = rec.ID
				break
			}
		}
	}
	if targetChapterID == "" && targetClean != "" {
		for _, rec := range records {
			rc := cleanTitle(rec.Title)
			if strings.Contains(rc, targetClean) || strings.Contains(targetClean, rc) {
				targetChapterID = rec.ID
				break
			}
		}
	}
	if targetChapterID == "" && curOrdinal >= 0 && curOrdinal < len(records) {
		targetChapterID = records[curOrdinal].ID
	}
	if targetChapterID == "" && len(records) > 0 {
		targetChapterID = records[0].ID
	}

	progress.ChapterID = targetChapterID
	progress.Version++
	if e = s.saveProgress(r.Context(), tx, b.ID, progress); e != nil {
		return e
	}

	if e = tx.Commit(); e != nil {
		return e
	}
	_ = os.RemoveAll(filepath.Join(s.cfg.DataDir, "cache", "books", b.ID))

	respond(w, map[string]any{
		"ok":               true,
		"currentChapterId": targetChapterID,
		"chapterCount":     len(records),
		"sourceName":       src.Name,
	})
	return nil
}

type BookSourceCandidate struct {
	SourceID      string `json:"sourceId"`
	SourceName    string `json:"sourceName"`
	BookURL       string `json:"bookUrl"`
	Title         string `json:"title"`
	Author        string `json:"author"`
	LatestChapter string `json:"latestChapter"`
	Cover         string `json:"cover"`
	IsCurrent     bool   `json:"isCurrent"`
}

func (s *Server) bookSources(w http.ResponseWriter, r *http.Request) error {
	b, e := s.book(r.Context(), current(r).ID, r.PathValue("id"))
	if e != nil {
		return e
	}
	if b.Kind != "online" {
		return fail(400, "LOCAL_BOOK", "本地导入书籍不支持在线换源")
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	uid := current(r).ID
	sources, err := s.resolveSearchSources(ctx, uid, nil, 1000)
	if err != nil {
		return err
	}
	if len(sources) == 0 {
		respond(w, []BookSourceCandidate{})
		return nil
	}

	keyword := strings.TrimSpace(b.Title)
	if keyword == "" {
		return fail(400, "PARAM", "书名为空无法换源搜索")
	}

	candidates := []BookSourceCandidate{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 16)

	for _, src := range sources {
		wg.Add(1)
		go func(v Source) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}

			srcCtx, srcCancel := context.WithTimeout(ctx, 12*time.Second)
			items, err := s.engine.Search(srcCtx, engine.Source{ID: v.ID, Rule: v.Rule}, keyword)
			srcCancel()
			if err != nil || len(items) == 0 {
				return
			}

			cleanBookTitle := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(b.Title, " ", ""), "　", ""))
			for _, item := range items {
				itemTitle := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(item.Title, " ", ""), "　", ""))
				if itemTitle != cleanBookTitle && !strings.Contains(itemTitle, cleanBookTitle) && !strings.Contains(cleanBookTitle, itemTitle) {
					continue
				}
				isCur := (v.ID == b.SourceID && item.URL == b.URL)
				cand := BookSourceCandidate{
					SourceID:      v.ID,
					SourceName:    v.Name,
					BookURL:       item.URL,
					Title:         item.Title,
					Author:        item.Author,
					LatestChapter: item.LatestChapter,
					Cover:         item.Cover,
					IsCurrent:     isCur,
				}
				mu.Lock()
				candidates = append(candidates, cand)
				mu.Unlock()
			}
		}(src)
	}
	wg.Wait()

	foundCurrent := false
	for _, c := range candidates {
		if c.IsCurrent {
			foundCurrent = true
			break
		}
	}
	if !foundCurrent && b.SourceID != "" {
		if curSrc, err := s.source(r.Context(), uid, b.SourceID, false); err == nil {
			candidates = append([]BookSourceCandidate{{
				SourceID:   curSrc.ID,
				SourceName: curSrc.Name,
				BookURL:    b.URL,
				Title:      b.Title,
				Author:     b.Author,
				Cover:      b.Cover,
				IsCurrent:  true,
			}}, candidates...)
		}
	}
	// 排序：当前书源最前，其余按是否有最新章节及名称匹配度排序
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].IsCurrent != candidates[j].IsCurrent {
			return candidates[i].IsCurrent
		}
		hasLatestI := candidates[i].LatestChapter != ""
		hasLatestJ := candidates[j].LatestChapter != ""
		if hasLatestI != hasLatestJ {
			return hasLatestI
		}
		return candidates[i].SourceName < candidates[j].SourceName
	})

	respond(w, candidates)
	return nil
}
