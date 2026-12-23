package podcasts

import (
	"slices"
	"strconv"
	"testing"
	"time"

	sdk "github.com/beamfall/plugin-sdk"
	"github.com/beamfall/plugin-sdk/filetemplate"
	"github.com/beamfall/plugin-sdk/sdktest"
)

func TestLocalShowRoundTrip(t *testing.T) {
	for _, tc := range []struct{ preset, source, want string }{
		{"date-ordered", "Local Show - 2024-03-18 - Bonus Trailer.mp3", "Local Show/2024-03-18 - Bonus Trailer.mp3"},
		{"serial-season-episode", "Local Show/Season 02/Season Recap.mp3", "Local Show/Season 02/S02 - Season Recap.mp3"},
		{"serial-season-episode", "Other Show/S02E05 - Pilot.mp3", "Other Show/Season 02/S02 - E05 - Pilot.mp3"},
	} {
		t.Run(tc.preset, func(t *testing.T) {
			var raw string
			for _, p := range Bundle().FileManagement.Presets {
				if p.ID == tc.preset {
					raw = p.Template
				}
			}
			tmpl, err := filetemplate.Parse(raw)
			if err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{tc.source, tc.want} {
				parser := NewParser()
				parsed, ok := parser.Parse(path, sdk.ParseProbe{})
				if !ok {
					t.Fatalf("Parse(%q) failed", path)
				}
				fields := make(map[string]string)
				for _, f := range parser.ParseMediaFields(path, sdk.ParseProbe{}) {
					fields[f.Name] = f.Text
				}
				// Numeric media fields come from hydration, not the text parser.
				h := MapHydration(nil, path)
				if !h.Published.IsZero() {
					fields["date"] = h.Published.UTC().Format(time.DateOnly)
				}
				if h.SeasonNumber > 0 {
					fields["season"] = strconv.Itoa(h.SeasonNumber)
				}
				if h.EpisodeNumber > 0 {
					fields["episode-number"] = strconv.Itoa(h.EpisodeNumber)
				}
				got := tmpl.Render(filetemplate.Context{Title: parsed.Title, Ext: "mp3", MediaFields: fields})
				if got.MissingRequired || got.Path != tc.want {
					t.Errorf("render after parsing %q = %+v, want %q", path, got, tc.want)
				}
			}
		})
	}
}

func TestSeasonOnlyMarker(t *testing.T) {
	got, ok := NewParser().Parse("S02 - Season Recap.mp3", sdk.ParseProbe{})
	if !ok || got.Title != "Season Recap" || got.Sequence != "2" || got.Index != 0 {
		t.Fatalf("season-only parse = %+v, ok=%t", got, ok)
	}
}

func TestFileManagementConformance(t *testing.T) {
	bundle := Bundle()
	if err := sdk.ValidateBundle(bundle); err != nil {
		t.Fatalf("sdk.ValidateBundle: %v", err)
	}

	sdktest.RunFileManagementConformance(t, bundle, []sdktest.FileManagementFixture{
		{
			Name:     "feed date-ordered full context",
			PresetID: "feed-date-ordered",
			Context: filetemplate.Context{
				Title: "Episode 42: Deep Dive",
				Ext:   "mp3",
				MediaFields: map[string]string{
					"date": "2026-03-14",
				},
				Relations: map[string]filetemplate.RelationValue{
					"episode": {Title: "Tech Talk Weekly"},
				},
			},
			WantPath: "Tech Talk Weekly/2026-03-14 - Episode 42 - Deep Dive.mp3",
		},
		{
			Name:     "local date-ordered skips a feed-only show",
			PresetID: "date-ordered",
			Context: filetemplate.Context{
				Title: "Bonus Trailer",
				Ext:   "m4a",
				Relations: map[string]filetemplate.RelationValue{
					"episode": {Title: "Tech Talk Weekly"},
				},
			},
			WantPath:            "Bonus Trailer.m4a",
			WantMissingRequired: true,
		},
		{
			Name:     "feed serial-season-episode full context",
			PresetID: "feed-serial-season-episode",
			Context: filetemplate.Context{
				Title: "The Beginning",
				Ext:   "mp3",
				MediaFields: map[string]string{
					"season":         "1",
					"episode-number": "5",
				},
				Relations: map[string]filetemplate.RelationValue{
					"episode": {Title: "Mystery Serial"},
				},
			},
			WantPath: "Mystery Serial/Season 01/S01 - E05 - The Beginning.mp3",
		},
		{
			Name:     "serial-season-episode season-only collapses episode cleanly",
			PresetID: "serial-season-episode",
			Context: filetemplate.Context{
				Title: "Season Recap",
				Ext:   "mp3",
				MediaFields: map[string]string{
					"season": "2",
					"show":   "Mystery Serial",
				},
			},
			WantPath: "Mystery Serial/Season 02/S02 - Season Recap.mp3",
		},
		{
			Name:     "serial-season-episode without season collapses season folder",
			PresetID: "feed-serial-season-episode",
			Context: filetemplate.Context{
				Title: "Standalone Special",
				Ext:   "mp3",
				MediaFields: map[string]string{
					"episode-number": "12",
				},
				Relations: map[string]filetemplate.RelationValue{
					"episode": {Title: "Mystery Serial"},
				},
			},
			WantPath: "Mystery Serial/E12 - Standalone Special.mp3",
		},
		{
			Name:     "feed date-ordered missing required title",
			PresetID: "feed-date-ordered",
			Context: filetemplate.Context{
				Ext: "mp3",
				Relations: map[string]filetemplate.RelationValue{
					"episode": {Title: "Tech Talk Weekly"},
				},
			},
			WantPath:            "Tech Talk Weekly/.mp3",
			WantMissingRequired: true,
		},
	})
}

func TestFileManagementWritebackProbeRoundTrip(t *testing.T) {
	tw := Bundle().FileManagement.TagWriteback
	if tw == nil {
		t.Fatal("TagWriteback is nil")
	}

	// Episode metadata as FFmpeg 9.1 ffprobe -show_entries format_tags reports
	// it for files tagged with Core's writer. keys are what that writer was
	// given; probed names differ, e.g. ldes comes back as synopsis.
	for _, tc := range []struct {
		format, path string
		keys         map[string]string
		feed, local  map[string]string
	}{
		{
			format: "id3v2", path: "episode.mp3",
			keys: map[string]string{
				"rel.episode.title": "TALB", "media.show": "TXXX:SHOW",
				"media.season": "TXXX:SEASON", "media.episode-number": "TRCK",
				"title": "TIT2", "media.date": "TDRL", "media.description": "TDES",
			},
			feed: map[string]string{
				"album": "Feed Serial", "SEASON": "2", "track": "5",
				"title": "Pilot", "date": "2026-03-14", "TDES": "Show notes.", "synopsis": "Show notes.", "description": "Old notes.",
			},
			local: map[string]string{
				"SHOW": "Local Serial", "SEASON": "2", "track": "5",
				"title": "Pilot", "date": "2026-03-14", "TDES": "Show notes.", "synopsis": "Show notes.", "description": "Old notes.",
			},
		},
		{
			format: "mp4", path: "episode.m4a",
			keys: map[string]string{
				"rel.episode.title": "©alb", "media.show": "tvsh",
				"media.season": "tvsn", "media.episode-number": "tves",
				"title": "©nam", "media.date": "©day", "media.description": "ldes",
			},
			feed: map[string]string{
				"album": "Feed Serial", "season_number": "2", "episode_sort": "5",
				"title": "Pilot", "date": "2026-03-14", "synopsis": "Show notes.",
			},
			local: map[string]string{
				"show": "Local Serial", "season_number": "2", "episode_sort": "5",
				"title": "Pilot", "date": "2026-03-14", "synopsis": "Show notes.",
			},
		},
		{
			format: "vorbis", path: "episode.flac",
			keys: map[string]string{
				"rel.episode.title": "ALBUM", "media.show": "SHOW",
				"media.season": "SEASONNUMBER", "media.episode-number": "EPISODENUMBER",
				"title": "TITLE", "media.date": "DATE", "media.description": "SYNOPSIS",
			},
			feed: map[string]string{
				"ALBUM": "Feed Serial", "SEASONNUMBER": "2", "EPISODENUMBER": "5",
				"TITLE": "Pilot", "DATE": "2026-03-14", "SYNOPSIS": "Show notes.",
			},
			local: map[string]string{
				"SHOW": "Local Serial", "SEASONNUMBER": "2", "EPISODENUMBER": "5",
				"TITLE": "Pilot", "DATE": "2026-03-14", "SYNOPSIS": "Show notes.",
			},
		},
	} {
		t.Run(tc.format, func(t *testing.T) {
			writable := make(map[string]string)
			for _, m := range tw.FieldMappings {
				if m.Writable {
					writable[m.Source] = m.FormatKeys[tc.format]
				}
			}
			for source, want := range tc.keys {
				if got := writable[source]; got != want {
					t.Errorf("%s write key = %q, want %q", source, got, want)
				}
			}
			if tc.format == "id3v2" && !slices.ContainsFunc(tw.FieldMappings, func(m sdk.TagFieldMappingSpec) bool {
				return m.Writable && m.Source == "media.description" && m.FormatKeys["id3v2"] == "TXXX:synopsis"
			}) {
				t.Error("description is not also written to TXXX:synopsis")
			}
			for show, tags := range map[string]map[string]string{"Feed Serial": tc.feed, "Local Serial": tc.local} {
				got := MapHydration(tags, tc.path)
				if got.Show != show || got.SeasonNumber != 2 || got.EpisodeNumber != 5 ||
					got.Title != "Pilot" || got.Description != "Show notes." || got.Published.Format(time.DateOnly) != "2026-03-14" {
					t.Errorf("hydrating %q S02E05 from %v: got %+v", show, tags, got)
				}
			}
		})
	}
}
