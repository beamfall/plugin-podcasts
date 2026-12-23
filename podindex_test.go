package podcasts

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"
)

// fakeDoer captures the request and returns a canned body/error.
type fakeDoer struct {
	gotURL     string
	gotHeaders map[string]string
	body       []byte
	err        error
	calls      int
}

func (f *fakeDoer) FetchDocument(_ context.Context, rawURL string, headers map[string]string) ([]byte, error) {
	f.calls++
	f.gotURL = rawURL
	f.gotHeaders = headers
	return f.body, f.err
}

// TestSignedHeadersDeterministic pins the Podcast Index signing scheme against a
// fixed key+secret+clock fixture: Authorization is sha1(key+secret+unix) hex and
// the secret never leaks into the headers.
func TestSignedHeadersDeterministic(t *testing.T) {
	const (
		key    = "TESTKEY1234"
		secret = "s3cr3t-do-not-log"
	)
	// Fixed clock → deterministic signature.
	now := time.Unix(1700000000, 0).UTC()

	headers := signedHeaders(key, secret, now)

	if got := headers["X-Auth-Key"]; got != key {
		t.Errorf("X-Auth-Key = %q, want %q", got, key)
	}
	if got := headers["X-Auth-Date"]; got != "1700000000" {
		t.Errorf("X-Auth-Date = %q, want %q", got, "1700000000")
	}
	// Independently recompute the expected hash the way the API verifies it.
	want := sha1.Sum([]byte(key + secret + "1700000000"))
	if got := headers["Authorization"]; got != hex.EncodeToString(want[:]) {
		t.Errorf("Authorization = %q, want %q", got, hex.EncodeToString(want[:]))
	}
	// The secret must never travel — only the hash derived from it.
	for name, value := range headers {
		if value == secret {
			t.Fatalf("header %q leaked the raw api-secret", name)
		}
	}
	// Calling again with the same fixture is byte-identical.
	again := signedHeaders(key, secret, now)
	if again["Authorization"] != headers["Authorization"] {
		t.Errorf("signing not deterministic: %q vs %q", again["Authorization"], headers["Authorization"])
	}
}

// TestSearchParsesResults checks the byterm response is decoded into Feeds and
// that the request carried the signed-auth headers.
func TestSearchParsesResults(t *testing.T) {
	doer := &fakeDoer{body: []byte(`{
		"status": "true",
		"feeds": [
			{"title": "Show One", "url": "https://one.example/feed.xml", "image": "https://one.example/art.jpg", "description": "first"},
			{"title": "Show Two", "url": "https://two.example/feed.xml", "image": "", "description": "second"}
		],
		"count": 2
	}`)}
	const key, secret = "k", "s3cr3t-search-path"
	c := NewClient(key, secret, doer)

	feeds, err := c.Search(context.Background(), "go time")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(feeds) != 2 {
		t.Fatalf("got %d feeds, want 2", len(feeds))
	}
	if feeds[0].Title != "Show One" || feeds[0].FeedURL != "https://one.example/feed.xml" {
		t.Errorf("feed[0] = %+v", feeds[0])
	}
	if feeds[1].Description != "second" {
		t.Errorf("feed[1].Description = %q, want %q", feeds[1].Description, "second")
	}
	// Query term must be URL-escaped into the request.
	if want := "https://api.podcastindex.org/api/1.0/search/byterm?q=go+time"; doer.gotURL != want {
		t.Errorf("request URL = %q, want %q", doer.gotURL, want)
	}
	// The signed-auth headers must be present on the wire request, and the
	// Authorization value must independently verify against the wire-carried
	// X-Auth-Key/X-Auth-Date the way the API itself would recompute it — not
	// just be non-empty.
	for _, h := range []string{"X-Auth-Key", "X-Auth-Date", "Authorization"} {
		if doer.gotHeaders[h] == "" {
			t.Errorf("request missing signed-auth header %q", h)
		}
	}
	wantSum := sha1.Sum([]byte(doer.gotHeaders["X-Auth-Key"] + secret + doer.gotHeaders["X-Auth-Date"]))
	if got, want := doer.gotHeaders["Authorization"], hex.EncodeToString(wantSum[:]); got != want {
		t.Errorf("Authorization = %q, want %q (recomputed from wire X-Auth-Key/X-Auth-Date)", got, want)
	}
	// The secret must never travel on the wire — in any header value or the URL.
	for name, value := range doer.gotHeaders {
		if value == secret {
			t.Fatalf("header %q leaked the raw api-secret on the search path", name)
		}
	}
	if strings.Contains(doer.gotURL, secret) {
		t.Fatalf("request URL leaked the raw api-secret: %q", doer.gotURL)
	}
}

// TestSearchMissingCredentials verifies the missing-credentials path: Search
// returns ErrMissingCredentials and makes no request when either credential is
// absent.
func TestSearchMissingCredentials(t *testing.T) {
	cases := []struct {
		name        string
		key, secret string
	}{
		{"both empty", "", ""},
		{"no key", "", "s"},
		{"no secret", "k", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doer := &fakeDoer{body: []byte(`{"feeds":[]}`)}
			c := NewClient(tc.key, tc.secret, doer)
			if c.HasCredentials() {
				t.Fatalf("HasCredentials() = true for %s", tc.name)
			}
			_, err := c.Search(context.Background(), "anything")
			if !errors.Is(err, ErrMissingCredentials) {
				t.Fatalf("err = %v, want ErrMissingCredentials", err)
			}
			if doer.calls != 0 {
				t.Errorf("made %d fetch calls; want 0 without credentials", doer.calls)
			}
		})
	}
}

// TestSearchStatusFalse ensures a status:false response (either JSON bool or
// string form) is reported as ErrAPIStatusFalse instead of silently returning
// an empty result, so callers can distinguish "API failed" from "no matches".
func TestSearchStatusFalse(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"bool false", `{"status": false, "feeds": []}`},
		{"string false", `{"status": "false", "feeds": []}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doer := &fakeDoer{body: []byte(tc.body)}
			c := NewClient("k", "s", doer)
			feeds, err := c.Search(context.Background(), "anything")
			if !errors.Is(err, ErrAPIStatusFalse) {
				t.Fatalf("err = %v, want ErrAPIStatusFalse", err)
			}
			if feeds != nil {
				t.Errorf("feeds = %+v, want nil", feeds)
			}
		})
	}
}

// TestSearchPropagatesFetchError ensures a transport error from the SSRF-gated
// fetcher surfaces wrapped, not swallowed.
func TestSearchPropagatesFetchError(t *testing.T) {
	wantErr := errors.New("ssrf: private range blocked")
	c := NewClient("k", "s", &fakeDoer{err: wantErr})
	_, err := c.Search(context.Background(), "q")
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want it to wrap %v", err, wantErr)
	}
}

// TestParseFeedsSkipsUnsafeFeedURLs verifies parseFeeds routes each hit's url
// through readSafeFeedURL: a javascript: scheme and a URL carrying embedded
// credentials are both dropped, rather than passed through untrusted
// (readSafeFeedURL semantics, opml.go).
func TestParseFeedsSkipsUnsafeFeedURLs(t *testing.T) {
	body := `{"status":"true","feeds":[
		{"title":"JS Scheme","url":"javascript:alert(1)"},
		{"title":"Embedded Creds","url":"https://user:pass@host/feed.xml"},
		{"title":"Has Feed","url":"https://ok.example/feed.xml"}
	]}`
	feeds, err := parseFeeds([]byte(body))
	if err != nil {
		t.Fatalf("parseFeeds: %v", err)
	}
	if len(feeds) != 1 || feeds[0].FeedURL != "https://ok.example/feed.xml" {
		t.Fatalf("feeds = %+v, want only the single safe feed-bearing hit", feeds)
	}
}

func TestParseFeedsDropsUnsafeArtworkKeepsFeed(t *testing.T) {
	body := `{"status":"true","feeds":[
		{"title":"Bad Art","url":"https://ok.example/feed.xml","image":"javascript:alert(1)"},
		{"title":"Cred Art","url":"https://ok.example/feed2.xml","image":"https://user:pass@cdn.example/art.png"},
		{"title":"Good Art","url":"https://ok.example/feed3.xml","image":"https://cdn.example/art.png"}
	]}`
	feeds, err := parseFeeds([]byte(body))
	if err != nil {
		t.Fatalf("parseFeeds: %v", err)
	}
	if len(feeds) != 3 {
		t.Fatalf("feeds count = %d, want 3", len(feeds))
	}
	if feeds[0].ArtworkURL != "" || feeds[1].ArtworkURL != "" {
		t.Fatalf("unsafe artwork was kept: %+v", feeds[:2])
	}
	if feeds[2].ArtworkURL != "https://cdn.example/art.png" {
		t.Fatalf("valid artwork = %q, want https://cdn.example/art.png", feeds[2].ArtworkURL)
	}
}

type fakeResponseDoer struct {
	calls      int
	gotURL     string
	gotHeaders map[string]string
	resp       Response
	err        error
}

func (f *fakeResponseDoer) FetchDocument(ctx context.Context, rawURL string, headers map[string]string) ([]byte, error) {
	resp, err := f.FetchResponse(ctx, rawURL, headers)
	return resp.Body, err
}

func (f *fakeResponseDoer) FetchResponse(_ context.Context, rawURL string, headers map[string]string) (Response, error) {
	f.calls++
	f.gotURL = rawURL
	f.gotHeaders = headers
	return f.resp, f.err
}

func assertSignedHeadersAndNoSecret(t *testing.T, gotHeaders map[string]string, gotURL, secret string) {
	t.Helper()
	for _, h := range []string{"X-Auth-Key", "X-Auth-Date", "Authorization"} {
		if gotHeaders[h] == "" {
			t.Errorf("request missing signed-auth header %q", h)
		}
	}
	wantSum := sha1.Sum([]byte(gotHeaders["X-Auth-Key"] + secret + gotHeaders["X-Auth-Date"]))
	if got, want := gotHeaders["Authorization"], hex.EncodeToString(wantSum[:]); got != want {
		t.Errorf("Authorization = %q, want %q", got, want)
	}
	for name, value := range gotHeaders {
		if value == secret {
			t.Fatalf("header %q leaked the raw api-secret", name)
		}
	}
	if strings.Contains(gotURL, secret) {
		t.Fatalf("request URL leaked the raw api-secret: %q", gotURL)
	}
}

func TestTrendingParsesResultsAndSignsRequest(t *testing.T) {
	doer := &fakeDoer{body: []byte(`{
		"status": "true",
		"feeds": [
			{"title": "Hot Show", "url": "https://hot.example/feed.xml", "image": "https://hot.example/art.jpg", "description": "trending"},
			{"title": "Unsafe", "url": "javascript:alert(1)", "image": "", "description": "bad"}
		],
		"count": 2
	}`)}
	const key, secret = "trend-key", "s3cr3t-trending"
	c := NewClient(key, secret, doer)

	feeds, err := c.Trending(context.Background(), TrendingOptions{
		Max:    10,
		Lang:   "en",
		Cat:    "Technology",
		NotCat: "News",
		Since:  1700000000,
	})
	if err != nil {
		t.Fatalf("Trending: %v", err)
	}
	if len(feeds) != 1 || feeds[0].Title != "Hot Show" || feeds[0].FeedURL != "https://hot.example/feed.xml" {
		t.Fatalf("feeds = %+v, want only safe Hot Show", feeds)
	}
	wantURL := "https://api.podcastindex.org/api/1.0/podcasts/trending?cat=Technology&lang=en&max=10&notcat=News&since=1700000000"
	if doer.gotURL != wantURL {
		t.Errorf("request URL = %q, want %q", doer.gotURL, wantURL)
	}
	assertSignedHeadersAndNoSecret(t, doer.gotHeaders, doer.gotURL, secret)
}

func TestTrendingZeroOptionsOmitsQueryString(t *testing.T) {
	doer := &fakeDoer{body: []byte(`{"status":"true","feeds":[]}`)}
	c := NewClient("k", "s", doer)
	if _, err := c.Trending(context.Background(), TrendingOptions{}); err != nil {
		t.Fatalf("Trending: %v", err)
	}
	if want := "https://api.podcastindex.org/api/1.0/podcasts/trending"; doer.gotURL != want {
		t.Errorf("request URL = %q, want %q", doer.gotURL, want)
	}
}

func TestTrendingMissingCredentials(t *testing.T) {
	doer := &fakeDoer{body: []byte(`{"feeds":[]}`)}
	c := NewClient("", "s", doer)
	if _, err := c.Trending(context.Background(), TrendingOptions{Max: 5}); !errors.Is(err, ErrMissingCredentials) {
		t.Fatalf("err = %v, want ErrMissingCredentials", err)
	}
	if doer.calls != 0 {
		t.Errorf("made %d calls, want 0 without credentials", doer.calls)
	}
}

func TestTrendingStatusFalseAndFetchError(t *testing.T) {
	c := NewClient("k", "s", &fakeDoer{body: []byte(`{"status":"false","feeds":[]}`)})
	if _, err := c.Trending(context.Background(), TrendingOptions{}); !errors.Is(err, ErrAPIStatusFalse) {
		t.Fatalf("err = %v, want ErrAPIStatusFalse", err)
	}

	wantErr := errors.New("ssrf: private range blocked")
	c2 := NewClient("k", "s", &fakeDoer{err: wantErr})
	if _, err := c2.Trending(context.Background(), TrendingOptions{}); !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
}

func TestTrendingRespectsCacheAndBudget(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	policy := newPIPolicy(func() time.Time { return now }, func(context.Context, time.Duration) error { return nil }, func(time.Duration) time.Duration { return 0 })
	doer := &fakeResponseDoer{
		resp: Response{
			StatusCode: statusOK,
			Header:     map[string][]string{"Cache-Control": {"max-age=60"}},
			Body:       []byte(`{"status":"true","feeds":[{"title":"T","url":"https://t.example/feed.xml"}]}`),
		},
	}
	c := NewClient("k", "s", doer)
	c.policy = policy

	for i := 0; i < 2; i++ {
		feeds, err := c.Trending(context.Background(), TrendingOptions{Max: 1})
		if err != nil {
			t.Fatalf("Trending(%d): %v", i, err)
		}
		if len(feeds) != 1 {
			t.Fatalf("Trending(%d) len = %d, want 1", i, len(feeds))
		}
	}
	if doer.calls != 1 {
		t.Errorf("doer.calls = %d, want 1 (second call should hit cache)", doer.calls)
	}

	// Exhaust remaining budget with distinct queries.
	for i := 2; i <= piBudgetPerWindow; i++ {
		if _, err := c.Trending(context.Background(), TrendingOptions{Max: i}); err != nil {
			t.Fatalf("Trending(max=%d): %v", i, err)
		}
	}
	if _, err := c.Trending(context.Background(), TrendingOptions{Max: 999}); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
}

func TestCategoriesParsesResultsAndSignsRequest(t *testing.T) {
	doer := &fakeDoer{body: []byte(`{
		"status": "true",
		"feeds": [
			{"id": 1, "name": "Arts"},
			{"id": 2, "name": "  "},
			{"id": 9, "name": "Technology"}
		],
		"count": 3
	}`)}
	const key, secret = "cat-key", "s3cr3t-categories"
	c := NewClient(key, secret, doer)

	cats, err := c.Categories(context.Background())
	if err != nil {
		t.Fatalf("Categories: %v", err)
	}
	if len(cats) != 2 || cats[0] != (Category{ID: 1, Name: "Arts"}) || cats[1] != (Category{ID: 9, Name: "Technology"}) {
		t.Fatalf("cats = %+v, want [Arts, Technology]", cats)
	}
	if want := "https://api.podcastindex.org/api/1.0/categories/list"; doer.gotURL != want {
		t.Errorf("request URL = %q, want %q", doer.gotURL, want)
	}
	assertSignedHeadersAndNoSecret(t, doer.gotHeaders, doer.gotURL, secret)
}

func TestCategoriesMissingCredentialsStatusFalseAndFetchError(t *testing.T) {
	doer := &fakeDoer{body: []byte(`{"feeds":[]}`)}
	c := NewClient("k", "", doer)
	if _, err := c.Categories(context.Background()); !errors.Is(err, ErrMissingCredentials) {
		t.Fatalf("err = %v, want ErrMissingCredentials", err)
	}
	if doer.calls != 0 {
		t.Errorf("made %d calls, want 0 without credentials", doer.calls)
	}

	c2 := NewClient("k", "s", &fakeDoer{body: []byte(`{"status":false,"feeds":[]}`)})
	if _, err := c2.Categories(context.Background()); !errors.Is(err, ErrAPIStatusFalse) {
		t.Fatalf("err = %v, want ErrAPIStatusFalse", err)
	}

	wantErr := errors.New("ssrf: host blocked")
	c3 := NewClient("k", "s", &fakeDoer{err: wantErr})
	if _, err := c3.Categories(context.Background()); !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
}

func TestCategoriesRespectsCacheAndBudget(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	policy := newPIPolicy(func() time.Time { return now }, func(context.Context, time.Duration) error { return nil }, func(time.Duration) time.Duration { return 0 })
	doer := &fakeResponseDoer{
		resp: Response{
			StatusCode: statusOK,
			Header:     map[string][]string{"Cache-Control": {"max-age=60"}},
			Body:       []byte(`{"status":"true","feeds":[{"id":1,"name":"Arts"}]}`),
		},
	}
	c := NewClient("k", "s", doer)
	c.policy = policy

	for i := 0; i < 2; i++ {
		cats, err := c.Categories(context.Background())
		if err != nil {
			t.Fatalf("Categories(%d): %v", i, err)
		}
		if len(cats) != 1 || cats[0].Name != "Arts" {
			t.Fatalf("Categories(%d) = %+v, want [Arts]", i, cats)
		}
	}
	if doer.calls != 1 {
		t.Errorf("doer.calls = %d, want 1 (second call should hit cache)", doer.calls)
	}

	now = now.Add(61 * time.Second)
	for i := 0; i < piBudgetPerWindow; i++ {
		if _, err := policy.admit(); err != nil {
			t.Fatalf("admit %d: %v", i, err)
		}
	}
	if _, err := c.Categories(context.Background()); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
}
