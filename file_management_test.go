package podcasts

import (
	"testing"

	sdk "github.com/beamfall/plugin-sdk"
	"github.com/beamfall/plugin-sdk/filetemplate"
	"github.com/beamfall/plugin-sdk/sdktest"
)

func TestFileManagementConformance(t *testing.T) {
	bundle := Bundle()
	if err := sdk.ValidateBundle(bundle); err != nil {
		t.Fatalf("sdk.ValidateBundle: %v", err)
	}

	sdktest.RunFileManagementConformance(t, bundle, []sdktest.FileManagementFixture{
		{
			Name:     "date-ordered full context",
			PresetID: "date-ordered",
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
			Name:     "date-ordered without date or show uses fallback",
			PresetID: "date-ordered",
			Context: filetemplate.Context{
				Title: "Bonus Trailer",
				Ext:   "m4a",
			},
			WantPath: "Unknown Show/Bonus Trailer.m4a",
		},
		{
			Name:     "serial-season-episode full context",
			PresetID: "serial-season-episode",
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
				},
				Relations: map[string]filetemplate.RelationValue{
					"episode": {Title: "Mystery Serial"},
				},
			},
			WantPath: "Mystery Serial/Season 02/S02 - Season Recap.mp3",
		},
		{
			Name:     "serial-season-episode without season collapses season folder",
			PresetID: "serial-season-episode",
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
			Name:     "date-ordered missing required title",
			PresetID: "date-ordered",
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
