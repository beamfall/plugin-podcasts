package podcasts

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// piFixture is a Podcast Index byterm response with one hit.
const piFixture = `{"status":"true","feeds":[{"title":"Go Time","url":"https://changelog.com/gotime/feed","image":"https://example.com/a.png"}]}`

// httptestDoer sends every request to an httptest server, keeping the path and
// query, so the client's real request shape is exercised with no live network.
type httptestDoer struct {
	server *httptest.Server
}

func (d httptestDoer) FetchResponse(ctx context.Context, rawURL string, headers map[string]string) (Response, error) {
	target, err := url.Parse(rawURL)
	if err != nil {
		return Response{}, err
	}
	base, _ := url.Parse(d.server.URL)
	target.Scheme, target.Host = base.Scheme, base.Host
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return Response{}, err
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := d.server.Client().Do(req)
	if err != nil {
		return Response{}, err
	}
	body, err := io.ReadAll(resp.Body)
	if closeErr := resp.Body.Close(); err == nil {
		err = closeErr
	}
	return Response{StatusCode: resp.StatusCode, Header: resp.Header, Body: body}, err
}

func (d httptestDoer) FetchDocument(ctx context.Context, rawURL string, headers map[string]string) ([]byte, error) {
	resp, err := d.FetchResponse(ctx, rawURL, headers)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, errors.New("httptestDoer: HTTP " + strconv.Itoa(resp.StatusCode))
	}
	return resp.Body, nil
}

// piServer is an httptest Podcast Index (and iTunes) fixture that counts the
// Podcast Index requests and answers each with the next scripted reply.
type piServer struct {
	mu       sync.Mutex
	hits     int
	agents   []string
	replies  []func(http.ResponseWriter)
	fallback func(http.ResponseWriter)
}

func newPIServer(t *testing.T, fallback func(http.ResponseWriter), replies ...func(http.ResponseWriter)) (*piServer, httptestDoer) {
	t.Helper()
	s := &piServer{replies: replies, fallback: fallback}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.agents = append(s.agents, r.Header.Get("User-Agent"))
		if !strings.HasPrefix(r.URL.Path, "/api/1.0/search/byterm") {
			_, _ = io.WriteString(w, `{"results":[]}`)
			return
		}
		s.hits++
		reply := s.fallback
		if len(s.replies) > 0 {
			reply, s.replies = s.replies[0], s.replies[1:]
		}
		reply(w)
	}))
	t.Cleanup(server.Close)
	return s, httptestDoer{server: server}
}

func (s *piServer) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hits
}

func okReply(headers map[string]string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		for name, value := range headers {
			w.Header().Set(name, value)
		}
		_, _ = io.WriteString(w, piFixture)
	}
}

func statusReply(code int, retryAfter string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		if retryAfter != "" {
			w.Header().Set("Retry-After", retryAfter)
		}
		w.WriteHeader(code)
	}
}

// fakeClock drives the policy's clock; sleeping advances it.
type fakeClock struct {
	mu    sync.Mutex
	t     time.Time
	slept []time.Duration
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) sleep(_ context.Context, d time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.slept = append(c.slept, d)
	c.t = c.t.Add(d)
	return nil
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

var fixtureEpoch = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

// testClient builds a client on its own policy and clock, so tests never share
// the process budget or cache.
func testClient(doer Doer) (*Client, *fakeClock) {
	clock := &fakeClock{t: fixtureEpoch}
	c := NewClient("TESTKEY", "test-secret", doer)
	c.policy = newPIPolicy(clock.now, clock.sleep, func(time.Duration) time.Duration { return 0 })
	return c, clock
}

// TestPodcastIndexNoCompiledInCredentials proves no Podcast Index credential is
// compiled in and none is read from the environment: terms 4.2.1 bar keys
// embedded in open source, so the operator's config is the only source.
func TestPodcastIndexNoCompiledInCredentials(t *testing.T) {
	keyShape := regexp.MustCompile(`^[A-Z0-9]{16,24}$`)
	secretShape := regexp.MustCompile(`^[A-Za-z0-9^$#]{36,48}$`)
	envName := regexp.MustCompile(`(?i)^(PI|PODCAST_?INDEX)_(API_)?(KEY|SECRET)$`)
	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	checked := 0
	for _, path := range sources {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		ast.Inspect(file, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.BasicLit:
				if node.Kind != token.STRING {
					return true
				}
				value, err := strconv.Unquote(node.Value)
				if err != nil {
					return true
				}
				if keyShape.MatchString(value) || secretShape.MatchString(value) || envName.MatchString(value) {
					t.Errorf("%s: string literal %q looks like a Podcast Index credential or its variable", fset.Position(node.Pos()), value)
				}
			case *ast.SelectorExpr:
				if pkg, ok := node.X.(*ast.Ident); ok && pkg.Name == "os" {
					switch node.Sel.Name {
					case "Getenv", "LookupEnv", "Environ":
						t.Errorf("%s: os.%s; credentials must come from the operator's config only", fset.Position(node.Pos()), node.Sel.Name)
					}
				}
			}
			return true
		})
	}
	if checked == 0 {
		t.Fatal("no package sources scanned")
	}
	if NewClient("", "", &fakeDoer{}).HasCredentials() {
		t.Fatal("a client with no configured key reports credentials: a default or fallback key exists")
	}
}

// TestPodcastIndexBlankCredentialsDisableLeg checks that a missing or blank key
// turns the Podcast Index leg off before any request, and discovery still
// returns the keyless iTunes leg.
func TestPodcastIndexBlankCredentialsDisableLeg(t *testing.T) {
	for _, tc := range []struct{ name, key, secret string }{
		{"empty", "", ""},
		{"blank key", "   ", "secret"},
		{"blank secret", "KEY", "\t\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server, doer := newPIServer(t, okReply(nil))
			client := NewClient(tc.key, tc.secret, doer)
			if client.HasCredentials() {
				t.Fatal("HasCredentials() = true with a blank credential")
			}
			if _, err := client.Search(context.Background(), "q"); !errors.Is(err, ErrMissingCredentials) {
				t.Fatalf("Search err = %v, want ErrMissingCredentials", err)
			}
			if _, err := NewDirectory(tc.key, tc.secret, doer).Discover(context.Background(), "q"); err != nil {
				t.Fatalf("Discover: %v", err)
			}
			if got := server.count(); got != 0 {
				t.Fatalf("Podcast Index requests = %d, want 0 with no configured key", got)
			}
		})
	}
}

// TestPodcastIndexUserAgentNamesProductAndVersion pins the User-Agent: product,
// bundle version and project URL, and nothing about the operator.
func TestPodcastIndexUserAgentNamesProductAndVersion(t *testing.T) {
	server, doer := newPIServer(t, okReply(nil))
	client, _ := testClient(doer)
	if _, err := client.Search(context.Background(), "q"); err != nil {
		t.Fatalf("Search: %v", err)
	}
	want := "Beamfall-Podcasts/" + Bundle().Version + " (+https://github.com/beamfall/plugin-podcasts)"
	if len(server.agents) != 1 || server.agents[0] != want {
		t.Fatalf("User-Agent = %q, want %q", server.agents, want)
	}
}

// TestPodcastIndexCacheHonoursHeaders checks results are reused only for the
// lifetime Cache-Control or Expires allows, and never without a header.
func TestPodcastIndexCacheHonoursHeaders(t *testing.T) {
	for _, tc := range []struct {
		name     string
		headers  map[string]string
		lifetime time.Duration // 0: never reused
	}{
		{"max-age", map[string]string{"Cache-Control": "public, max-age=60"}, 60 * time.Second},
		{"max-age less Age", map[string]string{"Cache-Control": "max-age=60", "Age": "20"}, 40 * time.Second},
		{"expires", map[string]string{
			"Date":    fixtureEpoch.Format(http.TimeFormat),
			"Expires": fixtureEpoch.Add(90 * time.Second).Format(http.TimeFormat),
		}, 90 * time.Second},
		{"no-store", map[string]string{"Cache-Control": "no-store, max-age=60"}, 0},
		{"no-cache", map[string]string{"Cache-Control": "no-cache"}, 0},
		{"no header", nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server, doer := newPIServer(t, okReply(tc.headers))
			client, clock := testClient(doer)
			search := func() {
				t.Helper()
				feeds, err := client.Search(context.Background(), "go time")
				if err != nil || len(feeds) != 1 {
					t.Fatalf("Search = %v, %v", feeds, err)
				}
			}
			search()
			clock.advance(time.Second)
			search()
			if tc.lifetime == 0 {
				if got := server.count(); got != 2 {
					t.Fatalf("requests = %d, want 2: an uncacheable response was reused", got)
				}
				return
			}
			if got := server.count(); got != 1 {
				t.Fatalf("requests = %d, want 1 within the header lifetime", got)
			}
			clock.advance(tc.lifetime - time.Second)
			search()
			if got := server.count(); got != 2 {
				t.Fatalf("requests = %d, want 2: a result was kept past its cache header", got)
			}
		})
	}
}

// TestPodcastIndexRequestBudget checks the process budget refuses requests past
// its window and refills once the window passes.
func TestPodcastIndexRequestBudget(t *testing.T) {
	server, doer := newPIServer(t, okReply(nil))
	client, clock := testClient(doer)
	for i := range piBudgetPerWindow {
		if _, err := client.Search(context.Background(), "q"+strconv.Itoa(i)); err != nil {
			t.Fatalf("search %d: %v", i, err)
		}
	}
	if _, err := client.Search(context.Background(), "over"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("over-budget Search err = %v, want ErrRateLimited", err)
	}
	if got := server.count(); got != piBudgetPerWindow {
		t.Fatalf("requests = %d, want %d: the budget let a request through", got, piBudgetPerWindow)
	}
	clock.advance(piBudgetWindow)
	if _, err := client.Search(context.Background(), "after"); err != nil {
		t.Fatalf("Search after the window: %v", err)
	}
}

// TestPodcastIndexBackoffHonoursRetryAfter checks 429 and 5xx retry with
// back-off no shorter than Retry-After.
func TestPodcastIndexBackoffHonoursRetryAfter(t *testing.T) {
	server, doer := newPIServer(t, okReply(nil),
		statusReply(http.StatusTooManyRequests, "2"),
		statusReply(http.StatusServiceUnavailable, ""),
	)
	client, clock := testClient(doer)
	feeds, err := client.Search(context.Background(), "q")
	if err != nil || len(feeds) != 1 {
		t.Fatalf("Search = %v, %v; want the result after two retries", feeds, err)
	}
	if got := server.count(); got != 3 {
		t.Fatalf("requests = %d, want 3", got)
	}
	if len(clock.slept) != 2 || clock.slept[0] < 2*time.Second || clock.slept[1] < piBackoffBase {
		t.Fatalf("back-off waits = %v, want >= 2s (Retry-After) then >= %v", clock.slept, piBackoffBase)
	}
}

// TestPodcastIndexLongRetryAfterHoldsProcess checks a Retry-After too long to
// wait in the request fails the search and holds later requests until it
// passes, without another upstream call.
func TestPodcastIndexLongRetryAfterHoldsProcess(t *testing.T) {
	server, doer := newPIServer(t, okReply(nil), statusReply(http.StatusTooManyRequests, "120"))
	client, clock := testClient(doer)
	if _, err := client.Search(context.Background(), "q"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("Search err = %v, want ErrRateLimited", err)
	}
	clock.advance(119 * time.Second)
	if _, err := client.Search(context.Background(), "q"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("Search during Retry-After err = %v, want ErrRateLimited", err)
	}
	if got := server.count(); got != 1 {
		t.Fatalf("requests = %d, want 1: a request went out during Retry-After", got)
	}
	clock.advance(time.Second)
	if _, err := client.Search(context.Background(), "q"); err != nil {
		t.Fatalf("Search after Retry-After: %v", err)
	}
}

func TestPodcastIndexDeltaSeconds(t *testing.T) {
	now := time.Unix(0, 0)
	huge := strings.Repeat("9", 100)
	for _, tc := range []struct {
		raw  string
		want time.Duration
		ok   bool
	}{
		{"0", 0, true}, {"000899", 899 * time.Second, true},
		{"900", 15 * time.Minute, true}, {"901", 15 * time.Minute, true},
		{"9223372036854775808", 15 * time.Minute, true},
		{huge, 15 * time.Minute, true},
		{huge + "x", 0, false}, {"-" + huge, 0, false},
		{"+1", 0, false}, {"-0", 0, false}, {"1.5", 0, false}, {"", 0, false},
	} {
		got, ok := retryAfter(map[string][]string{"Retry-After": {tc.raw}}, now)
		if got != tc.want || ok != tc.ok {
			t.Errorf("retryAfter(%q) = %v, %v; want %v, %v", tc.raw, got, ok, tc.want, tc.ok)
		}
		for _, name := range []string{"max-age", "s-maxage"} {
			cc := name + "=" + tc.raw
			if got := cacheLifetime(map[string][]string{"Cache-Control": {cc}}, now); got != tc.want {
				t.Errorf("cacheLifetime(%q) = %v; want %v", cc, got, tc.want)
			}
		}
	}
	h := map[string][]string{"Age": {"901"}, "Cache-Control": {`max-age=10, s-maxage="9223372036854775808"`}}
	if got := cacheLifetime(h, now); got != 15*time.Minute {
		t.Errorf("overflowing s-maxage with Age = %v; want 15m", got)
	}
	for _, h := range []map[string][]string{
		{"Age": {huge}, "Cache-Control": {"max-age=900"}},
		{"Age": {huge}, "Expires": {"Fri, 31 Dec 9999 23:59:59 GMT"}},
		{"Cache-Control": {`max-age="` + huge}},
	} {
		if got := cacheLifetime(h, now); got != 0 {
			t.Errorf("cacheLifetime(%v) = %v; want zero", h, got)
		}
	}
}

func TestPodcastIndexClampsOverflowAndCapsHoldAndCache(t *testing.T) {
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

	// Huge Retry-After must clamp to 15m instead of overflowing time.Duration.
	if d, ok := retryAfter(map[string][]string{"Retry-After": {"9223372036854775807"}}, now); !ok || d != piMaxHoldAndCache {
		t.Fatalf("retryAfter(MaxInt64) = %v, %v; want %v, true", d, ok, piMaxHoldAndCache)
	}
	if d, ok := retryAfter(map[string][]string{"Retry-After": {"Wed, 23 Dec 2026 14:00:00 GMT"}}, now); !ok || d != piMaxHoldAndCache {
		t.Fatalf("retryAfter(date) = %v, %v; want %v, true", d, ok, piMaxHoldAndCache)
	}

	// Huge max-age / s-maxage must clamp to 15m instead of overflowing.
	for _, cc := range []string{"max-age=9223372036854775807", "s-maxage=9223372036854775807", "max-age=86400"} {
		if d := cacheLifetime(map[string][]string{"Cache-Control": {cc}}, now); d != piMaxHoldAndCache {
			t.Errorf("cacheLifetime(%q) = %v, want %v", cc, d, piMaxHoldAndCache)
		}
	}

	// hold() caps holdUntil at 15m.
	p := newPIPolicy(func() time.Time { return now }, sleepContext, func(d time.Duration) time.Duration { return 0 })
	p.hold(24 * time.Hour)
	if got := p.holdUntil.Sub(now); got != piMaxHoldAndCache {
		t.Fatalf("holdUntil delta = %v, want %v", got, piMaxHoldAndCache)
	}
}
