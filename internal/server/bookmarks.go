package server

import (
	"net/http"
)

func (s *Server) bookmarks(w http.ResponseWriter, r *http.Request) error {
	b, e := s.book(r.Context(), current(r).ID, r.PathValue("id"))
	if e != nil {
		return e
	}
	if r.Method == "POST" {
		var v struct {
			ChapterID string `json:"chapterId"`
			Position  float64
			Note      string
		}
		if e = decode(w, r, &v); e != nil {
			return e
		}
		if v.Position < 0 || v.Position > 1 || len([]rune(v.Note)) > 1000 {
			return fail(400, "BOOKMARK", "书签参数无效")
		}
		var n int
		if e = s.db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM chapters WHERE id=? AND book_id=?", v.ChapterID, b.ID).Scan(&n); e != nil {
			return e
		}
		if n == 0 {
			return fail(400, "CHAPTER", "章节不存在")
		}
		iid := id()
		if _, e = s.db.ExecContext(r.Context(), "INSERT INTO bookmarks(id,book_id,chapter_id,position,note) VALUES(?,?,?,?,?)", iid, b.ID, v.ChapterID, v.Position, v.Note); e != nil {
			return e
		}
		var ctitle string
		_ = s.db.QueryRowContext(r.Context(), "SELECT title FROM chapters WHERE id=? AND book_id=?", v.ChapterID, b.ID).Scan(&ctitle)
		respond(w, map[string]any{"id": iid, "chapterId": v.ChapterID, "chapterTitle": ctitle, "position": v.Position, "note": v.Note})
		return nil
	}
	rows, e := s.db.QueryContext(r.Context(), "SELECT b.id, b.chapter_id, COALESCE(c.title, ''), b.position, b.note FROM bookmarks b LEFT JOIN chapters c ON b.chapter_id=c.id WHERE b.book_id=? ORDER BY b.created_at DESC LIMIT 1000", b.ID)
	if e != nil {
		return e
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var iid, cid, ctitle, note string
		var pos float64
		if e = rows.Scan(&iid, &cid, &ctitle, &pos, &note); e != nil {
			return e
		}
		list = append(list, map[string]any{"id": iid, "chapterId": cid, "chapterTitle": ctitle, "position": pos, "note": note})
	}
	if e = rows.Err(); e != nil {
		return e
	}
	respond(w, list)
	return nil
}

func (s *Server) deleteBookmark(w http.ResponseWriter, r *http.Request) error {
	res, e := s.db.ExecContext(r.Context(), "DELETE FROM bookmarks WHERE id=? AND book_id IN (SELECT id FROM books WHERE user_id=?)", r.PathValue("id"), current(r).ID)
	if e != nil {
		return e
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fail(404, "NOT_FOUND", "书签不存在")
	}
	respond(w, map[string]bool{"ok": true})
	return nil
}
