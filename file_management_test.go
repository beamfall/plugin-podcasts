package podcasts

import (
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

func TestFileManagementVorbisWritebackRoundTrip(t *testing.T) {
	tw := Bundle().FileManagement.TagWriteback
	if tw == nil {
		t.Fatal("TagWriteback is nil")
	}

	sampleBySource := map[string]string{
		"rel.episode.title":    "Mystery Serial",
		"media.show":           "Mystery Serial",
		"title":                "The Beginning",
		"media.description":    "Pilot episode show notes.",
		"media.guid":           "ep-005",
		"media.date":           "2026-03-14",
		"media.season":         "2",
		"media.episode-number": "5",
	}

	written := make(map[string]string, len(tw.FieldMappings))
	for _, m := range tw.FieldMappings {
		if key, ok := m.FormatKeys["vorbis"]; ok {
			written[key] = sampleBySource[m.Source]
		}
	}

	got := MapHydration(written, "episode.ogg")
	if got.Show != "Mystery Serial" {
		t.Errorf("Show = %q, want %q", got.Show, "Mystery Serial")
	}
	if got.Title != "The Beginning" {
		t.Errorf("Title = %q, want %q", got.Title, "The Beginning")
	}
	if got.Description != "Pilot episode show notes." {
		t.Errorf("Description = %q, want %q", got.Description, "Pilot episode show notes.")
	}
	if got.SeasonNumber != 2 {
		t.Errorf("SeasonNumber = %d, want 2", got.SeasonNumber)
	}
	if got.EpisodeNumber != 5 {
		t.Errorf("EpisodeNumber = %d, want 5", got.EpisodeNumber)
	}
	if got.Published.Format("2006-01-02") != "2026-03-14" {
		t.Errorf("Published = %q, want %q", got.Published.Format("2006-01-02"), "2026-03-14")
	}
}
