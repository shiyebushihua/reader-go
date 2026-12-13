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

func TestParseQimaoJSON(t *testing.T) {
	raw := []byte(`{"data":{"table_data":[{"title":"盖世神医","author":"狐颜乱语","category1_name":"都市","category2_name":"都市修真","words_num":"949.15万字","intro":"简介文本","image_link":"https://cdn.qimao.com/a.jpg","number":"12.5","unit":"万热度","status":"连载"}]}}`)
	items, err := parseQimaoJSON(raw)
	if err != nil {
		t.Fatalf("parseQimaoJSON err: %v", err)
	}
	if len(items) != 1 || items[0].Title != "盖世神医" || items[0].Author != "狐颜乱语" || items[0].Score != "12.5万热度" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestParseDoubanJSON(t *testing.T) {
	raw := []byte(`{"subject_collection_items":[{"title":"索拉里斯星","author":["[波] 斯坦尼斯瓦夫·莱姆"],"tags":["科幻","科幻小说"],"card_subtitle":"[波] 斯坦尼斯瓦夫·莱姆 / 2021","cover":{"url":"https://img3.doubanio.com/a.jpg"},"rating":{"value":8.5,"count":34716}}]}`)
	items, err := parseDoubanJSON(raw)
	if err != nil {
		t.Fatalf("parseDoubanJSON err: %v", err)
	}
	if len(items) != 1 || items[0].Author != "[波] 斯坦尼斯瓦夫·莱姆" || items[0].Category != "科幻" || items[0].Score != "8.5 分" {
		t.Fatalf("unexpected items: %+v", items)
	}
}
