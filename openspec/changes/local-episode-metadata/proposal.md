# Local episode metadata from filenames and embedded tags

Ticket: CORE-1150 (`queue:core:main`).

## Why

A podcast episode that arrives as a local audio file (a downloaded archive, an export from another
app) shows its filename stem as the title and carries no show, episode number, date or description.
The plugin describes feeds only: it exposes no filename parser and no tag mapping, so the metadata
already embedded in the file is dropped and nothing groups the file under its show.

## What Changes

- Add `Parser` (`NewParser()`), an `sdk.FilenameParser` for local episode files. It reads the
  common download shapes (`Show - 042 - Title`, `2024-03-01 Title`, `S02E05 - Title`,
  `Ep 42 - Title`, `42. Title`) and uses the folder as the show. It deliberately supplies no typed
  Media fields of its own: the mapping below is the single source for show, date and description,
  so a value guessed from the path can never be written ahead of an embedded tag.
- Add `MapHydration(tags, path)`, which turns embedded tags into a neutral `Hydration` (title, show,
  author, episode and season numbers, published date, description) and falls back to the filename
  and folder for members the tags do not carry. Embedded tags always win over the path.
- Declare the Media fields the mapping lands in (`show`, `description` and the `podcasts-hydrated`
  marker flag, beside the existing `season` and `episode-number`); an episode groups under its show
  through the existing `episode` holder relation.
- Add parser conformance vectors, unit tests and the `FuzzParseFilename` target (its seed corpus
  runs under `go test`; the bounded fuzz gate stays on `FuzzParseOPML`).

## Non-goals

- No Core or SDK change. Core registers the parser and maps a `Hydration` to a write plan in its
  own composition root, after this plugin is released and repinned.
- No change to feed subscription, the feed scraper or the importers.
- No episode identity from tags (a tagged GUID is not read), no chapter, artwork or transcript
  extraction, and no network lookup.
- No sidecar reads: the parser and the mapping are pure functions of the path string and the tags.

## Capabilities

### New Capabilities

- `local-episode-metadata`: filename parsing and embedded-tag mapping for local episode files.

### Modified Capabilities

None.

## Failure modes

- A filename with no recoverable title (only an episode number or a date) and no title tag does not
  parse; the file keeps the host's default title rather than showing a number as a title.
- A malformed tag value (a non-numeric episode, an unparsable date, an impossible calendar date) is
  ignored and the filename fills that member when it can.
- A bare leading number that is not zero-padded or punctuated (`5 Ways to Win`) is kept as title
  text, so a title that starts with a number is not mistaken for an episode number.
- Until Core registers the parser and the mapping, the new declarations are inert: the fields are
  declared and nothing writes them.

## Acceptance evidence

- `go test ./...`: parser conformance vectors (`sdktest.RunConformance`), parser and mapping unit
  tests, bundle conformance with the new fields.
- Scoped checks: `go test -race`, gofmt, vet, golangci-lint on the package.

## Rollback

Revert the change. The parser and mapping are additive exports and the fields are
additive declarations, so a host pinned to the previous release is unaffected. A host that already
wrote the new fields keeps rows for fields the reverted bundle no longer declares; they are unread.
