package podcasts

import "testing"

func TestMapSeedHint(t *testing.T) {
	cases := []struct {
		name string
		tags map[string]string
		want SeedHint
	}{
		{"id3", map[string]string{"WFED": "https://example.com/feed.xml", "TGID": "urn:entry:7"},
			SeedHint{FeedURL: "https://example.com/feed.xml", EntryGUID: "urn:entry:7"}},
		{"mp4", map[string]string{"purl": " http://example.com/rss ", "egid": "abc"},
			SeedHint{FeedURL: "http://example.com/rss", EntryGUID: "abc"}},
		{"written back", map[string]string{"PODCASTID": "abc"}, SeedHint{EntryGUID: "abc"}},
		{"id3 wins over mp4", map[string]string{"wfed": "https://a.example/feed", "purl": "https://b.example/feed"},
			SeedHint{FeedURL: "https://a.example/feed"}},
		{"not a web url", map[string]string{"wfed": "file:///etc/passwd", "tgid": "g"},
			SeedHint{EntryGUID: "g"}},
		{"relative url", map[string]string{"wfed": "/feed.xml"}, SeedHint{}},
		{"untagged", map[string]string{"title": "Only a title"}, SeedHint{}},
		{"nil", nil, SeedHint{}},
	}
	for _, tc := range cases {
		if got := MapSeedHint(tc.tags); got != tc.want {
			t.Errorf("%s: MapSeedHint = %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

func TestSeedTagListsAreCopies(t *testing.T) {
	SeedFeedURLTags()[0] = "mutated"
	SeedEntryGUIDTags()[0] = "mutated"
	if SeedFeedURLTags()[0] != "wfed" || SeedEntryGUIDTags()[0] != "tgid" {
		t.Fatal("seed tag lists share their backing array with callers")
	}
}
