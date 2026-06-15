// Package smzdm is the library behind the smzdm command line:
// the HTTP client, request shaping, and typed data models for SMZDM (什么值得买).
package smzdm

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// DefaultUserAgent identifies the client to SMZDM.
const DefaultUserAgent = "Mozilla/5.0 (compatible; smzdm-cli/0.1)"

// Host is the main site host.
const Host = "www.smzdm.com"

// BaseURL is the root every request is built from.
const BaseURL = "https://" + Host

// searchURL is the SMZDM search endpoint.
const searchURL = "https://search.smzdm.com"

// Client talks to SMZDM over HTTP.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	// Rate is the minimum gap between requests. Zero means no pacing.
	Rate    time.Duration
	Retries int

	last time.Time
}

// NewClient returns a Client with sensible defaults.
func NewClient() *Client {
	return &Client{
		HTTP:      &http.Client{Timeout: 30 * time.Second},
		UserAgent: DefaultUserAgent,
		Rate:      200 * time.Millisecond,
		Retries:   5,
	}
}

// Get fetches url and returns the response body.
func (c *Client) Get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Referer", BaseURL+"/")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.Rate <= 0 {
		return
	}
	if wait := c.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// Deal is a single deal from SMZDM.
type Deal struct {
	ID    string `json:"id"    kit:"id" table:"id"`
	Title string `json:"title"          table:"title"`
	Price string `json:"price"          table:"price"`
	URL   string `json:"url"            table:"url,url"`
}

// dealLinkRE matches deal article links on SMZDM search pages.
// Format: href="https://www.smzdm.com/p/DIGITS/"
var dealLinkRE = regexp.MustCompile(`href="(https://www\.smzdm\.com/p/(\d+)/[^"]*)"[^>]*>([^<]{5,200})</a>`)

// dealIDRE extracts the numeric ID from a smzdm deal URL.
var dealIDRE = regexp.MustCompile(`/p/(\d+)/`)

// priceRE tries to find a price near the deal title.
var priceRE = regexp.MustCompile(`[￥¥](\d[\d,.]*)|(\d[\d,.]*)\s*元`)

// parseDeals extracts Deal records from SMZDM search HTML.
func parseDeals(body []byte, limit int) []*Deal {
	var out []*Deal
	seen := map[string]bool{}
	for _, m := range dealLinkRE.FindAllSubmatch(body, -1) {
		rawURL := string(m[1])
		id := string(m[2])
		title := strings.TrimSpace(string(m[3]))
		if title == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, &Deal{
			ID:    id,
			Title: title,
			Price: "",
			URL:   rawURL,
		})
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// Search fetches deal search results for query from SMZDM.
func (c *Client) Search(ctx context.Context, query string, limit int) ([]*Deal, error) {
	u, _ := url.Parse(searchURL)
	q := u.Query()
	q.Set("c", "home")
	q.Set("s", query)
	u.RawQuery = q.Encode()

	body, err := c.Get(ctx, u.String())
	if err != nil {
		return nil, err
	}
	deals := parseDeals(body, limit)
	return deals, nil
}
