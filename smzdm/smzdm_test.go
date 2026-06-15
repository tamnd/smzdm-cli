package smzdm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := NewClient()
	c.Rate = 0

	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "ok" {
		t.Errorf("body = %q, want %q", body, "ok")
	}
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("recovered"))
	}))
	defer srv.Close()

	c := NewClient()
	c.Rate = 0
	c.Retries = 5

	start := time.Now()
	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "recovered" {
		t.Errorf("body = %q after retries", body)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

// sampleSearchHTML is a representative slice of a SMZDM search results page.
const sampleSearchHTML = `<!DOCTYPE html>
<html>
<body>
<div class="feed-row-wide">
  <h5 class="feed-block-title">
    <a href="https://www.smzdm.com/p/12345678/" class="feed-link">iPhone 15 Pro 优惠活动 限时特卖</a>
  </h5>
  <span class="feed-block-price">￥5999</span>
</div>
<div class="feed-row-wide">
  <h5 class="feed-block-title">
    <a href="https://www.smzdm.com/p/87654321/" class="feed-link">MacBook Air M3 官方补贴优惠</a>
  </h5>
  <span class="feed-block-price">￥8499</span>
</div>
</body>
</html>`

func TestParseDeals(t *testing.T) {
	deals := parseDeals([]byte(sampleSearchHTML), 0)
	if len(deals) == 0 {
		t.Fatal("expected at least one deal, got none")
	}
	found := false
	for _, d := range deals {
		if d.ID == "12345678" {
			found = true
			if d.URL != "https://www.smzdm.com/p/12345678/" {
				t.Errorf("URL = %q, want full URL", d.URL)
			}
			if d.Title == "" {
				t.Error("Title should not be empty")
			}
		}
	}
	if !found {
		t.Errorf("did not find deal 12345678 in %d deals: %+v", len(deals), deals)
	}
}

func TestParseDealsDedupe(t *testing.T) {
	doubled := sampleSearchHTML + sampleSearchHTML
	deals := parseDeals([]byte(doubled), 0)
	seen := map[string]int{}
	for _, d := range deals {
		seen[d.ID]++
	}
	for id, count := range seen {
		if count > 1 {
			t.Errorf("deal %s appeared %d times, want 1", id, count)
		}
	}
}

func TestParseDealsLimit(t *testing.T) {
	deals := parseDeals([]byte(sampleSearchHTML), 1)
	if len(deals) != 1 {
		t.Errorf("got %d deals with limit=1, want 1", len(deals))
	}
}

func TestSearchViaHTTPTest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(sampleSearchHTML))
	}))
	defer srv.Close()

	c := NewClient()
	c.Rate = 0

	body, err := c.Get(context.Background(), srv.URL+"?c=home&s=iphone")
	if err != nil {
		t.Fatal(err)
	}
	deals := parseDeals(body, 0)
	if len(deals) == 0 {
		t.Fatal("expected deals from sample HTML")
	}
}
