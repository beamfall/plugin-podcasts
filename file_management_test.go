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
			WantPath: "Mystery Serial/Season 01/S01E05 - The Beginning.mp3",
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
