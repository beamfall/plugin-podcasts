package podcasts

import (
	"reflect"
	"testing"
	"time"
)

// TestMapHydrationTagsWin pins the central rule: a fully tagged file takes
// every member from its tags, whatever its filename says, and records no
// member as path-derived.
func TestMapHydrationTagsWin(t *testing.T) {
	tags := map[string]string{
		"title":         "The Real Title",
		"album":         "The Real Show",
		"artist":        "Host Name",
		"track":         "42/300",
		"season":        "3",
		"date":          "2024-03-01",
		"description":   "Short.",
		"synopsis":      "The long show notes.",
		"encoder":       "ignored",
		"creation_time": "1999-01-01T00:00:00Z",
	}
	got := MapHydration(tags, "Wrong Folder/Wrong Show - S09E99 - Wrong Title - 1999-12-31.mp3")
	want := Hydration{
		Title:         "The Real Title",
		Show:          "The Real Show",
		Author:        "Host Name",
		EpisodeNumber: 42,
		SeasonNumber:  3,
		Published:     day(2024, 3, 1),
		PublishedYear: 2024,
		Description:   "The long show notes.",
		Sources: map[string]string{
			"title": "tag", "show": "tag", "author": "tag", "episode-number": "tag",
			"season": "tag", "date": "tag", "description": "tag",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("MapHydration\n got %+v\nwant %+v", got, want)
	}
}

// TestMapHydrationDownloadName is the ticket's case: a file whose name says
// nothing (a download id) is fully described by its tags.
func TestMapHydrationDownloadName(t *testing.T) {
	got := MapHydration(map[string]string{
		"TITLE": "Episode Title", "ALBUM": "Show Name", "ARTIST": "Host", "TRACK": "42",
		"DATE": "2024-03-01", "COMMENT": "Show notes.",
	}, "download-8841.mp3")
	if got.Title != "Episode Title" || got.Show != "Show Name" || got.Author != "Host" ||
		got.EpisodeNumber != 42 || !got.Published.Equal(day(2024, 3, 1)) || got.Description != "Show notes." {
		t.Fatalf("MapHydration = %+v", got)
	}
	for member, source := range got.Sources {
		if source != HydrationSourceTag {
			t.Errorf("Sources[%q] = %q, want %q", member, source, HydrationSourceTag)
		}
	}
}

// TestMapHydrationPathFillsGaps pins the fallback: the path supplies only the
// members the tags leave out, and each is marked path-derived.
func TestMapHydrationPathFillsGaps(t *testing.T) {
	got := MapHydration(map[string]string{"title": "Tagged Title"},
		"Show Name/Show Name - 042 - Episode Title - 2024-03-01.mp3")
	want := Hydration{
		Title:         "Tagged Title",
		Show:          "Show Name",
		EpisodeNumber: 42,
		Published:     day(2024, 3, 1),
		PublishedYear: 2024,
		Sources: map[string]string{
			"title": "tag", "show": "path", "episode-number": "path", "date": "path",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("MapHydration\n got %+v\nwant %+v", got, want)
	}
}

func TestMapHydrationUntagged(t *testing.T) {
	got := MapHydration(nil, "Library/Show Name/Season 2/05 - Episode Title.mp3")
	want := Hydration{
		Title:         "Episode Title",
		Show:          "Show Name",
		EpisodeNumber: 5,
		SeasonNumber:  2,
		Sources: map[string]string{
			"title": "path", "show": "path", "episode-number": "path", "season": "path",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("MapHydration\n got %+v\nwant %+v", got, want)
	}
}

// TestMapHydrationTaggedShowTrimsFilename pins that a tagged show the filename
// repeats is dropped from the path-derived title.
func TestMapHydrationTaggedShowTrimsFilename(t *testing.T) {
	got := MapHydration(map[string]string{"album": "Tagged Show"}, "Inbox/Tagged Show - Episode Title.mp3")
	if got.Show != "Tagged Show" || got.Title != "Episode Title" {
		t.Fatalf("MapHydration show=%q title=%q, want %q / %q", got.Show, got.Title, "Tagged Show", "Episode Title")
	}
	if got.Sources["show"] != HydrationSourceTag || got.Sources["title"] != HydrationSourcePath {
		t.Fatalf("Sources = %v", got.Sources)
	}
}

func TestMapHydrationEmpty(t *testing.T) {
	for _, path := range []string{"", "/", ".mp3"} {
		got := MapHydration(map[string]string{"encoder": "Lavf", "title": "  ", " ": "x"}, path)
		if !got.Empty() || got.Sources != nil {
			t.Errorf("MapHydration(%q) = %+v, want empty with nil Sources", path, got)
		}
	}
	if (Hydration{PublishedYear: 2024}).Empty() || (Hydration{Description: "x"}).Empty() ||
		(Hydration{SeasonNumber: 1}).Empty() || (Hydration{Author: "x"}).Empty() {
		t.Error("Empty() reported a populated Hydration as empty")
	}
}

func TestMapHydrationDates(t *testing.T) {
	cases := []struct {
		name     string
		tags     map[string]string
		path     string
		wantDate time.Time
		wantYear int
		wantFrom string
	}{
		{name: "iso-date", tags: map[string]string{"date": "2024-03-01"}, path: "x.mp3",
			wantDate: day(2024, 3, 1), wantYear: 2024, wantFrom: "tag"},
		{name: "rfc3339-keeps-instant-in-utc", tags: map[string]string{"date": "2024-03-01T23:30:00-05:00"}, path: "x.mp3",
			wantDate: time.Date(2024, 3, 2, 4, 30, 0, 0, time.UTC), wantYear: 2024, wantFrom: "tag"},
		{name: "local-timestamp", tags: map[string]string{"date": "2024-03-01T08:00:00"}, path: "x.mp3",
			wantDate: time.Date(2024, 3, 1, 8, 0, 0, 0, time.UTC), wantYear: 2024, wantFrom: "tag"},
		{name: "spaced-timestamp", tags: map[string]string{"date": "2024-03-01 08:00:00"}, path: "x.mp3",
			wantDate: time.Date(2024, 3, 1, 8, 0, 0, 0, time.UTC), wantYear: 2024, wantFrom: "tag"},
		{name: "rfc1123z-pubdate", tags: map[string]string{"date": "Fri, 01 Mar 2024 08:00:00 +0000"}, path: "x.mp3",
			wantDate: time.Date(2024, 3, 1, 8, 0, 0, 0, time.UTC), wantYear: 2024, wantFrom: "tag"},
		{name: "rfc1123-pubdate", tags: map[string]string{"date": "Fri, 01 Mar 2024 08:00:00 UTC"}, path: "x.mp3",
			wantDate: time.Date(2024, 3, 1, 8, 0, 0, 0, time.UTC), wantYear: 2024, wantFrom: "tag"},
		{name: "year-month", tags: map[string]string{"date": "2024-03"}, path: "x.mp3",
			wantDate: day(2024, 3, 1), wantYear: 2024, wantFrom: "tag"},
		{name: "bare-year", tags: map[string]string{"date": "2024"}, path: "x.mp3",
			wantYear: 2024, wantFrom: "tag"},
		{name: "year-key", tags: map[string]string{"year": "2019"}, path: "x.mp3",
			wantYear: 2019, wantFrom: "tag"},
		{name: "date-with-trailing-text", tags: map[string]string{"date": "2024-03-01 (rebroadcast)"}, path: "x.mp3",
			wantDate: day(2024, 3, 1), wantYear: 2024, wantFrom: "tag"},
		{name: "zeroed-month-and-day", tags: map[string]string{"date": "2019-00-00"}, path: "x.mp3",
			wantYear: 2019, wantFrom: "tag"},
		{name: "first-date-key-wins", tags: map[string]string{"date": "2024-03-01", "year": "1999"}, path: "x.mp3",
			wantDate: day(2024, 3, 1), wantYear: 2024, wantFrom: "tag"},
		{name: "release-date-key", tags: map[string]string{"release_date": "2023-12-25"}, path: "x.mp3",
			wantDate: day(2023, 12, 25), wantYear: 2023, wantFrom: "tag"},
		{name: "creation-time-is-not-published", tags: map[string]string{"creation_time": "2024-03-01T00:00:00Z"}, path: "x.mp3"},
		{name: "malformed-tag-uses-filename", tags: map[string]string{"date": "sometime last spring"}, path: "2024-03-01 Title.mp3",
			wantDate: day(2024, 3, 1), wantYear: 2024, wantFrom: "path"},
		{name: "year-zero-tag-uses-filename", tags: map[string]string{"date": "0000"}, path: "2024-03-01 Title.mp3",
			wantDate: day(2024, 3, 1), wantYear: 2024, wantFrom: "path"},
		{name: "filename-completes-agreeing-year", tags: map[string]string{"date": "2024"}, path: "2024-03-01 Title.mp3",
			wantDate: day(2024, 3, 1), wantYear: 2024, wantFrom: "path"},
		{name: "filename-never-contradicts-year", tags: map[string]string{"date": "2023"}, path: "2024-03-01 Title.mp3",
			wantYear: 2023, wantFrom: "tag"},
		{name: "filename-never-replaces-full-date", tags: map[string]string{"date": "2024-02-28"}, path: "2024-03-01 Title.mp3",
			wantDate: day(2024, 2, 28), wantYear: 2024, wantFrom: "tag"},
		{name: "no-date-anywhere", path: "Title.mp3"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := MapHydration(c.tags, c.path)
			if !got.Published.Equal(c.wantDate) || got.PublishedYear != c.wantYear || got.Sources["date"] != c.wantFrom {
				t.Errorf("date = %v, year = %d, source = %q; want %v, %d, %q",
					got.Published, got.PublishedYear, got.Sources["date"], c.wantDate, c.wantYear, c.wantFrom)
			}
			if !got.Published.IsZero() && got.Published.Location() != time.UTC {
				t.Errorf("Published location = %v, want UTC", got.Published.Location())
			}
		})
	}
}

func TestMapHydrationOrdinals(t *testing.T) {
	cases := []struct {
		name        string
		tags        map[string]string
		path        string
		wantEpisode int
		wantSeason  int
	}{
		{name: "track", tags: map[string]string{"track": "7"}, wantEpisode: 7},
		{name: "track-of-total", tags: map[string]string{"track": "7/40"}, wantEpisode: 7},
		{name: "padded-track", tags: map[string]string{"tracknumber": "007"}, wantEpisode: 7},
		{name: "episode-sort-beats-track", tags: map[string]string{"episode_sort": "12", "track": "1"}, wantEpisode: 12},
		{name: "numeric-episode-id", tags: map[string]string{"episode_id": "88"}, wantEpisode: 88},
		{name: "opaque-episode-id", tags: map[string]string{"episode_id": "88abc"}},
		{name: "track-beats-episode-id", tags: map[string]string{"episode_id": "88", "track": "3"}, wantEpisode: 3},
		{name: "zero-track-falls-to-filename", tags: map[string]string{"track": "0"}, path: "Show - 042 - Title.mp3", wantEpisode: 42},
		{name: "date-as-track-is-ignored", tags: map[string]string{"track": "20240301"}},
		{name: "overflowing-track-is-ignored", tags: map[string]string{"track": "99999999999999999999999"}},
		{name: "non-numeric-track", tags: map[string]string{"track": "A1"}},
		{name: "season-number", tags: map[string]string{"season_number": "4"}, wantSeason: 4},
		{name: "season", tags: map[string]string{"season": "4"}, wantSeason: 4},
		{name: "season-out-of-range", tags: map[string]string{"season": "20240"}},
		{name: "tag-season-beats-filename", tags: map[string]string{"season": "4"}, path: "Show - S02E05 - Title.mp3",
			wantSeason: 4, wantEpisode: 5},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := MapHydration(c.tags, c.path)
			if got.EpisodeNumber != c.wantEpisode || got.SeasonNumber != c.wantSeason {
				t.Errorf("episode = %d, season = %d; want %d, %d", got.EpisodeNumber, got.SeasonNumber, c.wantEpisode, c.wantSeason)
			}
		})
	}
}

func TestMapHydrationDescription(t *testing.T) {
	cases := []struct {
		name string
		tags map[string]string
		want string
	}{
		{name: "long-form-beats-short", tags: map[string]string{"description": "Short.", "synopsis": "Long form."}, want: "Long form."},
		{name: "description-beats-comment", tags: map[string]string{"comment": "Encoded by x", "description": "Notes."}, want: "Notes."},
		{name: "comment-last-resort", tags: map[string]string{"comment": "Notes."}, want: "Notes."},
		{name: "subtitle", tags: map[string]string{"subtitle": "A subtitle."}, want: "A subtitle."},
		{name: "line-endings", tags: map[string]string{"description": "One.\r\nTwo.\rThree.\n"}, want: "One.\nTwo.\nThree."},
		{name: "blank", tags: map[string]string{"description": " \r\n "}, want: ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := MapHydration(c.tags, "x.mp3").Description; got != c.want {
				t.Errorf("Description = %q, want %q", got, c.want)
			}
		})
	}
}

func TestMapHydrationShowAndAuthorKeys(t *testing.T) {
	cases := []struct {
		name       string
		tags       map[string]string
		wantShow   string
		wantAuthor string
	}{
		{name: "album", tags: map[string]string{"album": "A"}, wantShow: "A"},
		{name: "show-key", tags: map[string]string{"show": "S"}, wantShow: "S"},
		{name: "album-beats-show", tags: map[string]string{"album": "A", "show": "S"}, wantShow: "A"},
		{name: "album-artist-beats-artist", tags: map[string]string{"album_artist": "Network", "artist": "Host"}, wantAuthor: "Network"},
		{name: "albumartist", tags: map[string]string{"ALBUMARTIST": "Network"}, wantAuthor: "Network"},
		{name: "author", tags: map[string]string{"author": "Writer"}, wantAuthor: "Writer"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := MapHydration(c.tags, "")
			if got.Show != c.wantShow || got.Author != c.wantAuthor {
				t.Errorf("show = %q, author = %q; want %q, %q", got.Show, got.Author, c.wantShow, c.wantAuthor)
			}
		})
	}
}

// TestMapHydrationDeterministicOnCollidingKeys pins the fixed tie-break when
// two tag keys differ only by case or padding: the first non-empty value in
// sorted source-key order wins, whatever order the map iterates in.
func TestMapHydrationDeterministicOnCollidingKeys(t *testing.T) {
	tags := map[string]string{"title": "lower", "TITLE": "upper", " Title ": "padded", "Album": "", "ALBUM": "Show"}
	for i := 0; i < 64; i++ {
		got := MapHydration(tags, "x.mp3")
		if got.Title != "padded" || got.Show != "Show" {
			t.Fatalf("run %d: title = %q, show = %q; want %q, %q", i, got.Title, got.Show, "padded", "Show")
		}
	}
}

func TestParsePublished(t *testing.T) {
	for _, v := range []string{"", "   ", "abcd", "20", "12/25/2023", "0000-01-01", "0000"} {
		if date, year := parsePublished(v); !date.IsZero() || year != 0 {
			t.Errorf("parsePublished(%q) = (%v, %d), want zero", v, date, year)
		}
	}
}

func TestLeadingInt(t *testing.T) {
	for in, want := range map[string]int{"5": 5, " 05 ": 5, "5/12": 5, "": 0, "x5": 0, "-5": 0, "99999999999999999999999": 0} {
		if got := leadingInt(in); got != want {
			t.Errorf("leadingInt(%q) = %d, want %d", in, got, want)
		}
	}
}
