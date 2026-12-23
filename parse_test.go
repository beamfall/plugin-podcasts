package podcasts

import (
	"reflect"
	"strings"
	"testing"
	"time"

	sdk "github.com/beamfall/plugin-sdk"
)

func day(year int, month time.Month, d int) time.Time {
	return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
}

// TestParsePath pins what a path alone says about an episode file: the show,
// the markers (date, season, episode number) and the title, for each filename
// shape the parser reads and each it deliberately leaves alone.
func TestParsePath(t *testing.T) {
	cases := []struct {
		name      string
		path      string
		knownShow string
		want      pathHints
	}{
		// Show, markers, title.
		{name: "show-number-title", path: "Show Name - 042 - Episode Title.mp3",
			want: pathHints{show: "Show Name", episode: 42, title: "Episode Title"}},
		{name: "show-unpadded-number-title", path: "Show - 42 - Title.mp3",
			want: pathHints{show: "Show", episode: 42, title: "Title"}},
		{name: "show-season-episode-title", path: "Show Name - S02E05 - Episode Title.m4a",
			want: pathHints{show: "Show Name", season: 2, episode: 5, title: "Episode Title"}},
		{name: "show-season-episode-words", path: "Show - Season 2, Ep. 5 - Title.mp3",
			want: pathHints{show: "Show", season: 2, episode: 5, title: "Title"}},
		{name: "season-episode-spaced", path: "Serial S01 E01 The Alibi.mp3",
			want: pathHints{show: "Serial", season: 1, episode: 1, title: "The Alibi"}},
		{name: "show-labelled-episode", path: "Show Name - Ep. 42 - Title.mp3",
			want: pathHints{show: "Show Name", episode: 42, title: "Title"}},
		{name: "show-hash-episode-segment", path: "Show Name - #42 - Title.mp3",
			want: pathHints{show: "Show Name", episode: 42, title: "Title"}},
		{name: "show-hash-episode-inline", path: "Show Name #42 - Title.mp3",
			want: pathHints{show: "Show Name", episode: 42, title: "Title"}},
		{name: "show-episode-word-colon", path: "Show Name Episode 42: Title.mp3",
			want: pathHints{show: "Show Name", episode: 42, title: "Title"}},
		{name: "show-e-prefixed-number", path: "Show - E05 - Title.mp3",
			want: pathHints{show: "Show", episode: 5, title: "Title"}},
		{name: "show-date-title", path: "Show - 2024.03.01 - Title.mp3",
			want: pathHints{show: "Show", date: day(2024, 3, 1), title: "Title"}},
		{name: "numeric-show-name", path: "99 Percent Invisible - 500 - Title.mp3",
			want: pathHints{show: "99 Percent Invisible", episode: 500, title: "Title"}},
		{name: "numeric-title-after-marker", path: "Show - 042 - 1984.mp3",
			want: pathHints{show: "Show", episode: 42, title: "1984"}},
		{name: "second-number-is-title", path: "Show - 12 - 34 - Title.mp3",
			want: pathHints{show: "Show", episode: 12, title: "34 - Title"}},
		{name: "title-keeps-inner-separator", path: "Show Name - 042 - Part 1 - The Start.mp3",
			want: pathHints{show: "Show Name", episode: 42, title: "Part 1 - The Start"}},

		// Markers first.
		{name: "date-title", path: "2024-03-01 Episode Title.mp3",
			want: pathHints{date: day(2024, 3, 1), title: "Episode Title"}},
		{name: "compact-date-title", path: "20240301 Title.mp3",
			want: pathHints{date: day(2024, 3, 1), title: "Title"}},
		{name: "number-dash-title", path: "42 - Title.mp3",
			want: pathHints{episode: 42, title: "Title"}},
		{name: "number-dot-title", path: "42. Title.mp3",
			want: pathHints{episode: 42, title: "Title"}},
		{name: "padded-number-title", path: "042 Title.mp3",
			want: pathHints{episode: 42, title: "Title"}},
		{name: "episode-word-title", path: "Episode 12: The Return.mp3",
			want: pathHints{episode: 12, title: "The Return"}},
		{name: "season-episode-words-title", path: "Season 2 Episode 5 - Title.mp3",
			want: pathHints{season: 2, episode: 5, title: "Title"}},
		{name: "date-show-number-title", path: "2024-03-01 Show Name - 042 - Title.mp3",
			want: pathHints{date: day(2024, 3, 1), show: "Show Name", episode: 42, title: "Title"}},
		{name: "date-then-number-run", path: "2024-03-01 - 042 - Title.mp3",
			want: pathHints{date: day(2024, 3, 1), episode: 42, title: "Title"}},

		// Markers last.
		{name: "trailing-date", path: "042 - Title - 2024-03-01.mp3",
			want: pathHints{episode: 42, date: day(2024, 3, 1), title: "Title"}},
		{name: "trailing-date-after-show", path: "Show - 042 - Title - 2024-03-01.mp3",
			want: pathHints{show: "Show", episode: 42, date: day(2024, 3, 1), title: "Title"}},
		{name: "trailing-date-parenthesized", path: "Show - 042 - Title (2024-03-01).mp3",
			want: pathHints{show: "Show", episode: 42, date: day(2024, 3, 1), title: "Title"}},
		{name: "text-then-padded-number", path: "Show - 042.mp3",
			want: pathHints{episode: 42, title: "Show"}},
		{name: "text-then-date", path: "Show - 2024-03-01.mp3",
			want: pathHints{date: day(2024, 3, 1), title: "Show"}},

		// Separator spellings.
		{name: "underscores", path: "Show_Name_-_042_-_Episode_Title.mp3",
			want: pathHints{show: "Show Name", episode: 42, title: "Episode Title"}},
		{name: "en-dashes", path: "Show Name – 042 – Episode Title.mp3",
			want: pathHints{show: "Show Name", episode: 42, title: "Episode Title"}},
		{name: "em-dashes", path: "Show Name — 042 — Episode Title.mp3",
			want: pathHints{show: "Show Name", episode: 42, title: "Episode Title"}},
		{name: "dotted-name", path: "Show.Name.S02E05.Episode.Title.mp3",
			want: pathHints{show: "Show Name", season: 2, episode: 5, title: "Episode Title"}},
		{name: "dotted-date", path: "Show.Name.2024.03.01.Title.mp3",
			want: pathHints{show: "Show Name", date: day(2024, 3, 1), title: "Title"}},
		{name: "non-latin", path: "ショー - 012 - タイトル.mp3",
			want: pathHints{show: "ショー", episode: 12, title: "タイトル"}},
		{name: "accented", path: "Émission - 007 - Été.mp3",
			want: pathHints{show: "Émission", episode: 7, title: "Été"}},

		// Left alone: a number or date that is part of the title.
		{name: "bare-leading-number-is-title", path: "5 Ways to Win.mp3",
			want: pathHints{title: "5 Ways to Win"}},
		{name: "closing-number-is-title", path: "Apollo - 11.mp3",
			want: pathHints{title: "Apollo - 11"}},
		{name: "episode-word-mid-title", path: "Why Episode 9 Failed.mp3",
			want: pathHints{title: "Why Episode 9 Failed"}},
		{name: "decimal-is-not-an-episode", path: "Ep 4.5 Bonus.mp3",
			want: pathHints{title: "Ep 4.5 Bonus"}},
		{name: "word-ending-in-ep", path: "Step 42 - Title.mp3",
			want: pathHints{title: "Step 42 - Title"}},
		{name: "impossible-date", path: "The 2024-13-45 Problem.mp3",
			want: pathHints{title: "The 2024-13-45 Problem"}},
		{name: "mixed-date-separators", path: "The 2024-03.01 Problem.mp3",
			want: pathHints{title: "The 2024-03.01 Problem"}},
		{name: "date-outside-range", path: "The 1066-10-14 Battle.mp3",
			want: pathHints{title: "The 1066-10-14 Battle"}},
		{name: "date-inside-longer-number", path: "Order 120240301 Shipped.mp3",
			want: pathHints{title: "Order 120240301 Shipped"}},
		{name: "show-title-without-marker", path: "Show Name - Episode Title.mp3",
			want: pathHints{title: "Show Name - Episode Title"}},
		{name: "dotted-abbreviation", path: "Mr. Smith Goes.mp3",
			want: pathHints{title: "Mr. Smith Goes"}},
		{name: "no-extension-with-dot", path: "Episode 1. Intro",
			want: pathHints{episode: 1, title: "Intro"}},

		// Nothing but markers: no title.
		{name: "number-only", path: "042.mp3", want: pathHints{episode: 42}},
		{name: "date-only", path: "2024-03-01.mp3", want: pathHints{date: day(2024, 3, 1)}},
		{name: "season-episode-only", path: "S02E05.mp3", want: pathHints{season: 2, episode: 5}},
		{name: "episode-zero-is-unknown", path: "Show - 000 - Trailer.mp3",
			want: pathHints{show: "Show", title: "Trailer"}},

		// No dangling separators.
		{name: "empty-title-segment", path: "Show Name - 042 - .mp3",
			want: pathHints{episode: 42, title: "Show Name"}},
		{name: "trailing-separator", path: "Show Name - 042 - Episode Title - .mp3",
			want: pathHints{show: "Show Name", episode: 42, title: "Episode Title"}},
		{name: "only-separators", path: "- - -.mp3", want: pathHints{}},

		// Folder as the show.
		{name: "folder-show", path: "Library/Show Name/2024-03-01 Episode Title.mp3",
			want: pathHints{show: "Show Name", date: day(2024, 3, 1), title: "Episode Title"}},
		{name: "folder-show-plain-title", path: "Show Name/Episode Title.mp3",
			want: pathHints{show: "Show Name", title: "Episode Title"}},
		{name: "folder-show-underscores", path: "Library/Show_Name/01_-_Pilot.mp3",
			want: pathHints{show: "Show Name", episode: 1, title: "Pilot"}},
		{name: "season-folder", path: "Library/Show Name/Season 2/05 - Episode Title.mp3",
			want: pathHints{show: "Show Name", season: 2, episode: 5, title: "Episode Title"}},
		{name: "short-season-folder", path: "Show/S03/E07 - Title.mp3",
			want: pathHints{show: "Show", season: 3, episode: 7, title: "Title"}},
		{name: "filename-season-beats-folder", path: "Show/Season 1/S02E05 - Title.mp3",
			want: pathHints{show: "Show", season: 2, episode: 5, title: "Title"}},
		{name: "year-folder", path: "Show/2023/2023-05-06 Title.opus",
			want: pathHints{show: "Show", date: day(2023, 5, 6), title: "Title"}},
		{name: "filename-show-beats-folder", path: "Inbox/Show Name - 042 - Title.mp3",
			want: pathHints{show: "Show Name", episode: 42, title: "Title"}},
		{name: "generic-folder-is-not-a-show", path: "/media/Podcasts/2024-03-01 Episode Title.mp3",
			want: pathHints{date: day(2024, 3, 1), title: "Episode Title"}},
		{name: "generic-folder-above-season", path: "Podcasts/Season 1/03 - Title.mp3",
			want: pathHints{season: 1, episode: 3, title: "Title"}},
		{name: "root-file", path: "/Episode Title.mp3", want: pathHints{title: "Episode Title"}},
		{name: "bare-file", path: "Episode Title.mp3", want: pathHints{title: "Episode Title"}},

		// A repeated show name is dropped from the filename.
		{name: "folder-show-repeated", path: "Show Name/Show Name - 042 - Episode Title.mp3",
			want: pathHints{show: "Show Name", episode: 42, title: "Episode Title"}},
		{name: "folder-show-repeated-case", path: "Show Name/SHOW NAME - Episode Title.mp3",
			want: pathHints{show: "Show Name", title: "Episode Title"}},
		{name: "folder-show-repeated-after-date", path: "The Daily/2024-03-01 - The Daily - Title.mp3",
			want: pathHints{show: "The Daily", date: day(2024, 3, 1), title: "Title"}},
		{name: "folder-show-repeated-then-lead", path: "Show Name/Show Name - Part One - 042 - Title.mp3",
			want: pathHints{show: "Show Name", episode: 42, title: "Part One - Title"}},
		{name: "folder-show-repeated-number-only", path: "Show Name/Show Name - 042.mp3",
			want: pathHints{show: "Show Name", episode: 42}},
		{name: "folder-show-is-whole-name", path: "Show Name/Show Name.mp3",
			want: pathHints{show: "Show Name", title: "Show Name"}},
		{name: "tagged-show-repeated", path: "Inbox/Tagged Show - 042 - Title.mp3", knownShow: "Tagged Show",
			want: pathHints{show: "Inbox", episode: 42, title: "Title"}},

		// Degenerate paths.
		{name: "empty", path: "", want: pathHints{}},
		{name: "root", path: "/", want: pathHints{}},
		{name: "extension-only", path: ".mp3", want: pathHints{}},
		{name: "parent-step", path: "a/b/..", want: pathHints{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := parsePath(c.path, c.knownShow); got != c.want {
				t.Errorf("parsePath(%q, %q)\n got %+v\nwant %+v", c.path, c.knownShow, got, c.want)
			}
		})
	}
}

// TestParserParse pins the ParsedMedia a parse yields: the tags win, the path
// fills the gaps, and a name with no recoverable title fails with the zero
// value so the host keeps its own default.
func TestParserParse(t *testing.T) {
	cases := []struct {
		name   string
		path   string
		tags   map[string]string
		want   sdk.ParsedMedia
		wantOK bool
	}{
		{name: "path-only", path: "Show Name - S02E05 - Episode Title.m4a",
			want: sdk.ParsedMedia{Class: "audio", Title: "Episode Title", Sequence: "2", Index: 5}, wantOK: true},
		{name: "path-date-year", path: "2024-03-01 Episode Title.mp3",
			want: sdk.ParsedMedia{Class: "audio", Title: "Episode Title", Year: 2024}, wantOK: true},
		{name: "tags-win", path: "Wrong Show - S09E99 - Wrong Title - 1999-01-01.mp3",
			tags: map[string]string{"title": "Right Title", "track": "7/40", "season_number": "3", "date": "2024-03-01"},
			want: sdk.ParsedMedia{Class: "audio", Title: "Right Title", Year: 2024, Sequence: "3", Index: 7}, wantOK: true},
		{name: "tag-title-on-number-only-name", path: "042.mp3", tags: map[string]string{"TITLE": "Tagged"},
			want: sdk.ParsedMedia{Class: "audio", Title: "Tagged", Index: 42}, wantOK: true},
		{name: "number-only-name", path: "042.mp3"},
		{name: "date-only-name", path: "2024-03-01.mp3"},
		{name: "empty-path", path: ""},
		{name: "blank-title-tag-falls-back", path: "Fallback Title.mp3", tags: map[string]string{"title": "   "},
			want: sdk.ParsedMedia{Class: "audio", Title: "Fallback Title"}, wantOK: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := NewParser().Parse(c.path, sdk.ParseProbe{HasAudio: true, Tags: c.tags})
			if ok != c.wantOK || !reflect.DeepEqual(got, c.want) {
				t.Errorf("Parse(%q) = (%+v, %v), want (%+v, %v)", c.path, got, ok, c.want, c.wantOK)
			}
		})
	}
}

// TestParserIgnoresProbeShape pins that only the tags of a probe matter: the
// fast scan path hands the parser an empty probe.
func TestParserIgnoresProbeShape(t *testing.T) {
	const path = "Show Name - 042 - Episode Title.mp3"
	bare, bareOK := NewParser().Parse(path, sdk.ParseProbe{})
	full, fullOK := NewParser().Parse(path, sdk.ParseProbe{HasAudio: true, HasVideo: true, DurationSeconds: 1800})
	if !bareOK || !fullOK || !reflect.DeepEqual(bare, full) {
		t.Fatalf("Parse differs by probe shape: bare=(%+v,%v) full=(%+v,%v)", bare, bareOK, full, fullOK)
	}
}

func TestIsToken(t *testing.T) {
	cases := []struct {
		s          string
		start, end int
		want       bool
	}{
		{s: "042", start: 0, end: 3, want: true},
		{s: "a 042 b", start: 2, end: 5, want: true},
		{s: "a042", start: 1, end: 4, want: false},
		{s: "042b", start: 0, end: 3, want: false},
		{s: "é042", start: 2, end: 5, want: false},
		{s: "042é", start: 0, end: 3, want: false},
		{s: "4.5", start: 0, end: 1, want: false},
		{s: "4,500", start: 0, end: 1, want: false},
		{s: "4. Title", start: 0, end: 1, want: true},
		{s: "4.", start: 0, end: 1, want: true},
		{s: "(042)", start: 1, end: 4, want: true},
	}
	for _, c := range cases {
		if got := isToken(c.s, c.start, c.end); got != c.want {
			t.Errorf("isToken(%q, %d, %d) = %v, want %v", c.s, c.start, c.end, got, c.want)
		}
	}
}

func TestIsMediaExtension(t *testing.T) {
	for ext, want := range map[string]bool{
		".mp3": true, ".m4a": true, ".opus": true, ".MP3": true, ".3gp": true, ".a": true,
		"": false, ".": false, ". Intro": false, ".toolong": false, ".mp-3": false, ".é": false,
	} {
		if got := isMediaExtension(ext); got != want {
			t.Errorf("isMediaExtension(%q) = %v, want %v", ext, got, want)
		}
	}
}

func TestTrimLeadingSeparators(t *testing.T) {
	for in, want := range map[string]string{
		"":             "",
		" - Title":     "Title",
		": Title":      "Title",
		". Title":      "Title",
		".":            "",
		") - Title":    "Title",
		" - . - Title": "Title",
		".5 Title":     ".5 Title",
		"Title":        "Title",
		"– — Title":    "Title",
	} {
		if got := trimLeadingSeparators(in); got != want {
			t.Errorf("trimLeadingSeparators(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanText(t *testing.T) {
	for in, want := range map[string]string{
		"":          "",
		" - ":       "",
		"...":       "",
		"(?)":       "",
		" - Title:": "Title",
		"Title, ":   "Title",
		"1984":      "1984",
		"タイトル":      "タイトル",
		"Q&A":       "Q&A",
	} {
		if got := cleanText(in); got != want {
			t.Errorf("cleanText(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestParsePathNeverDanglesSeparators sweeps separator-heavy names: whatever
// the parser makes of them, no title or show starts or ends with a separator.
func TestParsePathNeverDanglesSeparators(t *testing.T) {
	names := []string{
		" - 042 - ", "Show - - 042 - - Title", "- Show - 042 - Title -", "Show -- 042 -- Title",
		"Show - 042 -", "- 042 - Title", "Show – 042 –", "2024-03-01 - ", " - 2024-03-01",
		"Show: 042: Title", "Show, 042, Title", "Show - (042) - Title", "Show - [2024-03-01] - Title",
		"Show - #42 -", "Episode 42 -", "S02E05 - - ", "__Show__-__042__-__Title__",
	}
	for _, name := range names {
		h := parsePath("Folder - /"+name+".mp3", "")
		for label, value := range map[string]string{"title": h.title, "show": h.show} {
			if value != strings.Trim(value, " -–—:,") {
				t.Errorf("parsePath(%q) %s = %q has a dangling separator", name, label, value)
			}
		}
	}
}

func TestParserParseMediaFields(t *testing.T) {
	p := NewParser()

	cases := []struct {
		name  string
		path  string
		probe sdk.ParseProbe
		want  []sdk.ParsedTextField
	}{
		{
			name: "tagged show and description win over filename",
			path: "Wrong Show/Wrong Show - 042 - Episode Title.mp3",
			probe: sdk.ParseProbe{
				HasAudio: true,
				Tags: map[string]string{
					"ALBUM":       "Tagged Show",
					"SYNOPSIS":    "Long episode notes\r\nwith details.",
					"DESCRIPTION": "Short fallback",
				},
			},
			want: []sdk.ParsedTextField{
				{Name: "show", Text: "Tagged Show"},
				{Name: "description", Text: "Long episode notes\nwith details."},
			},
		},
		{
			name: "show inferred from filename when untagged",
			path: "Show Name - 042 - Episode Title.mp3",
			want: []sdk.ParsedTextField{
				{Name: "show", Text: "Show Name"},
			},
		},
		{
			name: "show inferred from folder when filename omits show",
			path: "Library/Folder Show/Season 2/05 - Episode Title.mp3",
			want: []sdk.ParsedTextField{
				{Name: "show", Text: "Folder Show"},
			},
		},
		{
			name:  "generic folder and bare title yield no fields",
			path:  "Podcasts/5 Ways to Win.mp3",
			probe: sdk.ParseProbe{HasAudio: true},
			want:  nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := p.ParseMediaFields(tc.path, tc.probe)
			if len(got) != len(tc.want) {
				t.Fatalf("ParseMediaFields() = %+v, want %+v", got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("ParseMediaFields()[%d] = %+v, want %+v", i, got[i], tc.want[i])
				}
			}
		})
	}
}
