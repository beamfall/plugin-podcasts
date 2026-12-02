package podcasts

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	sdk "github.com/beamfall/plugin-sdk"
)

func addOPMLSeeds(f *testing.F) {
	for _, dir := range []string{"testdata", filepath.Join("testdata", "adversarial")} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			f.Fatalf("read seed dir %s: %v", dir, err)
		}
		for _, entry := range entries {
			if entry.IsDir() || filepath.Ext(entry.Name()) != ".opml" {
				continue
			}
			data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil {
				f.Fatalf("read seed %s: %v", entry.Name(), err)
			}
			f.Add(data)
		}
	}
	f.Add([]byte(`<opml version="2.0"><body><outline xmlUrl="https://feeds.example.test/a.xml">` +
		`<outline guid="g1" played="yes" progress="0.5" starred="0"/><outline guid=" g2 " progress="NaN"/>` +
		`</outline><outline guid="orphan"/></body></opml>`))
	f.Add([]byte(`<opml><body><outline xmlUrl="https://u:p@h/x"><outline guid="g"/></outline></body></opml>`))
	f.Add([]byte(`<opml><body><outline xmlUrl=" "><outline guid="g" played="maybe"/></outline></body></opml>`))
}

// FuzzParseOvercastState holds Overcast's extended-OPML state import to its
// contract: no panic, and every state row names a safe feed URL and a
// non-empty trimmed GUID, with progress inside [0, 1] whenever it is set.
func FuzzParseOvercastState(f *testing.F) {
	addOPMLSeeds(f)
	f.Fuzz(func(t *testing.T, data []byte) {
		states, err := ParseOvercastState(bytes.NewReader(data))
		if err != nil {
			if bytes.Contains(data, []byte("user:token@")) && strings.Contains(err.Error(), "user:token@") {
				t.Fatalf("error echoed embedded credentials: %v", err)
			}
			return
		}
		for _, s := range states {
			if err := validateFuzzFeedURL(s.FeedURL); err != nil {
				t.Fatalf("state %+v: %v", s, err)
			}
			if s.GUID == "" || s.GUID != strings.TrimSpace(s.GUID) {
				t.Fatalf("state has bad GUID %q", s.GUID)
			}
			if s.HasProgress && !(s.Progress >= 0 && s.Progress <= 1) {
				t.Fatalf("progress %v outside [0, 1]", s.Progress)
			}
			if !s.HasProgress && s.Progress != 0 {
				t.Fatalf("progress %v set without HasProgress", s.Progress)
			}
		}
	})
}

// FuzzOPMLStreamMatchesParse checks the paged streaming importer against the
// in-memory one: neither may panic, and when both accept a document they
// must report the same subscriptions and item state.
func FuzzOPMLStreamMatchesParse(f *testing.F) {
	addOPMLSeeds(f)
	path := filepath.Join(f.TempDir(), "in.opml")
	f.Fuzz(func(t *testing.T, data []byte) {
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		src := opmlSource{
			path:         path,
			categories:   []string{sdk.CategorySubscriptions, sdk.CategoryItemState},
			includeState: true,
		}
		var streamed []sdk.ForeignItem
		serr := src.Stream(context.Background(), "", func(_ context.Context, page []sdk.ForeignItem, _ string) error {
			streamed = append(streamed, page...)
			return nil
		})
		items, ierr := src.Items(context.Background())
		if serr != nil || ierr != nil {
			return
		}
		if len(streamed) != len(items) {
			t.Fatalf("streamed %d items, Items returned %d", len(streamed), len(items))
		}
		for i := range items {
			if !reflect.DeepEqual(streamed[i], items[i]) {
				t.Fatalf("item %d differs:\nstreamed %+v\nitems    %+v", i, streamed[i], items[i])
			}
		}
	})
}

// FuzzParseDirectoryResponses covers the iTunes and Podcast Index JSON
// parsers: directory responses are untrusted and every feed they surface
// must be a safe feed URL.
func FuzzParseDirectoryResponses(f *testing.F) {
	for _, seed := range []string{
		`{"results":[{"collectionName":"A","feedUrl":"https://feeds.example.test/a.xml","artworkUrl600":"https://i.example.test/a.jpg"},{"feedUrl":""}]}`,
		`{"status":"true","feeds":[{"title":"B","url":"https://feeds.example.test/b.xml","image":"x","description":"d"}]}`,
		`{"status":false,"feeds":[]}`,
		`{"status":"false"}`,
		`{"results":[{"feedUrl":"https://user:token@h/f.xml"},{"feedUrl":"ftp://h/f"},{"feedUrl":"https:///f"}]}`,
		`[]`, `null`, ``, `{"feeds":null}`, `{"results":[null]}`,
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		check := func(feeds []Feed) {
			for _, feed := range feeds {
				if err := validateFuzzFeedURL(feed.FeedURL); err != nil {
					t.Fatalf("unsafe feed URL %q: %v", feed.FeedURL, err)
				}
			}
		}
		if feeds, err := parseITunesResults(data); err == nil {
			check(feeds)
		}
		if feeds, err := parseFeeds(data); err == nil {
			check(feeds)
		}
	})
}
