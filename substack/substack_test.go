package substack

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const mockFeedResponse = `[
  {
    "title": "My AI Opinions",
    "subtitle": "I have been thinking about AI for a while and here are my thoughts",
    "post_date": "2026-06-13T04:00:00.000Z",
    "slug": "my-ai-opinions",
    "canonical_url": "https://www.astralcodexten.com/p/my-ai-opinions",
    "type": "post"
  },
  {
    "title": "Weekly Links",
    "subtitle": "Links from around the web",
    "post_date": "2026-06-10T12:00:00.000Z",
    "slug": "weekly-links",
    "canonical_url": "https://www.astralcodexten.com/p/weekly-links",
    "type": "post"
  }
]`

func newTestClient(ts *httptest.Server) *Client {
	cfg := DefaultConfig()
	cfg.BaseURL = ts.URL
	cfg.Rate = 0
	return NewClient(cfg)
}

func TestFeedSendsUserAgent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte(mockFeedResponse))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	_, err := c.Feed(context.Background(), "astralcodexten", 10)
	if err != nil {
		t.Fatal(err)
	}
}

func TestFeedParsesResults(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(mockFeedResponse))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	posts, err := c.Feed(context.Background(), "astralcodexten", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(posts) != 2 {
		t.Fatalf("got %d posts, want 2", len(posts))
	}

	p := posts[0]
	if p.Rank != 1 {
		t.Errorf("rank = %d, want 1", p.Rank)
	}
	if p.Title != "My AI Opinions" {
		t.Errorf("title = %q", p.Title)
	}
	if p.PostDate != "2026-06-13" {
		t.Errorf("post_date = %q, want 2026-06-13", p.PostDate)
	}
	if p.URL != "https://www.astralcodexten.com/p/my-ai-opinions" {
		t.Errorf("url = %q", p.URL)
	}
	if p.Slug != "my-ai-opinions" {
		t.Errorf("slug = %q", p.Slug)
	}
	if p.Type != "post" {
		t.Errorf("type = %q, want post", p.Type)
	}

	if posts[1].Rank != 2 {
		t.Errorf("rank = %d, want 2", posts[1].Rank)
	}
}

func TestFeedDateTruncation(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"post_date":"2024-03-15T10:00:00.000Z","title":"t","canonical_url":"https://x.com/p/t"}]`))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	posts, err := c.Feed(context.Background(), "test", 1)
	if err != nil {
		t.Fatal(err)
	}
	if posts[0].PostDate != "2024-03-15" {
		t.Errorf("date = %q, want 2024-03-15", posts[0].PostDate)
	}
}

func TestFeedRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(mockFeedResponse))
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 5
	c := NewClient(cfg)

	start := time.Now()
	_, err := c.Feed(context.Background(), "test", 10)
	if err != nil {
		t.Fatal(err)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestFeedBadJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json"))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	_, err := c.Feed(context.Background(), "test", 10)
	if err == nil {
		t.Fatal("expected error for bad JSON, got nil")
	}
}
