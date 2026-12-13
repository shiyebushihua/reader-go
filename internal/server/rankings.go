package server

import (
	"net/http"
	"strings"

	"readergo/internal/ranking"
)

func (s *Server) rankingMeta(w http.ResponseWriter, r *http.Request) error {
	respond(w, map[string]any{
		"platforms": ranking.Platforms(),
	})
	return nil
}

func (s *Server) rankings(w http.ResponseWriter, r *http.Request) error {
	platform := strings.TrimSpace(r.URL.Query().Get("platform"))
	board := strings.TrimSpace(r.URL.Query().Get("board"))
	refresh := r.URL.Query().Get("refresh") == "1" || strings.EqualFold(r.URL.Query().Get("refresh"), "true")

	resp, err := s.ranking.Get(r.Context(), platform, board, refresh)
	if err != nil {
		if strings.Contains(err.Error(), "unsupported") {
			return fail(400, "INVALID_BOARD", "不支持的排行榜类型")
		}
		return fail(502, "RANKING_UNAVAILABLE", "拉取排行榜失败，请稍后重试："+err.Error())
	}
	respond(w, resp)
	return nil
}
