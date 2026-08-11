// Package substack is the library behind the substack command: the HTTP client,
// request shaping, and the typed data models for Substack newsletters.
//
// The client calls the public per-newsletter REST endpoint at
// https://{newsletter}.substack.com/api/v1/posts. No authentication is
// required. It follows redirects (newsletters may have custom domains), sets a
// real User-Agent, paces requests, and retries transient 429/5xx errors with
// exponential backoff.
package substack

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// DefaultUserAgent identifies the client to Substack.
const DefaultUserAgent = "substack/dev (+https://github.com/tamnd/substack-cli)"

// Host is the site this client talks to, and the host the URI driver in
// domain.go claims.
const Host = "substack.com"

// Config holds constructor parameters.
type Config struct {
	// BaseURL overrides the host when non-empty. Used in tests to point at a
	// local httptest server. In production leave it empty.
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Timeout   time.Duration
	Retries   int
}

// DefaultConfig returns sensible production defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   "",
		UserAgent: DefaultUserAgent,
		Rate:      500 * time.Millisecond,
		Timeout:   30 * time.Second,
		Retries:   3,
	}
}

// Client talks to the Substack API.
type Client struct {
	cfg        Config
	httpClient *http.Client
	mu         sync.Mutex
	last       time.Time
}

// NewClient returns a Client with the given config.
func NewClient(cfg Config) *Client {
	return &Client{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: cfg.Timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return fmt.Errorf("stopped after 10 redirects")
				}
				return nil
			},
		},
	}
}

// Feed fetches recent posts from the given newsletter.
// newsletter is the Substack slug (e.g. "astralcodexten").
// limit is the maximum number of posts to return.
func (c *Client) Feed(ctx context.Context, newsletter string, limit int) ([]Post, error) {
	url := c.feedURL(newsletter, limit)

	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		posts, retry, err := c.fetchFeed(ctx, url)
		if err == nil {
			return posts, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("feed %s: %w", newsletter, lastErr)
}

// Search finds Substack publications matching query.
// limit is the maximum number of results to return (0 means use API default).
func (c *Client) Search(ctx context.Context, query string, limit int) ([]Publication, error) {
	baseURL := c.cfg.BaseURL
	if baseURL == "" {
		baseURL = "https://substack.com"
	}
	url := fmt.Sprintf("%s/api/v1/search?q=%s&type=publication", baseURL, urlEscape(query))

	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		pubs, retry, err := c.fetchSearch(ctx, url, limit)
		if err == nil {
			return pubs, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("search %q: %w", query, lastErr)
}

func (c *Client) fetchSearch(ctx context.Context, url string, limit int) ([]Publication, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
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

	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, true, err
	}

	var wire searchResp
	if err := json.Unmarshal(b, &wire); err != nil {
		return nil, false, fmt.Errorf("decode search: %w", err)
	}

	results := wire.Results
	if limit > 0 && limit < len(results) {
		results = results[:limit]
	}
	out := make([]Publication, len(results))
	for i, r := range results {
		out[i] = Publication{
			Rank:        i + 1,
			Name:        r.Handle,
			Title:       r.Name,
			Description: r.Description,
			URL:         r.BaseURL,
		}
	}
	return out, false, nil
}

func (c *Client) feedURL(newsletter string, limit int) string {
	if c.cfg.BaseURL != "" {
		return fmt.Sprintf("%s/api/v1/posts?limit=%d", c.cfg.BaseURL, limit)
	}
	return fmt.Sprintf("https://%s.substack.com/api/v1/posts?limit=%d", newsletter, limit)
}

func (c *Client) fetchFeed(ctx context.Context, url string) ([]Post, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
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

	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, true, err
	}

	var wire []wirePost
	if err := json.Unmarshal(b, &wire); err != nil {
		return nil, false, fmt.Errorf("decode feed: %w", err)
	}
	return wireToPosts(wire), false, nil
}

func (c *Client) pace() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

// urlEscape percent-encodes a query string value.
func urlEscape(s string) string { return url.QueryEscape(s) }

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}
