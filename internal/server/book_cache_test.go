package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"readergo/internal/engine"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestResolveCacheConcurrency(t *testing.T) {
	t.Setenv("READER_CACHE_CONCURRENCY", "")
	if got := resolveCacheConcurrency(0); got != defaultChapterCacheConcurrency {
		t.Fatalf("default concurrency=%d want=%d", got, defaultChapterCacheConcurrency)
	}
	if got := resolveCacheConcurrency(4); got != 4 {
		t.Fatalf("explicit concurrency=%d want=4", got)
	}
	if got := resolveCacheConcurrency(99); got != maxChapterCacheConcurrency {
		t.Fatalf("clamped concurrency=%d want=%d", got, maxChapterCacheConcurrency)
	}
	t.Setenv("READER_CACHE_CONCURRENCY", "12")
	if got := resolveCacheConcurrency(0); got != 12 {
		t.Fatalf("env concurrency=%d want=12", got)
	}
	t.Setenv("READER_CACHE_CONCURRENCY", "100")
	if got := resolveCacheConcurrency(0); got != maxChapterCacheConcurrency {
		t.Fatalf("env clamped concurrency=%d want=%d", got, maxChapterCacheConcurrency)
	}
}

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "nested", "chap.txt")
	if err := writeFileAtomic(dest, []byte("hello chapter")); err != nil {
		t.Fatalf("writeFileAtomic first write failed: %v", err)
	}
	if err := writeFileAtomic(dest, []byte("updated chapter")); err != nil {
		t.Fatalf("writeFileAtomic overwrite failed: %v", err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatalf("read failed: %v", err)
	}
	if string(got) != "updated chapter" {
		t.Fatalf("got=%q want=%q", string(got), "updated chapter")
	}
}

func TestCacheChaptersConcurrentWorkerPool(t *testing.T) {
	t.Setenv("READER_DB_DRIVER", string(DriverSQLite))
	cfg := Config{DataDir: t.TempDir()}
	db, _, err := OpenDBWithConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	uid, bid, sid := id(), id(), id()
	ctx := context.WithValue(t.Context(), userKey{}, User{ID: uid})
	if err := MigrateDB(ctx, db, DriverSQLite); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO users(id,username,password_hash,role) VALUES(?,?,'x','user')", uid, uid)
	exec("INSERT INTO sources(id,user_id,source_key,name,url,rule) VALUES(?,?,?,'mock source','https://example.test','{}')", sid, uid, sid)
	exec("INSERT INTO books(id,user_id,source_id,title,cover,intro,kind,url,identity_hash) VALUES(?,?,?,'concurrent book','','','online','https://example.test/book',?)", bid, uid, sid, bid)

	const totalChapters = 16
	for i := 0; i < totalChapters; i++ {
		exec(
			"INSERT INTO chapters(id,book_id,ordinal,title,url) VALUES(?,?,?,?,?)",
			fmt.Sprintf("ch-%02d", i),
			bid,
			i,
			fmt.Sprintf("第%d章", i+1),
			fmt.Sprintf("https://example.test/ch/%d", i),
		)
	}

	var inflight atomic.Int64
	var maxInflight atomic.Int64
	s := &Server{
		db:  db,
		cfg: cfg,
		fetchChapter: func(ctx context.Context, _ engine.Source, chapURL, _ string) (string, error) {
			cur := inflight.Add(1)
			for {
				prev := maxInflight.Load()
				if cur <= prev || maxInflight.CompareAndSwap(prev, cur) {
					break
				}
			}
			defer inflight.Add(-1)
			time.Sleep(25 * time.Millisecond)
			if strings.HasSuffix(chapURL, "/5") {
				return "", fmt.Errorf("simulated upstream failure")
			}
			return "正文内容 " + chapURL, nil
		},
	}

	req := httptest.NewRequestWithContext(ctx, "POST", "/api/v1/books/"+bid+"/cache", strings.NewReader(`{"fromOrdinal":0,"count":16,"concurrency":6}`))
	req.SetPathValue("id", bid)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	if err := s.cacheChapters(w, req); err != nil {
		t.Fatalf("cacheChapters failed: %v", err)
	}

	var resp struct {
		Data struct {
			OK          bool  `json:"ok"`
			Cached      int64 `json:"cached"`
			Skipped     int64 `json:"skipped"`
			Failed      int64 `json:"failed"`
			Total       int   `json:"total"`
			Concurrency int   `json:"concurrency"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response failed: %v body=%s", err, w.Body.String())
	}
	if !resp.Data.OK || resp.Data.Total != totalChapters || resp.Data.Cached != totalChapters-1 || resp.Data.Failed != 1 || resp.Data.Skipped != 0 || resp.Data.Concurrency != 6 {
		t.Fatalf("unexpected cache response: %+v", resp.Data)
	}
	if peak := maxInflight.Load(); peak < 2 || peak > 6 {
		t.Fatalf("expected concurrent execution in [2, 6], got peak=%d", peak)
	}

	// Second call should skip all 15 already cached chapters and retry only the previously failed one.
	s.fetchChapter = func(ctx context.Context, _ engine.Source, chapURL, _ string) (string, error) {
		return "补抓成功 " + chapURL, nil
	}
	req2 := httptest.NewRequestWithContext(ctx, "POST", "/api/v1/books/"+bid+"/cache", strings.NewReader(`{"fromOrdinal":0,"count":16,"concurrency":4}`))
	req2.SetPathValue("id", bid)
	req2.Header.Set("Content-Type", "application/json")
	w2 := httptest.NewRecorder()
	if err := s.cacheChapters(w2, req2); err != nil {
		t.Fatalf("second cacheChapters failed: %v", err)
	}
	var resp2 struct {
		Data struct {
			Cached  int64 `json:"cached"`
			Skipped int64 `json:"skipped"`
			Failed  int64 `json:"failed"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w2.Body.Bytes(), &resp2); err != nil {
		t.Fatalf("unmarshal second response failed: %v", err)
	}
	if resp2.Data.Cached != 1 || resp2.Data.Skipped != totalChapters-1 || resp2.Data.Failed != 0 {
		t.Fatalf("unexpected second cache response: %+v", resp2.Data)
	}
}
