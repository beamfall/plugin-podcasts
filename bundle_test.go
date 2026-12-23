package podcasts

import (
	"testing"

	sdk "github.com/beamfall/plugin-sdk"
)

// TestBundleImporterIDs asserts the Bundle's importer dispatch keys match the
// exported ID constants and the raw slugs core's composition root keys on.
func TestBundleImporterIDs(t *testing.T) {
	b := Bundle()

	if len(b.Importers) != 3 {
		t.Fatalf("len(Bundle().Importers) = %d, want 3", len(b.Importers))
	}

	opml := b.Importers[0]
	if opml.ID != OPMLImporterID || OPMLImporterID != "opml" {
		t.Errorf("Importers[0].ID = %q, OPMLImporterID = %q, want %q", opml.ID, OPMLImporterID, "opml")
	}

	overcast := b.Importers[1]
	if overcast.ID != OvercastImporterID || OvercastImporterID != "overcast" {
		t.Errorf("Importers[1].ID = %q, OvercastImporterID = %q, want %q", overcast.ID, OvercastImporterID, "overcast")
	}

	antennapod := b.Importers[2]
	if antennapod.ID != AntennaPodImporterID || AntennaPodImporterID != "antennapod" {
		t.Errorf("Importers[2].ID = %q, AntennaPodImporterID = %q, want %q", antennapod.ID, AntennaPodImporterID, "antennapod")
	}
}

func TestBundleBrowseSections(t *testing.T) {
	b := Bundle()
	want := []string{"latest-episodes", "continue-listening", "shows", "archive-search"}
	sections := b.Layouts[0].Sections
	if len(sections) != len(want) {
		t.Fatalf("browse section count = %d, want %d", len(sections), len(want))
	}
	for i, section := range sections {
		if section.ID != want[i] {
			t.Errorf("browse section %d = %q, want %q", i, section.ID, want[i])
		}
	}
}

func TestBundleLayoutsHaveNoDirectorySources(t *testing.T) {
	// Core does not resolve directory layout sources yet; lift this once it does.
	for _, layout := range Bundle().Layouts {
		for _, section := range layout.Sections {
			if section.Source.Kind == "directory" {
				t.Errorf("layout %q section %q binds a directory source", layout.ID, section.ID)
			}
		}
	}
}

func TestBundleLatestEpisodesSection(t *testing.T) {
	b := Bundle()
	if err := sdk.ValidateBundle(b); err != nil {
		t.Fatalf("ValidateBundle: %v", err)
	}

	for _, section := range b.Layouts[0].Sections {
		if section.ID == "latest-episodes" {
			if section.Source.Kind != "subscription-new" {
				t.Fatalf("latest-episodes source = %#v, want subscription-new", section.Source)
			}
			return
		}
	}
	t.Fatal("missing latest-episodes section")
}

func TestBundleArchiveSearchSection(t *testing.T) {
	b := Bundle()

	for _, section := range b.Layouts[0].Sections {
		if section.ID == "archive-search" {
			if section.Source.Kind != "all-items" {
				t.Fatalf("archive-search source = %#v, want all-items", section.Source)
			}
			return
		}
	}
	t.Fatal("missing archive-search section")
}

// wantBundleVersion is the release semver this head carries: the release step
// tags the head `v`+wantBundleVersion, so a bundle Version left behind by a
// tag bump fails here instead of shipping a stale identity.
const wantBundleVersion = "0.1.4"

// TestBundleVersionMatchesReleaseTag pins Bundle().Version to the semver of
// the release tag applied to this head.
func TestBundleVersionMatchesReleaseTag(t *testing.T) {
	if got := Bundle().Version; got != wantBundleVersion {
		t.Fatalf("Bundle().Version = %q, want %q", got, wantBundleVersion)
	}
}

// TestBundleCompatibleWithPinnedSDK pins the declared [SDKFloor, SDKCeiling]
// range against the SDK identity this module pins, so a bundle whose range
// excludes its own pinned SDK fails here rather than at core load time
// (sdk.CompatibleWithSDK).
func TestBundleCompatibleWithPinnedSDK(t *testing.T) {
	b := Bundle()
	if !sdk.CompatibleWithSDK(b, sdk.Version) {
		t.Fatalf("Bundle() compat range [%s, %s] excludes pinned SDK %s", b.SDKFloor, b.SDKCeiling, sdk.Version)
	}
}

func TestBundleShowHolderRelationAndShelf(t *testing.T) {
	b := Bundle()
	var found bool
	for _, k := range b.EntityKinds {
		if k.Name != "show" {
			continue
		}
		for _, r := range k.Relations {
			if r.Name == "episode" && r.ToKind == sdk.MediaKindName && r.Cardinality == "one" {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("show lacks the episode holder relation")
	}
	for _, s := range b.Layouts[0].Sections {
		if s.ID == "shows" && s.Source.Kind == "entity-items" && s.Source.EntityKind == "show" {
			return
		}
	}
	t.Fatal("home layout lacks the shows entity-items shelf")
}

// TestBundleDeclaresLocalEpisodeFields pins the landing fields a host needs to
// write a local episode's hydrated metadata: the declared Media fields, with
// the types MapHydration's members carry, the completion marker under the
// exported HydratedField name. A host rejects a write to an undeclared field.
// Show membership uses the show kind's episode holder relation, pinned by
// TestBundleShowHolderRelationAndShelf.
func TestBundleDeclaresLocalEpisodeFields(t *testing.T) {
	b := Bundle()
	if string(b.ID) != PluginID || PluginID != "podcasts" {
		t.Fatalf("Bundle().ID = %q, PluginID = %q, want %q", b.ID, PluginID, "podcasts")
	}
	if HydratedField != "podcasts-hydrated" {
		t.Fatalf("HydratedField = %q, want %q", HydratedField, "podcasts-hydrated")
	}

	declared := map[string]sdk.FieldSpec{}
	for _, field := range b.MediaFields {
		if _, duplicate := declared[field.Name]; duplicate {
			t.Errorf("Media field %q is declared twice", field.Name)
		}
		declared[field.Name] = field
	}
	for name, wantType := range map[string]string{
		sourceShow:        "text",
		sourceEpisode:     "number",
		sourceSeason:      "number",
		sourceDate:        "date",
		sourceDescription: "text",
		HydratedField:     "flag",
	} {
		field, ok := declared[name]
		if !ok {
			t.Errorf("Media field %q is not declared", name)
			continue
		}
		if field.Type != wantType {
			t.Errorf("Media field %q type = %q, want %q", name, field.Type, wantType)
		}
		if field.Label["en"] == "" || field.Label["fr"] == "" {
			t.Errorf("Media field %q is missing an en or fr label", name)
		}
	}
	if !declared[sourceShow].Searchable || !declared[sourceDescription].Searchable {
		t.Error("show and description must be searchable")
	}
}

// The Podcast Index credentials are per-operator secret setup fields (CORE-4266
// forbids an embedded key): optional, advanced, secret, never carrying a default.
func TestBundlePodcastIndexCredentialsAreSecretSetupFields(t *testing.T) {
	if err := sdk.ValidateBundle(Bundle()); err != nil {
		t.Fatalf("ValidateBundle: %v", err)
	}
	spec, ok := sdk.LibraryTypeByID(Bundle(), "podcasts")
	if !ok {
		t.Fatal("podcasts library type missing")
	}
	for _, name := range []string{"podcast-index-key", "podcast-index-secret"} {
		var found bool
		for _, f := range spec.Setup.Fields {
			if f.Name != name {
				continue
			}
			found = true
			if c := f.Credential; c == nil || c.Ref != name || !f.Secret || c.EffectiveScope() != sdk.CredentialScopeServer ||
				c.SignupURL != "https://api.podcastindex.org/signup" || c.Degraded["en"] != "Search uses iTunes only" {
				t.Errorf("%s: want server-scoped credential with signup and degraded text, got %+v", name, c)
			}
			if f.Type != sdk.SetupFieldSecret || !f.IsSecret() || f.Required || !f.Advanced || f.Default != "" {
				t.Errorf("%s: want optional advanced secret without default, got %+v", name, f)
			}
		}
		if !found {
			t.Errorf("setup field %s missing", name)
		}
	}
	in := sdk.LibrarySetupInput{Values: []sdk.LibrarySetupValue{
		{Name: "podcast-index-key", Value: "k"}, {Name: "podcast-index-secret", Value: "s"},
	}}
	if err := sdk.ValidateLibrarySetupInput(spec.Setup, in); err != nil {
		t.Fatalf("valid input refused: %v", err)
	}
	if got := in.NonSecret(spec.Setup); len(got.Values) != 0 {
		t.Errorf("NonSecret kept %d secret values", len(got.Values))
	}
}

func TestBundleCalendarDeclaration(t *testing.T) {
	b := Bundle()
	if err := sdk.ValidateBundle(b); err != nil {
		t.Fatalf("ValidateBundle: %v", err)
	}
	if b.Calendar == nil || !b.Calendar.Enabled {
		t.Fatalf("Bundle().Calendar = %+v, want enabled", b.Calendar)
	}
	if b.Calendar.ArtworkSlot != "square" || b.Calendar.CardStyle != "episode" || !b.Calendar.GroupByContainer {
		t.Fatalf("unexpected Calendar fields: %+v", b.Calendar)
	}
	if len(b.Calendar.DateFields) != 2 || b.Calendar.DateFields[0] != "date" || b.Calendar.DateFields[1] != "release-date" {
		t.Fatalf("DateFields = %v, want [date release-date]", b.Calendar.DateFields)
	}
}

func TestBundleLockableMediaFields(t *testing.T) {
	b := Bundle()
	if err := sdk.ValidateBundle(b); err != nil {
		t.Fatalf("ValidateBundle: %v", err)
	}
	if len(b.LockableMediaFields) == 0 {
		t.Fatal("LockableMediaFields is empty")
	}
}

func TestBundleMediaSubtitle(t *testing.T) {
	b := Bundle()
	if err := sdk.ValidateBundle(b); err != nil {
		t.Fatalf("ValidateBundle: %v", err)
	}
	if len(b.MediaSubtitle) != 3 {
		t.Fatalf("len(MediaSubtitle) = %d, want 3", len(b.MediaSubtitle))
	}
	lookup := func(vals map[string]string) func(string) (string, bool) {
		return func(name string) (string, bool) {
			v, ok := vals[name]
			return v, ok
		}
	}
	all := map[string]string{"show": "Tech Talk", "sequence": "2", "index": "14"}
	if got := sdk.RenderMediaSubtitle(b.MediaSubtitle, "en", lookup(all)); got != "Tech Talk · S2 · E14" {
		t.Errorf("en full subtitle = %q, want %q", got, "Tech Talk · S2 · E14")
	}
	if got := sdk.RenderMediaSubtitle(b.MediaSubtitle, "fr", lookup(all)); got != "Tech Talk · S2 · É14" {
		t.Errorf("fr full subtitle = %q, want %q", got, "Tech Talk · S2 · É14")
	}
	if got := sdk.RenderMediaSubtitle(b.MediaSubtitle, "en", lookup(map[string]string{"show": "Tech Talk"})); got != "Tech Talk" {
		t.Errorf("show-only subtitle = %q, want %q", got, "Tech Talk")
	}
}

func TestBundleHomeRows(t *testing.T) {
	b := Bundle()
	if err := sdk.ValidateBundle(b); err != nil {
		t.Fatalf("ValidateBundle: %v", err)
	}
	if len(b.HomeRows) != 2 {
		t.Fatalf("len(Bundle().HomeRows) = %d, want 2", len(b.HomeRows))
	}

	want := []struct {
		id         string
		kind       string
		sourceKind string
		suggested  bool
	}{
		{id: "latest-episodes", kind: "shelf", sourceKind: "subscription-new", suggested: true},
		{id: "continue-listening", kind: "shelf", sourceKind: "continue-watching", suggested: true},
	}

	suggestedCount := 0
	for i, w := range want {
		row := b.HomeRows[i]
		if row.ID != w.id {
			t.Errorf("HomeRows[%d].ID = %q, want %q", i, row.ID, w.id)
		}
		if row.Kind != w.kind {
			t.Errorf("HomeRows[%d].Kind = %q, want %q", i, row.Kind, w.kind)
		}
		if row.Source.Kind != w.sourceKind {
			t.Errorf("HomeRows[%d].Source.Kind = %q, want %q", i, row.Source.Kind, w.sourceKind)
		}
		if row.Suggested != w.suggested {
			t.Errorf("HomeRows[%d].Suggested = %v, want %v", i, row.Suggested, w.suggested)
		}
		if row.Title["en"] == "" || row.Title["fr"] == "" {
			t.Errorf("HomeRows[%d].Title missing en or fr: %v", i, row.Title)
		}
		if row.Suggested {
			suggestedCount++
		}
	}
	if suggestedCount > sdk.MaxSuggestedHomeRows {
		t.Fatalf("suggested HomeRows = %d, exceeds MaxSuggestedHomeRows (%d)", suggestedCount, sdk.MaxSuggestedHomeRows)
	}
}
