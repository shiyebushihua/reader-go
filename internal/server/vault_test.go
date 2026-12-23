package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestPrivacyVaultLifecycle(t *testing.T) {
	t.Setenv("READER_DB_DRIVER", string(DriverSQLite))
	cfg := Config{DataDir: t.TempDir()}
	db, _, err := OpenDBWithConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	uid := id()
	pubBookID := id()
	privBookID := id()
	ctx := context.WithValue(t.Context(), userKey{}, User{ID: uid, Username: "alice", Role: "user", Status: "active"})
	ctx = context.WithValue(ctx, sessionKey{}, "sess-hash-1")

	if err := MigrateDB(ctx, db, DriverSQLite); err != nil {
		t.Fatal(err)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte("MySecretPass123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO users(id,username,password_hash,role,status,must_change) VALUES(?,?,?,'user','active',0)", uid, "alice", string(hash))
	exec("INSERT INTO books(id,user_id,title,cover,intro,kind,url,identity_hash) VALUES(?,?,'Public Book','','','txt','',?)", pubBookID, uid, pubBookID)
	exec("INSERT INTO books(id,user_id,title,cover,intro,kind,url,identity_hash) VALUES(?,?,'Secret Book','','','txt','',?)", privBookID, uid, privBookID)

	s := New(db, cfg, nil)

	// 1. Move Secret Book into privacy space while vault is locked.
	patchReq := httptest.NewRequestWithContext(ctx, "PATCH", "/api/v1/books/"+privBookID, strings.NewReader(`{"isPrivate":true}`))
	patchReq.SetPathValue("id", privBookID)
	patchW := httptest.NewRecorder()
	if err := s.updateBook(patchW, patchReq); err != nil {
		t.Fatalf("moving book to privacy space failed: %v", err)
	}
	var movedResp struct {
		Data Book `json:"data"`
	}
	if err := json.Unmarshal(patchW.Body.Bytes(), &movedResp); err != nil {
		t.Fatal(err)
	}
	if !movedResp.Data.IsPrivate {
		t.Fatalf("expected moved book to be private")
	}

	// 2. Normal shelf hides the private book.
	listW := httptest.NewRecorder()
	if err := s.books(listW, httptest.NewRequestWithContext(ctx, "GET", "/api/v1/books", nil)); err != nil {
		t.Fatal(err)
	}
	var pubList struct {
		Data []Book `json:"data"`
	}
	if err := json.Unmarshal(listW.Body.Bytes(), &pubList); err != nil {
		t.Fatal(err)
	}
	if len(pubList.Data) != 1 || pubList.Data[0].ID != pubBookID {
		t.Fatalf("public shelf should only contain public book, got: %+v", pubList.Data)
	}

	// 3. Private shelf and direct private book access are blocked while locked.
	privListErr := s.books(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, "GET", "/api/v1/books?scope=private", nil))
	var apiErr *apiError
	if !errors.As(privListErr, &apiErr) || apiErr.status != 403 || apiErr.code != "VAULT_LOCKED" {
		t.Fatalf("expected 403 VAULT_LOCKED on locked private shelf, got: %v", privListErr)
	}
	getPrivReq := httptest.NewRequestWithContext(ctx, "GET", "/api/v1/books/"+privBookID, nil)
	getPrivReq.SetPathValue("id", privBookID)
	if err := s.getBook(httptest.NewRecorder(), getPrivReq); !errors.As(err, &apiErr) || apiErr.code != "VAULT_LOCKED" {
		t.Fatalf("expected VAULT_LOCKED on direct private book access, got: %v", err)
	}

	// 4. Wrong password is rejected.
	badUnlockReq := httptest.NewRequestWithContext(ctx, "POST", "/api/v1/vault/unlock", strings.NewReader(`{"password":"wrong-password"}`))
	badUnlockReq.RemoteAddr = "127.0.0.1:12345"
	if err := s.vaultUnlock(httptest.NewRecorder(), badUnlockReq); !errors.As(err, &apiErr) || apiErr.status != 403 || apiErr.code != "INVALID_PASSWORD" {
		t.Fatalf("expected 403 INVALID_PASSWORD, got: %v", err)
	}

	// 5. Correct password unlocks vault.
	okUnlockReq := httptest.NewRequestWithContext(ctx, "POST", "/api/v1/vault/unlock", strings.NewReader(`{"password":"MySecretPass123"}`))
	okUnlockReq.RemoteAddr = "127.0.0.1:12345"
	okUnlockW := httptest.NewRecorder()
	if err := s.vaultUnlock(okUnlockW, okUnlockReq); err != nil {
		t.Fatalf("valid unlock failed: %v", err)
	}

	// 6. Unlocked private shelf returns only the private book and direct getBook succeeds.
	privListW := httptest.NewRecorder()
	if err := s.books(privListW, httptest.NewRequestWithContext(ctx, "GET", "/api/v1/books?scope=private", nil)); err != nil {
		t.Fatalf("unlocked private shelf failed: %v", err)
	}
	var privList struct {
		Data []Book `json:"data"`
	}
	if err := json.Unmarshal(privListW.Body.Bytes(), &privList); err != nil {
		t.Fatal(err)
	}
	if len(privList.Data) != 1 || privList.Data[0].ID != privBookID {
		t.Fatalf("expected only Secret Book in private shelf, got: %+v", privList.Data)
	}
	if err := s.getBook(httptest.NewRecorder(), getPrivReq); err != nil {
		t.Fatalf("expected unlocked private getBook to succeed, got: %v", err)
	}

	// 7. Another session for the same user remains locked.
	otherSessCtx := context.WithValue(t.Context(), userKey{}, User{ID: uid, Username: "alice", Role: "user", Status: "active"})
	otherSessCtx = context.WithValue(otherSessCtx, sessionKey{}, "sess-hash-2")
	if err := s.books(httptest.NewRecorder(), httptest.NewRequestWithContext(otherSessCtx, "GET", "/api/v1/books?scope=private", nil)); !errors.As(err, &apiErr) || apiErr.code != "VAULT_LOCKED" {
		t.Fatalf("other session should remain locked, got: %v", err)
	}

	// 8. Lock immediately revokes access.
	if err := s.vaultLock(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, "POST", "/api/v1/vault/lock", nil)); err != nil {
		t.Fatal(err)
	}
	if err := s.books(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, "GET", "/api/v1/books?scope=private", nil)); !errors.As(err, &apiErr) || apiErr.code != "VAULT_LOCKED" {
		t.Fatalf("expected locked after vaultLock, got: %v", err)
	}
}

func TestEnsureBooksPrivateSchemaMigration(t *testing.T) {
	t.Setenv("READER_DB_DRIVER", string(DriverSQLite))
	cfg := Config{DataDir: t.TempDir()}
	db, _, err := OpenDBWithConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	// Create a legacy books table without is_private column.
	if _, err := db.ExecContext(t.Context(), `CREATE TABLE books (
		id TEXT PRIMARY KEY,
		user_id TEXT NOT NULL,
		title TEXT NOT NULL,
		author TEXT NOT NULL DEFAULT '',
		cover TEXT NOT NULL,
		intro TEXT NOT NULL,
		kind TEXT NOT NULL,
		group_name TEXT NOT NULL DEFAULT '',
		source_id TEXT NULL,
		url TEXT NOT NULL,
		identity_hash TEXT NOT NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	)`); err != nil {
		t.Fatal(err)
	}
	if err := EnsureBooksPrivateSchema(t.Context(), db, DriverSQLite); err != nil {
		t.Fatalf("EnsureBooksPrivateSchema failed: %v", err)
	}
	// Running a second time must be idempotent.
	if err := EnsureBooksPrivateSchema(t.Context(), db, DriverSQLite); err != nil {
		t.Fatalf("EnsureBooksPrivateSchema second run failed: %v", err)
	}
	if _, err := db.ExecContext(t.Context(), "SELECT is_private FROM books"); err != nil {
		t.Fatalf("is_private column missing after migration: %v", err)
	}
}
