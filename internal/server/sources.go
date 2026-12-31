package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"readergo/internal/engine"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Source struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	URL       string          `json:"url"`
	Group     string          `json:"group"`
	Enabled   bool            `json:"enabled"`
	Shared    bool            `json:"shared,omitempty"`
	Rule      json.RawMessage `json:"rule,omitempty"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

// accessibleSourcesClause matches sources owned by uid plus active admin shared sources
// whose source_key is not overridden by uid's own personal copy.
const accessibleSourcesClause = "(user_id=? OR (user_id IN (SELECT id FROM users WHERE role='admin' AND status='active') AND NOT EXISTS (SELECT 1 FROM sources own WHERE own.user_id=? AND own.source_key=sources.source_key)))"

func (s *Server) source(ctx context.Context, uid, id string, enabled bool) (Source, error) {
	var v Source
	var ownerID string
	var rawRule []byte
	q := "SELECT id,user_id,name,url,group_name,enabled,rule,updated_at FROM sources WHERE id=? AND (user_id=? OR user_id IN (SELECT id FROM users WHERE role='admin' AND status='active'))"
	if enabled {
		q += " AND enabled=TRUE"
	}
	e := s.db.QueryRowContext(ctx, q, id, uid).Scan(&v.ID, &ownerID, &v.Name, &v.URL, &v.Group, &v.Enabled, &rawRule, &v.UpdatedAt)
	if errors.Is(e, sql.ErrNoRows) {
		return v, fail(404, "SOURCE_NOT_FOUND", "书源不存在或已禁用")
	}
	v.Shared = ownerID != uid
	v.Rule = json.RawMessage(rawRule)
	return v, e
}

func (s *Server) sources(w http.ResponseWriter, r *http.Request) error {
	uid := current(r).ID
	conds := []string{accessibleSourcesClause}
	args := []any{uid, uid}
	if enabledStr := r.URL.Query().Get("enabled"); enabledStr != "" && enabledStr != "all" {
		if enabledStr == "true" {
			conds = append(conds, "enabled=TRUE")
		} else if enabledStr == "false" {
			conds = append(conds, "enabled=FALSE")
		}
	}
	if group := strings.TrimSpace(r.URL.Query().Get("group")); group != "" {
		if group == "__none__" || group == "未分组" {
			conds = append(conds, "(group_name IS NULL OR group_name='')")
		} else {
			conds = append(conds, "group_name=?")
			args = append(args, group)
		}
	}
	if kw := strings.TrimSpace(r.URL.Query().Get("query")); kw != "" {
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(kw)
		conds = append(conds, `(name LIKE ? ESCAPE '\\' OR url LIKE ? ESCAPE '\\')`)
		args = append(args, "%"+escaped+"%", "%"+escaped+"%")
	}

	whereClause := " WHERE " + strings.Join(conds, " AND ")

	pageStr := r.URL.Query().Get("page")
	if pageStr != "" {
		page, _ := strconv.Atoi(pageStr)
		if page < 1 {
			page = 1
		}
		pageSize, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
		if pageSize <= 0 {
			pageSize = 5
		}
		if pageSize > 100 {
			pageSize = 100
		}

		var total int
		countQ := "SELECT COUNT(*) FROM sources" + whereClause
		if err := s.db.QueryRowContext(r.Context(), countQ, args...).Scan(&total); err != nil {
			return err
		}

		totalPages := (total + pageSize - 1) / pageSize
		offset := (page - 1) * pageSize

		q := "SELECT id,user_id,name,url,group_name,enabled,rule,updated_at FROM sources" + whereClause + " ORDER BY name LIMIT ? OFFSET ?"
		qArgs := append(append([]any{}, args...), pageSize, offset)
		rows, err := s.db.QueryContext(r.Context(), q, qArgs...)
		if err != nil {
			return err
		}
		defer rows.Close()

		list := []Source{}
		for rows.Next() {
			var v Source
			var ownerID string
			var rawRule []byte
			if err = rows.Scan(&v.ID, &ownerID, &v.Name, &v.URL, &v.Group, &v.Enabled, &rawRule, &v.UpdatedAt); err != nil {
				return err
			}
			v.Shared = ownerID != uid
			v.Rule = json.RawMessage(rawRule)
			list = append(list, v)
		}
		if err = rows.Err(); err != nil {
			return err
		}
		meta := map[string]any{
			"total":      total,
			"page":       page,
			"pageSize":   pageSize,
			"totalPages": totalPages,
		}
		respondWithMeta(w, list, meta)
		return nil
	}

	brief := r.URL.Query().Get("brief") == "1" || r.URL.Query().Get("brief") == "true"
	if brief {
		q := "SELECT id,user_id,name,url,group_name,enabled,updated_at FROM sources" + whereClause + " ORDER BY name LIMIT 2000"
		rows, e := s.db.QueryContext(r.Context(), q, args...)
		if e != nil {
			return e
		}
		defer rows.Close()
		list := []Source{}
		for rows.Next() {
			var v Source
			var ownerID string
			if e = rows.Scan(&v.ID, &ownerID, &v.Name, &v.URL, &v.Group, &v.Enabled, &v.UpdatedAt); e != nil {
				return e
			}
			v.Shared = ownerID != uid
			list = append(list, v)
		}
		if e = rows.Err(); e != nil {
			return e
		}
		respond(w, list)
		return nil
	}
	q := "SELECT id,user_id,name,url,group_name,enabled,rule,updated_at FROM sources" + whereClause + " ORDER BY name LIMIT 2000"
	rows, e := s.db.QueryContext(r.Context(), q, args...)
	if e != nil {
		return e
	}
	defer rows.Close()
	list := []Source{}
	for rows.Next() {
		var v Source
		var ownerID string
		var rawRule []byte
		if e = rows.Scan(&v.ID, &ownerID, &v.Name, &v.URL, &v.Group, &v.Enabled, &rawRule, &v.UpdatedAt); e != nil {
			return e
		}
		v.Shared = ownerID != uid
		v.Rule = json.RawMessage(rawRule)
		list = append(list, v)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	respond(w, list)
	return nil
}

func (s *Server) sourceGroups(w http.ResponseWriter, r *http.Request) error {
	uid := current(r).ID
	rows, err := s.db.QueryContext(r.Context(), "SELECT DISTINCT group_name FROM sources WHERE "+accessibleSourcesClause+" AND group_name IS NOT NULL AND group_name!='' ORDER BY group_name", uid, uid)
	if err != nil {
		return err
	}
	defer rows.Close()
	groups := []string{}
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err == nil && g != "" {
			groups = append(groups, g)
		}
	}
	respond(w, groups)
	return nil
}

func (s *Server) batchSources(w http.ResponseWriter, r *http.Request) error {
	uid := current(r).ID
	var body struct {
		IDs    []string `json:"ids"`
		Action string   `json:"action"`
	}
	if err := decode(w, r, &body); err != nil {
		return err
	}
	if len(body.IDs) == 0 {
		return fail(400, "BAD_REQUEST", "未选择任何书源")
	}
	if len(body.IDs) > 500 {
		return fail(400, "LIMIT_EXCEEDED", "单次最多操作 500 个书源")
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	affected := 0
	switch body.Action {
	case "enable":
		stmt, err := tx.PrepareContext(r.Context(), "UPDATE sources SET enabled=TRUE WHERE id=? AND user_id=?")
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, sid := range body.IDs {
			if res, err := stmt.ExecContext(r.Context(), sid, uid); err == nil {
				if n, _ := res.RowsAffected(); n > 0 {
					affected++
				}
			}
		}
	case "disable":
		stmt, err := tx.PrepareContext(r.Context(), "UPDATE sources SET enabled=FALSE WHERE id=? AND user_id=?")
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, sid := range body.IDs {
			if res, err := stmt.ExecContext(r.Context(), sid, uid); err == nil {
				if n, _ := res.RowsAffected(); n > 0 {
					affected++
				}
			}
		}
	case "delete":
		stmt, err := tx.PrepareContext(r.Context(), "DELETE FROM sources WHERE id=? AND user_id=?")
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, sid := range body.IDs {
			if res, err := stmt.ExecContext(r.Context(), sid, uid); err == nil {
				if n, _ := res.RowsAffected(); n > 0 {
					affected++
				}
			}
		}
	default:
		return fail(400, "INVALID_ACTION", "不支持的操作类型")
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	s.audit(r, "sources.batch."+body.Action, fmt.Sprintf("%d sources", affected))
	respond(w, map[string]any{"affected": affected})
	return nil
}

func (s *Server) updateSource(w http.ResponseWriter, r *http.Request) error {
	uid := current(r).ID
	old, e := s.source(r.Context(), uid, r.PathValue("id"), false)
	if e != nil {
		return e
	}
	if old.Shared {
		return fail(403, "FORBIDDEN", "管理员共享书源不可直接修改，如需自定义请导入个人书源")
	}
	var v struct {
		Name, Group *string
		Enabled     *bool
		Rule        json.RawMessage
	}
	if e = decode(w, r, &v); e != nil {
		return e
	}
	if len(v.Rule) > 0 {
		p, e := parseSource(v.Rule)
		if e != nil {
			return e
		}
		old.Name = p.Name
		old.URL = p.URL
		old.Group = p.Group
		old.Enabled = p.Enabled
		old.Rule = v.Rule
	}
	if v.Name != nil {
		old.Name = *v.Name
	}
	if v.Group != nil {
		old.Group = *v.Group
	}
	if v.Enabled != nil {
		old.Enabled = *v.Enabled
	}
	if len(old.Name) == 0 || len(old.Name) > 255 || len(old.Group) > 255 {
		return fail(400, "SOURCE_FIELDS", "名称或分组长度无效")
	}
	var obj map[string]any
	if e = json.Unmarshal(old.Rule, &obj); e != nil {
		return e
	}
	obj["bookSourceName"] = old.Name
	obj["bookSourceGroup"] = old.Group
	obj["enabled"] = old.Enabled
	old.Rule, _ = json.Marshal(obj)
	_, e = s.db.ExecContext(r.Context(), "UPDATE sources SET source_key=?,name=?,url=?,group_name=?,enabled=?,rule=? WHERE id=? AND user_id=?", digest(old.URL), old.Name, old.URL, old.Group, old.Enabled, string(old.Rule), old.ID, uid)
	if e != nil {
		return e
	}
	s.audit(r, "source.update", old.ID)
	respond(w, old)
	return nil
}

func (s *Server) deleteSource(w http.ResponseWriter, r *http.Request) error {
	res, e := s.db.ExecContext(r.Context(), "DELETE FROM sources WHERE id=? AND user_id=?", r.PathValue("id"), current(r).ID)
	if e != nil {
		return e
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fail(404, "NOT_FOUND", "书源不存在")
	}
	s.audit(r, "source.delete", r.PathValue("id"))
	respond(w, map[string]bool{"ok": true})
	return nil
}

func (s *Server) remoteSource(w http.ResponseWriter, r *http.Request) error {
	var v struct{ URL string }
	if e := decode(w, r, &v); e != nil {
		return e
	}
	raw, e := s.engine.FetchSource(r.Context(), v.URL)
	if e != nil {
		return fail(422, "SOURCE_FETCH", "远程书源获取失败，请检查地址、网络或访问限制")
	}
	respond(w, raw)
	return nil
}

func (s *Server) checkSource(w http.ResponseWriter, r *http.Request) error {
	v, e := s.source(r.Context(), current(r).ID, r.PathValue("id"), false)
	if e != nil {
		return e
	}
	var body struct{ Keyword string }
	if e = decode(w, r, &body); e != nil {
		return e
	}
	if len(body.Keyword) == 0 || len(body.Keyword) > 200 {
		return fail(400, "KEYWORD", "请输入有效关键词")
	}
	results, e := s.engine.Search(r.Context(), engine.Source{ID: v.ID, Rule: v.Rule}, body.Keyword)
	if e != nil {
		return fail(422, "SOURCE_CHECK", "书源搜索失败或使用暂不支持的规则；请查看兼容说明")
	}
	respond(w, results)
	return nil
}

func (s *Server) overview(w http.ResponseWriter, r *http.Request) error {
	v := map[string]any{"version": Version}
	for _, table := range []string{"users", "books", "sources"} {
		var n int
		if e := s.db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM "+table).Scan(&n); e != nil {
			return e
		}
		v[table] = n
	}
	respond(w, v)
	return nil
}

func (s *Server) deduplicateSources(w http.ResponseWriter, r *http.Request) error {
	uid := current(r).ID
	var body struct {
		Mode string `json:"mode"`
	}
	_ = decode(w, r, &body)
	if body.Mode == "" {
		body.Mode = "all"
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	deletedIDs := make(map[string]bool)

	// 1. 同用户下同 source_key / URL 规范化重复清理：保留最新 updated_at
	rows, err := tx.QueryContext(r.Context(), `
		SELECT s1.id 
		FROM sources s1
		JOIN sources s2 ON s1.user_id = s2.user_id AND s1.source_key = s2.source_key AND s1.id != s2.id
		WHERE s1.user_id = ? AND (s1.updated_at < s2.updated_at OR (s1.updated_at = s2.updated_at AND s1.id < s2.id))
	`, uid)
	if err == nil {
		for rows.Next() {
			var dupID string
			if err := rows.Scan(&dupID); err == nil {
				deletedIDs[dupID] = true
			}
		}
		rows.Close()
	}

	// 2. 如果包含 name 模式，当前用户同名源保留最新更新记录
	if body.Mode == "name" || body.Mode == "all" {
		nameRows, err := tx.QueryContext(r.Context(), `
			SELECT s1.id
			FROM sources s1
			JOIN sources s2 ON s1.user_id = s2.user_id AND s1.name = s2.name AND s1.id != s2.id
			WHERE s1.user_id = ? AND (s1.updated_at < s2.updated_at OR (s1.updated_at = s2.updated_at AND s1.id < s2.id))
		`, uid)
		if err == nil {
			for nameRows.Next() {
				var dupID string
				if err := nameRows.Scan(&dupID); err == nil {
					deletedIDs[dupID] = true
				}
			}
			nameRows.Close()
		}
	}

	cleanedCount := 0
	if len(deletedIDs) > 0 {
		ids := make([]any, 0, len(deletedIDs)+1)
		ids = append(ids, uid)
		placeholders := make([]string, 0, len(deletedIDs))
		for id := range deletedIDs {
			ids = append(ids, id)
			placeholders = append(placeholders, "?")
		}
		delQ := "DELETE FROM sources WHERE user_id=? AND id IN (" + strings.Join(placeholders, ",") + ")"
		res, err := tx.ExecContext(r.Context(), delQ, ids...)
		if err != nil {
			return err
		}
		aff, _ := res.RowsAffected()
		cleanedCount = int(aff)
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	var totalRemaining int
	_ = s.db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM sources WHERE user_id=?", uid).Scan(&totalRemaining)

	s.audit(r, "sources.deduplicate", fmt.Sprintf("mode=%s, cleaned=%d, remaining=%d", body.Mode, cleanedCount, totalRemaining))
	respond(w, map[string]any{
		"cleaned":   cleanedCount,
		"remaining": totalRemaining,
		"removed":   cleanedCount,
		"retained":  totalRemaining,
		"total":     cleanedCount + totalRemaining,
		"mode":      body.Mode,
	})
	return nil
}

func (s *Server) probeSources(w http.ResponseWriter, r *http.Request) error {
	uid := current(r).ID
	var body struct {
		AutoDelete *bool    `json:"autoDelete"`
		IDs        []string `json:"ids"`
	}
	_ = decode(w, r, &body)
	autoDelete := true
	if body.AutoDelete != nil {
		autoDelete = *body.AutoDelete
	}

	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()

	var rows *sql.Rows
	var err error
	if len(body.IDs) > 0 && len(body.IDs) <= 500 {
		args := make([]any, 0, len(body.IDs)+1)
		args = append(args, uid)
		placeholders := make([]string, 0, len(body.IDs))
		for _, sid := range body.IDs {
			args = append(args, sid)
			placeholders = append(placeholders, "?")
		}
		rows, err = s.db.QueryContext(ctx, "SELECT id,name,url,group_name,enabled,rule,updated_at FROM sources WHERE user_id=? AND id IN ("+strings.Join(placeholders, ",")+") ORDER BY name", args...)
	} else {
		rows, err = s.db.QueryContext(ctx, "SELECT id,name,url,group_name,enabled,rule,updated_at FROM sources WHERE user_id=? ORDER BY name LIMIT 1000", uid)
	}
	if err != nil {
		return err
	}
	defer rows.Close()

	list := []Source{}
	for rows.Next() {
		var v Source
		if err := rows.Scan(&v.ID, &v.Name, &v.URL, &v.Group, &v.Enabled, &v.Rule, &v.UpdatedAt); err == nil {
			list = append(list, v)
		}
	}

	type deadItem struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		URL    string `json:"url"`
		Reason string `json:"reason"`
	}

	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 16)
	deadList := []deadItem{}
	aliveIDs := []string{}

	for _, src := range list {
		wg.Add(1)
		go func(v Source) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				return
			}
			ok, reason := s.engine.Probe(ctx, engine.Source{ID: v.ID, Rule: v.Rule})
			mu.Lock()
			defer mu.Unlock()
			if ok {
				aliveIDs = append(aliveIDs, v.ID)
			} else {
				deadList = append(deadList, deadItem{
					ID:     v.ID,
					Name:   v.Name,
					URL:    v.URL,
					Reason: reason,
				})
			}
		}(src)
	}
	wg.Wait()

	removedCount := 0
	if autoDelete && len(deadList) > 0 {
		args := make([]any, 0, len(deadList)+1)
		args = append(args, uid)
		placeholders := make([]string, 0, len(deadList))
		for _, d := range deadList {
			args = append(args, d.ID)
			placeholders = append(placeholders, "?")
		}
		res, err := s.db.ExecContext(r.Context(), "DELETE FROM sources WHERE user_id=? AND id IN ("+strings.Join(placeholders, ",")+")", args...)
		if err == nil {
			aff, _ := res.RowsAffected()
			removedCount = int(aff)
		}
	}

	var totalRemaining int
	_ = s.db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM sources WHERE user_id=?", uid).Scan(&totalRemaining)

	s.audit(r, "sources.probe", fmt.Sprintf("probed=%d, alive=%d, dead=%d, removed=%d", len(list), len(aliveIDs), len(deadList), removedCount))
	respond(w, map[string]any{
		"probed":      len(list),
		"alive":       len(aliveIDs),
		"aliveIds":    aliveIDs,
		"dead":        len(deadList),
		"removed":     removedCount,
		"retained":    totalRemaining,
		"deadSources": deadList,
	})
	return nil
}

func (s *Server) auditList(w http.ResponseWriter, r *http.Request) error {
	pageStr := r.URL.Query().Get("page")
	if pageStr != "" {
		page, _ := strconv.Atoi(pageStr)
		if page < 1 {
			page = 1
		}
		pageSize, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))
		if pageSize <= 0 {
			pageSize = 5
		}
		if pageSize > 100 {
			pageSize = 100
		}

		var total int
		if err := s.db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM audit_logs").Scan(&total); err != nil {
			return err
		}

		offset := (page - 1) * pageSize
		rows, err := s.db.QueryContext(r.Context(), "SELECT id,actor,action,target,created_at FROM audit_logs ORDER BY id DESC LIMIT ? OFFSET ?", pageSize, offset)
		if err != nil {
			return err
		}
		defer rows.Close()

		list := []map[string]any{}
		for rows.Next() {
			var id int64
			var actor, action, target string
			var at time.Time
			if err = rows.Scan(&id, &actor, &action, &target, &at); err != nil {
				return err
			}
			list = append(list, map[string]any{"id": id, "actor": actor, "action": action, "target": target, "createdAt": at})
		}
		if err = rows.Err(); err != nil {
			return err
		}
		totalPages := (total + pageSize - 1) / pageSize
		respondWithMeta(w, list, map[string]any{
			"total":      total,
			"page":       page,
			"pageSize":   pageSize,
			"totalPages": totalPages,
		})
		return nil
	}

	rows, e := s.db.QueryContext(r.Context(), "SELECT id,actor,action,target,created_at FROM audit_logs ORDER BY id DESC LIMIT 200")
	if e != nil {
		return e
	}
	defer rows.Close()
	list := []map[string]any{}
	for rows.Next() {
		var id int64
		var actor, action, target string
		var at time.Time
		if e = rows.Scan(&id, &actor, &action, &target, &at); e != nil {
			return e
		}
		list = append(list, map[string]any{"id": id, "actor": actor, "action": action, "target": target, "createdAt": at})
	}
	if e = rows.Err(); e != nil {
		return e
	}
	respond(w, list)
	return nil
}
