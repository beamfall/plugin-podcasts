package podcasts

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	sdk "github.com/beamfall/plugin-sdk"
)

// FuzzParseFilename drives the filename parser and the hydration mapping it
// shares with arbitrary paths and tags. Neither may panic, both must be
// deterministic, and what they derive must stay well-formed: a trimmed title,
// bounded ordinals, no dangling separators, and a Sources entry for exactly
// the members that are present.
func FuzzParseFilename(f *testing.F) {
	seeds := []struct {
		path, title, show, track, date string
	}{
		{path: "Show Name - 042 - Episode Title.mp3"},
		{path: "2024-03-01 Episode Title.mp3"},
		{path: "Library/Show Name/Season 2/05 - Episode Title.mp3"},
		{path: "Show.Name.S02E05.Episode.Title.mp3"},
		{path: "Show Name - 042 - .mp3"},
		{path: "042.mp3"},
		{path: "ショー - 012 - タイトル.mp3"},
		{path: "Ⱥurora – Ep. 7 – Ⱦitle (2024-03-01).m4a"},
		{path: "download-8841.mp3", title: "Tagged Title", show: "Tagged Show", track: "42/300", date: "2024-03-01T08:00:00Z"},
		{path: "Tagged Show/Tagged Show - 2024-03-01 - #5 - T.mp3", show: "tagged show", date: "2024"},
		{path: "\xff - \xfe - 1.mp3", title: "\xff"},
		{path: ""},
	}
	for _, seed := range seeds {
		f.Add(seed.path, seed.title, seed.show, seed.track, seed.date)
	}

	f.Fuzz(func(t *testing.T, path, title, show, track, date string) {
		tags := map[string]string{"TITLE": title, "ALBUM": show, "TRACK": track, "DATE": date}
		probe := sdk.ParseProbe{Tags: tags}

		parser := NewParser()
		got, ok := parser.Parse(path, probe)
		again, againOK := parser.Parse(path, probe)
		if ok != againOK || !reflect.DeepEqual(got, again) {
			t.Fatalf("Parse is not deterministic: first=(%#v,%v) second=(%#v,%v)", got, ok, again, againOK)
		}
		h := MapHydration(tags, path)
		if !reflect.DeepEqual(h, MapHydration(tags, path)) {
			t.Fatalf("MapHydration is not deterministic for path %q", path)
		}
		checkHydration(t, h)

		if !ok {
			if !reflect.DeepEqual(got, sdk.ParsedMedia{}) {
				t.Fatalf("failed parse returned non-zero media: %#v", got)
			}
			if h.Title != "" {
				t.Fatalf("parse failed although a title was mapped: %q", h.Title)
			}
			return
		}
		if got.Class != "audio" {
			t.Fatalf("successful parse class = %q, want audio", got.Class)
		}
		if got.Title == "" || got.Title != strings.TrimSpace(got.Title) {
			t.Fatalf("successful parse returned invalid title %q", got.Title)
		}
		if got.Title != h.Title || got.Index != h.EpisodeNumber || got.Year != h.PublishedYear {
			t.Fatalf("parse %#v disagrees with hydration %+v", got, h)
		}
		if got.Sequence != "" {
			sequence, err := strconv.Atoi(got.Sequence)
			if err != nil || sequence != h.SeasonNumber {
				t.Fatalf("successful parse returned sequence %q for season %d", got.Sequence, h.SeasonNumber)
			}
		} else if h.SeasonNumber != 0 {
			t.Fatalf("parse dropped season %d", h.SeasonNumber)
		}
	})
}

// checkHydration asserts the invariants every Hydration holds.
func checkHydration(t *testing.T, h Hydration) {
	t.Helper()
	if h.EpisodeNumber < 0 || h.EpisodeNumber > maxEpisodeNumber {
		t.Fatalf("episode number %d out of range", h.EpisodeNumber)
	}
	if h.SeasonNumber < 0 || h.SeasonNumber > maxSeasonNumber {
		t.Fatalf("season number %d out of range", h.SeasonNumber)
	}
	if h.PublishedYear < 0 || (!h.Published.IsZero() && h.Published.Year() != h.PublishedYear) {
		t.Fatalf("published %v disagrees with year %d", h.Published, h.PublishedYear)
	}
	present := map[string]bool{
		sourceTitle:       h.Title != "",
		sourceShow:        h.Show != "",
		sourceAuthor:      h.Author != "",
		sourceEpisode:     h.EpisodeNumber != 0,
		sourceSeason:      h.SeasonNumber != 0,
		sourceDate:        h.PublishedYear != 0,
		sourceDescription: h.Description != "",
	}
	for member, isPresent := range present {
		source, recorded := h.Sources[member]
		if isPresent != recorded {
			t.Fatalf("member %q present=%v but Sources recorded=%v (%+v)", member, isPresent, recorded, h)
		}
		if recorded && source != HydrationSourceTag && source != HydrationSourcePath {
			t.Fatalf("member %q has unknown source %q", member, source)
		}
	}
	if len(h.Sources) == 0 && h.Sources != nil {
		t.Fatalf("empty Sources is not nil")
	}
	if h.Empty() != (h.Sources == nil) {
		t.Fatalf("Empty() = %v disagrees with Sources %v", h.Empty(), h.Sources)
	}
	for member, value := range map[string]string{sourceTitle: h.Title, sourceShow: h.Show} {
		if value != strings.TrimSpace(value) {
			t.Fatalf("%s %q is not trimmed", member, value)
		}
		if h.Sources[member] == HydrationSourcePath && value != strings.Trim(value, " -–—:,") {
			t.Fatalf("path-derived %s %q has a dangling separator", member, value)
		}
	}
}
