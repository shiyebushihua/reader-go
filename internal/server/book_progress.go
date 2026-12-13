package server

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"net/http"
)

type Progress struct {
	ChapterID    string  `json:"chapterId"`
	ChapterTitle string  `json:"chapterTitle"`
	ChapterIndex int     `json:"chapterIndex"`
	Position     float64 `json:"position"`
	Version      int64   `json:"version"`
}

func (s *Server) getProgress(w http.ResponseWriter, r *http.Request) error {
	b, e := s.book(r.Context(), current(r).ID, r.PathValue("id"))
	if e != nil {
		return e
	}
	if b.Progress == nil {
		respond(w, Progress{})
	} else {
		respond(w, b.Progress)
	}
	return nil
}

func (s *Server) putProgress(w http.ResponseWriter, r *http.Request) error {
	var v Progress
	if e := decode(w, r, &v); e != nil {
		return e
	}
	if math.IsNaN(v.Position) || math.IsInf(v.Position, 0) || v.Position < 0 || v.Position > 1 || v.Version < 0 {
		return fail(400, "PROGRESS", "进度值无效")
	}
	tx, e := s.db.BeginTx(r.Context(), nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var bid string
	e = tx.QueryRowContext(r.Context(), "SELECT id FROM books WHERE id=? AND user_id=?"+s.forUpdateClause(), r.PathValue("id"), current(r).ID).Scan(&bid)
	if errors.Is(e, sql.ErrNoRows) {
		return fail(404, "NOT_FOUND", "书籍不存在")
	}
	if e != nil {
		return e
	}
	if e = tx.QueryRowContext(r.Context(), "SELECT title,ordinal FROM chapters WHERE id=? AND book_id=?", v.ChapterID, bid).Scan(&v.ChapterTitle, &v.ChapterIndex); errors.Is(e, sql.ErrNoRows) {
		return fail(400, "CHAPTER", "章节不属于此书籍")
	}
	if e != nil {
		return e
	}
	var old int64
	e = tx.QueryRowContext(r.Context(), "SELECT version FROM progress WHERE book_id=?", bid).Scan(&old)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	if old != v.Version {
		return fail(409, "PROGRESS_CONFLICT", "其他设备已更新进度，请刷新后重试")
	}
	v.Version = old + 1
	if e = s.saveProgress(r.Context(), tx, bid, v); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	respond(w, v)
	return nil
}

// Both callers hold the book lock and pass the incremented version.
func (s *Server) saveProgress(ctx context.Context, tx *sql.Tx, bid string, v Progress) error {
	if v.Version == 1 {
		_, err := tx.ExecContext(ctx, "INSERT INTO progress(book_id,chapter_id,position,version) VALUES(?,?,?,?)", bid, v.ChapterID, v.Position, v.Version)
		return err
	}
	now := "CURRENT_TIMESTAMP(6)"
	if s.isSQLite() {
		now = "strftime('%Y-%m-%d %H:%M:%f','now')"
	}
	_, err := tx.ExecContext(ctx, "UPDATE progress SET chapter_id=?,position=?,version=?,updated_at="+now+" WHERE book_id=?", v.ChapterID, v.Position, v.Version, bid)
	return err
}
