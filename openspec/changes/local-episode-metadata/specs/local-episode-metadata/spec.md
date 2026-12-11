## ADDED Requirements

### Requirement: Filename parser for local episode files

The plugin SHALL export a parser constructor, `NewParser()`, whose value implements the SDK
filename-parser contract for local audio episode files. A successful parse SHALL set the class to
`audio`, a non-empty trimmed title, the episode number as the index, the season number as the
sequence and the published year, each only when known. The parser SHALL be deterministic and SHALL
NOT read the filesystem or the network.

#### Scenario: Show, episode number and title

- **WHEN** the file is named `Show Name - 042 - Episode Title.mp3` and carries no tags
- **THEN** the parse succeeds with title `Episode Title` and index 42

#### Scenario: Leading published date

- **WHEN** the file is named `2024-03-01 Episode Title.mp3` and carries no tags
- **THEN** the parse succeeds with title `Episode Title` and year 2024

#### Scenario: Season and episode marker

- **WHEN** the file is named `Show Name - S02E05 - Episode Title.m4a` and carries no tags
- **THEN** the parse succeeds with title `Episode Title`, sequence `2` and index 5

#### Scenario: No recoverable title

- **WHEN** the file is named `042.mp3` and carries no title tag
- **THEN** the parse fails and returns the zero value

#### Scenario: A title that starts with a number

- **WHEN** the file is named `5 Ways to Win.mp3` and carries no tags
- **THEN** the parse succeeds with title `5 Ways to Win` and no index

### Requirement: Embedded tags win over the filename

The plugin SHALL export `MapHydration(tags, path)`, which maps embedded tags to the episode title,
show, author, episode number, season number, published date and description. A member carried by a
tag SHALL NOT be replaced by a value derived from the filename or folder. A member the tags do not
carry SHALL fall back to the filename or folder when one can be read, and the result SHALL record
which members came from the path. The parser SHALL apply the same precedence.

#### Scenario: Tagged file with an unhelpful filename

- **WHEN** the file is named `download-8841.mp3` and its tags carry a title, an album, a track
  number, a date and a description
- **THEN** the mapping returns the tag title, the album as the show, the track number as the
  episode number, the date as the published date and the description, with no member marked as
  derived from the path

#### Scenario: Partly tagged file

- **WHEN** the file is `Show Name/Show Name - 042 - Episode Title.mp3` and its tags carry only a
  title
- **THEN** the mapping keeps the tag title and takes the show and episode number from the path,
  marking both as derived from the path

#### Scenario: Malformed tag value

- **WHEN** a date tag does not hold a readable date
- **THEN** the mapping ignores it and uses a date from the filename when one is present

### Requirement: Show from the filename or folder

When no tag names the show, the mapping SHALL take it from the filename segment that precedes the
episode marker, and otherwise from the folder that holds the file. A folder that names only a
season or a year SHALL be skipped in favour of its parent, and a folder with a generic collection
name (`Podcasts`, `Episodes`, `Downloads`) SHALL NOT be taken as the show. A show name the filename
repeats SHALL be dropped from the title.

#### Scenario: Folder is the show

- **WHEN** the file is `Podcasts/Show Name/2024-03-01 Episode Title.mp3` and carries no tags
- **THEN** the show is `Show Name`

#### Scenario: Season folder

- **WHEN** the file is `Podcasts/Show Name/Season 2/05 - Episode Title.mp3` and carries no tags
- **THEN** the show is `Show Name`

#### Scenario: Generic collection folder

- **WHEN** the file is `Podcasts/2024-03-01 Episode Title.mp3` and carries no tags
- **THEN** no show is derived

#### Scenario: Show name repeated in the filename

- **WHEN** the file is `Show Name/2024-03-01 - Show Name - Episode Title.mp3` and carries no tags
- **THEN** the show is `Show Name` and the title is `Episode Title`

### Requirement: Clean titles

A title derived from a filename SHALL NOT keep the file extension, the show name, the episode or
date marker, or a leading or trailing separator. Underscores SHALL read as spaces, and dots SHALL
read as spaces when the name has no other word separator.

#### Scenario: No dangling separator

- **WHEN** the file is named `Show Name - 042 - .mp3`
- **THEN** no derived value begins or ends with a separator

#### Scenario: Dotted download name

- **WHEN** the file is named `Show.Name.S02E05.Episode.Title.mp3` and carries no tags
- **THEN** the title is `Episode Title`

### Requirement: Declared landing fields and grouping relation

The bundle SHALL declare the Media fields the mapping lands in (`show`, `description`, the existing
`date`, `season` and `episode-number` the feed path also writes, and the `podcasts-hydrated` marker
flag), and the `show` kind's `episode` holder relation to Media with cardinality one, so a host can
persist a mapped episode and group it under its show through the bundle-validated write path.

#### Scenario: Bundle conformance

- **WHEN** the SDK bundle conformance suite runs against the bundle
- **THEN** it passes with the added fields and relation
