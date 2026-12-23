package podcasts

import sdk "github.com/beamfall/plugin-sdk"

// fileManagementSpec declares how Podcast Libraries organize downloaded
// episodes under per-show container directories, match transcript/chapter/art
// stem sidecars, write back podcast audio tags, and flag disk hygiene issues.
func fileManagementSpec() *sdk.FileManagementSpec {
	// The SDK accepts literal fallbacks only. Keep local and feed sources
	// separate so a file carrying both names gets a single show directory.
	const (
		local  = `{media.show}/`
		feed   = `{rel.episode.title}/`
		dated  = `[{media.date|iso} - ]{title}.{ext}`
		serial = `[Season {media.season|pad:2}/][S{media.season|pad:2} - ][E{media.episode-number|pad:2} - ]{title}.{ext}`
	)
	return &sdk.FileManagementSpec{
		StorageBacked:  true,
		FolderUnitMode: "container-dir",
		Presets: []sdk.NamingPresetSpec{
			{
				ID:          "date-ordered",
				DisplayName: sdk.LocaleString{"en": "Local show / Date - Title", "fr": "Émission locale / Date - Titre"},
				Template:    local + dated,
				Default:     true,
			},
			{
				ID:          "serial-season-episode",
				DisplayName: sdk.LocaleString{"en": "Local show / Season / Episode", "fr": "Émission locale / Saison / Épisode"},
				Template:    local + serial,
			},
			{
				ID:          "feed-date-ordered",
				DisplayName: sdk.LocaleString{"en": "Feed show / Date - Title", "fr": "Émission du flux / Date - Titre"},
				Template:    feed + dated,
			},
			{
				ID:          "feed-serial-season-episode",
				DisplayName: sdk.LocaleString{"en": "Feed show / Season / Episode", "fr": "Émission du flux / Saison / Épisode"},
				Template:    feed + serial,
			},
		},
		CompanionSidecars: []sdk.CompanionSidecarSpec{
			{
				Kind:            "caption",
				MatchMode:       "stem-exact",
				Extensions:      []string{"vtt", "srt", "txt"},
				RenameWithMedia: true,
			},
			{
				Kind:            "caption",
				MatchMode:       "stem-dot",
				Extensions:      []string{"vtt", "srt"},
				RenameWithMedia: true,
			},
			{
				Kind:            "metadata",
				MatchMode:       "stem-exact",
				Extensions:      []string{"json"},
				RenameWithMedia: true,
			},
			{
				Kind:            "artwork",
				MatchMode:       "stem-exact",
				Extensions:      []string{"jpg", "jpeg", "png", "webp"},
				RenameWithMedia: true,
			},
		},
		TagWriteback: &sdk.TagWritebackSpec{
			Formats:          []string{"id3v2", "vorbis", "mp4"},
			EmbedArtworkSlot: "poster",
			FieldMappings: []sdk.TagFieldMappingSpec{
				{
					// Hydration reads the album first, so a corrected local
					// show replaces it too. Listed first: a feed-backed
					// episode's container title below wins the same tag.
					Source:     "media.show",
					FormatKeys: map[string]string{"id3v2": "TALB", "vorbis": "ALBUM", "mp4": "©alb"},
					MultiValue: "first",
					Writable:   true,
				},
				{
					// Feed-backed episodes carry their show name on the
					// container relation (rel.episode.title); map it to the
					// canonical album tag so players group episodes by show.
					Source: "rel.episode.title",
					FormatKeys: map[string]string{
						"id3v2":  "TALB",
						"vorbis": "ALBUM",
						"mp4":    "©alb",
					},
					MultiValue: "first",
					Writable:   true,
				},
				{
					// Local-file episodes without a show container carry the
					// show name on media.show; write to distinct show frames so
					// it does not collide with rel.episode.title while still
					// round-tripping through MapHydration ("album", "show").
					Source: "media.show",
					FormatKeys: map[string]string{
						"id3v2":  "TXXX:SHOW",
						"vorbis": "SHOW",
						"mp4":    "tvsh",
					},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source: "title",
					FormatKeys: map[string]string{
						"id3v2":  "TIT2",
						"vorbis": "TITLE",
						"mp4":    "©nam",
					},
					MultiValue: "first",
					Writable:   true,
				},
				{
					// Older downloads carry description frames that outrank
					// TDES; synopsis outranks them all. Listed first so TDES
					// wins a tag readback.
					Source:     "media.description",
					FormatKeys: map[string]string{"id3v2": "TXXX:synopsis"},
					MultiValue: "first",
					Writable:   true,
				},
				{
					// Episode show notes (media.description; built-in summary
					// is not a filetemplate token yet), in the long-form tags
					// hydration prefers over older short descriptions.
					Source: "media.description",
					FormatKeys: map[string]string{
						"id3v2":  "TDES",
						"vorbis": "SYNOPSIS",
						"mp4":    "ldes",
					},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source: "media.guid",
					FormatKeys: map[string]string{
						"id3v2":  "TGID",
						"vorbis": "PODCASTID",
						"mp4":    "----:com.apple.iTunes:PODCASTID",
					},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source: "media.date",
					FormatKeys: map[string]string{
						"id3v2":  "TDRL",
						"vorbis": "DATE",
						"mp4":    "©day",
					},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source: "media.season",
					FormatKeys: map[string]string{
						"id3v2":  "TXXX:SEASON",
						"vorbis": "SEASONNUMBER",
						"mp4":    "tvsn",
					},
					MultiValue: "first",
					Writable:   true,
				},
				{
					Source: "media.episode-number",
					FormatKeys: map[string]string{
						"id3v2":  "TRCK",
						"vorbis": "EPISODENUMBER",
						"mp4":    "tves",
					},
					MultiValue: "first",
					Writable:   true,
				},
			},
		},
		HygieneRules: &sdk.DiskHygieneSpec{
			JunkGlobs:             []string{".DS_Store", "Thumbs.db", "desktop.ini", "*.tmp", "*.part"},
			FlagUnmatchedSidecars: true,
		},
	}
}
