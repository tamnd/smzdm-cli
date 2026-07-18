// Package smzdm is the library behind the smzdm command line:
// the HTTP client, pacing, and typed data models for smzdm.com.
//
// smzdm.com uses a WAF (Aliyun) that blocks many datacenter IPs. The client
// tries the RSS feed and search suggest API, detects WAF challenges, and
// returns ErrWAF with exit code 3 when blocked. Tests use httptest.
package smzdm

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// DefaultUserAgent identifies the client to smzdm servers.
const DefaultUserAgent = "smzdm/dev (+https://github.com/tamnd/smzdm-cli)"

// Host is the primary hostname the URI driver claims.
const Host = "smzdm.com"

// BaseURL is the root URL for smzdm.com.
const BaseURL = "https://www." + Host

// ErrWAF is returned when the smzdm WAF challenge is detected.
// Maps to exit code 3 (KindNoResults).
var ErrWAF = errors.New("smzdm WAF challenge: this IP is blocked; try from a residential network")

// ErrNotFound is returned when no results are found.
var ErrNotFound = errors.New("not found")

// Config holds HTTP client parameters.
type Config struct {
	UserAgent  string
	Rate       time.Duration
	Retries    int
	Timeout    time.Duration
	FeedBase   string // overridable for tests
	SearchBase string // overridable for tests
}

// DefaultConfig returns sensible defaults for smzdm APIs.
func DefaultConfig() Config {
	return Config{
		UserAgent:  DefaultUserAgent,
		Rate:       500 * time.Millisecond,
		Retries:    3,
		Timeout:    30 * time.Second,
		FeedBase:   "https://www.smzdm.com",
		SearchBase: "https://search.smzdm.com",
	}
}

// Client is a rate-limited HTTP client for smzdm.com.
type Client struct {
	cfg  Config
	http *http.Client
	mu   sync.Mutex
	last time.Time
}

// NewClient returns a Client with sensible defaults.
func NewClient() *Client {
	cfg := DefaultConfig()
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// NewClientFromConfig returns a Client configured with cfg.
func NewClientFromConfig(cfg Config) *Client {
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: cfg.Timeout},
	}
}

// SetBaseURLs overrides base URLs for testing.
func (c *Client) SetBaseURLs(feedBase, searchBase string) {
	c.cfg.FeedBase = feedBase
	c.cfg.SearchBase = searchBase
}

// pace waits until the minimum interval since the last request has elapsed.
func (c *Client) pace() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.Rate > 0 {
		if elapsed := time.Since(c.last); elapsed < c.cfg.Rate {
			time.Sleep(c.cfg.Rate - elapsed)
		}
	}
	c.last = time.Now()
}

// Deal is one deal item from smzdm.com.
type Deal struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	Price       string `json:"price"`
	Source      string `json:"source"`
	PublishedAt string `json:"published_at"`
	Description string `json:"description"`
}

// rssFeed is the parsed structure of the smzdm RSS feed.
type rssFeed struct {
	XMLName xml.Name   `xml:"rss"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Items []rssItem `xml:"item"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	PubDate     string `xml:"pubDate"`
	Author      string `xml:"author"`
}

// suggestResponse is the JSONP payload from search.smzdm.com.
type suggestResponse struct {
	Data  []string `json:"data"`
	Other []string `json:"other"`
}

var (
	dealIDRE   = regexp.MustCompile(`/p/(\d+)/`)
	wafProbeRE = regexp.MustCompile(`probe\.js`)
)

// isWAFChallenge returns true when the response body is the smzdm WAF challenge page.
func isWAFChallenge(status int, body []byte) bool {
	if status == http.StatusAccepted {
		return true
	}
	return len(body) < 1000 && wafProbeRE.Match(body)
}

// HotDeals fetches hot deals from the smzdm RSS feed.
func (c *Client) HotDeals(ctx context.Context, limit int) ([]Deal, error) {
	body, status, err := c.getRaw(ctx, c.cfg.FeedBase+"/feed/")
	if err != nil {
		return nil, err
	}
	if isWAFChallenge(status, body) {
		return nil, ErrWAF
	}

	var feed rssFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("parse RSS feed: %w", err)
	}

	var deals []Deal
	for _, item := range feed.Channel.Items {
		deal := rssItemToDeal(item)
		deals = append(deals, deal)
	}

	if limit > 0 && limit < len(deals) {
		deals = deals[:limit]
	}
	return deals, nil
}

// rssItemToDeal converts an RSS item to a Deal.
func rssItemToDeal(item rssItem) Deal {
	d := Deal{
		Title:       item.Title,
		URL:         item.Link,
		Source:      item.Author,
		Description: stripHTML(item.Description),
	}
	// Extract deal ID from URL like https://www.smzdm.com/p/12345678/
	if m := dealIDRE.FindStringSubmatch(item.Link); len(m) > 1 {
		d.ID = m[1]
	}
	// Parse publish date
	if item.PubDate != "" {
		t, err := time.Parse("Mon, 02 Jan 2006 15:04:05 -0700", item.PubDate)
		if err == nil {
			d.PublishedAt = t.UTC().Format(time.RFC3339)
		} else {
			d.PublishedAt = item.PubDate
		}
	}
	return d
}

var htmlTagRE = regexp.MustCompile(`<[^>]+>`)

// stripHTML removes HTML tags from a string.
func stripHTML(s string) string {
	return strings.TrimSpace(htmlTagRE.ReplaceAllString(s, ""))
}

// SearchDeals returns deal suggestions for a query from smzdm search suggest.
func (c *Client) SearchDeals(ctx context.Context, query string, limit int) ([]Deal, error) {
	u := fmt.Sprintf("%s/ajax/suggestion/suggestion_jsonp?keyword=%s&callback=cb",
		c.cfg.SearchBase, url.QueryEscape(query))

	body, status, err := c.getRaw(ctx, u)
	if err != nil {
		return nil, err
	}
	if isWAFChallenge(status, body) {
		return nil, ErrWAF
	}

	// Strip JSONP wrapper: cb({...}) -> {...}
	data := bytes.TrimPrefix(bytes.TrimSpace(body), []byte("cb("))
	data = bytes.TrimSuffix(data, []byte(")"))

	var resp suggestResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("parse search suggest: %w", err)
	}

	searchURL := fmt.Sprintf("%s/?c=home&s=%s&v=b", c.cfg.SearchBase, url.QueryEscape(query))
	var deals []Deal
	for i, title := range resp.Data {
		deal := Deal{
			ID:     fmt.Sprintf("%d", i+1),
			Title:  title,
			URL:    searchURL,
			Source: "smzdm",
		}
		deals = append(deals, deal)
	}
	for _, title := range resp.Other {
		deal := Deal{
			ID:     fmt.Sprintf("%d", len(deals)+1),
			Title:  title,
			URL:    searchURL,
			Source: "smzdm",
		}
		deals = append(deals, deal)
	}

	if limit > 0 && limit < len(deals) {
		deals = deals[:limit]
	}
	return deals, nil
}

// getRaw fetches a URL and returns body and status code (for WAF detection).
func (c *Client) getRaw(ctx context.Context, rawURL string) ([]byte, int, error) {
	var lastErr error
	var lastStatus int
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			wait := time.Duration(attempt) * 500 * time.Millisecond
			if wait > 5*time.Second {
				wait = 5 * time.Second
			}
			select {
			case <-ctx.Done():
				return nil, 0, ctx.Err()
			case <-time.After(wait):
			}
		}
		b, status, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return b, status, nil
		}
		lastErr = err
		lastStatus = status
		if !retry {
			return nil, lastStatus, err
		}
	}
	return nil, lastStatus, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, int, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, 0, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml,application/json;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, resp.StatusCode, true, err
	}

	// WAF returns 202 with a challenge page; treat as non-retryable.
	if resp.StatusCode == http.StatusAccepted {
		return b, resp.StatusCode, false, nil
	}

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, resp.StatusCode, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, false, fmt.Errorf("http %d", resp.StatusCode)
	}
	return b, resp.StatusCode, false, nil
}
