// Package podcasts is the first-party Podcast Domain Plugin bundle: a pure
// declarative contribution — Entity Kinds, a home Layout, and declarative
// scrapers. The plugin's full scope is a podcast archive (downloaded-only
// Media, Subscription vs Follow, the Play Queue); this bundle is the
// declarative slice the plugin contract supports today, following the same
// shape as the audio plugin.
//
// Shape: a show is a container with ordered children (publication order);
// episodes are Media ("Episode" is a display label, never a schema name). People (hosts, guests) are one person-archetype kind, with
// hosting/guesting expressed as relations-with-attributes, and topics are a
// flat category kind.
package podcasts

import sdk "github.com/beamfall/plugin-sdk"

// OPMLImporterID is the podcasts plugin's OPML Migration Wizard importer
// slug — the (Bundle().ID, OPMLImporterID) pair core's migrationSourceResolver
// dispatches on.
const OPMLImporterID = "opml"

// OvercastImporterID is the podcasts plugin's Overcast extended-OPML
// Migration Wizard importer slug.
const OvercastImporterID = "overcast"

// AntennaPodImporterID is the podcasts plugin's AntennaPod DB-export
// Migration Wizard importer slug.
const AntennaPodImporterID = "antennapod"

// podcastLibraryIcon is the default Library icon and LibraryType icon for
// podcasts (a broadcast glyph rather than the audio default music note).
const podcastLibraryIcon = "broadcast"

// bundleVersion is the bundle's declared version; the directory User-Agent
// carries it too.
const bundleVersion = "0.1.4"

// PluginID is the podcasts plugin's bundle ID: the key a host registers this
// plugin's parser and hydration mapping under.
const PluginID = "podcasts"

// Bundle returns the Podcast plugin's declarative contribution.
func Bundle() sdk.Bundle {
	return sdk.Bundle{
		ID:             PluginID,
		Version:        bundleVersion,
		SDKFloor:       "0.7.1",
		SDKCeiling:     "0.7.1",
		PlayerSpecs:    playerSpecs(),
		FileManagement: fileManagementSpec(),
		Calendar: &sdk.CalendarSpec{
			Enabled:          true,
			DateFields:       []string{"date", "release-date"},
			GroupByContainer: true,
			ArtworkSlot:      "square",
			CardStyle:        "episode",
			Label:            sdk.L("New Episodes"),
		},
		DisplayName:  sdk.LocaleString{"en": "Podcasts", "fr": "Balados"},
		MediaLabel:   sdk.LocaleString{"en": "Episode", "fr": "Épisode"},
		MediaClasses: []string{"audio"},
		MediaSubtitle: []sdk.LocaleString{
			sdk.L("{show}"),
			sdk.L("S{sequence}"),
			{"en": "E{index}", "fr": "É{index}"},
		},
		// A podcast Library shows a broadcast glyph, not the audio default
		// (a music note).
		LibraryDefaults: sdk.LibraryDefaults{Icon: podcastLibraryIcon},
		LibraryTypes: []sdk.LibraryTypeSpec{
			{
				ID:          podcastsLibraryTypeID,
				DisplayName: sdk.LocaleString{"en": "Podcasts", "fr": "Balados"},
				Description: sdk.LocaleString{
					"en": "Shows you follow by feed, with new episodes downloaded.",
					"fr": "Des émissions suivies par flux, nouveaux épisodes téléchargés.",
				},
				Icon:  podcastLibraryIcon,
				Group: sdk.LibraryGroupRemote,
				Setup: sdk.LibrarySetupSpec{
					Kind:        sdk.LibrarySetupFeed,
					Folders:     sdk.LibraryFolderRange{Min: 0, Max: 1},
					FolderLabel: sdk.LocaleString{"en": "Save episodes in", "fr": "Enregistrer les épisodes dans"},
					FolderHelp: sdk.LocaleString{
						"en": "Optional. Leave empty and the server keeps episodes in its own folder.",
						"fr": "Facultatif. Laissez vide et le serveur garde les épisodes dans son propre dossier.",
					},
					Fields: []sdk.LibrarySetupField{
						{
							Name:  "feeds",
							Type:  sdk.SetupFieldURLList,
							Label: sdk.LocaleString{"en": "Feeds", "fr": "Flux"},
							Description: sdk.LocaleString{
								"en": "Paste a feed's address, or search by name. You can follow more later.",
								"fr": "Collez l'adresse d'un flux ou cherchez par nom. Vous pourrez en suivre d'autres plus tard.",
							},
							MaxItems: 100,
							Search:   "itunes-directory",
						},
						{
							Name:       podcastIndexKeyField,
							Type:       sdk.SetupFieldSecret,
							Label:      sdk.LocaleString{"en": "Podcast Index API key", "fr": "Clé d'API Podcast Index"},
							Advanced:   true,
							Secret:     true,
							Credential: podcastIndexCredential(podcastIndexKeyField),
							Description: sdk.LocaleString{
								"en": "Optional. Your own key from podcastindex.org adds its directory to search. Set it with the secret.",
								"fr": "Facultatif. Votre propre clé de podcastindex.org ajoute son répertoire à la recherche. À saisir avec le secret.",
							},
						},
						{
							Name:       podcastIndexSecretField,
							Type:       sdk.SetupFieldSecret,
							Label:      sdk.LocaleString{"en": "Podcast Index API secret", "fr": "Secret d'API Podcast Index"},
							Advanced:   true,
							Secret:     true,
							Credential: podcastIndexCredential(podcastIndexSecretField),
							Description: sdk.LocaleString{
								"en": "Optional. The secret that goes with your key. Stored write-only; search skips Podcast Index unless both are set.",
								"fr": "Facultatif. Le secret associé à votre clé. Stocké en écriture seule ; la recherche ignore Podcast Index sans les deux.",
							},
						},
					},
				},
			},
		},
		// Episode (Media) fields the feed scraper routes through the
		// "media." namespace (episodes carry pubDate, duration, and the
		// episode GUID). A bare FieldMap key no-ops at identification;
		// "media.<name>" persists onto the episode Media row.
		MediaFields: []sdk.FieldSpec{
			{Name: "date", Type: "date",
				Label: sdk.LocaleString{"en": "Published", "fr": "Publié le"}},
			{Name: "duration", Type: "number",
				Label: sdk.LocaleString{"en": "Duration", "fr": "Durée"}},
			{Name: "guid", Type: "text",
				Label: sdk.LocaleString{"en": "Episode GUID", "fr": "GUID de l'épisode"}},
			// The transcript's plain text, written by the host from the
			// item's linked transcript (DocumentMap below) and searchable.
			{Name: "transcript", Type: "text", Searchable: true,
				Label: sdk.LocaleString{"en": "Transcript", "fr": "Transcription"}},
			{Name: "season", Type: "number",
				Label: sdk.LocaleString{"en": "Season", "fr": "Saison"}},
			{Name: "episode-number", Type: "number",
				Label: sdk.LocaleString{"en": "Episode number", "fr": "Numéro d'épisode"}},
			// Local episode files (no feed): what the embedded tags, and
			// failing those the filename and folder, say about the episode.
			// MapHydration produces the values; the host lands them here
			// beside the feed-written season and episode-number above.
			{Name: "show", Type: "text", Searchable: true,
				Label: sdk.LocaleString{"en": "Show", "fr": "Émission"}},
			{Name: "description", Type: "text", Searchable: true,
				Label: sdk.LocaleString{"en": "Description", "fr": "Description"}},
			// Local-episode hydration completion marker: set once per file so
			// the stale-set scan skips it. It must be declared here, or the
			// host's Media-field boundary rejects the write as an unknown
			// field. The name is HydratedField (same package), so the marker
			// writer and this declaration cannot drift.
			{Name: HydratedField, Type: "flag",
				Label: sdk.LocaleString{"en": "Hydrated", "fr": "Hydraté"}},
		},
		LockableMediaFields: []string{
			"title",
			"summary",
			"media.date",
			"media.duration",
			"media.guid",
			"media.season",
			"media.episode-number",
			"media.show",
			"media.description",
		},
		// Podcast episodes resume mid-play — the one place the audio
		// no-resume default is wrong (resume eligibility is declarative,
		// not a media-class convention).
		Engagement: sdk.Engagement{ResumeMedia: boolPtr(true)},
		EntityKinds: []sdk.EntityKind{
			{
				// The feed/program. Children are episodes (Media) in
				// publication order — OrderedChildren carries the
				// play-next semantics (oldest-first for serial shows
				// is a Source concern, not structure).
				Name:              "show",
				DisplayName:       sdk.LocaleString{"en": "Show", "fr": "Émission"},
				PluralDisplayName: sdk.LocaleString{"en": "Shows", "fr": "Émissions"},
				Archetype:         "container",
				OrderedChildren:   true,
				Fields: []sdk.FieldSpec{
					{Name: "feed-url", Type: "url",
						Label: sdk.LocaleString{"en": "Feed URL", "fr": "URL du flux"}},
					{Name: "website", Type: "url",
						Label: sdk.LocaleString{"en": "Website", "fr": "Site web"}},
					{Name: "publisher", Type: "text",
						Label: sdk.LocaleString{"en": "Publisher", "fr": "Éditeur"}},
					{Name: "summary", Type: "text",
						Label: sdk.LocaleString{"en": "Summary", "fr": "Résumé"}},
					// itunes:type — serial shows want oldest-first.
					{Name: "serial", Type: "flag",
						Label: sdk.LocaleString{"en": "Serial", "fr": "Sériel"}},
					{Name: "explicit", Type: "flag",
						Label: sdk.LocaleString{"en": "Explicit", "fr": "Explicite"}},
				},
				Relations: []sdk.RelationSpec{
					// Hosting: a standing role on the show.
					{Name: "hosted-by", ToKind: "person", Attributes: []string{"role", "since"}},
					// Guesting: per-appearance. Relations target
					// declared kinds, so the episode is carried as
					// attributes (episode-guid).
					{Name: "guested-by", ToKind: "person", Attributes: []string{"role", "episode-guid"}},
					{Name: "about", ToKind: "topic"},
					// Holder: core publishes one show container per subscription
					// and holds its episodes through this single-holder relation.
					{Name: "episode", ToKind: sdk.MediaKindName, Cardinality: "one"},
				},
			},
			{
				// Hosts and guests share one kind; the relation
				// (hosted-by vs guested-by) is what distinguishes them.
				Name:              "person",
				DisplayName:       sdk.LocaleString{"en": "Person", "fr": "Personne"},
				PluralDisplayName: sdk.LocaleString{"en": "People", "fr": "Personnes"},
				Archetype:         "person",
				Fields: []sdk.FieldSpec{
					{Name: "bio", Type: "text",
						Label: sdk.LocaleString{"en": "Biography", "fr": "Biographie"}},
					{Name: "website", Type: "url",
						Label: sdk.LocaleString{"en": "Website", "fr": "Site web"}},
				},
			},
			{
				// Flat topic taxonomy (Apple genre vocabulary seeds it).
				Name:              "topic",
				DisplayName:       sdk.LocaleString{"en": "Topic", "fr": "Sujet"},
				PluralDisplayName: sdk.LocaleString{"en": "Topics", "fr": "Sujets"},
				Archetype:         "category",
			},
		},
		// Section titles use the full locale-map form: en + fr at launch
		// (further locales can be added without a schema change).
		Layouts: []sdk.LayoutSpec{{ID: "home", Role: "browse", Sections: []sdk.SectionSpec{
			{
				ID:          "latest-episodes",
				Kind:        "shelf",
				Title:       sdk.LocaleString{"en": "Latest Episodes", "fr": "Derniers épisodes"},
				ArtworkSlot: "poster",
				Source:      sdk.SourceSpec{Kind: "subscription-new"},
			},
			{
				// Backed by the Engagement.ResumeMedia override above:
				// podcast audio stores resume positions.
				ID:          "continue-listening",
				Kind:        "shelf",
				Title:       sdk.LocaleString{"en": "Continue Listening", "fr": "Reprendre l'écoute"},
				ArtworkSlot: "thumb",
				Source:      sdk.SourceSpec{Kind: "continue-watching"},
			},
			{
				ID:          "shows",
				Kind:        "shelf",
				Title:       sdk.LocaleString{"en": "Shows", "fr": "Émissions"},
				ArtworkSlot: "poster",
				Source:      sdk.SourceSpec{Kind: "entity-items", EntityKind: "show"},
			},
			{
				ID:          "archive-search",
				Kind:        "list",
				Title:       sdk.LocaleString{"en": "Search Archive", "fr": "Rechercher dans l'archive"},
				ArtworkSlot: "thumb",
				Source:      sdk.SourceSpec{Kind: "all-items"},
			},
		}}},
		HomeRows: []sdk.HomeRowSpec{
			{
				SectionSpec: sdk.SectionSpec{
					ID:          "latest-episodes",
					Kind:        "shelf",
					Title:       sdk.LocaleString{"en": "Latest Episodes", "fr": "Derniers épisodes"},
					ArtworkSlot: "poster",
					Source:      sdk.SourceSpec{Kind: "subscription-new"},
				},
				Suggested: true,
			},
			{
				SectionSpec: sdk.SectionSpec{
					ID:          "continue-listening",
					Kind:        "shelf",
					Title:       sdk.LocaleString{"en": "Continue Listening", "fr": "Reprendre l'écoute"},
					ArtworkSlot: "thumb",
					Source:      sdk.SourceSpec{Kind: "continue-watching"},
				},
				Suggested: true,
			},
		},
		Scrapers: []sdk.ScraperSpec{
			{
				// The feed is the scraper: the subscription's own RSS
				// is the metadata source for subscribed shows. {id} is
				// the absolute feed URL, so LookupTemplate "{id}" makes
				// the runtime use the feed URL directly — Endpoint is
				// unused for rss-kind scrapers and is set to a sentinel
				// value. Directory search uses the itunes-directory
				// scraper below.
				// Both scrapers are retained: rss for episode metadata,
				// itunes-directory for catalog search.
				ID:             "feed",
				DisplayName:    sdk.L("Podcast Feed (RSS)"),
				Kind:           "rss",
				Endpoint:       "https://feed.invalid",
				LookupTemplate: "{id}",
				FieldMap: map[string]string{
					// Episode (Media) fields. title/summary are core built-ins;
					// date/duration/guid route through the "media." namespace
					// to the declared MediaFields above.
					"title":   "item.title",
					"summary": "item.description",
					// pubDate is RFC-822; itunes:duration is "HH:MM:SS",
					// "MM:SS", or seconds — both normalized by transforms.
					"media.date":     "item.pubDate",
					"media.duration": "item.itunes:duration",
					"media.guid":     "item.guid",
					// itunes:season and itunes:episode are the numbering
					// Apple requires and most feeds carry; podcast:season and
					// podcast:episode usually repeat them.
					"media.season":         "item.itunes:season",
					"media.episode-number": "item.itunes:episode",
					// Show (container entity) fields (channel.title,
					// channel.description, channel.itunes:author) belong on the
					// `show` Entity, which FieldMap cannot target — entity
					// hydration is EntityMap's job and entity-field population
					// is a later layer. They are intentionally
					// not mapped here rather than silently no-op'd.
				},
				// Podcasting 2.0 item documents: the host fetches the linked
				// chapters JSON and transcript within its egress limits,
				// turns chapters into chapter Markers and serves the
				// transcript as timed text, writing its plain text to the
				// searchable transcript field. An item may list several
				// transcripts; the host prefers the richest format.
				DocumentMap: map[string]sdk.DocumentMapping{
					sdk.DocumentKindChapters:   {Element: "podcast:chapters"},
					sdk.DocumentKindTranscript: {Element: "podcast:transcript", TextField: "transcript"},
				},
				Transforms: map[string]string{
					"media.date":     "date-from-rfc822",
					"media.duration": "seconds-from-clock",
				},
				ArtworkMap: map[string]string{
					// Show-level square art fills poster; per-episode
					// art (rare) fills thumb.
					"poster": "channel.itunes:image.href",
					"thumb":  "item.itunes:image.href",
				},
			},
			{
				// Directory search: iTunes Search API — keyless,
				// rate-limited, the de-facto podcast catalog. A real
				// search→candidates declaration: each `results` element is
				// one show, mapped element-relative, and the candidate "id"
				// is its feed URL — the value the rss feed scraper's
				// {id}-is-the-URL lookup consumes. Search-only by nature.
				ID:              "itunes-directory",
				DisplayName:     sdk.L("Apple Podcasts Directory"),
				Kind:            "http-json",
				Endpoint:        "https://itunes.apple.com",
				SearchTemplate:  "/search?media=podcast&term={query}",
				CandidatesPath:  "results",
				CandidateIDPath: "feedUrl",
				FieldMap: map[string]string{
					// The core "title" field so identification candidates
					// render with a name (each candidate IS a program). This
					// is a search-only directory: candidates carry only the
					// built-in candidate fields, so artistName/feedUrl/
					// primaryGenreName (publisher/feed-url/topic) have no
					// FieldMap route — they describe the `show` Entity, not the
					// episode Media, and entity-field population is a later
					// layer. Left unmapped rather than no-op'd.
					"title": "collectionName",
				},
				ArtworkMap: map[string]string{
					"poster": "artworkUrl600",
				},
			},
		},
		// Migration Wizard importers. OPML and Overcast's extended OPML both
		// carry feed URLs that can create Library subscriptions and follow them
		// for the importing Profile. The parsers (opml.go, overcast.go,
		// antennapod.go) have no store dependencies; the sdk.Source
		// implementations in source.go adapt them into migration items.
		//
		// Overcast extended OPML and AntennaPod DB exports also carry feed-scoped
		// item-state rows. The Core handler records those rows in the generic
		// subscription/GUID replay ledger; OPML remains subscription-only.
		Importers: []sdk.ImporterSpec{
			{
				ID:          OPMLImporterID,
				DisplayName: sdk.LocaleString{"en": "OPML", "fr": "OPML"},
				Categories:  []string{"subscriptions"},
				Input:       "export-file",
				Conflict:    "additive",
			},
			{
				ID:          OvercastImporterID,
				DisplayName: sdk.LocaleString{"en": "Overcast", "fr": "Overcast"},
				Categories:  []string{"subscriptions", "item-state"},
				Input:       "export-file",
				Conflict:    "additive",
			},
			{
				ID:          AntennaPodImporterID,
				DisplayName: sdk.LocaleString{"en": "AntennaPod", "fr": "AntennaPod"},
				Categories:  []string{"item-state"},
				Input:       "export-file",
				Conflict:    "additive",
			},
		},
	}
}

func boolPtr(value bool) *bool {
	return &value
}

// podcastIndexCredential declares one Podcast Index API credential as an
// optional, server-scoped setup credential: each operator signs up for their
// own key (Podcast Index terms 4.2.1; CORE-4266), and skipping it leaves
// search on iTunes alone.
func podcastIndexCredential(ref string) *sdk.SetupCredential {
	return &sdk.SetupCredential{
		Ref:         ref,
		Scope:       sdk.CredentialScopeServer,
		SignupURL:   "https://api.podcastindex.org/signup",
		SignupLabel: sdk.LocaleString{"en": "Get a Podcast Index API key", "fr": "Obtenir une clé d'API Podcast Index"},
		Degraded:    sdk.LocaleString{"en": "Search uses iTunes only", "fr": "La recherche n'utilise qu'iTunes"},
	}
}
