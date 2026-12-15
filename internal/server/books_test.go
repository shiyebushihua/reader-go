package server

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"readergo/internal/engine"
)

func TestSQLiteBookProgress(t *testing.T) { checkBookProgress(t, DriverSQLite) }

func TestMySQLBookProgress(t *testing.T) {
	if os.Getenv("READER_INTEGRATION") != "1" {
		t.Skip("requires dedicated MySQL database and READER_INTEGRATION=1")
	}
	checkBookProgress(t, DriverMySQL)
}

func checkBookProgress(t *testing.T, driver DBDriver) {
	t.Setenv("READER_DB_DRIVER", string(driver))
	cfg := Config{DataDir: t.TempDir()}
	db, _, err := OpenDBWithConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	uid, bid, sid := id(), id(), id()
	ctx := context.WithValue(t.Context(), userKey{}, User{ID: uid})
	if err := MigrateDB(ctx, db, driver); err != nil {
		t.Fatal(err)
	}
	s := &Server{db: db, cfg: cfg}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO users(id,username,password_hash,role) VALUES(?,?,'x','user')", uid, uid)
	defer exec("DELETE FROM users WHERE id=?", uid)
	exec("INSERT INTO sources(id,user_id,source_key,name,url,rule) VALUES(?,?,?,'new source','','{}')", sid, uid, sid)
	defer exec("DELETE FROM sources WHERE id=?", sid)
	exec("INSERT INTO books(id,user_id,title,cover,intro,kind,url,identity_hash) VALUES(?,?,'story','','','online','',?)", bid, uid, bid)
	first, second := id(), id()
	exec("INSERT INTO chapters(id,book_id,ordinal,title,url) VALUES(?,?,0,'first',''),(?,?,1,'second','')", first, bid, second, bid)
	r := httptest.NewRequestWithContext(ctx, "GET", "/", nil)
	r.SetPathValue("id", bid)
	get := func(h handler, dst any) {
		t.Helper()
		w := httptest.NewRecorder()
		if err := h(w, r); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(w.Body.Bytes(), &struct{ Data any }{dst}); err != nil {
			t.Fatal(err)
		}
	}
	var single Book
	get(s.getBook, &single)
	if single.Progress != nil {
		t.Fatal("unexpected initial progress")
	}
	put := func(cid string, version int64) {
		t.Helper()
		body, _ := json.Marshal(Progress{ChapterID: cid, Position: 0.4, Version: version})
		req := httptest.NewRequestWithContext(ctx, "PUT", "/", strings.NewReader(string(body)))
		req.SetPathValue("id", bid)
		req.Header.Set("Content-Type", "application/json")
		if err := s.putProgress(httptest.NewRecorder(), req); err != nil {
			t.Fatal(err)
		}
	}
	backdate := func() { exec("UPDATE progress SET updated_at='2000-01-01 00:00:00' WHERE book_id=?", bid) }
	checkTime := func() {
		t.Helper()
		var updated time.Time
		if err := db.QueryRow("SELECT updated_at FROM progress WHERE book_id=?", bid).Scan(&updated); err != nil || updated.Year() <= 2000 {
			t.Fatalf("updated_at=%v err=%v", updated, err)
		}
	}
	put(first, 0)
	backdate()
	put(second, 1)
	checkTime()
	get(s.getBook, &single)
	want := Progress{ChapterID: second, ChapterTitle: "second", ChapterIndex: 1, Version: 2, Position: 0.4}
	if single.Progress == nil || *single.Progress != want {
		t.Fatalf("single progress: %+v", single.Progress)
	}
	backdate()
	detail := engine.Detail{Chapters: []engine.Chapter{{Title: "second"}, {Title: "last"}}}
	if err := s.applyBookSource(httptest.NewRecorder(), r, single, Source{ID: sid}, changeSourceRequest{URL: "new"}, detail); err != nil {
		t.Fatal(err)
	}
	checkTime()
	var shelf []Book
	get(s.books, &shelf)
	if len(shelf) != 1 || shelf[0].SourceName != "new source" || shelf[0].Progress == nil {
		t.Fatalf("shelf: %+v", shelf)
	}
	p := shelf[0].Progress
	if p.Version != 3 || p.Position != 0.4 || p.ChapterIndex != 0 || p.ChapterTitle != "second" || p.ChapterID == second {
		t.Fatalf("after switch: %+v", p)
	}
	if driver == DriverSQLite {
		exec(`WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i<1000)
		INSERT INTO books(id,user_id,title,cover,intro,kind,url,identity_hash,created_at)
		SELECT 'b'||i,?,'other','','','txt','',i,'2001-01-01 00:00:00' FROM n`, uid)
		exec(`WITH RECURSIVE n(i) AS (VALUES(2) UNION ALL SELECT i+1 FROM n WHERE i<20000)
		INSERT INTO chapters(id,book_id,ordinal,title,url) SELECT 'c'||i,?,i,i,'' FROM n`, bid)
		get(s.books, &shelf)
		if len(shelf) != 1001 || shelf[0].ID != bid || shelf[0].ChapterCount != 20001 {
			t.Fatalf("wrong shelf order/count, len=%d", len(shelf))
		}
		var list []Chapter
		get(s.chapters, &list)
		if len(list) != 20001 || list[20000].Index != 20000 || list[0].ID != p.ChapterID {
			t.Fatalf("wrong chapter order/count, len=%d", len(list))
		}
	}
}

func TestMySQLProgressUpdateSQL(t *testing.T) {
	t.Setenv("READER_DB_DRIVER", "mysql")
	s, m := testServer(t)
	m.ExpectBegin()
	m.ExpectExec(`UPDATE progress SET .*updated_at=CURRENT_TIMESTAMP\(6\) WHERE book_id=\?`).WithArgs("c", 0.5, int64(2), "b").WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectCommit()
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := s.saveProgress(t.Context(), tx, "b", Progress{ChapterID: "c", Position: 0.5, Version: 2}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestExportBookReadsImportedChapterFiles(t *testing.T) {
	t.Setenv("READER_DB_DRIVER", "sqlite")
	cfg := Config{DataDir: t.TempDir()}
	db, _, err := OpenDBWithConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	uid, bid, cid := id(), id(), id()
	ctx := context.WithValue(t.Context(), userKey{}, User{ID: uid})
	if err := MigrateDB(ctx, db, DriverSQLite); err != nil {
		t.Fatal(err)
	}
	s := &Server{db: db, cfg: cfg}
	if _, err := db.ExecContext(ctx, "INSERT INTO users(id,username,password_hash,role) VALUES(?,?,'x','user')", uid, uid); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO books(id,user_id,title,cover,intro,kind,url,identity_hash) VALUES(?,?,'导出测试','','','txt','',?)", bid, uid, bid); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO chapters(id,book_id,ordinal,title,url) VALUES(?,?,0,'第一章','')", cid, bid); err != nil {
		t.Fatal(err)
	}
	importDir := filepath.Join(cfg.DataDir, "books", bid)
	if err := os.MkdirAll(importDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(importDir, cid+".txt"), []byte("导入书籍的正文内容"), 0600); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(ctx, "GET", "/", nil)
	r.SetPathValue("id", bid)
	w := httptest.NewRecorder()
	if err := s.exportBook(w, r); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("missing attachment header: %q", w.Header().Get("Content-Disposition"))
	}
	body := w.Body.String()
	if !strings.Contains(body, "导入书籍的正文内容") {
		t.Fatalf("export missing imported chapter content: %q", body)
	}
	if strings.Contains(body, "本章暂未缓存至本地") {
		t.Fatalf("export used wrong cache dir: %q", body)
	}
}
