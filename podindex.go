// podindex is the Podcast Index API directory-search client: discovery over
// the Podcast Index directory, the richer Podcast 2.0 catalog alongside the
// keyless iTunes Search.
//
// The Podcast Index API authenticates with a per-request signed scheme rather
// than a static bearer token: each request carries the API key in plaintext
// (X-Auth-Key), a Unix timestamp (X-Auth-Date), and an Authorization header
// holding sha1(apiKey + apiSecret + unixTime) as lowercase hex. The secret is
// never transmitted — only the hash that proves possession of it — and the
// timestamp bounds replay. The api-secret is operator config:
// it lives in the secure config surface, never in code, and is never logged.
//
// This package owns only the signing + parse; the actual HTTPS GET is done by
// an injected Doer so the request flows through the caller's SSRF
// gate (scrape.Engine.FetchDocument satisfies Doer) and so signing is
// unit-testable against a fixed clock without a network.
package podcasts

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	podcastIndexBaseURL = "https://api.podcastindex.org/api/1.0"
	// searchByTermPath is the Podcast Index API v1 byterm search endpoint.
	searchByTermPath = podcastIndexBaseURL + "/search/byterm?q="
	// trendingPath is the Podcast Index API v1 trending podcasts endpoint.
	trendingPath = podcastIndexBaseURL + "/podcasts/trending"
	// categoriesListPath is the Podcast Index API v1 categories list endpoint.
	categoriesListPath = podcastIndexBaseURL + "/categories/list"
)

// verifyTerm is the fixed query of the credential check: one signed byterm
// call for one result proves the key and secret without a real search.
const verifyTerm = "beamfall"

// ErrCredentialsRejected is returned when Podcast Index refuses the signed
// request (HTTP 401 or 403, or status:false on the credential check): the key
// or secret is wrong, not merely unavailable. A plain Doer cannot show the
// status, so a host whose fetcher knows the upstream refused its credentials
// wraps this error to get the same result.
var ErrCredentialsRejected = errors.New("podindex: API rejected the key and secret")

// ErrMissingCredentials is returned when Search is called without both an API
// key and secret configured. Callers treat this as "directory unavailable, use
// the keyless iTunes path" rather than an error to surface — Podcast Index is
// the optional richer directory, not the mandatory one.
var ErrMissingCredentials = errors.New("podindex: API key and secret are required")

// Doer fetches a URL with the given request headers and returns the response
// body. scrape.Engine.FetchDocument satisfies it, routing the request through
// the SSRF gate (https-only, no literal IPs, host-pinned
// redirects). Kept as an interface so the client never imports scrape.
type Doer interface {
	FetchDocument(ctx context.Context, rawURL string, headers map[string]string) ([]byte, error)
}

// Feed is one directory search hit: a program and its RSS feed URL (the value
// the rss feed scraper's {id}-is-the-URL lookup consumes).
type Feed struct {
	Title       string
	FeedURL     string
	ArtworkURL  string
	Description string
}

// Category is one Podcast Index directory category from /categories/list.
type Category struct {
	ID   int
	Name string
}

// TrendingOptions filters the Podcast Index /podcasts/trending query.
// Zero values omit the corresponding query parameter.
type TrendingOptions struct {
	Max    int
	Lang   string
	Cat    string
	NotCat string
	Since  int64
}

// Client searches the Podcast Index directory with signed-auth requests.
type Client struct {
	key            string
	secret         string
	doer           Doer
	base           string
	trendingBase   string
	categoriesBase string
	policy         *piPolicy
}

// NewClient builds a Podcast Index search client. key/secret are the operator's
// own API credentials from secure config: Podcast Index terms 4.2.1 bar keys
// embedded in open source, so the package has no default, fallback or
// environment key, and blank credentials leave the client disabled. doer
// performs the SSRF-gated fetch. Every Client shares the process-wide request
// budget and response cache (podindex_terms.go).
func NewClient(key, secret string, doer Doer) *Client {
	return &Client{
		key:            strings.TrimSpace(key),
		secret:         strings.TrimSpace(secret),
		doer:           doer,
		base:           searchByTermPath,
		trendingBase:   trendingPath,
		categoriesBase: categoriesListPath,
		policy:         processPolicy,
	}
}

// HasCredentials reports whether both the API key and secret are present, so a
// caller can skip the Podcast Index leg cheaply before constructing a request.
func (c *Client) HasCredentials() bool {
	return c.key != "" && c.secret != ""
}

// signedHeaders builds the Podcast Index signed-auth headers for a request made
// at now. The Authorization value is sha1(apiKey + apiSecret + unixSeconds) as
// lowercase hex; X-Auth-Key carries the key in plaintext and X-Auth-Date the
// timestamp the hash was computed over. Deterministic in (key, secret, now) so
// it can be asserted against a fixed fixture. The secret never appears in the
// returned map — only the hash derived from it.
func signedHeaders(key, secret string, now time.Time) map[string]string {
	unix := strconv.FormatInt(now.Unix(), 10)
	sum := sha1.Sum([]byte(key + secret + unix))
	return map[string]string{
		"X-Auth-Key":    key,
		"X-Auth-Date":   unix,
		"Authorization": hex.EncodeToString(sum[:]),
		"User-Agent":    userAgent,
	}
}

// userAgent identifies the product and version to the directories, as the
// Podcast Index API asks ("identify the system/product you are using"). It
// carries the project URL and nothing about the operator or user.
const userAgent = "Beamfall-Podcasts/" + bundleVersion + " (+https://github.com/beamfall/plugin-podcasts)"

// Search queries the directory by term and returns the matching feeds. Returns
// ErrMissingCredentials (and no request is made) when either credential is
// absent, and ErrRateLimited when the process budget is spent or the upstream
// asked the process to back off. A result is reused only while its cache
// header allows.
func (c *Client) Search(ctx context.Context, query string) ([]Feed, error) {
	if !c.HasCredentials() {
		return nil, ErrMissingCredentials
	}
	reqURL := c.base + url.QueryEscape(query)
	if feeds, ok := c.policy.cached(reqURL); ok {
		return feeds, nil
	}
	resp, err := c.policy.fetch(ctx, c.doer, reqURL, func(now time.Time) map[string]string {
		return signedHeaders(c.key, c.secret, now.UTC())
	})
	if err != nil {
		return nil, err
	}
	feeds, err := parseFeeds(resp.Body)
	if err != nil {
		return nil, err
	}
	c.policy.store(reqURL, feeds, resp.Header)
	return feeds, nil
}

// Trending queries the /podcasts/trending endpoint and returns the matching
// feeds, following the same signed-auth, SSRF, request-budget, and response
// cache discipline as Search.
func (c *Client) Trending(ctx context.Context, opts TrendingOptions) ([]Feed, error) {
	if !c.HasCredentials() {
		return nil, ErrMissingCredentials
	}
	reqURL := buildTrendingURL(c.trendingBase, opts)
	if feeds, ok := c.policy.cached(reqURL); ok {
		return feeds, nil
	}
	resp, err := c.policy.fetch(ctx, c.doer, reqURL, func(now time.Time) map[string]string {
		return signedHeaders(c.key, c.secret, now.UTC())
	})
	if err != nil {
		return nil, err
	}
	feeds, err := parseFeeds(resp.Body)
	if err != nil {
		return nil, err
	}
	c.policy.store(reqURL, feeds, resp.Header)
	return feeds, nil
}

func buildTrendingURL(base string, opts TrendingOptions) string {
	params := url.Values{}
	if opts.Max > 0 {
		params.Set("max", strconv.Itoa(opts.Max))
	}
	if lang := strings.TrimSpace(opts.Lang); lang != "" {
		params.Set("lang", lang)
	}
	if cat := strings.TrimSpace(opts.Cat); cat != "" {
		params.Set("cat", cat)
	}
	if notCat := strings.TrimSpace(opts.NotCat); notCat != "" {
		params.Set("notcat", notCat)
	}
	if opts.Since > 0 {
		params.Set("since", strconv.FormatInt(opts.Since, 10))
	}
	encoded := params.Encode()
	if encoded == "" {
		return base
	}
	return base + "?" + encoded
}

// Categories queries the /categories/list endpoint and returns the directory
// categories, following the same signed-auth, SSRF, request-budget, and
// response cache discipline as Search.
func (c *Client) Categories(ctx context.Context) ([]Category, error) {
	if !c.HasCredentials() {
		return nil, ErrMissingCredentials
	}
	reqURL := c.categoriesBase
	if categories, ok := c.policy.cachedCategories(reqURL); ok {
		return categories, nil
	}
	resp, err := c.policy.fetch(ctx, c.doer, reqURL, func(now time.Time) map[string]string {
		return signedHeaders(c.key, c.secret, now.UTC())
	})
	if err != nil {
		return nil, err
	}
	categories, err := parseCategories(resp.Body)
	if err != nil {
		return nil, err
	}
	c.policy.storeCategories(reqURL, categories, resp.Header)
	return categories, nil
}

// Verify makes one signed byterm call for a single result and reports whether
// Podcast Index accepts the key and secret. It returns ErrMissingCredentials
// (and sends nothing) without both, ErrCredentialsRejected when the API refuses
// the signed request, and the fetch error (ErrRateLimited, a network or 5xx
// failure) when the API could not answer. The call draws on the request budget
// and is never cached.
func (c *Client) Verify(ctx context.Context) error {
	if !c.HasCredentials() {
		return ErrMissingCredentials
	}
	reqURL := c.base + url.QueryEscape(verifyTerm) + "&max=1"
	resp, err := c.policy.fetch(ctx, c.doer, reqURL, func(now time.Time) map[string]string {
		return signedHeaders(c.key, c.secret, now.UTC())
	})
	if err != nil {
		return err
	}
	if _, err := parseFeeds(resp.Body); err != nil {
		if errors.Is(err, ErrAPIStatusFalse) {
			return fmt.Errorf("%w: status false", ErrCredentialsRejected)
		}
		return err
	}
	return nil
}

// ErrAPIStatusFalse is returned when the Podcast Index API responds with
// status:false, which signals a server-side failure (e.g. bad auth, upstream
// error) rather than a genuine zero-result search. Surfacing this distinctly
// keeps callers from mistaking "the API rejected the request" for "no feeds
// matched the query".
var ErrAPIStatusFalse = errors.New("podindex: API responded with status:false")

// parseFeeds decodes a byterm search response into Feeds. The Podcast Index
// schema nests results under "feeds"; each carries title, url (the RSS feed),
// image, and description. The response also carries a "status" field that the
// API sets to false (as either a JSON bool or the string "false") on failure;
// that case is reported as ErrAPIStatusFalse rather than silently returning
// zero feeds.
func parseFeeds(data []byte) ([]Feed, error) {
	var parsed struct {
		Status json.RawMessage `json:"status"`
		Feeds  []struct {
			Title       string `json:"title"`
			FeedURL     string `json:"url"`
			ArtworkURL  string `json:"image"`
			Description string `json:"description"`
		} `json:"feeds"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("podindex: decoding search response: %w", err)
	}
	if hasStatusFalse(parsed.Status) {
		return nil, ErrAPIStatusFalse
	}
	feeds := make([]Feed, 0, len(parsed.Feeds))
	for _, f := range parsed.Feeds {
		feedURL, err := readSafeFeedURL(f.FeedURL)
		if err != nil || feedURL == "" {
			continue
		}
		feeds = append(feeds, Feed{
			Title:       f.Title,
			FeedURL:     feedURL,
			ArtworkURL:  safeArtworkURL(f.ArtworkURL),
			Description: f.Description,
		})
	}
	return feeds, nil
}

// parseCategories decodes a /categories/list response into Categories.
func parseCategories(data []byte) ([]Category, error) {
	var parsed struct {
		Status json.RawMessage `json:"status"`
		Feeds  []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"feeds"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("podindex: decoding categories response: %w", err)
	}
	if hasStatusFalse(parsed.Status) {
		return nil, ErrAPIStatusFalse
	}
	categories := make([]Category, 0, len(parsed.Feeds))
	for _, item := range parsed.Feeds {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		categories = append(categories, Category{
			ID:   item.ID,
			Name: name,
		})
	}
	return categories, nil
}

func hasStatusFalse(raw json.RawMessage) bool {
	status := strings.TrimSpace(string(raw))
	return status == "false" || status == `"false"`
}
