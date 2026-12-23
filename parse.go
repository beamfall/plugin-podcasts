package podcasts

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	sdk "github.com/beamfall/plugin-sdk"
)

// Parser implements sdk.FilenameParser and sdk.MediaFieldParser for local
// episode files. Embedded tags are authoritative: it reuses the tag mapping the
// hydration seam uses (MapHydration), so a tagged title, episode number,
// season, date, show and description win, and the filename and folder only fill
// what the tags do not carry.
type Parser struct{}

var _ sdk.MediaFieldParser = (*Parser)(nil)

// NewParser returns a ready Parser.
func NewParser() *Parser { return &Parser{} }

// Parse derives a best-guess ParsedMedia for one episode file: Title, the
// episode number as Index, the season number as Sequence and the published
// year as Year, each only when known. Class is always "audio" on success. ok
// is false when no title can be recovered (a name that is nothing but an
// episode number or a date), so the host keeps its own default title rather
// than showing a number as one.
func (p *Parser) Parse(path string, probe sdk.ParseProbe) (sdk.ParsedMedia, bool) {
	h := MapHydration(probe.Tags, path)
	if h.Title == "" {
		return sdk.ParsedMedia{}, false
	}
	parsed := sdk.ParsedMedia{
		Class: "audio",
		Title: h.Title,
		Year:  h.PublishedYear,
		Index: h.EpisodeNumber,
	}
	if h.SeasonNumber > 0 {
		parsed.Sequence = strconv.Itoa(h.SeasonNumber)
	}
	return parsed, true
}

// ParseMediaFields implements sdk.MediaFieldParser, returning the declared
// text Media fields ("show" and "description") derived from embedded tags and
// the file path via MapHydration.
func (p *Parser) ParseMediaFields(path string, probe sdk.ParseProbe) []sdk.ParsedTextField {
	h := MapHydration(probe.Tags, path)
	var fields []sdk.ParsedTextField
	if h.Show != "" {
		fields = append(fields, sdk.ParsedTextField{Name: sourceShow, Text: h.Show})
	}
	if h.Description != "" {
		fields = append(fields, sdk.ParsedTextField{Name: sourceDescription, Text: h.Description})
	}
	return fields
}

// pathHints is what a path alone says about an episode file.
type pathHints struct {
	title, show     string
	episode, season int
	date            time.Time
}

// markerKind names the metadata a filename marker carries. A kind is read at
// most once per name: a second date or episode number is title text.
type markerKind uint8

const (
	kindDate markerKind = 1 << iota
	kindEpisode
	kindSeason
)

type marker struct {
	kinds           markerKind
	episode, season int
	date            time.Time
}

// Filename markers. Every pattern runs over the raw name, never a case-folded
// copy: folding can change the byte length of multi-byte case pairs, so
// offsets from a folded copy would mis-slice the name.
var (
	// A full date: 2024-03-01, 2024.03.01, 2024 03 01 or 20240301. The two
	// separators must match and the date must exist (checked in code).
	reDate = regexp.MustCompile(`(\d{4})([-. ]?)(\d{2})([-. ]?)(\d{2})`)
	// Season and episode together: S02E05, "S2 E5", "Season 2 Episode 5",
	// "Season 2, Ep. 5".
	reSeasonEpisode = regexp.MustCompile(`(?i)s(?:eason\s*)?(\d{1,4})\s*[,-]?\s*e(?:p(?:isode)?\.?\s*)?(\d{1,5})`)
	// The serial preset also emits a standalone season before the title.
	reSeasonPrefix = regexp.MustCompile(`(?i)^s(\d{2,4}) - `)
	// A labelled episode number: "Episode 42", "Ep 42", "Ep. 42", "#42".
	reEpisodeLabel = regexp.MustCompile(`(?i)(?:(?:episode|ep\.?)\s*|#\s?)(\d{1,5})`)
	// A segment that is nothing but a number, optionally "E"-prefixed.
	reOrdinalSegment = regexp.MustCompile(`^([eE]?)(\d{1,5})$`)
	// A number opening a segment: punctuated ("42. Title", "42) Title") or
	// zero-padded ("042 Title"). A bare "5 Ways to Win" is title text.
	reOrdinalPrefix = regexp.MustCompile(`^(?:(\d{1,5})\s*[.):]\s+|(0\d{1,4})\s+)`)
	// A folder that names a season, not a show.
	reSeasonFolder = regexp.MustCompile(`(?i)^(?:season|series|s)\s*(\d{1,4})$`)
	reYearFolder   = regexp.MustCompile(`^\d{4}$`)
)

// segmentSeparator divides a name into segments: "Show - 042 - Title".
const segmentSeparator = " - "

// parsePath reads the filename and folder. knownShow is the tagged show, when
// there is one: like the folder name, it is dropped from the front of the
// filename so "Show - Title.mp3" inside "Show/" yields the title alone.
//
// The filename is read as optional show text, a run of markers (date, season
// and episode, episode number), then the title. Text before the markers is the
// show only when a title follows them; otherwise it is the title. The show
// falls back to the folder, skipping a season or year folder.
func parsePath(path, knownShow string) pathHints {
	folder, folderSeason := folderHints(path)

	h := parseStem(fileStem(path), knownShow, folder)
	h.title = cleanText(h.title)
	h.show = cleanText(h.show)
	if h.show == "" {
		h.show = folder
	}
	if h.season == 0 {
		h.season = folderSeason
	}
	return h
}

// parseStem splits a normalized filename stem into show, markers and title.
// shows are the names already known for the show (tag, folder): a segment
// that only repeats one is dropped, and what the name then puts before its
// markers is title text, not a second show.
func parseStem(stem string, shows ...string) pathHints {
	var h pathHints
	var used markerKind
	text, showKnown := stripShowPrefix(stem, shows...)
	for {
		start, end, m, ok := nextMarker(text, used)
		if !ok {
			h.title = text
			return h
		}
		lead := trimTrailingSeparators(text[:start])
		used = h.apply(m, used)
		rest := trimLeadingSeparators(text[end:])
		// Markers that follow directly belong to the same run:
		// "2024-03-01 - 042 - Title".
		for {
			nextStart, nextEnd, next, found := nextMarker(rest, used)
			if !found || nextStart != 0 {
				break
			}
			used = h.apply(next, used)
			rest = trimLeadingSeparators(rest[nextEnd:])
		}
		switch {
		case lead != "" && rest == "":
			// "Episode Title - 2024-03-01": nothing follows, so the text
			// before the markers is the title.
			h.title = lead
			return h
		case lead != "" && showKnown:
			h.title = lead + segmentSeparator + h.peelTrailingMarkers(rest, used)
			return h
		case lead != "":
			h.show = lead
			h.title = h.peelTrailingMarkers(rest, used)
			return h
		case rest == "":
			return h
		}
		// The name opened with markers ("2024-03-01 Show - 042 - Title"):
		// read what follows the same way.
		text = rest
		if !showKnown {
			text, showKnown = stripShowPrefix(rest, shows...)
		}
	}
}

// peelTrailingMarkers reads markers that close the title
// ("Show - 042 - Title - 2024-03-01"). A marker with text after it stays in
// the title.
func (h *pathHints) peelTrailingMarkers(title string, used markerKind) string {
	for {
		start, end, m, ok := nextMarker(title, used)
		if !ok || trimLeadingSeparators(title[end:]) != "" {
			return title
		}
		before := trimTrailingSeparators(title[:start])
		if before == "" {
			return title
		}
		used = h.apply(m, used)
		title = before
	}
}

func (h *pathHints) apply(m marker, used markerKind) markerKind {
	if m.kinds&kindDate != 0 {
		h.date = m.date
	}
	if m.kinds&kindEpisode != 0 {
		h.episode = m.episode
	}
	if m.kinds&kindSeason != 0 {
		h.season = m.season
	}
	return used | m.kinds
}

// nextMarker finds the earliest marker in text whose kind is still unread. On
// a tie the more specific marker wins (date, season and episode, labelled
// episode, bare number).
func nextMarker(text string, used markerKind) (start, end int, m marker, ok bool) {
	consider := func(candidateStart, candidateEnd int, candidate marker) {
		if ok && candidateStart >= start {
			return
		}
		start, end, m, ok = candidateStart, candidateEnd, candidate, true
	}
	if used&kindDate == 0 {
		if loc, date := findDate(text); loc != nil {
			consider(loc[0], loc[1], marker{kinds: kindDate, date: date})
		}
	}
	if used&(kindEpisode|kindSeason) == 0 {
		if loc := firstBounded(reSeasonEpisode, text, nil); loc != nil {
			consider(loc[0], loc[1], marker{
				kinds:   kindEpisode | kindSeason,
				season:  atoi(text[loc[2]:loc[3]]),
				episode: atoi(text[loc[4]:loc[5]]),
			})
		}
	}
	if used&kindSeason == 0 {
		if match := reSeasonPrefix.FindStringSubmatch(text); match != nil {
			if season := atoi(match[1]); season > 0 {
				consider(0, len(match[0]), marker{kinds: kindSeason, season: season})
			}
		}
	}
	if used&kindEpisode == 0 {
		// A labelled number counts only at a segment edge: "Ep 42 - Title" and
		// "Show #42 - Title" carry an episode number, "Why Episode 9 Failed"
		// is a title.
		atSegmentEdge := func(loc []int) bool {
			return loc[0] == 0 || strings.HasSuffix(text[:loc[0]], segmentSeparator) ||
				strings.HasPrefix(text[loc[1]:], segmentSeparator) || strings.HasPrefix(text[loc[1]:], ": ")
		}
		if loc := firstBounded(reEpisodeLabel, text, atSegmentEdge); loc != nil {
			consider(loc[0], loc[1], marker{kinds: kindEpisode, episode: atoi(text[loc[2]:loc[3]])})
		}
		if ordinalStart, ordinalEnd, n, found := findOrdinal(text); found {
			consider(ordinalStart, ordinalEnd, marker{kinds: kindEpisode, episode: n})
		}
	}
	return start, end, m, ok
}

// findDate returns the first full, real calendar date in text.
func findDate(text string) ([]int, time.Time) {
	var date time.Time
	loc := firstBounded(reDate, text, func(loc []int) bool {
		if text[loc[4]:loc[5]] != text[loc[8]:loc[9]] {
			return false
		}
		year, month, day := atoi(text[loc[2]:loc[3]]), atoi(text[loc[6]:loc[7]]), atoi(text[loc[10]:loc[11]])
		if year < 1900 || year > 2100 {
			return false
		}
		candidate := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
		if candidate.Year() != year || int(candidate.Month()) != month || candidate.Day() != day {
			return false
		}
		date = candidate
		return true
	})
	return loc, date
}

// findOrdinal finds a bare episode number: a segment that is only a number, or
// a punctuated or zero-padded number opening a segment. A number that closes
// the name counts only when it is zero-padded or "E"-prefixed, so
// "Apollo - 11" keeps its title.
func findOrdinal(text string) (start, end, n int, ok bool) {
	segments := strings.Split(text, segmentSeparator)
	offset := 0
	for i, segment := range segments {
		trimmed := strings.TrimLeft(segment, " ")
		segmentStart := offset + len(segment) - len(trimmed)
		trimmed = strings.TrimRight(trimmed, " ")
		offset += len(segment) + len(segmentSeparator)

		if match := reOrdinalSegment.FindStringSubmatch(trimmed); match != nil {
			labelled := match[1] != ""
			padded := len(match[2]) > 1 && match[2][0] == '0'
			closesName := i > 0 && i == len(segments)-1
			if labelled || padded || !closesName {
				return segmentStart, segmentStart + len(trimmed), atoi(match[2]), true
			}
			continue
		}
		if match := reOrdinalPrefix.FindStringSubmatch(trimmed); match != nil {
			// Exactly one of the two alternatives captured the digits.
			return segmentStart, segmentStart + len(match[0]), atoi(match[1] + match[2]), true
		}
	}
	return 0, 0, 0, false
}

// firstBounded returns the first match of re in s that stands alone as a token
// and, when valid is set, satisfies it.
func firstBounded(re *regexp.Regexp, s string, valid func(loc []int) bool) []int {
	for _, loc := range re.FindAllStringSubmatchIndex(s, -1) {
		if isToken(s, loc[0], loc[1]) && (valid == nil || valid(loc)) {
			return loc
		}
	}
	return nil
}

// isToken reports whether s[start:end] is not part of a longer word or
// number: no letter or digit touches it, and no decimal part follows it
// ("Ep 4.5" is not episode 4).
func isToken(s string, start, end int) bool {
	if start > 0 {
		if r, _ := utf8.DecodeLastRuneInString(s[:start]); isWordRune(r) {
			return false
		}
	}
	if end >= len(s) {
		return true
	}
	r, size := utf8.DecodeRuneInString(s[end:])
	if isWordRune(r) {
		return false
	}
	if (r == '.' || r == ',') && end+size < len(s) && s[end+size] >= '0' && s[end+size] <= '9' {
		return false
	}
	return true
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r)
}

// hasWordRune reports whether s carries a letter or number: the signal that a
// residue is a real (possibly non-Latin) name rather than leftover punctuation.
func hasWordRune(s string) bool {
	return strings.ContainsFunc(s, isWordRune)
}

// Separator runes that may sit between a marker and the text around it.
const (
	leadingSeparators  = " -–—:,)]"
	trailingSeparators = " -–—:,(["
)

// trimLeadingSeparators drops the separators a marker leaves in front of the
// text that follows it, including a sentence stop ("Episode 42. Title").
func trimLeadingSeparators(s string) string {
	for {
		trimmed := strings.TrimLeft(s, leadingSeparators)
		if trimmed == "." || strings.HasPrefix(trimmed, ". ") {
			trimmed = trimmed[1:]
		}
		if trimmed == s {
			return s
		}
		s = trimmed
	}
}

func trimTrailingSeparators(s string) string {
	return strings.TrimRight(s, trailingSeparators)
}

// cleanText finishes a derived title or show: no dangling separator at either
// end, and nothing at all when only punctuation is left.
func cleanText(s string) string {
	s = strings.Trim(s, " -–—:,")
	if !hasWordRune(s) {
		return ""
	}
	return s
}

// fileStem returns the filename without its extension, with the separators
// downloaders substitute for spaces read back as spaces.
func fileStem(path string) string {
	base := filepath.Base(path)
	if !usablePathComponent(base) {
		return ""
	}
	if ext := filepath.Ext(base); isMediaExtension(ext) {
		base = strings.TrimSuffix(base, ext)
	}
	return normalizeName(base, true)
}

// isMediaExtension reports whether ext looks like a file extension (".mp3",
// ".opus") rather than the tail of a dotted title ("Mr. Smith").
func isMediaExtension(ext string) bool {
	if len(ext) < 2 || len(ext) > 6 {
		return false
	}
	for i := 1; i < len(ext); i++ {
		c := ext[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') {
			return false
		}
	}
	return true
}

// normalizeName reads underscores as spaces, collapses whitespace, and spells
// en and em dash separators as " - ". With dotted set, a name that has no
// other word separator reads its dots as spaces ("Show.Name.S02E05.Title").
func normalizeName(name string, dotted bool) string {
	name = strings.ReplaceAll(name, "_", " ")
	if dotted && !strings.ContainsFunc(name, unicode.IsSpace) {
		name = strings.ReplaceAll(name, ".", " ")
	}
	name = strings.Join(strings.Fields(name), " ")
	name = strings.ReplaceAll(name, " – ", segmentSeparator)
	name = strings.ReplaceAll(name, " — ", segmentSeparator)
	return strings.Trim(name, " -–—")
}

// stripShowPrefix drops a leading segment that only repeats a known show
// name, and reports whether it did.
func stripShowPrefix(stem string, shows ...string) (string, bool) {
	first, rest, found := strings.Cut(stem, segmentSeparator)
	if !found {
		return stem, false
	}
	for _, show := range shows {
		if show != "" && strings.EqualFold(first, normalizeName(show, false)) {
			return trimLeadingSeparators(rest), true
		}
	}
	return stem, false
}

// folderHints returns the show a file's folder names, and the season when the
// file sits in a season folder ("Show/Season 2/05 - Title.mp3"). A season or
// year folder is skipped in favour of its parent.
func folderHints(path string) (show string, season int) {
	dir := filepath.Dir(filepath.Clean(path))
	name := filepath.Base(dir)
	normalized := normalizeName(name, false)
	if match := reSeasonFolder.FindStringSubmatch(normalized); match != nil {
		season = boundedOrdinal(atoi(match[1]), maxSeasonNumber)
		name = filepath.Base(filepath.Dir(dir))
	} else if year := atoi(normalized); reYearFolder.MatchString(normalized) && year >= 1900 && year <= 2100 {
		name = filepath.Base(filepath.Dir(dir))
	}
	if !usablePathComponent(name) {
		return "", season
	}
	show = cleanText(normalizeName(name, false))
	for _, generic := range genericFolders {
		if strings.EqualFold(show, generic) {
			return "", season
		}
	}
	return show, season
}

// genericFolders are folder names that say where podcasts are kept, not which
// show a file belongs to: the usual names of a library root. Calling a show
// "Podcasts" would group every loose file under one false show.
var genericFolders = []string{"podcasts", "podcast", "episodes", "downloads"}

// usablePathComponent reports whether a path element names something, rather
// than standing for the root or a relative step.
func usablePathComponent(value string) bool {
	return value != "" && value != "." && value != ".." && value != string(filepath.Separator)
}

// atoi parses a short run of digits a pattern already matched.
func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
