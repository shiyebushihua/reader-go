package ranking

import "testing"

func TestCleanSearchTitle(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"送你一颗子弹（微信读书特别版）", "送你一颗子弹"},
		{"三体（全三册）", "三体"},
		{"诡秘之主", "诡秘之主"},
		{"活着 (精装典藏版)", "活着"},
	}
	for _, tc := range cases {
		if got := cleanSearchTitle(tc.in); got != tc.want {
			t.Fatalf("cleanSearchTitle(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseWeReadJSON(t *testing.T) {
	raw := []byte(`{"books":[{"searchIdx":1,"readingCount":2797,"bookInfo":{"title":"送你一颗子弹（微信读书特别版）","author":"刘瑜","category":"社科","newRating":885,"cover":"https://cdn.weread.qq.com/s_1.jpg","intro":"简介"}}]}`)
	items, err := parseWeReadJSON(raw)
	if err != nil {
		t.Fatalf("parseWeReadJSON err: %v", err)
	}
	if len(items) != 1 || items[0].SearchTitle != "送你一颗子弹" || items[0].Score != "88.5% 推荐" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestParseQidianHTML(t *testing.T) {
	raw := []byte(`<html><script id="vite-plugin-ssr_pageContext" type="application/json">{"pageContext":{"pageProps":{"pageData":{"records":[{"rankNum":1,"bid":"1049898328","bName":"请勿高考时渡劫","bAuth":"最白的乌鸦","cat":"都市","subCat":"都市异能","cnt":"74.46万字","rankCnt":"5.05万月票","desc":"简介文本"}]}}}}</script></html>`)
	items, err := parseQidianHTML(raw)
	if err != nil {
		t.Fatalf("parseQidianHTML err: %v", err)
	}
	if len(items) != 1 || items[0].Title != "请勿高考时渡劫" || items[0].Author != "最白的乌鸦" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestParseDoubanJSON(t *testing.T) {
	raw := []byte(`{"subject_collection_items":[{"title":"索拉里斯星","card_subtitle":"[波] 斯坦尼斯瓦夫·莱姆 / 2021","cover":{"url":"https://img3.doubanio.com/a.jpg"},"rating":{"value":8.5,"count":34716}}]}`)
	items, err := parseDoubanJSON(raw)
	if err != nil {
		t.Fatalf("parseDoubanJSON err: %v", err)
	}
	if len(items) != 1 || items[0].Author != "[波] 斯坦尼斯瓦夫·莱姆" || items[0].Score != "8.5 分" {
		t.Fatalf("unexpected items: %+v", items)
	}
}
