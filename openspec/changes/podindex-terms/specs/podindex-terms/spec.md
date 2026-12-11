## ADDED Requirements

### Requirement: Operator-only Podcast Index credentials

The plugin SHALL take Podcast Index credentials only from its caller. It SHALL NOT compile in a key
or secret, read one from the environment, or fall back to a default. A blank or whitespace-only key
or secret SHALL disable the Podcast Index leg without any request.

#### Scenario: No key configured

- **WHEN** the directory is built with an empty or whitespace-only key or secret
- **THEN** discovery makes no Podcast Index request and returns the iTunes results

### Requirement: Descriptive User-Agent

Every directory request SHALL send `Beamfall-Podcasts/<bundle version>` and the project URL as its
User-Agent, and nothing that identifies the operator or user.

#### Scenario: Search request

- **WHEN** a Podcast Index search is sent
- **THEN** its User-Agent is `Beamfall-Podcasts/<bundle version> (+https://github.com/beamfall/plugin-podcasts)`

### Requirement: Header-bounded caching

Search results SHALL be cached in memory only, and only for the lifetime the response's
`Cache-Control` or `Expires` header allows. A response with `no-store`, `no-cache`, `private` or no
cache header SHALL NOT be cached.

#### Scenario: max-age

- **WHEN** a search response carries `Cache-Control: max-age=60`
- **THEN** the same search within 60 seconds is served from memory and a later one is sent upstream

### Requirement: Request budget and backoff

The client SHALL enforce a process-wide Podcast Index request budget. On 429 or 5xx it SHALL retry
with jittered exponential backoff no sooner than `Retry-After`, and a `Retry-After` too long to wait
in the request SHALL hold later requests until it passes.

#### Scenario: Budget exhausted

- **WHEN** the budget for the current minute is spent
- **THEN** a search returns `ErrRateLimited` without a request

#### Scenario: Throttled with Retry-After

- **WHEN** the upstream answers 429 with `Retry-After: 2`
- **THEN** the client waits at least two seconds before the next attempt
