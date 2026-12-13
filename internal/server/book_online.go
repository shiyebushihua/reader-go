package server

import (
	"net/http"
	"readergo/internal/engine"
	"time"
)

func (s *Server) onlineBook(w http.ResponseWriter, r *http.Request) error {
	var v struct {
		SourceID                         string `json:"sourceId"`
		URL, Title, Author, Cover, Intro string
	}
	if e := decode(w, r, &v); e != nil {
		return e
	}
	src, e := s.source(r.Context(), current(r).ID, v.SourceID, true)
	if e != nil {
		return e
	}
	if len(v.URL) > 4096 || v.URL == "" {
		return fail(400, "URL", "书籍地址无效")
	}
	detail, e := s.engine.Details(r.Context(), engine.Source{ID: src.ID, Rule: src.Rule}, v.URL)
	if e != nil {
		return fail(422, "DETAILS", "详情或目录解析失败，请检查书源兼容情况")
	}
	if detail.Title == "" {
		detail.Title = v.Title
	}
	if detail.Author == "" {
		detail.Author = v.Author
	}
	if detail.Cover == "" {
		detail.Cover = v.Cover
	}
	if detail.Intro == "" {
		detail.Intro = v.Intro
	}
	b := Book{ID: id(), Title: detail.Title, Author: detail.Author, Cover: detail.Cover, Intro: detail.Intro, Kind: "online", SourceID: src.ID, URL: v.URL, CreatedAt: time.Now().UTC(), ChapterCount: len(detail.Chapters)}
	if e = validateBook(b); e != nil {
		return e
	}
	if len(detail.Chapters) == 0 || len(detail.Chapters) > 20000 {
		return fail(422, "CHAPTERS", "目录为空或章节过多")
	}
	tx, e := s.db.BeginTx(r.Context(), nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = insertBook(r.Context(), tx, current(r).ID, b, digest(src.ID+"\n"+v.URL)); e != nil {
		return e
	}
	records := make([]chapterRecord, len(detail.Chapters))
	for i, c := range detail.Chapters {
		records[i] = chapterRecord{ID: id(), Ordinal: i, Title: c.Title, URL: c.URL}
	}
	if e = batchInsertChapterRecords(r.Context(), tx, b.ID, records); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	respond(w, b)
	return nil
}

func (s *Server) refreshBook(w http.ResponseWriter, r *http.Request) error {
	b, e := s.book(r.Context(), current(r).ID, r.PathValue("id"))
	if e != nil {
		return e
	}
	if b.Kind != "online" {
		return fail(400, "LOCAL_BOOK", "本地书籍无需刷新")
	}
	src, e := s.source(r.Context(), current(r).ID, b.SourceID, true)
	if e != nil {
		return e
	}
	detail, e := s.engine.Details(r.Context(), engine.Source{ID: src.ID, Rule: src.Rule}, b.URL)
	if e != nil {
		return fail(422, "REFRESH", "目录刷新失败")
	}
	if len(detail.Chapters) == 0 || len(detail.Chapters) > 20000 {
		return fail(422, "CHAPTERS", "目录数量无效")
	}
	tx, e := s.db.BeginTx(r.Context(), nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var lock string
	if e = tx.QueryRowContext(r.Context(), "SELECT id FROM books WHERE id=? AND user_id=?"+s.forUpdateClause(), b.ID, current(r).ID).Scan(&lock); e != nil {
		return e
	}
	rows, e := tx.QueryContext(r.Context(), "SELECT id,url,title,ordinal FROM chapters WHERE book_id=? ORDER BY ordinal", b.ID)
	if e != nil {
		return e
	}
	existing := map[string]string{}
	oldCount := 0
	for rows.Next() {
		var cid, url, title string
		var ord int
		if e = rows.Scan(&cid, &url, &title, &ord); e != nil {
			rows.Close()
			return e
		}
		existing[url] = cid
		oldCount++
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(r.Context(), "UPDATE chapters SET ordinal=ordinal+100000 WHERE book_id=?", b.ID); e != nil {
		return e
	}
	kept := map[string]bool{}
	for i, c := range detail.Chapters {
		cid := existing[c.URL]
		if cid != "" && !kept[cid] {
			_, e = tx.ExecContext(r.Context(), "UPDATE chapters SET ordinal=?,title=? WHERE id=?", i, clip(c.Title, 1000), cid)
			kept[cid] = true
		} else {
			cid = id()
			_, e = tx.ExecContext(r.Context(), "INSERT INTO chapters(id,book_id,ordinal,title,url) VALUES(?,?,?,?,?)", cid, b.ID, i, clip(c.Title, 1000), c.URL)
		}
		if e != nil {
			return e
		}
	}
	if _, e = tx.ExecContext(r.Context(), "DELETE FROM bookmarks WHERE book_id=? AND chapter_id IN (SELECT id FROM chapters WHERE book_id=? AND ordinal>=100000)", b.ID, b.ID); e != nil {
		return e
	}
	if _, e = tx.ExecContext(r.Context(), "DELETE FROM progress WHERE book_id=? AND chapter_id IN (SELECT id FROM chapters WHERE book_id=? AND ordinal>=100000)", b.ID, b.ID); e != nil {
		return e
	}
	if _, e = tx.ExecContext(r.Context(), "DELETE FROM chapters WHERE book_id=? AND ordinal>=100000", b.ID); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	respond(w, map[string]int{"chapterCount": len(detail.Chapters), "previousCount": oldCount})
	return nil
}
