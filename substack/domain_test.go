package substack

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tamnd/any-cli/kit"
)

// These tests are offline: they exercise the kit domain wiring and the
// feed/search handlers via an httptest.Server.

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "substack" {
		t.Errorf("Scheme = %q, want substack", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "substack" {
		t.Errorf("Identity.Binary = %q, want substack", info.Identity.Binary)
	}
}

// TestHostWiring verifies that kit.Open succeeds after the init registration.
func TestHostWiring(t *testing.T) {
	_, err := kit.Open()
	if err != nil {
		t.Fatalf("kit.Open: %v", err)
	}
}

// samplePosts is a minimal JSON array returned by the Substack posts API.
var samplePosts = []wirePost{
	{
		Title:        "First Post",
		Subtitle:     "A subtitle",
		PostDate:     "2026-06-15T10:00:00.000Z",
		Slug:         "first-post",
		CanonicalURL: "https://example.substack.com/p/first-post",
		Type:         "newsletter",
	},
	{
		Title:        "Second Post",
		Subtitle:     "",
		PostDate:     "2026-06-14T08:00:00.000Z",
		Slug:         "second-post",
		CanonicalURL: "https://example.substack.com/p/second-post",
		Type:         "newsletter",
	},
}

func sampleSearchResp() searchResp {
	return searchResp{
		Results: []searchResult{
			{Handle: "astralcodexten", Name: "Astral Codex Ten", Description: "A blog about everything", BaseURL: "https://astralcodexten.substack.com"},
			{Handle: "stratechery", Name: "Stratechery", Description: "Technology strategy", BaseURL: "https://stratechery.com"},
		},
	}
}

func newDomainTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 1
	return NewClient(cfg)
}

// TestFeedReturnsPosts verifies that Feed parses post JSON from the API.
func TestFeedReturnsPosts(t *testing.T) {
	body, _ := json.Marshal(samplePosts)
	c := newDomainTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/v1/posts") {
			t.Errorf("unexpected path %q, want /api/v1/posts", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})

	posts, err := c.Feed(context.Background(), "example", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(posts) != 2 {
		t.Fatalf("got %d posts, want 2", len(posts))
	}
	if posts[0].Title != "First Post" {
		t.Errorf("title = %q, want First Post", posts[0].Title)
	}
	if posts[0].URL != "https://example.substack.com/p/first-post" {
		t.Errorf("url = %q", posts[0].URL)
	}
	// PostDate should be truncated to YYYY-MM-DD.
	if posts[0].PostDate != "2026-06-15" {
		t.Errorf("post_date = %q, want 2026-06-15", posts[0].PostDate)
	}
	if posts[0].Rank != 1 {
		t.Errorf("rank = %d, want 1", posts[0].Rank)
	}
}

// TestFeedLimitQueryParam verifies that limit is sent as a query param to the API.
func TestFeedLimitQueryParam(t *testing.T) {
	body, _ := json.Marshal(samplePosts)
	var gotLimit string
	c := newDomainTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotLimit = r.URL.Query().Get("limit")
		_, _ = w.Write(body)
	})

	_, err := c.Feed(context.Background(), "example", 5)
	if err != nil {
		t.Fatal(err)
	}
	if gotLimit != "5" {
		t.Errorf("limit query param = %q, want 5", gotLimit)
	}
}

// TestSearchReturnsPublications verifies that Search parses the search API response.
func TestSearchReturnsPublications(t *testing.T) {
	resp := sampleSearchResp()
	body, _ := json.Marshal(resp)

	c := newDomainTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/search" {
			t.Errorf("unexpected path %q, want /api/v1/search", r.URL.Path)
		}
		if r.URL.Query().Get("type") != "publication" {
			t.Errorf("type param = %q, want publication", r.URL.Query().Get("type"))
		}
		q := r.URL.Query().Get("q")
		if q == "" {
			t.Error("q param is empty")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})

	pubs, err := c.Search(context.Background(), "technology", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(pubs) != 2 {
		t.Fatalf("got %d publications, want 2", len(pubs))
	}
	if pubs[0].Name != "astralcodexten" {
		t.Errorf("name = %q, want astralcodexten", pubs[0].Name)
	}
	if pubs[0].Title != "Astral Codex Ten" {
		t.Errorf("title = %q, want Astral Codex Ten", pubs[0].Title)
	}
	if pubs[0].URL != "https://astralcodexten.substack.com" {
		t.Errorf("url = %q", pubs[0].URL)
	}
	if pubs[0].Rank != 1 {
		t.Errorf("rank = %d, want 1", pubs[0].Rank)
	}
}

// TestSearchLimit verifies that limit is applied to search results.
func TestSearchLimit(t *testing.T) {
	resp := sampleSearchResp()
	body, _ := json.Marshal(resp)

	c := newDomainTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	})

	pubs, err := c.Search(context.Background(), "technology", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(pubs) != 1 {
		t.Fatalf("got %d publications with limit=1, want 1", len(pubs))
	}
}

// TestSearchQueryEncoding verifies that the query is URL-encoded in the request.
func TestSearchQueryEncoding(t *testing.T) {
	resp := sampleSearchResp()
	body, _ := json.Marshal(resp)
	var gotQ string

	c := newDomainTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotQ = r.URL.Query().Get("q")
		_, _ = w.Write(body)
	})

	_, err := c.Search(context.Background(), "machine learning", 0)
	if err != nil {
		t.Fatal(err)
	}
	if gotQ != "machine learning" {
		t.Errorf("q = %q, want machine learning", gotQ)
	}
}

// TestDomainFeedSendsUserAgent verifies that the client sets a User-Agent header.
func TestDomainFeedSendsUserAgent(t *testing.T) {
	body, _ := json.Marshal(samplePosts)
	var gotUA string

	c := newDomainTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotUA = r.Header.Get("User-Agent")
		_, _ = w.Write(body)
	})

	_, err := c.Feed(context.Background(), "example", 0)
	if err != nil {
		t.Fatal(err)
	}
	if gotUA == "" {
		t.Error("request carried no User-Agent")
	}
}

// TestSearchEmptyResults verifies that an empty results array is handled.
func TestSearchEmptyResults(t *testing.T) {
	body := []byte(`{"results":[]}`)
	c := newDomainTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	})

	pubs, err := c.Search(context.Background(), "nothing", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(pubs) != 0 {
		t.Errorf("got %d publications, want 0", len(pubs))
	}
}
