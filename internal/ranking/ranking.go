package ranking

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	defaultCacheTTL = time.Hour
	defaultUA       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

type BoardMeta struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type PlatformMeta struct {
	ID     string      `json:"id"`
	Name   string      `json:"name"`
	Boards []BoardMeta `json:"boards"`
}

type Item struct {
	Rank        int    `json:"rank"`
	Title       string `json:"title"`
	SearchTitle string `json:"searchTitle"`
	Author      string `json:"author"`
	Cover       string `json:"cover"`
	Category    string `json:"category"`
	Intro       string `json:"intro"`
	Score       string `json:"score"`
	Metric      string `json:"metric"`
}

type Response struct {
	Platform  string    `json:"platform"`
	Board     string    `json:"board"`
	BoardName string    `json:"boardName"`
	UpdatedAt time.Time `json:"updatedAt"`
	Cached    bool      `json:"cached"`
	Items     []Item    `json:"items"`
}

type cacheEntry struct {
	resp      Response
	expiresAt time.Time
}

type Service struct {
	client *http.Client
	ttl    time.Duration
	mu     sync.RWMutex
	cache  map[string]cacheEntry
}

func NewService() *Service {
	return &Service{
		client: &http.Client{Timeout: 12 * time.Second},
		ttl:    defaultCacheTTL,
		cache:  make(map[string]cacheEntry),
	}
}

func Platforms() []PlatformMeta {
	return []PlatformMeta{
		{
			ID:   "weread",
			Name: "微信读书",
			Boards: []BoardMeta{
				{ID: "rising", Name: "飙升榜"},
				{ID: "hot_search", Name: "热搜榜"},
				{ID: "general_novel_rising", Name: "小说榜"},
				{ID: "newbook", Name: "新书榜"},
				{ID: "all", Name: "总榜"},
			},
		},
		{
			ID:   "qimao",
			Name: "七猫小说",
			Boards: []BoardMeta{
				{ID: "boy_hot", Name: "男频大热"},
				{ID: "boy_new", Name: "男频新书"},
				{ID: "boy_over", Name: "男频完结"},
				{ID: "girl_hot", Name: "女频大热"},
			},
		},
		{
			ID:   "douban",
			Name: "豆瓣读书",
			Boards: []BoardMeta{
				{ID: "book_fiction", Name: "虚构热门"},
				{ID: "book_nonfiction", Name: "非虚构热门"},
				{ID: "book_top250", Name: "豆瓣 Top250"},
			},
		},
	}
}

func findBoard(platformID, boardID string) (PlatformMeta, BoardMeta, bool) {
	for _, p := range Platforms() {
		if p.ID != platformID {
			continue
		}
		if boardID == "" && len(p.Boards) > 0 {
			return p, p.Boards[0], true
		}
		for _, b := range p.Boards {
			if b.ID == boardID {
				return p, b, true
			}
		}
	}
	return PlatformMeta{}, BoardMeta{}, false
}

var editionSuffixRe = regexp.MustCompile(`[（(][^）)]*(?:微信读书|特别版|典藏版|精装|全[一二三四五六七八九十\d]+[册卷部]|纪念版|修订版|新版|完整版)[^）)]*[）)]$`)

func cleanSearchTitle(title string) string {
	t := strings.TrimSpace(title)
	if t == "" {
		return ""
	}
	cleaned := strings.TrimSpace(editionSuffixRe.ReplaceAllString(t, ""))
	if cleaned != "" {
		return cleaned
	}
	return t
}

func (s *Service) Get(ctx context.Context, platformID, boardID string, forceRefresh bool) (Response, error) {
	if platformID == "" {
		platformID = "weread"
	}
	pMeta, bMeta, ok := findBoard(platformID, boardID)
	if !ok {
		return Response{}, fmt.Errorf("unsupported ranking board: %s/%s", platformID, boardID)
	}
	cacheKey := pMeta.ID + ":" + bMeta.ID

	if !forceRefresh {
		s.mu.RLock()
		entry, hit := s.cache[cacheKey]
		s.mu.RUnlock()
		if hit && time.Now().Before(entry.expiresAt) {
			resp := entry.resp
			resp.Cached = true
			return resp, nil
		}
	}

	var (
		items []Item
		err   error
	)
	switch pMeta.ID {
	case "weread":
		items, err = s.fetchWeRead(ctx, bMeta.ID)
	case "qimao":
		items, err = s.fetchQimao(ctx, bMeta.ID)
	case "douban":
		items, err = s.fetchDouban(ctx, bMeta.ID)
	default:
		err = errors.New("unsupported platform")
	}

	if err != nil {
		s.mu.RLock()
		entry, hit := s.cache[cacheKey]
		s.mu.RUnlock()
		if hit && len(entry.resp.Items) > 0 {
			resp := entry.resp
			resp.Cached = true
			return resp, nil
		}
		return Response{}, err
	}

	resp := Response{
		Platform:  pMeta.ID,
		Board:     bMeta.ID,
		BoardName: bMeta.Name,
		UpdatedAt: time.Now(),
		Cached:    false,
		Items:     items,
	}
	s.mu.Lock()
	s.cache[cacheKey] = cacheEntry{resp: resp, expiresAt: time.Now().Add(s.ttl)}
	s.mu.Unlock()
	return resp, nil
}

func (s *Service) fetchBody(ctx context.Context, targetURL string, headers map[string]string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", defaultUA)
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("upstream status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

func (s *Service) fetchWeRead(ctx context.Context, board string) ([]Item, error) {
	url := fmt.Sprintf("https://weread.qq.com/web/bookListInCategory/%s?rank=1", board)
	body, err := s.fetchBody(ctx, url, map[string]string{
		"Referer": "https://weread.qq.com/",
	})
	if err != nil {
		return nil, err
	}
	return parseWeReadJSON(body)
}

func parseWeReadJSON(body []byte) ([]Item, error) {
	var payload struct {
		Books []struct {
			SearchIdx    int `json:"searchIdx"`
			ReadingCount int `json:"readingCount"`
			BookInfo     struct {
				Title     string `json:"title"`
				Author    string `json:"author"`
				Cover     string `json:"cover"`
				Category  string `json:"category"`
				Intro     string `json:"intro"`
				NewRating int    `json:"newRating"`
			} `json:"bookInfo"`
		} `json:"books"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(payload.Books))
	for i, b := range payload.Books {
		title := strings.TrimSpace(b.BookInfo.Title)
		if title == "" {
			continue
		}
		rank := b.SearchIdx
		if rank <= 0 {
			rank = i + 1
		}
		score := ""
		if b.BookInfo.NewRating > 0 {
			score = fmt.Sprintf("%.1f%% 推荐", float64(b.BookInfo.NewRating)/10.0)
		}
		metric := ""
		if b.ReadingCount > 0 {
			if b.ReadingCount >= 10000 {
				metric = fmt.Sprintf("%.1f万人今日在读", float64(b.ReadingCount)/10000.0)
			} else {
				metric = fmt.Sprintf("%d人今日在读", b.ReadingCount)
			}
		}
		cover := strings.Replace(b.BookInfo.Cover, "/s_", "/t6_", 1)
		items = append(items, Item{
			Rank:        rank,
			Title:       title,
			SearchTitle: cleanSearchTitle(title),
			Author:      strings.TrimSpace(b.BookInfo.Author),
			Cover:       cover,
			Category:    strings.TrimSpace(b.BookInfo.Category),
			Intro:       strings.TrimSpace(b.BookInfo.Intro),
			Score:       score,
			Metric:      metric,
		})
	}
	return items, nil
}

func (s *Service) fetchQimao(ctx context.Context, board string) ([]Item, error) {
	qsMap := map[string]string{
		"boy_hot":  "is_girl=0&rank_type=1&date_type=1&page=1",
		"boy_new":  "is_girl=0&rank_type=2&date_type=1&page=1",
		"boy_over": "is_girl=0&rank_type=3&date_type=1&page=1",
		"girl_hot": "is_girl=1&rank_type=1&date_type=1&page=1",
	}
	qs, ok := qsMap[board]
	if !ok {
		return nil, fmt.Errorf("unsupported qimao board: %s", board)
	}
	url := "https://www.qimao.com/api/rank/book-list?" + qs
	body, err := s.fetchBody(ctx, url, map[string]string{
		"Referer": "https://www.qimao.com/paihang/",
	})
	if err != nil {
		return nil, err
	}
	return parseQimaoJSON(body)
}

func parseQimaoJSON(body []byte) ([]Item, error) {
	var payload struct {
		Data struct {
			TableData []struct {
				Title         string `json:"title"`
				Author        string `json:"author"`
				Category1Name string `json:"category1_name"`
				Category2Name string `json:"category2_name"`
				WordsNum      string `json:"words_num"`
				Intro         string `json:"intro"`
				ImageLink     string `json:"image_link"`
				Number        string `json:"number"`
				Unit          string `json:"unit"`
				Status        string `json:"status"`
			} `json:"table_data"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	rows := payload.Data.TableData
	items := make([]Item, 0, len(rows))
	for i, r := range rows {
		title := strings.TrimSpace(r.Title)
		if title == "" {
			continue
		}
		cat := strings.TrimSpace(r.Category1Name)
		if r.Category2Name != "" && r.Category2Name != cat {
			cat = cat + " · " + strings.TrimSpace(r.Category2Name)
		}
		score := ""
		if r.Number != "" {
			score = strings.TrimSpace(r.Number + r.Unit)
		}
		metric := strings.TrimSpace(r.WordsNum)
		if r.Status != "" {
			if metric != "" {
				metric = metric + " · " + strings.TrimSpace(r.Status)
			} else {
				metric = strings.TrimSpace(r.Status)
			}
		}
		items = append(items, Item{
			Rank:        i + 1,
			Title:       title,
			SearchTitle: cleanSearchTitle(title),
			Author:      strings.TrimSpace(r.Author),
			Cover:       strings.TrimSpace(r.ImageLink),
			Category:    cat,
			Intro:       strings.TrimSpace(r.Intro),
			Score:       score,
			Metric:      metric,
		})
	}
	return items, nil
}

func (s *Service) fetchDouban(ctx context.Context, board string) ([]Item, error) {
	count := 30
	if board == "book_top250" {
		count = 50
	}
	url := fmt.Sprintf("https://m.douban.com/rexxar/api/v2/subject_collection/%s/items?start=0&count=%d", board, count)
	body, err := s.fetchBody(ctx, url, map[string]string{
		"Referer": "https://m.douban.com/",
	})
	if err != nil {
		return nil, err
	}
	return parseDoubanJSON(body)
}

func parseDoubanJSON(body []byte) ([]Item, error) {
	var payload struct {
		Items []struct {
			Title        string   `json:"title"`
			Author       []string `json:"author"`
			CardSubtitle string   `json:"card_subtitle"`
			Info         string   `json:"info"`
			Description  string   `json:"description"`
			Cover        struct {
				URL string `json:"url"`
			} `json:"cover"`
			Rating struct {
				Value float64 `json:"value"`
				Count int     `json:"count"`
			} `json:"rating"`
			Tags []string `json:"tags"`
		} `json:"subject_collection_items"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	items := make([]Item, 0, len(payload.Items))
	for i, d := range payload.Items {
		title := strings.TrimSpace(d.Title)
		if title == "" {
			continue
		}
		author := strings.Join(d.Author, " / ")
		if author == "" && d.CardSubtitle != "" {
			parts := strings.Split(d.CardSubtitle, "/")
			if len(parts) > 0 {
				author = strings.TrimSpace(parts[0])
			}
		}
		cat := ""
		if len(d.Tags) > 0 {
			cat = strings.TrimSpace(d.Tags[0])
		}
		score := ""
		if d.Rating.Value > 0 {
			score = fmt.Sprintf("%.1f 分", d.Rating.Value)
		}
		metric := ""
		if d.Rating.Count > 0 {
			if d.Rating.Count >= 10000 {
				metric = fmt.Sprintf("%.1f万人评价", float64(d.Rating.Count)/10000.0)
			} else {
				metric = fmt.Sprintf("%d人评价", d.Rating.Count)
			}
		}
		intro := strings.TrimSpace(d.Description)
		if intro == "" {
			intro = strings.TrimSpace(d.CardSubtitle)
		}
		items = append(items, Item{
			Rank:        i + 1,
			Title:       title,
			SearchTitle: cleanSearchTitle(title),
			Author:      author,
			Cover:       d.Cover.URL,
			Category:    cat,
			Intro:       intro,
			Score:       score,
			Metric:      metric,
		})
	}
	return items, nil
}
