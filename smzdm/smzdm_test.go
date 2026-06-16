package smzdm_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tamnd/smzdm-cli/smzdm"
)

// newTestClient starts an httptest server with mux and returns a rate-free
// client pointed at it, plus a cleanup function.
func newTestClient(t *testing.T, mux *http.ServeMux) (*smzdm.Client, func()) {
	t.Helper()
	srv := httptest.NewServer(mux)
	cfg := smzdm.DefaultConfig()
	cfg.Rate = 0
	cfg.Retries = 0
	c := smzdm.NewClientFromConfig(cfg)
	c.SetBaseURLs(srv.URL, srv.URL)
	return c, srv.Close
}

// --- HotDeals ---

func TestHotDealsRSS(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/feed/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>什么值得买</title>
    <item>
      <title>AirPods Pro 2 降至599元</title>
      <link>https://www.smzdm.com/p/12345678/</link>
      <description>限时优惠，需要使用优惠券</description>
      <pubDate>Mon, 16 Jun 2026 09:00:00 +0800</pubDate>
      <author>bargain_hunter</author>
    </item>
    <item>
      <title>小米 15 Ultra 限时优惠</title>
      <link>https://www.smzdm.com/p/87654321/</link>
      <description>领券直减200元</description>
      <pubDate>Mon, 16 Jun 2026 08:30:00 +0800</pubDate>
      <author>tech_shopper</author>
    </item>
  </channel>
</rss>`))
	})

	c, close := newTestClient(t, mux)
	defer close()

	deals, err := c.HotDeals(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(deals) != 2 {
		t.Fatalf("got %d deals, want 2", len(deals))
	}

	d := deals[0]
	if d.ID != "12345678" {
		t.Errorf("deals[0].ID = %q, want 12345678", d.ID)
	}
	if d.Title != "AirPods Pro 2 降至599元" {
		t.Errorf("deals[0].Title = %q, unexpected", d.Title)
	}
	if d.URL != "https://www.smzdm.com/p/12345678/" {
		t.Errorf("deals[0].URL = %q, unexpected", d.URL)
	}
	if d.Source != "bargain_hunter" {
		t.Errorf("deals[0].Source = %q, want bargain_hunter", d.Source)
	}
	if d.PublishedAt == "" {
		t.Error("deals[0].PublishedAt is empty, want RFC3339 string")
	}
}

func TestHotDealsLimit(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/feed/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <item><title>Deal 1</title><link>https://www.smzdm.com/p/11111111/</link></item>
    <item><title>Deal 2</title><link>https://www.smzdm.com/p/22222222/</link></item>
    <item><title>Deal 3</title><link>https://www.smzdm.com/p/33333333/</link></item>
  </channel>
</rss>`))
	})

	c, close := newTestClient(t, mux)
	defer close()

	deals, err := c.HotDeals(context.Background(), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(deals) != 2 {
		t.Fatalf("got %d deals, want 2", len(deals))
	}
}

func TestHotDealsEmpty(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/feed/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>什么值得买</title></channel></rss>`))
	})

	c, close := newTestClient(t, mux)
	defer close()

	deals, err := c.HotDeals(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(deals) != 0 {
		t.Errorf("got %d deals, want 0", len(deals))
	}
}

func TestHotDealsWAF202(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/feed/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`<!DOCTYPE html><html><head><script src="/probe.js"></script></head><body></body></html>`))
	})

	c, close := newTestClient(t, mux)
	defer close()

	_, err := c.HotDeals(context.Background(), 10)
	if err == nil {
		t.Fatal("expected ErrWAF, got nil")
	}
	if err != smzdm.ErrWAF {
		t.Errorf("err = %v, want ErrWAF", err)
	}
}

func TestHotDealsServerError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/feed/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	c, close := newTestClient(t, mux)
	defer close()

	_, err := c.HotDeals(context.Background(), 10)
	if err == nil {
		t.Fatal("expected error on 500, got nil")
	}
}

func TestHotDealsContextCancelled(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/feed/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<rss></rss>`))
	})

	c, close := newTestClient(t, mux)
	defer close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := c.HotDeals(ctx, 10)
	if err == nil {
		t.Fatal("expected error with cancelled context, got nil")
	}
}

// --- SearchDeals ---

func TestSearchDealsJSONP(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ajax/suggestion/suggestion_jsonp", func(w http.ResponseWriter, r *http.Request) {
		kw := r.URL.Query().Get("keyword")
		if kw == "" {
			t.Error("missing keyword parameter")
		}
		w.Header().Set("Content-Type", "text/javascript")
		_, _ = w.Write([]byte(`cb({"data":["AirPods Pro","iPhone 15 Pro","MacBook Air M3"],"other":[]})`))
	})

	c, close := newTestClient(t, mux)
	defer close()

	deals, err := c.SearchDeals(context.Background(), "airpods", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(deals) != 3 {
		t.Fatalf("got %d deals, want 3", len(deals))
	}
	if deals[0].Title != "AirPods Pro" {
		t.Errorf("deals[0].Title = %q, want AirPods Pro", deals[0].Title)
	}
	if deals[1].Title != "iPhone 15 Pro" {
		t.Errorf("deals[1].Title = %q, want iPhone 15 Pro", deals[1].Title)
	}
}

func TestSearchDealsLimit(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ajax/suggestion/suggestion_jsonp", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`cb({"data":["A","B","C","D","E"],"other":[]})`))
	})

	c, close := newTestClient(t, mux)
	defer close()

	deals, err := c.SearchDeals(context.Background(), "test", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(deals) != 2 {
		t.Fatalf("got %d deals, want 2", len(deals))
	}
}

func TestSearchDealsEmpty(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ajax/suggestion/suggestion_jsonp", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`cb({"data":[],"other":[]})`))
	})

	c, close := newTestClient(t, mux)
	defer close()

	deals, err := c.SearchDeals(context.Background(), "xyznotexist", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(deals) != 0 {
		t.Errorf("got %d deals, want 0", len(deals))
	}
}

func TestSearchDealsWithOther(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ajax/suggestion/suggestion_jsonp", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`cb({"data":["AirPods Pro"],"other":["AirPods Max","AirPods 3"]})`))
	})

	c, close := newTestClient(t, mux)
	defer close()

	deals, err := c.SearchDeals(context.Background(), "airpods", 10)
	if err != nil {
		t.Fatal(err)
	}
	// data (1) + other (2) = 3 total
	if len(deals) != 3 {
		t.Fatalf("got %d deals, want 3 (1 data + 2 other)", len(deals))
	}
}

func TestSearchDealsMalformedJSONP(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ajax/suggestion/suggestion_jsonp", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`cb(not-valid-json)`))
	})

	c, close := newTestClient(t, mux)
	defer close()

	_, err := c.SearchDeals(context.Background(), "test", 10)
	if err == nil {
		t.Fatal("expected parse error, got nil")
	}
}

func TestSearchDealsWAF(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/ajax/suggestion/suggestion_jsonp", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`<!DOCTYPE html><script src="/probe.js"></script>`))
	})

	c, close := newTestClient(t, mux)
	defer close()

	_, err := c.SearchDeals(context.Background(), "test", 10)
	if err != smzdm.ErrWAF {
		t.Errorf("err = %v, want ErrWAF", err)
	}
}
