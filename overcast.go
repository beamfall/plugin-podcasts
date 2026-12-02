package podcasts

import (
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// Sentinel errors distinguishing Overcast OPML state failure paths. Callers
// can use errors.Is to tell a missing feed URL from a malformed attribute.
var (
	// ErrOvercastMissingFeedURL is returned when an item outline carries a
	// guid but no enclosing xmlUrl was found to scope it to a feed.
	ErrOvercastMissingFeedURL = errors.New("overcast: item guid has no enclosing feed URL")
	// ErrOvercastInvalidPlayed is returned when a played attribute is present
	// but not a recognized boolean value.
	ErrOvercastInvalidPlayed = errors.New("overcast: invalid played attribute")
	// ErrOvercastInvalidProgress is returned when a progress attribute is
	// present but not a parseable float.
	ErrOvercastInvalidProgress = errors.New("overcast: invalid progress attribute")
	// ErrOvercastInvalidStarred is returned when a starred attribute is
	// present but not a recognized boolean value.
	ErrOvercastInvalidStarred = errors.New("overcast: invalid starred attribute")
)

// ParseOvercastState reads Overcast's extended OPML state and returns
// feed-scoped item state rows.
func ParseOvercastState(r io.Reader) ([]ItemState, error) {
	raw, err := decodeOPMLDocument(r)
	if err != nil {
		return nil, err
	}
	var states []ItemState
	for _, outline := range raw.Body.Outlines {
		if err := collectState(outline, "", &states); err != nil {
			return nil, err
		}
	}
	return states, nil
}

func collectState(in opmlOutline, feedURL string, states *[]ItemState) error {
	// A blank xmlUrl names no feed: keep the enclosing one, as the streaming
	// importer (streamOPMLFile) does.
	if strings.TrimSpace(in.XMLURL) != "" {
		parsed, err := readSafeFeedURL(strings.TrimSpace(in.XMLURL))
		if err != nil {
			return err
		}
		feedURL = parsed
	}
	guid := strings.TrimSpace(in.GUID)
	if guid != "" {
		if feedURL == "" {
			return ErrOvercastMissingFeedURL
		}
		state := ItemState{FeedURL: feedURL, GUID: guid}
		if played, ok := parseBoolAttr(in.Played); ok {
			state.Played = played
		} else if strings.TrimSpace(in.Played) != "" {
			return ErrOvercastInvalidPlayed
		}
		progress, present, err := parseProgressAttr(in.Progress)
		if err != nil {
			return err
		}
		state.Progress, state.HasProgress = progress, present
		if starred, ok := parseBoolAttr(in.Starred); ok {
			state.Starred = starred
		} else if strings.TrimSpace(in.Starred) != "" {
			return ErrOvercastInvalidStarred
		}
		*states = append(*states, state)
	}
	for _, child := range in.Outlines {
		if err := collectState(child, feedURL, states); err != nil {
			return err
		}
	}
	return nil
}

func parseBoolAttr(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "yes", "1":
		return true, true
	case "false", "no", "0":
		return false, true
	default:
		return false, false
	}
}

// parseProgressAttr distinguishes malformed syntax from absent progress. A NaN
// or a value outside [0, 1], including float overflow, counts as absent.
func parseProgressAttr(raw string) (float64, bool, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false, nil
	}
	value, err := strconv.ParseFloat(raw, 64)
	if errors.Is(err, strconv.ErrRange) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("%w: %w", ErrOvercastInvalidProgress, err)
	}
	if math.IsNaN(value) || value < 0 || value > 1 {
		return 0, false, nil
	}
	return value, true, nil
}
