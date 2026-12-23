package podcasts

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

// HydratedField is the declared flag Media field a host sets once a local
// episode's metadata has been hydrated. It is the single source of truth for
// the marker name, so the writer and the stale-set reader cannot drift.
const HydratedField = "podcasts-hydrated"

// Hydration provenance values, recorded per member in Hydration.Sources.
const (
	// HydrationSourceTag marks a member read from an embedded tag.
	HydrationSourceTag = "tag"
	// HydrationSourcePath marks a member inferred from the filename or folder.
	HydrationSourcePath = "path"
)

// Hydration source keys: the declared field each Hydration member lands in.
const (
	sourceTitle       = "title"
	sourceShow        = "show"
	sourceAuthor      = "author"
	sourceEpisode     = "episode-number"
	sourceSeason      = "season"
	sourceDate        = "date"
	sourceDescription = "description"
)

// Ordinal bounds. A tag or filename number outside them is not an episode or
// season number (a date written as a track number, a build counter).
const (
	maxEpisodeNumber = 99999
	maxSeasonNumber  = 9999
)

// Hydration is the neutral intent a local episode file maps to. Every member
// is best-effort: an absent value leaves it zero, and a host writes only the
// members that are present. It names no store or host types, so the mapping
// stays a pure function of the tags and the path string.
type Hydration struct {
	// Title is the episode title.
	Title string
	// Show is the name of the show the episode belongs to.
	Show string
	// Author is the show's author or publisher as tagged.
	Author string
	// EpisodeNumber and SeasonNumber are the ordinals; zero means unknown.
	EpisodeNumber int
	SeasonNumber  int
	// Published is the publication date in UTC, zero when no full date is
	// known. PublishedYear is its year, or the year alone when that is all
	// the file carries.
	Published     time.Time
	PublishedYear int
	// Description is the episode description or show notes.
	Description string
	// Sources records where each present member came from, keyed by the
	// declared field it lands in ("title", "show", "author", "episode-number",
	// "season", "date", "description"): HydrationSourceTag or
	// HydrationSourcePath. It is nil when nothing was mapped.
	Sources map[string]string
}

// Empty reports whether the tags and the path produced nothing worth writing.
func (h Hydration) Empty() bool {
	return h.Title == "" && h.Show == "" && h.Author == "" &&
		h.EpisodeNumber == 0 && h.SeasonNumber == 0 &&
		h.Published.IsZero() && h.PublishedYear == 0 && h.Description == ""
}

// MapHydration maps a local episode file to its Hydration. Tag keys are
// matched case-insensitively across the ID3, Vorbis and MP4 spellings FFmpeg
// surfaces. An embedded tag always wins; a member the tags do not carry falls
// back to the filename and then the folder (see parsePath), and Sources says
// which. It reads neither the filesystem nor the network.
func MapHydration(tags map[string]string, path string) Hydration {
	lookup := normalizeTags(tags)
	h := Hydration{Sources: map[string]string{}}

	h.setText(&h.Title, sourceTitle, firstTagValue(lookup, "title"), HydrationSourceTag)
	h.setText(&h.Show, sourceShow, firstTagValue(lookup, "album", "show"), HydrationSourceTag)
	h.setText(&h.Author, sourceAuthor, firstTagValue(lookup, "album_artist", "albumartist", "artist", "author"), HydrationSourceTag)
	h.setNumber(&h.EpisodeNumber, sourceEpisode, tagEpisodeNumber(lookup), HydrationSourceTag)
	h.setNumber(&h.SeasonNumber, sourceSeason, boundedOrdinal(leadingInt(firstTagValue(lookup, "season_number", "seasonnumber", "season")), maxSeasonNumber), HydrationSourceTag)
	// The long form first: MP4 files carry a truncated "description" beside
	// the full "synopsis". A free-form comment is the last resort.
	h.setText(&h.Description, sourceDescription, cleanDescription(firstTagValue(lookup,
		"synopsis", "longdesc", "ldes", "description", "podcastdesc", "tdes", "summary", "subtitle", "tit3", "comment", "comment-eng")), HydrationSourceTag)
	if date, year := parsePublished(firstTagValue(lookup, "date", "tdrl", "release_date", "releasedate", "originaldate", "year")); year != 0 {
		h.Published, h.PublishedYear = date, year
		h.Sources[sourceDate] = HydrationSourceTag
	}

	hints := parsePath(path, h.Show)
	h.setText(&h.Title, sourceTitle, hints.title, HydrationSourcePath)
	h.setText(&h.Show, sourceShow, hints.show, HydrationSourcePath)
	h.setNumber(&h.EpisodeNumber, sourceEpisode, hints.episode, HydrationSourcePath)
	h.setNumber(&h.SeasonNumber, sourceSeason, hints.season, HydrationSourcePath)
	// A filename date fills a missing date, and completes a tagged bare year
	// it agrees with; it never contradicts the tag.
	if !hints.date.IsZero() && h.Published.IsZero() && (h.PublishedYear == 0 || h.PublishedYear == hints.date.Year()) {
		h.Published, h.PublishedYear = hints.date, hints.date.Year()
		h.Sources[sourceDate] = HydrationSourcePath
	}

	if len(h.Sources) == 0 {
		h.Sources = nil
	}
	return h
}

// setText fills an unset text member and records its source.
func (h *Hydration) setText(member *string, key, value, source string) {
	if *member != "" || value == "" {
		return
	}
	*member = value
	h.Sources[key] = source
}

// setNumber fills an unset ordinal member and records its source.
func (h *Hydration) setNumber(member *int, key string, value int, source string) {
	if *member != 0 || value <= 0 {
		return
	}
	*member = value
	h.Sources[key] = source
}

// tagEpisodeNumber reads the episode ordinal: the MP4 episode sort number, the
// track number ("5" or "5/12"), or an episode id that is nothing but a number.
func tagEpisodeNumber(lookup map[string]string) int {
	for _, key := range []string{"episode_sort", "episodenumber", "track", "tracknumber"} {
		if n := boundedOrdinal(leadingInt(lookup[key]), maxEpisodeNumber); n > 0 {
			return n
		}
	}
	if id := lookup["episode_id"]; isDigits(id) {
		return boundedOrdinal(leadingInt(id), maxEpisodeNumber)
	}
	return 0
}

// boundedOrdinal returns n when it is a plausible ordinal, else zero.
func boundedOrdinal(n, limit int) int {
	if n < 1 || n > limit {
		return 0
	}
	return n
}

func isDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// cleanDescription normalizes line endings; the text is otherwise kept as
// tagged.
func cleanDescription(v string) string {
	v = strings.ReplaceAll(v, "\r\n", "\n")
	v = strings.ReplaceAll(v, "\r", "\n")
	return strings.TrimSpace(v)
}

// publishedLayouts are the date spellings taggers and FFmpeg emit, most
// specific first. The last three carry no time of day.
var publishedLayouts = []string{
	time.RFC3339,
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05",
	time.RFC1123Z,
	time.RFC1123,
	"2006-01-02",
	"2006-01",
	"2006",
}

// parsePublished parses a date tag into a UTC date and its year. A bare year
// yields a zero date and the year. A longer value falls back to its leading
// date, then its leading year ("2019-00-00", "2019 (remaster)"). It returns
// (zero, 0) when no year can be read.
func parsePublished(v string) (time.Time, int) {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}, 0
	}
	for _, layout := range publishedLayouts {
		t, err := time.Parse(layout, v)
		if err != nil {
			continue
		}
		t = t.UTC()
		if t.Year() < 1 {
			return time.Time{}, 0
		}
		if layout == "2006" {
			return time.Time{}, t.Year()
		}
		return t, t.Year()
	}
	if len(v) >= 10 {
		if t, err := time.Parse("2006-01-02", v[:10]); err == nil && t.Year() >= 1 {
			return t.UTC(), t.Year()
		}
	}
	if len(v) >= 4 && isDigits(v[:4]) {
		if year, err := strconv.Atoi(v[:4]); err == nil && year > 0 {
			return time.Time{}, year
		}
	}
	return time.Time{}, 0
}

// normalizeTags lower-cases keys and trims values so lookups are spelling- and
// case-insensitive. When two source keys collide after normalization the first
// non-empty value in sorted source-key order wins: a fixed rule rather than
// map iteration order, so MapHydration (and Parser.Parse through it) stays
// deterministic for the same tags, the sdk.FilenameParser contract.
func normalizeTags(tags map[string]string) map[string]string {
	keys := make([]string, 0, len(tags))
	for k := range tags {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(map[string]string, len(tags))
	for _, k := range keys {
		key := strings.ToLower(strings.TrimSpace(k))
		val := strings.TrimSpace(tags[k])
		if key == "" || val == "" {
			continue
		}
		if _, ok := out[key]; !ok {
			out[key] = val
		}
	}
	return out
}

// firstTagValue returns the first present value among the candidate keys
// (already normalized to lowercase).
func firstTagValue(lookup map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := lookup[k]; v != "" {
			return v
		}
	}
	return ""
}

// leadingInt parses the leading integer of a tag like "5", "5/12" or "05". It
// returns 0 when the value has no leading digits or overflows.
func leadingInt(v string) int {
	v = strings.TrimSpace(v)
	end := 0
	for end < len(v) && v[end] >= '0' && v[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0
	}
	n, err := strconv.Atoi(v[:end])
	if err != nil {
		return 0
	}
	return n
}
