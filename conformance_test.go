// Package podcasts_test pins the podcasts bundle against the SDK contract
// vectors. Any regression in the
// declarative Bundle will cause this test to fail before it reaches CI.
package podcasts_test

import (
	"reflect"
	"testing"

	podcasts "github.com/beamfall/plugin-podcasts"
	sdk "github.com/beamfall/plugin-sdk"
	sdktest "github.com/beamfall/plugin-sdk/sdktest"
)

func TestBundleConformance(t *testing.T) {
	sdktest.RunBundleConformance(t, podcasts.Bundle())
}

// TestParseConformance pins the local-episode filename parser against the SDK
// scan contract: the filename shapes it reads ("Show - 042 - Title", a leading
// date, season and episode markers, dotted and underscored names, a folder
// carrying the season), the names it must not misread, the tag-authoritative
// path, and the names with no recoverable title, which fail so the host keeps
// its own default.
func TestParseConformance(t *testing.T) {
	sdktest.RunConformance(t, podcasts.NewParser(), []sdktest.ParseVector{
		{
			Name:   "show, episode number, title",
			Path:   "Show Name - 042 - Episode Title.mp3",
			Want:   sdk.ParsedMedia{Title: "Episode Title", Class: "audio", Index: 42},
			WantOK: true,
		},
		{
			Name:   "leading date",
			Path:   "2024-03-01 Episode Title.mp3",
			Want:   sdk.ParsedMedia{Title: "Episode Title", Class: "audio", Year: 2024},
			WantOK: true,
		},
		{
			Name:   "season and episode marker",
			Path:   "Show Name - S02E05 - Episode Title.m4a",
			Want:   sdk.ParsedMedia{Title: "Episode Title", Class: "audio", Sequence: "2", Index: 5},
			WantOK: true,
		},
		{
			Name:   "dotted name",
			Path:   "Show.Name.S02E05.Episode.Title.mp3",
			Want:   sdk.ParsedMedia{Title: "Episode Title", Class: "audio", Sequence: "2", Index: 5},
			WantOK: true,
		},
		{
			Name:   "underscored name",
			Path:   "Show_Name_-_042_-_Episode_Title.mp3",
			Want:   sdk.ParsedMedia{Title: "Episode Title", Class: "audio", Index: 42},
			WantOK: true,
		},
		{
			Name:   "season folder, show folder, numbered file",
			Path:   "Library/Show Name/Season 2/05 - Episode Title.mp3",
			Want:   sdk.ParsedMedia{Title: "Episode Title", Class: "audio", Sequence: "2", Index: 5},
			WantOK: true,
		},
		{
			Name:   "show folder repeated in the filename",
			Path:   "Library/Show Name/Show Name - 2024-03-01 - Episode Title.mp3",
			Want:   sdk.ParsedMedia{Title: "Episode Title", Class: "audio", Year: 2024},
			WantOK: true,
		},
		{
			Name:   "labelled episode number",
			Path:   "Episode 12: The Return.mp3",
			Want:   sdk.ParsedMedia{Title: "The Return", Class: "audio", Index: 12},
			WantOK: true,
		},
		{
			Name:   "episode number, title, trailing date",
			Path:   "042 - Episode Title - 2024-03-01.mp3",
			Want:   sdk.ParsedMedia{Title: "Episode Title", Class: "audio", Year: 2024, Index: 42},
			WantOK: true,
		},
		{
			Name:   "non-Latin show and title",
			Path:   "ショー - 012 - タイトル.mp3",
			Want:   sdk.ParsedMedia{Title: "タイトル", Class: "audio", Index: 12},
			WantOK: true,
		},
		{
			Name:   "a leading number that is part of the title",
			Path:   "5 Ways to Win.mp3",
			Want:   sdk.ParsedMedia{Title: "5 Ways to Win", Class: "audio"},
			WantOK: true,
		},
		{
			Name:   "a closing number that is part of the title",
			Path:   "Apollo - 11.mp3",
			Want:   sdk.ParsedMedia{Title: "Apollo - 11", Class: "audio"},
			WantOK: true,
		},
		{
			Name:   "empty title segment leaves no dangling separator",
			Path:   "Show Name - 042 - .mp3",
			Want:   sdk.ParsedMedia{Title: "Show Name", Class: "audio", Index: 42},
			WantOK: true,
		},
		{
			Name: "embedded tags win over the filename",
			Path: "Wrong Show - S09E99 - Wrong Title - 1999-12-31.mp3",
			Probe: sdk.ParseProbe{HasAudio: true, Tags: map[string]string{
				"TITLE": "Tagged Title", "TRACK": "7/40", "SEASON_NUMBER": "3", "DATE": "2024-03-01",
			}},
			Want:   sdk.ParsedMedia{Title: "Tagged Title", Class: "audio", Year: 2024, Sequence: "3", Index: 7},
			WantOK: true,
		},
		{
			Name:   "tagged title on a meaningless filename",
			Path:   "download-8841.mp3",
			Probe:  sdk.ParseProbe{HasAudio: true, Tags: map[string]string{"title": "Tagged Title", "album": "Show Name"}},
			Want:   sdk.ParsedMedia{Title: "Tagged Title", Class: "audio"},
			WantOK: true,
		},
		{
			Name:   "the filename fills what the tags leave out",
			Path:   "Show Name - 042 - Episode Title.mp3",
			Probe:  sdk.ParseProbe{HasAudio: true, Tags: map[string]string{"title": "Tagged Title"}},
			Want:   sdk.ParsedMedia{Title: "Tagged Title", Class: "audio", Index: 42},
			WantOK: true,
		},
		{
			Name:   "malformed date tag falls back to the filename date",
			Path:   "2024-03-01 Episode Title.mp3",
			Probe:  sdk.ParseProbe{HasAudio: true, Tags: map[string]string{"date": "sometime last spring"}},
			Want:   sdk.ParsedMedia{Title: "Episode Title", Class: "audio", Year: 2024},
			WantOK: true,
		},
		{
			Name:   "nothing but an episode number has no title",
			Path:   "042.mp3",
			WantOK: false,
		},
		{
			Name:   "nothing but a date has no title",
			Path:   "2024-03-01.mp3",
			WantOK: false,
		},
		{
			Name:   "nothing but separators has no title",
			Path:   "- - -.mp3",
			WantOK: false,
		},
	})
}

// TestBundleKindVocab pins the shipping bundle's EntityKind vocabulary (name +
// archetype, in order) to the SDK's published podcast vocabulary via its
// cross-repo conformance helper. Unlike the plugin-sdk's own vocab test, which
// can only assert against a synthetic vector because it cannot import a
// concrete plugin, this test constructs the real shipping bundle — so a rename
// or archetype change in bundle.go reds this repo's own gate.
func TestBundleKindVocab(t *testing.T) {
	sdktest.RequireEntityKindVocab(t, podcasts.Bundle(), sdktest.PodcastADR0030KindVocab)
}

func TestBundleKindNames(t *testing.T) {
	b := podcasts.Bundle()

	got := make([]string, 0, len(b.EntityKinds))
	for _, kind := range b.EntityKinds {
		got = append(got, kind.Name)
	}

	want := []string{"show", "person", "topic"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Bundle().EntityKinds names = %v, want %v", got, want)
	}
}

// TestBundleStructuralFields is a defense-in-depth structural check on this bundle's
// own ScraperSpec/ImporterSpec declarations, independent of how deep the
// shared sdktest.RunBundleConformance harness happens to be. It fails if a
// future edit to bundle.go silently drops, blanks, or mismaps a field this
// plugin's scrapers/importers rely on to function (an empty Endpoint, a
// missing LookupTemplate, a FieldMap entry pointed at the wrong response
// path, an Importer with no Categories, …), and passes on the bundle as
// declared today. Map fields (FieldMap/ArtworkMap/Transforms) are compared
// key-for-key via reflect.DeepEqual, not just by size, so a malformed value
// at an unchanged map length still fails.
func TestBundleStructuralFields(t *testing.T) {
	b := podcasts.Bundle()

	// scraperFields is the comparable projection of ScraperSpec's
	// contractual structural fields this bundle relies on (ID, DisplayName,
	// Kind, Endpoint, Lookup/Search/CandidateID templates+paths, and the
	// FieldMap/ArtworkMap/Transforms contents), scoped to this repo so the
	// test needs no SDK change.
	type scraperFields struct {
		id, displayName, kind                    string
		endpoint, lookupTemplate, searchTemplate string
		candidatesPath, candidateIDPath          string
		fieldMap, artworkMap, transforms         map[string]string
	}
	scrapers := map[string]scraperFields{}
	for _, s := range b.Scrapers {
		scrapers[s.ID] = scraperFields{
			id: s.ID, displayName: s.DisplayName["en"], kind: s.Kind,
			endpoint: s.Endpoint, lookupTemplate: s.LookupTemplate, searchTemplate: s.SearchTemplate,
			candidatesPath: s.CandidatesPath, candidateIDPath: s.CandidateIDPath,
			fieldMap: s.FieldMap, artworkMap: s.ArtworkMap, transforms: s.Transforms,
		}
	}

	wantScrapers := map[string]scraperFields{
		"feed": {
			id: "feed", displayName: "Podcast Feed (RSS)", kind: "rss",
			endpoint: "https://feed.invalid", lookupTemplate: "{id}",
			fieldMap: map[string]string{
				"title":                "item.title",
				"summary":              "item.description",
				"media.date":           "item.pubDate",
				"media.duration":       "item.itunes:duration",
				"media.guid":           "item.guid",
				"media.season":         "item.itunes:season",
				"media.episode-number": "item.itunes:episode",
			},
			artworkMap: map[string]string{
				"poster": "channel.itunes:image.href",
				"thumb":  "item.itunes:image.href",
			},
			transforms: map[string]string{
				"media.date":     "date-from-rfc822",
				"media.duration": "seconds-from-clock",
			},
		},
		"itunes-directory": {
			id: "itunes-directory", displayName: "Apple Podcasts Directory", kind: "http-json",
			endpoint:        "https://itunes.apple.com",
			searchTemplate:  "/search?media=podcast&term={query}",
			candidatesPath:  "results",
			candidateIDPath: "feedUrl",
			fieldMap:        map[string]string{"title": "collectionName"},
			artworkMap:      map[string]string{"poster": "artworkUrl600"},
		},
	}

	for id, want := range wantScrapers {
		got, ok := scrapers[id]
		if !ok {
			t.Errorf("Bundle().Scrapers is missing scraper %q", id)
			continue
		}
		if got.id != want.id || got.displayName != want.displayName || got.kind != want.kind ||
			got.endpoint != want.endpoint || got.lookupTemplate != want.lookupTemplate ||
			got.searchTemplate != want.searchTemplate || got.candidatesPath != want.candidatesPath ||
			got.candidateIDPath != want.candidateIDPath {
			t.Errorf("Scrapers[%s] scalar fields = %+v, want %+v", id, got, want)
		}
		if !reflect.DeepEqual(got.fieldMap, want.fieldMap) {
			t.Errorf("Scrapers[%s].FieldMap = %v, want %v", id, got.fieldMap, want.fieldMap)
		}
		if !reflect.DeepEqual(got.artworkMap, want.artworkMap) {
			t.Errorf("Scrapers[%s].ArtworkMap = %v, want %v", id, got.artworkMap, want.artworkMap)
		}
		if !reflect.DeepEqual(got.transforms, want.transforms) {
			t.Errorf("Scrapers[%s].Transforms = %v, want %v", id, got.transforms, want.transforms)
		}
	}
	if len(scrapers) != len(wantScrapers) {
		t.Errorf("Bundle().Scrapers has %d entries, want %d", len(scrapers), len(wantScrapers))
	}

	// importerFields is the comparable projection of ImporterSpec's
	// contractual structural fields: ID, English DisplayName, Categories
	// (full slice, order-sensitive per the declared vocabulary), Input form,
	// and Conflict strategy.
	type importerFields struct {
		id, displayNameEN, input, conflict string
		categories                         []string
	}
	importers := map[string]importerFields{}
	for _, imp := range b.Importers {
		importers[imp.ID] = importerFields{
			id: imp.ID, displayNameEN: imp.DisplayName["en"],
			categories: imp.Categories,
			input:      imp.Input, conflict: imp.Conflict,
		}
	}

	wantImporters := map[string]importerFields{
		"opml":       {id: "opml", displayNameEN: "OPML", categories: []string{"subscriptions"}, input: "export-file", conflict: "additive"},
		"overcast":   {id: "overcast", displayNameEN: "Overcast", categories: []string{"subscriptions", "item-state"}, input: "export-file", conflict: "additive"},
		"antennapod": {id: "antennapod", displayNameEN: "AntennaPod", categories: []string{"item-state"}, input: "export-file", conflict: "additive"},
	}

	for id, want := range wantImporters {
		got, ok := importers[id]
		if !ok {
			t.Errorf("Bundle().Importers is missing importer %q", id)
			continue
		}
		if got.id != want.id || got.displayNameEN != want.displayNameEN ||
			got.input != want.input || got.conflict != want.conflict {
			t.Errorf("Importers[%s] scalar fields = %+v, want %+v", id, got, want)
		}
		if !reflect.DeepEqual(got.categories, want.categories) {
			t.Errorf("Importers[%s].Categories = %v, want %v", id, got.categories, want.categories)
		}
	}
	if len(importers) != len(wantImporters) {
		t.Errorf("Bundle().Importers has %d entries, want %d", len(importers), len(wantImporters))
	}
}

// TestBundleTranscriptAndNumberingFields: the transcript field is searchable
// text, and season and episode-number are numbers (CORE-2965).
func TestBundleTranscriptAndNumberingFields(t *testing.T) {
	want := map[string]struct {
		typ        string
		searchable bool
	}{"transcript": {"text", true}, "season": {"number", false}, "episode-number": {"number", false}}
	for _, field := range podcasts.Bundle().MediaFields {
		if w, ok := want[field.Name]; ok {
			if field.Type != w.typ || field.Searchable != w.searchable {
				t.Errorf("MediaField %s = %s searchable %v, want %s searchable %v", field.Name, field.Type, field.Searchable, w.typ, w.searchable)
			}
			delete(want, field.Name)
		}
	}
	if len(want) != 0 {
		t.Errorf("missing MediaFields %v", want)
	}
}

// TestBundleFeedDocumentMap: the feed scraper maps Podcasting 2.0 chapters
// and transcripts, routing transcript text to the transcript field.
func TestBundleFeedDocumentMap(t *testing.T) {
	for _, scraper := range podcasts.Bundle().Scrapers {
		if scraper.ID != "feed" {
			continue
		}
		want := map[string]sdk.DocumentMapping{
			sdk.DocumentKindChapters:   {Element: "podcast:chapters"},
			sdk.DocumentKindTranscript: {Element: "podcast:transcript", TextField: "transcript"},
		}
		if !reflect.DeepEqual(scraper.DocumentMap, want) {
			t.Fatalf("feed DocumentMap = %+v, want %+v", scraper.DocumentMap, want)
		}
		return
	}
	t.Fatal("no feed scraper")
}

// A podcast Library draws the broadcast glyph, not the audio default note.
func TestBundleDeclaresBroadcastIcon(t *testing.T) {
	if got := podcasts.Bundle().LibraryDefaults.Icon; got != "broadcast" {
		t.Fatalf("LibraryDefaults.Icon = %q, want broadcast", got)
	}
}

func TestBundleLibraryTypes(t *testing.T) {
	b := podcasts.Bundle()
	if err := sdk.ValidateBundle(b); err != nil {
		t.Fatalf("sdk.ValidateBundle: %v", err)
	}
	spec, ok := sdk.LibraryTypeByID(b, "podcasts")
	if !ok {
		t.Fatal("sdk.LibraryTypeByID(\"podcasts\") = false, want true")
	}
	if spec.Group != sdk.LibraryGroupRemote {
		t.Errorf("LibraryType.Group = %q, want %q", spec.Group, sdk.LibraryGroupRemote)
	}
	if spec.Icon != b.LibraryDefaults.Icon {
		t.Errorf("LibraryType.Icon = %q, want %q", spec.Icon, b.LibraryDefaults.Icon)
	}
	if spec.Setup.Kind != sdk.LibrarySetupFeed {
		t.Errorf("LibraryType.Setup.Kind = %q, want %q", spec.Setup.Kind, sdk.LibrarySetupFeed)
	}
	wantFolders := sdk.LibraryFolderRange{Min: 0, Max: 1}
	if spec.Setup.Folders != wantFolders {
		t.Errorf("LibraryType.Setup.Folders = %+v, want %+v", spec.Setup.Folders, wantFolders)
	}
	if len(spec.Setup.Fields) != 3 || spec.Setup.Fields[0].Name != "feeds" || spec.Setup.Fields[0].Type != sdk.SetupFieldURLList || spec.Setup.Fields[0].MaxItems != 100 || spec.Setup.Fields[0].Search != "itunes-directory" {
		t.Errorf("LibraryType.Setup.Fields = %+v, want feeds url-list (MaxItems 100, Search itunes-directory) then the two Podcast Index secret fields", spec.Setup.Fields)
	}
}
