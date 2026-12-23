// podindex_terms keeps the Podcast Index client inside the API's terms of
// service (v1.1): results are cached in memory only, and only as long as the
// response's cache header allows (5.5.1 bars permanent copies and caches kept
// past the header); every request draws on a process-wide budget, and a 429 or
// 5xx backs off with jitter, never sooner than Retry-After (2.4 lets Podcast
// Index set and enforce limits; it publishes no number).
package podcasts

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// piBudgetPerWindow is the number of Podcast Index requests, retries
	// included, one process may send per piBudgetWindow.
	piBudgetPerWindow = 30
	piBudgetWindow    = time.Minute
	// piMaxAttempts bounds the tries for one search, the first included.
	piMaxAttempts = 3
	// piBackoffBase is the first retry delay before jitter; it doubles per try.
	piBackoffBase = 500 * time.Millisecond
	// piMaxInlineWait is the longest wait a search sits through. A longer
	// Retry-After fails the search and holds the process instead.
	piMaxInlineWait = 10 * time.Second
	// piMaxHoldAndCache caps Retry-After, process holdUntil, and in-memory
	// cache lifetimes so a hostile header cannot overflow time.Duration or
	// wedge the process-wide client.
	piMaxHoldAndCache        = 15 * time.Minute
	piMaxHoldAndCacheSeconds = int64(piMaxHoldAndCache / time.Second)
	// piCacheEntries bounds the in-memory result cache.
	piCacheEntries = 256
)

// ErrRateLimited is returned when the process request budget is spent or the
// upstream asked the process to back off and that wait has not passed. Callers
// treat it like any other optional-leg failure.
var ErrRateLimited = errors.New("podindex: request budget spent or upstream asked to back off")

// Response is one upstream HTTP response: its status, headers and body. Header
// takes a net/http Header as is; names match case-insensitively.
type Response struct {
	StatusCode int
	Header     map[string][]string
	Body       []byte
}

const (
	statusOK              = 200
	statusUnauthorized    = 401
	statusForbidden       = 403
	statusTooManyRequests = 429
	statusServerError     = 500
)

// headerValues returns every value of the named header, matched
// case-insensitively.
func headerValues(header map[string][]string, name string) []string {
	var values []string
	for key, vs := range header {
		if strings.EqualFold(key, name) {
			values = append(values, vs...)
		}
	}
	return values
}

// headerGet returns the first value of the named header, or "".
func headerGet(header map[string][]string, name string) string {
	if values := headerValues(header, name); len(values) > 0 {
		return values[0]
	}
	return ""
}

// parseHTTPDate reads the three date formats HTTP/1.1 accepts.
func parseHTTPDate(raw string) (time.Time, error) {
	var err error
	for _, layout := range []string{
		"Mon, 02 Jan 2006 15:04:05 GMT",
		time.RFC850,
		time.ANSIC,
	} {
		var t time.Time
		if t, err = time.Parse(layout, strings.TrimSpace(raw)); err == nil {
			return t, nil
		}
	}
	return time.Time{}, err
}

// ResponseDoer is an optional extension of Doer. A Doer that also implements it
// returns every response, non-2xx included, with its status and headers, so the
// client can honour Cache-Control, Expires and Retry-After. A plain Doer gets no
// caching (no header is visible) and no status-aware retry.
type ResponseDoer interface {
	FetchResponse(ctx context.Context, rawURL string, headers map[string]string) (Response, error)
}

// piPolicy is the process-wide request budget, back-off hold and result cache.
// Clients are cheap and built per call, so this state lives in one shared value.
type piPolicy struct {
	now    func() time.Time
	sleep  func(context.Context, time.Duration) error
	jitter func(time.Duration) time.Duration

	mu        sync.Mutex
	sent      []time.Time
	holdUntil time.Time
	cache     map[string]piCacheEntry
}

type piCacheEntry struct {
	feeds      []Feed
	categories []Category
	expires    time.Time
}

// processPolicy is shared by every Client in the process.
var processPolicy = newPIPolicy(time.Now, sleepContext, func(d time.Duration) time.Duration {
	if d <= 0 {
		return 0
	}
	return rand.N(d) //nolint:gosec // back-off jitter, not a secret
})

func newPIPolicy(now func() time.Time, sleep func(context.Context, time.Duration) error, jitter func(time.Duration) time.Duration) *piPolicy {
	return &piPolicy{now: now, sleep: sleep, jitter: jitter, cache: make(map[string]piCacheEntry)}
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// fetch sends one search through the budget, retrying 429 and 5xx. headers is
// called per attempt so each carries a fresh signed timestamp.
func (p *piPolicy) fetch(ctx context.Context, doer Doer, rawURL string, headers func(time.Time) map[string]string) (Response, error) {
	for attempt := 0; ; attempt++ {
		now, err := p.admit()
		if err != nil {
			return Response{}, err
		}
		resp, err := doRequest(ctx, doer, rawURL, headers(now))
		if err != nil {
			// Never wrap with the URL; keep the error shape uniform with the
			// rest of the directory path.
			return Response{}, fmt.Errorf("podindex: search request failed: %w", err)
		}
		if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
			return resp, nil
		}
		if resp.StatusCode == statusUnauthorized || resp.StatusCode == statusForbidden {
			return Response{}, fmt.Errorf("%w: HTTP %d", ErrCredentialsRejected, resp.StatusCode)
		}
		if resp.StatusCode != statusTooManyRequests && resp.StatusCode < statusServerError {
			return Response{}, fmt.Errorf("podindex: search returned HTTP %d", resp.StatusCode)
		}
		wait := p.backoff(attempt, resp.Header)
		if wait > piMaxInlineWait {
			p.hold(wait)
			return Response{}, fmt.Errorf("%w: HTTP %d", ErrRateLimited, resp.StatusCode)
		}
		if attempt+1 >= piMaxAttempts {
			p.hold(wait)
			return Response{}, fmt.Errorf("podindex: search returned HTTP %d after %d attempts", resp.StatusCode, piMaxAttempts)
		}
		p.hold(wait)
		if err := p.sleep(ctx, wait); err != nil {
			return Response{}, err
		}
	}
}

func doRequest(ctx context.Context, doer Doer, rawURL string, headers map[string]string) (Response, error) {
	if rd, ok := doer.(ResponseDoer); ok {
		return rd.FetchResponse(ctx, rawURL, headers)
	}
	body, err := doer.FetchDocument(ctx, rawURL, headers)
	if err != nil {
		return Response{}, err
	}
	return Response{StatusCode: statusOK, Body: body}, nil
}

// admit takes one request from the budget, or refuses while a back-off hold
// is in force or the window's budget is spent.
func (p *piPolicy) admit() (time.Time, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	if now.Before(p.holdUntil) {
		return now, ErrRateLimited
	}
	cutoff := now.Add(-piBudgetWindow)
	p.sent = slices.DeleteFunc(p.sent, func(t time.Time) bool { return !t.After(cutoff) })
	if len(p.sent) >= piBudgetPerWindow {
		return now, ErrRateLimited
	}
	p.sent = append(p.sent, now)
	return now, nil
}

// hold refuses every request in the process until wait has passed, capped at
// piMaxHoldAndCache.
func (p *piPolicy) hold(wait time.Duration) {
	if wait <= 0 {
		return
	}
	wait = min(wait, piMaxHoldAndCache)
	p.mu.Lock()
	defer p.mu.Unlock()
	if until := p.now().Add(wait); until.After(p.holdUntil) {
		p.holdUntil = until
	}
}

// backoff is the delay before retry attempt+1: exponential with jitter over its
// upper half, and never shorter than the response's Retry-After.
func (p *piPolicy) backoff(attempt int, header map[string][]string) time.Duration {
	d := piBackoffBase << attempt
	wait := d/2 + p.jitter(d/2)
	if after, ok := retryAfter(header, p.now()); ok && after > wait {
		wait = after
	}
	return wait
}

// retryAfter reads Retry-After as delay seconds or an HTTP date, clamped to
// piMaxHoldAndCache before converting to time.Duration.
func retryAfter(header map[string][]string, now time.Time) (time.Duration, bool) {
	raw := strings.TrimSpace(headerGet(header, "Retry-After"))
	if raw == "" {
		return 0, false
	}
	if secs := parseSeconds(raw); secs >= 0 {
		return time.Duration(min(secs, piMaxHoldAndCacheSeconds)) * time.Second, true
	}
	if at, err := parseHTTPDate(raw); err == nil {
		return min(max(at.Sub(now), 0), piMaxHoldAndCache), true
	}
	return 0, false
}

// cached returns a copy of a cached result that has not yet expired.
func (p *piPolicy) cached(key string) ([]Feed, bool) {
	entry, ok := p.cachedEntry(key)
	if !ok {
		return nil, false
	}
	return slices.Clone(entry.feeds), true
}

// cachedCategories returns a copy of a cached category list that has not yet
// expired.
func (p *piPolicy) cachedCategories(key string) ([]Category, bool) {
	entry, ok := p.cachedEntry(key)
	if !ok {
		return nil, false
	}
	return slices.Clone(entry.categories), true
}

func (p *piPolicy) cachedEntry(key string) (piCacheEntry, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry, ok := p.cache[key]
	if !ok {
		return piCacheEntry{}, false
	}
	if !p.now().Before(entry.expires) {
		delete(p.cache, key)
		return piCacheEntry{}, false
	}
	return entry, true
}

// store caches feeds for exactly the lifetime the response header allows, and
// not at all without one.
func (p *piPolicy) store(key string, feeds []Feed, header map[string][]string) {
	p.storeEntry(key, piCacheEntry{feeds: slices.Clone(feeds)}, header)
}

// storeCategories caches categories for exactly the lifetime the response
// header allows, and not at all without one.
func (p *piPolicy) storeCategories(key string, categories []Category, header map[string][]string) {
	p.storeEntry(key, piCacheEntry{categories: slices.Clone(categories)}, header)
}

func (p *piPolicy) storeEntry(key string, entry piCacheEntry, header map[string][]string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	lifetime := cacheLifetime(header, now)
	if lifetime <= 0 {
		return
	}
	for k, existing := range p.cache {
		if !now.Before(existing.expires) {
			delete(p.cache, k)
		}
	}
	if len(p.cache) >= piCacheEntries {
		soonest := ""
		for k, existing := range p.cache {
			if soonest == "" || existing.expires.Before(p.cache[soonest].expires) {
				soonest = k
			}
		}
		delete(p.cache, soonest)
	}
	entry.expires = now.Add(lifetime)
	p.cache[key] = entry
}

// cacheLifetime is how long a response may be reused by this shared,
// in-memory cache: s-maxage, then max-age, less Age; else Expires against Date.
// no-store, no-cache and private, or no header at all, allow no reuse.
func cacheLifetime(header map[string][]string, now time.Time) time.Duration {
	if header == nil {
		return 0
	}
	maxAge, sMaxAge := int64(-1), int64(-1)
	for _, directive := range strings.Split(strings.Join(headerValues(header, "Cache-Control"), ","), ",") {
		name, value, _ := strings.Cut(strings.TrimSpace(directive), "=")
		value = strings.TrimSpace(value)
		if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
			value = value[1 : len(value)-1]
		}
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "no-store", "no-cache", "private":
			return 0
		case "max-age":
			maxAge = parseSeconds(value)
		case "s-maxage":
			sMaxAge = parseSeconds(value)
		}
	}
	ageSecs := max(parseSeconds(headerGet(header, "Age")), 0)
	switch {
	case sMaxAge >= 0:
		delta := min(sMaxAge-ageSecs, piMaxHoldAndCacheSeconds)
		if delta <= 0 {
			return 0
		}
		return time.Duration(delta) * time.Second
	case maxAge >= 0:
		delta := min(maxAge-ageSecs, piMaxHoldAndCacheSeconds)
		if delta <= 0 {
			return 0
		}
		return time.Duration(delta) * time.Second
	}
	rawExpires := headerGet(header, "Expires")
	if rawExpires == "" {
		return 0
	}
	expires, err := parseHTTPDate(rawExpires)
	if err != nil {
		return 0
	}
	base := now
	if date, err := parseHTTPDate(headerGet(header, "Date")); err == nil {
		base = date
	}
	const maxDurationSecs = math.MaxInt64 / int64(time.Second)
	if ageSecs > maxDurationSecs {
		return 0
	}
	age := time.Duration(ageSecs) * time.Second
	lifetime := expires.Sub(base)
	if lifetime <= age {
		return 0
	}
	return min(lifetime-age, piMaxHoldAndCache)
}

// parseSeconds saturates decimal delta-seconds at MaxInt64 before Age
// subtraction. Keep checking digits after overflow; malformed input returns -1.
func parseSeconds(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return -1
	}
	var n int64
	for _, c := range raw {
		if c < '0' || c > '9' {
			return -1
		}
		digit := int64(c - '0')
		if n > (math.MaxInt64-digit)/10 {
			n = math.MaxInt64
		} else {
			n = n*10 + digit
		}
	}
	return n
}
