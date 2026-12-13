package ranking

import (
	"context"
	"os"
	"testing"
)

func TestLiveAllBoards(t *testing.T) {
	if os.Getenv("LIVE_RANKING_TEST") != "1" {
		t.Skip("set LIVE_RANKING_TEST=1 to run")
	}
	svc := NewService()
	for _, p := range Platforms() {
		for _, b := range p.Boards {
			resp, err := svc.Get(context.Background(), p.ID, b.ID, true)
			if err != nil {
				t.Errorf("%s/%s FAILED: %v", p.ID, b.ID, err)
				continue
			}
			if len(resp.Items) == 0 {
				t.Errorf("%s/%s returned 0 items", p.ID, b.ID)
				continue
			}
			t.Logf("OK %s/%s: %d items, #1=%q score=%q metric=%q", p.ID, b.ID, len(resp.Items), resp.Items[0].Title, resp.Items[0].Score, resp.Items[0].Metric)
		}
	}
}
