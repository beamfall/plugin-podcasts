package podcasts

import (
	"net/url"
	"strings"
)

// Seed hints (CORE-2964). Feed clients write the feed an episode came from
// and the episode's feed GUID into the file: ID3 WFED and TGID, MP4 purl and
// egid; tag writeback stores it as PODCASTID in MP4 and Vorbis. A host seeding a library from a folder of earlier downloads reads
// them to match each file to its feed entry before any poll. The feed URL may
// embed private-feed credentials, so a host must never log it.

var (
	seedFeedURLTags   = []string{"wfed", "purl", "podcast_url"}
	seedEntryGUIDTags = []string{"tgid", "egid", "episode_guid", "podcastid"}
)

// SeedFeedURLTags lists the tag keys, lowercased, that may carry the feed URL.
func SeedFeedURLTags() []string { return append([]string(nil), seedFeedURLTags...) }

// SeedEntryGUIDTags lists the tag keys, lowercased, that may carry the
// episode's feed GUID.
func SeedEntryGUIDTags() []string { return append([]string(nil), seedEntryGUIDTags...) }

// SeedHint is what a local file says about its feed. Either member may be
// empty.
type SeedHint struct {
	// FeedURL is the tagged feed address: an absolute http or https URL.
	FeedURL string
	// EntryGUID is the tagged episode GUID, exactly as tagged.
	EntryGUID string
}

// MapSeedHint reads a file's seed hint from its tags. Keys match
// case-insensitively. A feed URL that is not an absolute http or https URL is
// dropped. It reads neither the filesystem nor the network.
func MapSeedHint(tags map[string]string) SeedHint {
	lookup := normalizeTags(tags)
	hint := SeedHint{EntryGUID: firstTagValue(lookup, seedEntryGUIDTags...)}
	if raw := firstTagValue(lookup, seedFeedURLTags...); raw != "" {
		if parsed, err := url.Parse(raw); err == nil && parsed.Host != "" &&
			(strings.EqualFold(parsed.Scheme, "http") || strings.EqualFold(parsed.Scheme, "https")) {
			hint.FeedURL = raw
		}
	}
	return hint
}
