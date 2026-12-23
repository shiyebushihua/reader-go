package server

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Book struct {
	ID           string    `json:"id"`
	Title        string    `json:"title"`
	Author       string    `json:"author"`
	Cover        string    `json:"cover"`
	Intro        string    `json:"intro"`
	Kind         string    `json:"kind"`
	Group        string    `json:"group"`
	IsPrivate    bool      `json:"isPrivate"`
	SourceID     string    `json:"sourceId"`
	URL          string    `json:"url"`
	ChapterCount int       `json:"chapterCount"`
	Progress     *Progress `json:"progress"`
	CreatedAt    time.Time `json:"createdAt"`
	SourceName   string    `json:"sourceName,omitempty"`
}

const bookQuery = `SELECT b.id,b.title,b.author,b.cover,b.intro,b.kind,b.group_name,b.is_private,
    COALESCE(b.source_id,''),b.url,b.created_at,
    (SELECT COUNT(*) FROM chapters c WHERE c.book_id=b.id),
    p.chapter_id,p.position,p.version,COALESCE(pc.title,''),COALESCE(pc.ordinal,-1),COALESCE(src.name,'')
FROM books b
LEFT JOIN progress p ON p.book_id=b.id
LEFT JOIN chapters pc ON pc.id=p.chapter_id AND pc.book_id=b.id
LEFT JOIN sources src ON src.id=b.source_id AND src.user_id=b.user_id
`

type scanner interface{ Scan(...any) error }

func scanBook(row scanner) (Book, error) {
	var b Book
	var p Progress
	var ch sql.NullString
	var pos sql.NullFloat64
	var ver sql.NullInt64
	e := row.Scan(&b.ID, &b.Title, &b.Author, &b.Cover, &b.Intro, &b.Kind, &b.Group, &b.IsPrivate, &b.SourceID, &b.URL, &b.CreatedAt,
		&b.ChapterCount, &ch, &pos, &ver, &p.ChapterTitle, &p.ChapterIndex, &b.SourceName)
	if ch.Valid {
		p.ChapterID, p.Position, p.Version = ch.String, pos.Float64, ver.Int64
		b.Progress = &p
	}
	if b.SourceName == "" && b.Kind != "online" {
		b.SourceName = "本地导入"
	}
	return b, e
}

func (s *Server) book(ctx context.Context, uid, bid string) (Book, error) {
	b, e := scanBook(s.db.QueryRowContext(ctx, bookQuery+"WHERE b.id=? AND b.user_id=?", bid, uid))
	if errors.Is(e, sql.ErrNoRows) {
		return b, fail(404, "BOOK_NOT_FOUND", "书籍不存在")
	}
	if e != nil {
		return b, e
	}
	if b.IsPrivate {
		if unlocked, _ := s.isVaultUnlockedCtx(ctx); !unlocked {
			return Book{}, fail(403, "VAULT_LOCKED", "该书籍位于隐私空间，请先在书架验证密码解锁")
		}
	}
	return b, nil
}

func (s *Server) books(w http.ResponseWriter, r *http.Request) error {
	scope := strings.TrimSpace(r.URL.Query().Get("scope"))
	var whereClause string
	if scope == "private" {
		if unlocked, _ := s.isVaultUnlockedCtx(r.Context()); !unlocked {
			return fail(403, "VAULT_LOCKED", "请先验证密码进入隐私空间")
		}
		whereClause = "WHERE b.user_id=? AND b.is_private=TRUE ORDER BY COALESCE(p.updated_at,b.created_at) DESC,b.id"
	} else {
		whereClause = "WHERE b.user_id=? AND b.is_private=FALSE ORDER BY COALESCE(p.updated_at,b.created_at) DESC,b.id"
	}
	rows, e := s.db.QueryContext(r.Context(), bookQuery+whereClause, current(r).ID)
	if e != nil {
		return e
	}
	defer rows.Close()
	list := []Book{}
	for rows.Next() {
		b, e := scanBook(rows)
		if e != nil {
			return e
		}
		list = append(list, b)
	}
	if e = rows.Err(); e != nil {
		return e
	}

	respond(w, list)
	return nil
}

func (s *Server) getBook(w http.ResponseWriter, r *http.Request) error {
	b, e := s.book(r.Context(), current(r).ID, r.PathValue("id"))
	if e != nil {
		return e
	}

	respond(w, b)
	return nil
}

func (s *Server) updateBook(w http.ResponseWriter, r *http.Request) error {
	b, e := s.book(r.Context(), current(r).ID, r.PathValue("id"))
	if e != nil {
		return e
	}
	var v struct {
		Group     *string `json:"group"`
		IsPrivate *bool   `json:"isPrivate"`
	}
	if e := decode(w, r, &v); e != nil {
		return e
	}
	newGroup := b.Group
	if v.Group != nil {
		if len(*v.Group) > 255 {
			return fail(400, "GROUP", "分组名称过长")
		}
		newGroup = *v.Group
	}
	newPrivate := b.IsPrivate
	if v.IsPrivate != nil {
		newPrivate = *v.IsPrivate
	}
	if _, e := s.db.ExecContext(r.Context(), "UPDATE books SET group_name=?,is_private=? WHERE id=? AND user_id=?", newGroup, newPrivate, b.ID, current(r).ID); e != nil {
		return e
	}
	b.Group = newGroup
	b.IsPrivate = newPrivate
	respond(w, b)
	return nil
}

func (s *Server) deleteBook(w http.ResponseWriter, r *http.Request) error {
	b, e := s.book(r.Context(), current(r).ID, r.PathValue("id"))
	if e != nil {
		return e
	}
	if _, e = s.db.ExecContext(r.Context(), "DELETE FROM books WHERE id=? AND user_id=?", b.ID, current(r).ID); e != nil {
		return e
	}
	_ = os.RemoveAll(filepath.Join(s.cfg.DataDir, "cache", "books", b.ID))
	if e = os.RemoveAll(filepath.Join(s.cfg.DataDir, "books", b.ID)); e != nil {
		return fail(500, "FILE_CLEANUP", "记录已移除，但文件清理失败，请联系管理员")
	}
	respond(w, map[string]bool{"ok": true})
	return nil
}

func validateBook(b Book) error {
	if b.Title == "" || len(b.Title) > 2000 || len(b.Author) > 1000 || len(b.Intro) > 1<<20 || len(b.Cover) > 4096 {
		return fail(400, "BOOK_FIELDS", "书籍元信息无效或过长")
	}
	return nil
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

func insertBook(ctx context.Context, tx *sql.Tx, uid string, b Book, identity string) error {
	var sid any
	if b.SourceID != "" {
		sid = b.SourceID
	}
	_, e := tx.ExecContext(ctx, "INSERT INTO books(id,user_id,title,author,cover,intro,kind,source_id,url,identity_hash) VALUES(?,?,?,?,?,?,?,?,?,?)", b.ID, uid, clip(b.Title, 500), clip(b.Author, 250), b.Cover, b.Intro, b.Kind, sid, b.URL, identity)
	return e
}

type chapterRecord struct {
	ID      string
	Ordinal int
	Title   string
	URL     string
}

func batchInsertChapterRecords(ctx context.Context, tx *sql.Tx, bookID string, records []chapterRecord) error {
	const batchSize = 500
	for i := 0; i < len(records); i += batchSize {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := i + batchSize
		if end > len(records) {
			end = len(records)
		}
		batch := records[i:end]
		var query strings.Builder
		query.WriteString("INSERT INTO chapters(id,book_id,ordinal,title,url) VALUES ")
		args := make([]any, 0, len(batch)*5)
		for j, c := range batch {
			if j > 0 {
				query.WriteString(",")
			}
			query.WriteString("(?,?,?,?,?)")
			args = append(args, c.ID, bookID, c.Ordinal, clip(c.Title, 1000), c.URL)
		}
		if _, err := tx.ExecContext(ctx, query.String(), args...); err != nil {
			return err
		}
	}
	return nil
}
