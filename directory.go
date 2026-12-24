// directory wires the two directory-discovery sources — the keyless iTunes
// Search catalog and the signed-auth Podcast Index 2.0 catalog — behind one
// Discover entry point that queries both and merges the results, so the server
// exposes one search endpoint over both directories.
//
// iTunes is keyless and always available; Podcast Index is the optional richer
// leg gated on operator credentials (podindex.go). Discover therefore always
// runs the iTunes leg and runs Podcast Index only when credentials are present,
// deduplicating the merged hits by feed URL so a program listed in both
// directories surfaces once. The iTunes leg mirrors the same Doer-injection +
// Feed shape as the Podcast Index client so both flow through the caller's
// SSRF gate and stay unit-testable without a network.
package podcasts

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"net/url"
	"path"
	"slices"
	"strings"
)

// iTunesSearchPath is the keyless iTunes Search podcast endpoint — the same
// Endpoint+SearchTemplate the declarative itunes-directory scraper pins
// (bundle.go), expressed here for the programmatic discovery path.
const iTunesSearchPath = "https://itunes.apple.com/search?media=podcast&term="

// iTunesClient searches the keyless iTunes Search directory. It carries no
// credentials (the API is keyless); the injected Doer routes the GET through
// the caller's SSRF gate, matching the Podcast Index client's shape.
type iTunesClient struct {
	doer Doer
}

// Search queries the iTunes directory by term and returns the matching feeds.
// The response nests hits under "results"; each carries collectionName (title),
// feedUrl (the RSS feed the rss scraper's {id}-is-the-URL lookup consumes),
// and artworkUrl600 (square art) — the same fields the declarative
// itunes-directory scraper maps.
func (c *iTunesClient) Search(ctx context.Context, query string) ([]Feed, error) {
	reqURL := iTunesSearchPath + url.QueryEscape(query)
	data, err := c.doer.FetchDocument(ctx, reqURL, map[string]string{"User-Agent": userAgent})
	if err != nil {
		return nil, fmt.Errorf("itunes: search request failed: %w", err)
	}
	return parseITunesResults(data)
}

// iTunesLookupPath is the keyless iTunes lookup endpoint, which resolves an
// Apple Podcasts show ID to its directory entry.
const iTunesLookupPath = "https://itunes.apple.com/lookup?"

// ResolveDirectoryLink resolves an Apple Podcasts show page
// (https://podcasts.apple.com/<country>/podcast/<slug>/id<digits>) to its feed
// through the keyless iTunes lookup. matched reports whether link is an Apple
// Podcasts page at all. A page without a numeric show ID matches with no feeds
// and makes no request, so the caller does not go on to scrape Apple's HTML for
// feed links. The lookup runs through doer, so it shares the caller's SSRF gate,
// request budget and response cap.
func ResolveDirectoryLink(ctx context.Context, doer Doer, link *url.URL) (feeds []Feed, matched bool, err error) {
	if !strings.EqualFold(link.Hostname(), "podcasts.apple.com") {
		return nil, false, nil
	}
	id, ok := strings.CutPrefix(path.Base(link.Path), "id")
	if !ok || !hasPodcastSegment(link.Path) || id == "" || strings.Trim(id, "0123456789") != "" {
		return nil, true, nil
	}
	query := url.Values{"id": {id}}
	if country, _, _ := strings.Cut(strings.TrimPrefix(link.Path, "/"), "/"); isCountryCode(country) {
		query.Set("country", strings.ToLower(country))
	}
	data, err := doer.FetchDocument(ctx, iTunesLookupPath+query.Encode(), map[string]string{"User-Agent": userAgent})
	if err != nil {
		return nil, true, fmt.Errorf("itunes: lookup request failed: %w", err)
	}
	feeds, err = parseITunesResults(data)
	return feeds, true, err
}

// hasPodcastSegment reports whether p names a show page: genre and other
// catalogue pages also end in id<digits> (/us/genre/podcasts/id26) but are not
// shows, and looking them up would resolve an unrelated entry.
func hasPodcastSegment(p string) bool {
	return slices.Contains(strings.Split(p, "/"), "podcast")
}

// isCountryCode reports whether segment is a two-letter storefront code.
func isCountryCode(segment string) bool {
	return len(segment) == 2 && strings.Trim(strings.ToLower(segment), "abcdefghijklmnopqrstuvwxyz") == ""
}

// parseITunesResults decodes an iTunes Search response into Feeds. Entries whose
// feedUrl is empty (some collections have none) are skipped: a directory hit
// with no feed URL is not add-able and carries no discovery value.
func parseITunesResults(data []byte) ([]Feed, error) {
	var parsed struct {
		Results []struct {
			Title      string `json:"collectionName"`
			FeedURL    string `json:"feedUrl"`
			ArtworkURL string `json:"artworkUrl600"`
		} `json:"results"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, fmt.Errorf("itunes: decoding search response: %w", err)
	}
	feeds := make([]Feed, 0, len(parsed.Results))
	for _, r := range parsed.Results {
		feedURL, err := readSafeFeedURL(r.FeedURL)
		if err != nil || feedURL == "" {
			continue
		}
		feeds = append(feeds, Feed{
			Title:      r.Title,
			FeedURL:    feedURL,
			ArtworkURL: safeArtworkURL(r.ArtworkURL),
		})
	}
	return feeds, nil
}

// Reject local literals before sending artwork to clients. Fetchers still
// need to check resolved addresses and redirects at request time.
func safeArtworkURL(raw string) string {
	safe, err := readSafeFeedURL(raw)
	if err != nil || safe == "" {
		return ""
	}
	u, err := url.Parse(safe)
	if err != nil {
		return ""
	}
	// Require IDNs in ASCII (punycode) form: browser normalization can
	// otherwise turn Unicode digits and separators into an IP literal.
	if strings.ContainsFunc(u.Hostname(), func(r rune) bool { return r > 127 }) {
		return ""
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return ""
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		ip = ip.Unmap()
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
			return ""
		}
	} else if endsInNumber(host) {
		return ""
	}
	return safe
}

// Browsers try IPv4 parsing for a numeric final label (WHATWG URL).
// Reject noncanonical forms such as 127.1, 0177.1 and 0x7f000001.
func endsInNumber(host string) bool {
	last := host[strings.LastIndexByte(host, '.')+1:]
	if hex, ok := strings.CutPrefix(last, "0x"); ok {
		return strings.Trim(hex, "0123456789abcdef") == ""
	}
	return last != "" && strings.Trim(last, "0123456789") == ""
}

// Directory queries both directory-discovery sources. The
// iTunes leg is keyless and always present; the Podcast Index leg is added only
// when operator credentials are configured (its client reports HasCredentials).
type Directory struct {
	itunes   *iTunesClient
	podindex *Client
}

// NewDirectory builds a two-source discovery directory over one Doer. Both legs
// share the SSRF-gated fetcher; key/secret are the operator's Podcast Index
// credentials (empty disables that leg, leaving the keyless iTunes leg).
func NewDirectory(key, secret string, doer Doer) *Directory {
	return &Directory{
		itunes:   &iTunesClient{doer: doer},
		podindex: NewClient(key, secret, doer),
	}
}

// Discover searches both directories for query and returns the merged feeds,
// deduplicated by feed URL (a program listed in both directories surfaces once,
// preferring the iTunes hit for a stable order). The iTunes leg always runs;
// the Podcast Index leg runs only when credentials are present, and a failure
// of the optional Podcast Index leg never fails the whole discovery — the
// keyless iTunes results still return. A failure of the iTunes leg is surfaced.
func (d *Directory) Discover(ctx context.Context, query string) ([]Feed, error) {
	itunesFeeds, err := d.itunes.Search(ctx, query)
	if err != nil {
		return nil, err
	}
	merged := append([]Feed(nil), itunesFeeds...)
	if d.podindex.HasCredentials() {
		merged = appendPodcastIndexLeg(ctx, d.podindex, query, merged)
	}
	return dedupeByFeedURL(merged), nil
}

// appendPodcastIndexLeg runs the optional Podcast Index search and appends its
// hits. Any failure (missing credentials, upstream error) is swallowed: the leg
// is best-effort enrichment over the mandatory iTunes results (Podcast Index is
// the richer directory, not a required one).
func appendPodcastIndexLeg(ctx context.Context, client *Client, query string, into []Feed) []Feed {
	feeds, err := client.Search(ctx, query)
	if err != nil {
		return into
	}
	return append(into, feeds...)
}

// dedupeByFeedURL collapses feeds sharing a feed URL, keeping the first seen so
// the iTunes leg wins for a program present in both directories. Feeds with an
// empty feed URL are dropped (not add-able).
func dedupeByFeedURL(feeds []Feed) []Feed {
	seen := make(map[string]struct{}, len(feeds))
	deduped := make([]Feed, 0, len(feeds))
	for _, f := range feeds {
		key := strings.TrimSpace(f.FeedURL)
		if key == "" {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		deduped = append(deduped, f)
	}
	return deduped
}
