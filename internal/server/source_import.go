package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

func canonicalSourceURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		if strings.Contains(raw, ".") && !strings.HasPrefix(raw, "#") && !strings.ContainsAny(raw, " \t\r\n") {
			raw = "http://" + raw
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	if u.Scheme == "http" && strings.HasSuffix(u.Host, ":80") {
		u.Host = strings.TrimSuffix(u.Host, ":80")
	} else if u.Scheme == "https" && strings.HasSuffix(u.Host, ":443") {
		u.Host = strings.TrimSuffix(u.Host, ":443")
	}
	u.Fragment = ""
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String()
}

func parseSource(raw json.RawMessage) (Source, error) {
	var v struct {
		Name    string `json:"bookSourceName"`
		URL     string `json:"bookSourceUrl"`
		Group   string `json:"bookSourceGroup"`
		Enabled *bool  `json:"enabled"`
	}
	if e := json.Unmarshal(raw, &v); e != nil {
		return Source{}, fail(400, "SOURCE_JSON", "书源必须是 JSON 对象")
	}
	v.Name = strings.TrimSpace(v.Name)
	v.URL = canonicalSourceURL(v.URL)
	v.Group = strings.TrimSpace(v.Group)
	u, e := url.Parse(v.URL)
	if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || v.Name == "" || len(v.Name) > 255 || len(v.Group) > 255 || len(v.URL) > 4096 {
		return Source{}, fail(400, "SOURCE_FIELDS", "书源名称或 HTTP(S) 地址无效")
	}
	enabled := true
	if v.Enabled != nil {
		enabled = *v.Enabled
	}
	return Source{ID: id(), Name: v.Name, URL: v.URL, Group: v.Group, Enabled: enabled, Rule: raw}, nil
}

func (s *Server) importSources(w http.ResponseWriter, r *http.Request) error {
	var body struct {
		Sources   json.RawMessage
		Overwrite bool
	}
	if e := decode(w, r, &body); e != nil {
		return e
	}
	raw := strings.TrimSpace(string(body.Sources))
	var entries []json.RawMessage
	if strings.HasPrefix(raw, "[") {
		if e := json.Unmarshal(body.Sources, &entries); e != nil {
			return fail(400, "SOURCE_JSON", "无效书源数组")
		}
	} else {
		entries = []json.RawMessage{body.Sources}
	}
	if len(entries) == 0 || len(entries) > 10000 {
		return fail(400, "SOURCE_LIMIT", "单次导入 1–10000 个书源")
	}

	type dedupItem struct {
		source Source
		order  int
	}
	dedupMap := make(map[string]dedupItem)
	skippedInBatch := 0

	for i, entry := range entries {
		v, e := parseSource(entry)
		if e != nil {
			skippedInBatch++
			continue
		}
		key := digest(v.URL)
		if _, exists := dedupMap[key]; exists {
			if !body.Overwrite {
				skippedInBatch++
				continue
			}
		}
		dedupMap[key] = dedupItem{source: v, order: i}
	}

	if len(dedupMap) == 0 {
		return fail(400, "SOURCE_NONE_VALID", "未发现有效的合法书源（书源名称与合法HTTP/HTTPS地址为必填项）")
	}

	items := make([]dedupItem, 0, len(dedupMap))
	for _, item := range dedupMap {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].order < items[j].order })

	parsed := make([]Source, 0, len(items))
	for _, it := range items {
		parsed = append(parsed, it.source)
	}

	uid := current(r).ID
	tx, e := s.db.BeginTx(r.Context(), nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	imported, updated, skipped := 0, 0, skippedInBatch
	for _, v := range parsed {
		var existing string
		sourceKey := digest(v.URL)
		e = tx.QueryRowContext(r.Context(), "SELECT id FROM sources WHERE user_id=? AND source_key=?", uid, sourceKey).Scan(&existing)
		if e == nil {
			if !body.Overwrite {
				skipped++
				continue
			}
			_, e = tx.ExecContext(r.Context(), "UPDATE sources SET name=?,url=?,group_name=?,enabled=?,rule=?,updated_at=CURRENT_TIMESTAMP WHERE id=? AND user_id=?", v.Name, v.URL, v.Group, v.Enabled, string(v.Rule), existing, uid)
			if e != nil {
				return e
			}
			updated++
		} else if errors.Is(e, sql.ErrNoRows) {
			_, e = tx.ExecContext(r.Context(), "INSERT INTO sources(id,user_id,source_key,name,url,group_name,enabled,rule) VALUES(?,?,?,?,?,?,?,?)", v.ID, uid, sourceKey, v.Name, v.URL, v.Group, v.Enabled, string(v.Rule))
			if e != nil {
				return e
			}
			imported++
		} else {
			return e
		}
	}
	if e = tx.Commit(); e != nil {
		return e
	}
	s.audit(r, "sources.import", fmt.Sprintf("imported=%d, updated=%d, skipped=%d", imported, updated, skipped))
	respond(w, map[string]int{
		"imported": imported,
		"updated":  updated,
		"skipped":  skipped,
		"total":    len(entries),
	})
	return nil
}
