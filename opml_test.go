package podcasts

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/beamfall/plugin-sdk"
)

func TestParseOPMLRepresentativeFixtures(t *testing.T) {
	cases := []struct {
		name     string
		filename string
		want     Document
	}{
		{
			name:     "overcast",
			filename: filepath.Join("testdata", "overcast.opml"),
			want: Document{
				Title: "Overcast subscriptions",
				Outlines: []Outline{
					{
						Text: "Daily",
						Children: []Outline{
							{Text: "Lambda Cast", XMLURL: "https://feeds.example.test/lambda.xml"},
							{Text: "Build Mode", XMLURL: "https://feeds.example.test/build.xml"},
						},
					},
				},
			},
		},
		{
			name:     "pocketcasts",
			filename: filepath.Join("testdata", "pocketcasts.opml"),
			want: Document{
				Title: "Pocket Casts subscriptions",
				Outlines: []Outline{
					{
						Text: "Tech",
						Children: []Outline{
							{Text: "Signal Path", XMLURL: "https://feeds.example.test/signal.xml"},
						},
					},
				},
			},
		},
		{
			name:     "antennapod",
			filename: filepath.Join("testdata", "antennapod.opml"),
			want: Document{
				Title: "AntennaPod subscriptions",
				Outlines: []Outline{
					{Text: "Archive", XMLURL: "https://feeds.example.test/archive.xml"},
				},
			},
		},
	}
	for _, tc := range cases {
		data, err := os.ReadFile(tc.filename)
		if err != nil {
			t.Fatalf("%s: read fixture: %v", tc.name, err)
		}
		got, err := ParseOPML(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s: ParseOPML returned error: %v", tc.name, err)
		}
		if got.Title != tc.want.Title {
			t.Fatalf("%s: title = %q, want %q", tc.name, got.Title, tc.want.Title)
		}
		if len(got.Outlines) != len(tc.want.Outlines) {
			t.Fatalf("%s: outlines = %d, want %d", tc.name, len(got.Outlines), len(tc.want.Outlines))
		}
		if got.Outlines[0].Text != tc.want.Outlines[0].Text {
			t.Fatalf("%s: top outline = %+v, want %+v", tc.name, got.Outlines[0], tc.want.Outlines[0])
		}
		if len(got.Outlines[0].Children) != len(tc.want.Outlines[0].Children) {
			t.Fatalf("%s: child outlines = %d, want %d", tc.name, len(got.Outlines[0].Children), len(tc.want.Outlines[0].Children))
		}
		for i, want := range tc.want.Outlines[0].Children {
			gotChild := got.Outlines[0].Children[i]
			if gotChild.Text != want.Text || gotChild.XMLURL != want.XMLURL {
				t.Fatalf("%s: child %d = %+v, want %+v", tc.name, i, gotChild, want)
			}
		}
	}
}

func TestWriteOPMLRoundTripsNestedSubscriptions(t *testing.T) {
	doc := Document{
		Title: "Seeded subscriptions",
		Outlines: []Outline{
			{
				Text: "Fiction",
				Children: []Outline{
					{Text: "Signal Path", XMLURL: "https://feeds.example.test/signal.xml"},
				},
			},
			{
				Text: "News",
				Children: []Outline{
					{Text: "Build Mode", XMLURL: "https://feeds.example.test/build.xml"},
				},
			},
		},
	}

	var buf bytes.Buffer
	if err := WriteOPML(&buf, doc); err != nil {
		t.Fatalf("WriteOPML returned error: %v", err)
	}
	if !strings.Contains(buf.String(), `version="2.0"`) {
		t.Fatalf("OPML output missing version: %s", buf.String())
	}

	got, err := ParseOPML(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("ParseOPML round-trip returned error: %v", err)
	}
	if got.Title != doc.Title {
		t.Fatalf("round-trip title = %q, want %q", got.Title, doc.Title)
	}
	if len(got.Outlines) != len(doc.Outlines) {
		t.Fatalf("round-trip outlines = %d, want %d", len(got.Outlines), len(doc.Outlines))
	}
}

func TestParseOPMLDoesNotEchoSecretFeedURLs(t *testing.T) {
	input := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<opml version="2.0">
  <head><title>Bad feed</title></head>
  <body>
    <outline text="Secret" xmlUrl="https://user:token@example.test:badport/private.xml"></outline>
  </body>
</opml>`)

	_, err := ParseOPML(bytes.NewReader(input))
	if err == nil {
		t.Fatal("ParseOPML succeeded, want error")
	}
	if strings.Contains(err.Error(), "user:token@example.test") {
		t.Fatalf("ParseOPML error echoed secret URL: %v", err)
	}
}

func TestParseOPMLCapsOversizedInput(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	buf.WriteString(`<opml version="2.0"><head><title>Oversized</title></head><body>` + "\n")
	// Pad well past maxOPMLBytes with a single unterminated outline so the
	// decoder is still mid-document when the limit reader cuts it off.
	padding := strings.Repeat("x", 1024)
	for buf.Len() < maxOPMLBytes+1024 {
		buf.WriteString(`<outline text="` + padding + `"></outline>` + "\n")
	}

	_, err := ParseOPML(&buf)
	if err == nil {
		t.Fatal("ParseOPML succeeded on oversized input, want error from truncated decode")
	}
}

func TestOPMLParsersRejectExcessiveDepthAndNodeCount(t *testing.T) {
	parsers := map[string]func(string) error{
		"subscriptions": func(input string) error {
			_, err := ParseOPML(strings.NewReader(input))
			return err
		},
		"overcast state": func(input string) error {
			_, err := ParseOvercastState(strings.NewReader(input))
			return err
		},
	}

	deep := `<opml><body>` + strings.Repeat(`<outline>`, maxOPMLDepth) + strings.Repeat(`</outline>`, maxOPMLDepth) + `</body></opml>`
	many := `<opml><body>` + strings.Repeat(`<outline/>`, maxOPMLOutlines+1) + `</body></opml>`
	for name, parse := range parsers {
		t.Run(name+" depth", func(t *testing.T) {
			if err := parse(deep); !errors.Is(err, ErrOPMLTooDeep) {
				t.Fatalf("depth error = %v, want ErrOPMLTooDeep", err)
			}
		})
		t.Run(name+" nodes", func(t *testing.T) {
			if err := parse(many); !errors.Is(err, ErrOPMLTooManyOutlines) {
				t.Fatalf("node error = %v, want ErrOPMLTooManyOutlines", err)
			}
		})
	}
}

func TestOPMLParsersRejectMalformedTrailingData(t *testing.T) {
	const document = `<opml><body><outline xmlUrl="https://feeds.example.test/one.xml"/></body></opml>`
	cases := []struct {
		name, tail string
		valid      bool
	}{
		{"second document", document, false},
		{"trailing text", "extra text", false},
		{"truncated element", "<extra", false},
		{"second XML declaration", `<?xml version="1.0"?>`, false},
		{"trailing comment, instruction and whitespace", "\r\n<!-- exported --><?export complete?>\t ", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := document + tc.tail
			_, subscriptionErr := ParseOPML(strings.NewReader(input))
			_, stateErr := ParseOvercastState(strings.NewReader(input))
			path := filepath.Join(t.TempDir(), "input.opml")
			if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
				t.Fatal(err)
			}
			streamed := 0
			streamErr := (opmlSource{path: path, categories: []string{sdk.CategorySubscriptions}}).Stream(
				t.Context(), "", func(_ context.Context, page []sdk.ForeignItem, _ string) error {
					streamed += len(page)
					return nil
				},
			)
			for name, err := range map[string]error{"subscriptions": subscriptionErr, "overcast": stateErr, "stream": streamErr} {
				if (err == nil) != tc.valid {
					t.Errorf("%s returned %v, want valid = %t", name, err, tc.valid)
				}
			}
			if tc.valid && streamed != 1 || !tc.valid && streamed != 0 {
				t.Errorf("streamed %d items for valid = %t", streamed, tc.valid)
			}
		})
	}
}

// TestReadSafeFeedURLTrimsWhitespace verifies readSafeFeedURL normalizes
// surrounding whitespace before validating: the directory-search callers
// (parseFeeds in podindex.go, parseITunesResults in directory.go) pass raw
// JSON values through unmodified, so a stray leading/trailing space or
// newline must not reject an otherwise safe https feed URL.
func TestReadSafeFeedURLTrimsWhitespace(t *testing.T) {
	got, err := readSafeFeedURL("  https://feeds.example.test/signal.xml\n")
	if err != nil {
		t.Fatalf("readSafeFeedURL returned error: %v", err)
	}
	if want := "https://feeds.example.test/signal.xml"; got != want {
		t.Fatalf("readSafeFeedURL = %q, want %q", got, want)
	}
}

func TestParseOPMLRejectsEmbeddedCredentials(t *testing.T) {
	input := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<opml version="2.0">
  <head><title>Bad feed</title></head>
  <body>
    <outline text="Secret" xmlUrl="https://user:token@example.test/private.xml"></outline>
  </body>
</opml>`)

	_, err := ParseOPML(bytes.NewReader(input))
	if err == nil {
		t.Fatal("ParseOPML succeeded, want error for embedded credentials")
	}
	if strings.Contains(err.Error(), "user:token@example.test") {
		t.Fatalf("ParseOPML error echoed secret URL: %v", err)
	}
}

func TestExportOPMLRoundTripsNestedSubscriptions(t *testing.T) {
	doc := Document{
		Title: "Exported subscriptions",
		Outlines: []Outline{
			{
				Text: "Fiction",
				Children: []Outline{
					{
						Text:    "Signal Path",
						Title:   "Signal Path",
						XMLURL:  "https://feeds.example.test/signal.xml",
						HTMLURL: "https://example.test/signal",
					},
				},
			},
			{
				Title:  "Only Title",
				XMLURL: "https://feeds.example.test/only-title.xml",
			},
		},
	}

	data, err := ExportOPML(doc)
	if err != nil {
		t.Fatalf("ExportOPML returned error: %v", err)
	}
	if !strings.HasPrefix(string(data), "<?xml version=\"1.0\" encoding=\"UTF-8\"?>") {
		t.Fatalf("ExportOPML missing XML header: %s", data)
	}

	got, err := ParseOPML(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("ParseOPML round-trip returned error: %v", err)
	}
	if got.Title != doc.Title {
		t.Fatalf("round-trip title = %q, want %q", got.Title, doc.Title)
	}
	if len(got.Outlines) != 2 {
		t.Fatalf("round-trip outlines = %d, want 2", len(got.Outlines))
	}
	if got.Outlines[0].Text != "Fiction" || len(got.Outlines[0].Children) != 1 {
		t.Fatalf("unexpected folder outline: %+v", got.Outlines[0])
	}
	child := got.Outlines[0].Children[0]
	if child.Text != "Signal Path" || child.XMLURL != "https://feeds.example.test/signal.xml" || child.HTMLURL != "https://example.test/signal" {
		t.Fatalf("unexpected child outline: %+v", child)
	}
	if got.Outlines[1].Text != "Only Title" || got.Outlines[1].Title != "Only Title" {
		t.Fatalf("unexpected normalized outline: %+v", got.Outlines[1])
	}
}

func TestExportOPMLXMLEscapingAndDeterminism(t *testing.T) {
	doc := Document{
		Title: `Tech & "Code" <Podcasts>`,
		Outlines: []Outline{
			{
				Text:    `A & B <Show>`,
				Title:   `A & B <Show>`,
				XMLURL:  `https://feeds.example.test/feed.xml?a=1&b=2`,
				HTMLURL: `https://example.test/?q="hello"&x=1`,
			},
		},
	}

	first, err := ExportOPML(doc)
	if err != nil {
		t.Fatalf("ExportOPML returned error: %v", err)
	}
	if !strings.Contains(string(first), "&amp;") || !strings.Contains(string(first), "&lt;") {
		t.Fatalf("expected XML-escaped output, got: %s", first)
	}

	for i := 0; i < 5; i++ {
		again, err := ExportOPML(doc)
		if err != nil {
			t.Fatalf("ExportOPML(%d) returned error: %v", i, err)
		}
		if !bytes.Equal(first, again) {
			t.Fatalf("ExportOPML not deterministic on run %d:\nfirst:\n%s\nagain:\n%s", i, first, again)
		}
	}

	got, err := ParseOPML(bytes.NewReader(first))
	if err != nil {
		t.Fatalf("ParseOPML returned error: %v", err)
	}
	if got.Title != doc.Title {
		t.Fatalf("round-trip title = %q, want %q", got.Title, doc.Title)
	}
	if got.Outlines[0].Text != doc.Outlines[0].Text || got.Outlines[0].XMLURL != doc.Outlines[0].XMLURL || got.Outlines[0].HTMLURL != doc.Outlines[0].HTMLURL {
		t.Fatalf("round-trip outline = %+v, want %+v", got.Outlines[0], doc.Outlines[0])
	}
}

func TestExportOPMLRejectsUnsafeFeedURLWithoutEchoing(t *testing.T) {
	cases := []struct {
		name   string
		secret string
		doc    Document
	}{
		{
			name:   "embedded credentials",
			secret: "user:secret-token@example.test",
			doc: Document{
				Title: "Secret",
				Outlines: []Outline{
					{Text: "Private", XMLURL: "https://user:secret-token@example.test/private.xml"},
				},
			},
		},
		{
			name:   "nested javascript scheme",
			secret: "javascript:alert",
			doc: Document{
				Title: "Nested",
				Outlines: []Outline{
					{
						Text: "Folder",
						Children: []Outline{
							{Text: "Bad", XMLURL: "javascript:alert(1)"},
						},
					},
				},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ExportOPML(tc.doc)
			if err == nil {
				t.Fatal("ExportOPML succeeded, want error")
			}
			if strings.Contains(err.Error(), tc.secret) {
				t.Fatalf("ExportOPML error echoed secret URL: %v", err)
			}
		})
	}
}

func TestExportOPMLEnforcesParseLimits(t *testing.T) {
	t.Run("outline count boundary", func(t *testing.T) {
		atLimit := Document{
			Title:    "At limit",
			Outlines: make([]Outline, maxOPMLOutlines),
		}
		for i := range atLimit.Outlines {
			atLimit.Outlines[i] = Outline{Text: "Show"}
		}
		data, err := ExportOPML(atLimit)
		if err != nil {
			t.Fatalf("ExportOPML at maxOPMLOutlines returned error: %v", err)
		}
		if _, err := ParseOPML(bytes.NewReader(data)); err != nil {
			t.Fatalf("ParseOPML at maxOPMLOutlines returned error: %v", err)
		}

		overFlat := Document{
			Title:    "Over flat",
			Outlines: make([]Outline, maxOPMLOutlines+1),
		}
		for i := range overFlat.Outlines {
			overFlat.Outlines[i] = Outline{Text: "Show"}
		}
		if _, err := ExportOPML(overFlat); !errors.Is(err, ErrOPMLTooManyOutlines) {
			t.Fatalf("ExportOPML over maxOPMLOutlines = %v, want ErrOPMLTooManyOutlines", err)
		}

		overNested := Document{
			Title: "Over nested",
			Outlines: []Outline{
				{
					Text:     "Folder",
					Children: make([]Outline, maxOPMLOutlines),
				},
			},
		}
		for i := range overNested.Outlines[0].Children {
			overNested.Outlines[0].Children[i] = Outline{Text: "Show"}
		}
		if _, err := ExportOPML(overNested); !errors.Is(err, ErrOPMLTooManyOutlines) {
			t.Fatalf("ExportOPML over nested maxOPMLOutlines = %v, want ErrOPMLTooManyOutlines", err)
		}
	})

	t.Run("depth boundary", func(t *testing.T) {
		buildNested := func(levels int) Document {
			cur := Outline{Text: "Leaf"}
			for i := 1; i < levels; i++ {
				cur = Outline{Text: "Folder", Children: []Outline{cur}}
			}
			return Document{Title: "Nested", Outlines: []Outline{cur}}
		}

		// <opml> (1) -> <body> (2) -> maxOPMLDepth-2 nested outlines reaches depth maxOPMLDepth.
		atLimit := buildNested(maxOPMLDepth - 2)
		data, err := ExportOPML(atLimit)
		if err != nil {
			t.Fatalf("ExportOPML at maxOPMLDepth returned error: %v", err)
		}
		if _, err := ParseOPML(bytes.NewReader(data)); err != nil {
			t.Fatalf("ParseOPML at maxOPMLDepth returned error: %v", err)
		}

		overLimit := buildNested(maxOPMLDepth - 1)
		if _, err := ExportOPML(overLimit); !errors.Is(err, ErrOPMLTooDeep) {
			t.Fatalf("ExportOPML over maxOPMLDepth = %v, want ErrOPMLTooDeep", err)
		}
	})

	t.Run("byte limit boundary", func(t *testing.T) {
		base, err := ExportOPML(Document{})
		if err != nil {
			t.Fatalf("ExportOPML(empty) returned error: %v", err)
		}
		exactTitleLen := maxOPMLBytes - len(base)
		atLimit := Document{Title: strings.Repeat("a", exactTitleLen)}
		data, err := ExportOPML(atLimit)
		if err != nil {
			t.Fatalf("ExportOPML at maxOPMLBytes returned error: %v", err)
		}
		if len(data) != maxOPMLBytes {
			t.Fatalf("ExportOPML len = %d, want %d", len(data), maxOPMLBytes)
		}
		if _, err := ParseOPML(bytes.NewReader(data)); err != nil {
			t.Fatalf("ParseOPML at maxOPMLBytes returned error: %v", err)
		}

		overLimit := Document{Title: strings.Repeat("a", exactTitleLen+1)}
		if _, err := ExportOPML(overLimit); !errors.Is(err, ErrOPMLTooLarge) {
			t.Fatalf("ExportOPML over maxOPMLBytes = %v, want ErrOPMLTooLarge", err)
		}
	})
}

func TestOPMLParsersReadUSASCII(t *testing.T) {
	document := `<?xml version="1.0" encoding="US-ASCII"?>` +
		`<opml version="2.0"><body><outline type="rss" text="Plain" xmlUrl="https://feeds.example/a"/></body></opml>`
	doc, err := ParseOPML(strings.NewReader(document))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Outlines) != 1 || doc.Outlines[0].Title != "Plain" {
		t.Fatalf("ParseOPML outlines = %+v", doc.Outlines)
	}
	path := filepath.Join(t.TempDir(), "feeds.opml")
	if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}
	items, err := collectPodcastStream(NewOPMLSource(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Subscription.Title != "Plain" {
		t.Fatalf("Stream items = %+v", items)
	}
}

func TestOPMLParsersReadLatin1(t *testing.T) {
	// Long enough that decoding spans several reads.
	title := strings.Repeat("Caf\xe9 ", 1000) + "end"
	want := strings.Repeat("Café ", 1000) + "end"
	document := func(encoding string) string {
		return `<?xml version="1.0" encoding="` + encoding + `"?>` +
			`<opml version="2.0"><body><outline type="rss" text="` + title + `" xmlUrl="https://feeds.example/a"/></body></opml>`
	}
	for _, encoding := range []string{"ISO-8859-1", "latin1"} {
		doc, err := ParseOPML(strings.NewReader(document(encoding)))
		if err != nil {
			t.Fatalf("ParseOPML(%s): %v", encoding, err)
		}
		if len(doc.Outlines) != 1 || doc.Outlines[0].Title != want {
			t.Fatalf("ParseOPML(%s) did not decode the title", encoding)
		}

		path := filepath.Join(t.TempDir(), "feeds.opml")
		if err := os.WriteFile(path, []byte(document(encoding)), 0o600); err != nil {
			t.Fatal(err)
		}
		items, err := collectPodcastStream(NewOPMLSource(path))
		if err != nil {
			t.Fatalf("Stream(%s): %v", encoding, err)
		}
		if len(items) != 1 || items[0].Subscription.Title != want {
			t.Fatalf("Stream(%s) did not decode the title", encoding)
		}
	}
	if _, err := ParseOPML(strings.NewReader(document("UTF-16"))); err == nil {
		t.Fatal("ParseOPML accepted an unsupported encoding")
	}
}

func TestParseOPMLClearsUnsafeHTMLURL(t *testing.T) {
	cases := []struct {
		name    string
		htmlURL string
		want    string
	}{
		{name: "https", htmlURL: "https://example.test/show", want: "https://example.test/show"},
		{name: "http", htmlURL: "http://example.test/show", want: "http://example.test/show"},
		{name: "trimmed https", htmlURL: "  https://example.test/show  ", want: "https://example.test/show"},
		{name: "javascript", htmlURL: "javascript:alert(1)", want: ""},
		{name: "uppercase javascript", htmlURL: "JAVASCRIPT:alert(1)", want: ""},
		{name: "data", htmlURL: "data:text/html,<script>alert(1)</script>", want: ""},
		{name: "file", htmlURL: "file:///etc/passwd", want: ""},
		{name: "embedded credentials", htmlURL: "https://user:secret@example.test/show", want: ""},
		{name: "relative", htmlURL: "/show", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := `<opml version="2.0"><body><outline text="Show" xmlUrl="https://feeds.example.test/a.xml" htmlUrl="` +
				strings.ReplaceAll(strings.ReplaceAll(tc.htmlURL, "<", "&lt;"), ">", "&gt;") + `"/></body></opml>`
			doc, err := ParseOPML(strings.NewReader(input))
			if err != nil {
				t.Fatalf("ParseOPML(%q) returned unexpected error: %v", tc.htmlURL, err)
			}
			if len(doc.Outlines) != 1 || doc.Outlines[0].HTMLURL != tc.want {
				t.Fatalf("HTMLURL = %q, want %q", doc.Outlines[0].HTMLURL, tc.want)
			}
			if doc.Outlines[0].XMLURL != "https://feeds.example.test/a.xml" {
				t.Fatalf("XMLURL = %q, want preserved feed URL", doc.Outlines[0].XMLURL)
			}
		})
	}
}
