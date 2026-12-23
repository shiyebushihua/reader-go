package server

import (
	"context"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type sessionKey struct{}

const vaultTTL = 30 * time.Minute

func vaultKeyFromCtx(ctx context.Context) string {
	u, _ := ctx.Value(userKey{}).(User)
	if u.ID == "" {
		return ""
	}
	sess, _ := ctx.Value(sessionKey{}).(string)
	return u.ID + "|" + sess
}

func (s *Server) isVaultUnlockedCtx(ctx context.Context) (bool, time.Time) {
	key := vaultKeyFromCtx(ctx)
	if key == "" {
		return false, time.Time{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vaults == nil {
		return false, time.Time{}
	}
	exp, ok := s.vaults[key]
	if !ok {
		return false, time.Time{}
	}
	now := time.Now().UTC()
	if now.After(exp) {
		delete(s.vaults, key)
		return false, time.Time{}
	}
	exp = now.Add(vaultTTL)
	s.vaults[key] = exp
	return true, exp
}

func (s *Server) unlockVaultCtx(ctx context.Context) time.Time {
	key := vaultKeyFromCtx(ctx)
	exp := time.Now().UTC().Add(vaultTTL)
	if key == "" {
		return exp
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vaults == nil {
		s.vaults = map[string]time.Time{}
	}
	now := time.Now().UTC()
	for k, v := range s.vaults {
		if now.After(v) {
			delete(s.vaults, k)
		}
	}
	s.vaults[key] = exp
	return exp
}

func (s *Server) lockVaultCtx(ctx context.Context) {
	key := vaultKeyFromCtx(ctx)
	if key == "" {
		return
	}
	s.mu.Lock()
	delete(s.vaults, key)
	s.mu.Unlock()
}

func (s *Server) lockVaultForUser(uid string) {
	if uid == "" {
		return
	}
	prefix := uid + "|"
	s.mu.Lock()
	for k := range s.vaults {
		if strings.HasPrefix(k, prefix) {
			delete(s.vaults, k)
		}
	}
	s.mu.Unlock()
}

func (s *Server) vaultStatus(w http.ResponseWriter, r *http.Request) error {
	unlocked, exp := s.isVaultUnlockedCtx(r.Context())
	res := map[string]any{"unlocked": unlocked}
	if unlocked {
		res["expiresAt"] = exp.Format(time.RFC3339)
	}
	respond(w, res)
	return nil
}

func (s *Server) vaultUnlock(w http.ResponseWriter, r *http.Request) error {
	u := current(r)
	limitKey := "vault|" + clientHost(r) + "|" + u.ID
	if !s.rateLimitKey(limitKey) {
		return fail(429, "RATE_LIMIT", "密码尝试次数过多，请稍后再试")
	}
	var v struct {
		Password string `json:"password"`
	}
	if e := decode(w, r, &v); e != nil {
		return e
	}
	if v.Password == "" || len(v.Password) > 72 {
		return fail(403, "INVALID_PASSWORD", "密码错误，请重试")
	}
	var hash string
	if e := s.db.QueryRowContext(r.Context(), "SELECT password_hash FROM users WHERE id=? AND status='active'", u.ID).Scan(&hash); e != nil {
		return e
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(v.Password)) != nil {
		return fail(403, "INVALID_PASSWORD", "密码错误，请重试")
	}
	s.clearRateLimit(limitKey)
	exp := s.unlockVaultCtx(r.Context())
	respond(w, map[string]any{
		"unlocked":  true,
		"expiresAt": exp.Format(time.RFC3339),
	})
	return nil
}

func (s *Server) vaultLock(w http.ResponseWriter, r *http.Request) error {
	s.lockVaultCtx(r.Context())
	respond(w, map[string]any{"unlocked": false})
	return nil
}
