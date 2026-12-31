package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAdminSharedSourcesForReaders(t *testing.T) {
	t.Setenv("READER_DB_DRIVER", string(DriverSQLite))
	cfg := Config{DataDir: t.TempDir()}
	db, _, err := OpenDBWithConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	adminID, reader1ID, reader2ID := id(), id(), id()
	if err := MigrateDB(t.Context(), db, DriverSQLite); err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(t.Context(), q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO users(id,username,password_hash,role,status,must_change) VALUES(?,?,'x','admin','active',0)", adminID, "admin")
	exec("INSERT INTO users(id,username,password_hash,role,status,must_change) VALUES(?,?,'x','user','active',0)", reader1ID, "reader1")
	exec("INSERT INTO users(id,username,password_hash,role,status,must_change) VALUES(?,?,'x','user','active',0)", reader2ID, "reader2")

	srcA, srcB, srcPrivate := id(), id(), id()
	exec("INSERT INTO sources(id,user_id,source_key,name,url,group_name,enabled,rule) VALUES(?,?,?,?,?,?,1,'{}')", srcA, adminID, digest("https://a.example"), "共享源A", "https://a.example", "精选")
	exec("INSERT INTO sources(id,user_id,source_key,name,url,group_name,enabled,rule) VALUES(?,?,?,?,?,?,1,'{}')", srcB, adminID, digest("https://b.example"), "共享源B", "https://b.example", "备用")
	exec("INSERT INTO sources(id,user_id,source_key,name,url,group_name,enabled,rule) VALUES(?,?,?,?,?,?,1,'{}')", srcPrivate, reader1ID, digest("https://private.example"), "读者1自建源", "https://private.example", "自建")

	s := New(db, cfg, nil)
	ctxFor := func(uid, role string) context.Context {
		return context.WithValue(t.Context(), userKey{}, User{ID: uid, Username: uid, Role: role, Status: "active"})
	}

	// 1. Brand new reader2 with 0 personal sources sees both admin shared sources.
	r2Ctx := ctxFor(reader2ID, "user")
	w := httptest.NewRecorder()
	if err := s.sources(w, httptest.NewRequestWithContext(r2Ctx, "GET", "/api/v1/sources?brief=1&enabled=true", nil)); err != nil {
		t.Fatal(err)
	}
	var listResp struct {
		Data []Source `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Data) != 2 {
		t.Fatalf("reader2 should see 2 admin shared sources (not reader1 personal), got %d: %+v", len(listResp.Data), listResp.Data)
	}
	for _, item := range listResp.Data {
		if !item.Shared {
			t.Fatalf("expected admin source %q to have shared=true for reader2", item.Name)
		}
	}

	// 2. Paginated list & groups & resolveSearchSources also include admin shared sources.
	wPage := httptest.NewRecorder()
	if err := s.sources(wPage, httptest.NewRequestWithContext(r2Ctx, "GET", "/api/v1/sources?page=1&pageSize=10", nil)); err != nil {
		t.Fatal(err)
	}
	var pageResp struct {
		Data []Source `json:"data"`
		Meta struct {
			Total int `json:"total"`
		} `json:"meta"`
	}
	if err := json.Unmarshal(wPage.Body.Bytes(), &pageResp); err != nil {
		t.Fatal(err)
	}
	if pageResp.Meta.Total != 2 || len(pageResp.Data) != 2 {
		t.Fatalf("unexpected paginated sources for reader2: total=%d len=%d", pageResp.Meta.Total, len(pageResp.Data))
	}

	wGroups := httptest.NewRecorder()
	if err := s.sourceGroups(wGroups, httptest.NewRequestWithContext(r2Ctx, "GET", "/api/v1/sources/groups", nil)); err != nil {
		t.Fatal(err)
	}
	var groupsResp struct {
		Data []string `json:"data"`
	}
	if err := json.Unmarshal(wGroups.Body.Bytes(), &groupsResp); err != nil {
		t.Fatal(err)
	}
	if len(groupsResp.Data) != 2 {
		t.Fatalf("expected 2 shared source groups for reader2, got %+v", groupsResp.Data)
	}

	searchSources, err := s.resolveSearchSources(r2Ctx, reader2ID, nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(searchSources) != 2 {
		t.Fatalf("expected 2 searchable sources for reader2, got %d", len(searchSources))
	}

	// 3. Reader2 can resolve shared source by ID for reading/caching, but CANNOT edit or delete it.
	if got, err := s.source(r2Ctx, reader2ID, srcA, true); err != nil || !got.Shared {
		t.Fatalf("reader2 should resolve shared source A, got=%+v err=%v", got, err)
	}
	updReq := httptest.NewRequestWithContext(r2Ctx, "PUT", "/api/v1/sources/"+srcA, strings.NewReader(`{"name":"hacked"}`))
	updReq.SetPathValue("id", srcA)
	var apiErr *apiError
	if err := s.updateSource(httptest.NewRecorder(), updReq); !errors.As(err, &apiErr) || apiErr.status != 403 {
		t.Fatalf("expected 403 when reader edits shared source, got: %v", err)
	}
	delReq := httptest.NewRequestWithContext(r2Ctx, "DELETE", "/api/v1/sources/"+srcA, nil)
	delReq.SetPathValue("id", srcA)
	if err := s.deleteSource(httptest.NewRecorder(), delReq); !errors.As(err, &apiErr) || apiErr.status != 404 {
		t.Fatalf("expected 404 when reader deletes shared source, got: %v", err)
	}

	// 4. Reader1 overrides srcA with personal copy: should see 3 total (personal override A + shared B + personal private), no duplicate A.
	srcAOverride := id()
	exec("INSERT INTO sources(id,user_id,source_key,name,url,group_name,enabled,rule) VALUES(?,?,?,?,?,?,1,'{}')", srcAOverride, reader1ID, digest("https://a.example"), "个人覆盖源A", "https://a.example", "自建")
	r1Ctx := ctxFor(reader1ID, "user")
	r1Sources, err := s.resolveSearchSources(r1Ctx, reader1ID, nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(r1Sources) != 3 {
		t.Fatalf("reader1 should have 3 deduplicated sources (override A + shared B + personal), got %d: %+v", len(r1Sources), r1Sources)
	}
	for _, item := range r1Sources {
		if item.ID == srcA {
			t.Fatalf("admin shared source A should be shadowed by reader1's personal override")
		}
	}

	// 5. Admin sees own sources with shared=false.
	adminCtx := ctxFor(adminID, "admin")
	adminSources, err := s.resolveSearchSources(adminCtx, adminID, nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(adminSources) != 2 || adminSources[0].Shared || adminSources[1].Shared {
		t.Fatalf("admin should own both sources with shared=false, got %+v", adminSources)
	}
}
