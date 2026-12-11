# Podcast Index terms compliance

Ticket: CORE-4266 (`queue:core:main`).

## Why

The Podcast Index terms of service (v1.1) bar developer credentials embedded in open source
projects (4.2.1), bar keeping cached copies longer than the cache header permits or building
permanent copies (5.5.1), let Podcast Index set and enforce usage limits (2.4), and ask every client
to identify its product in the User-Agent. The client sent a bare `Beamfall/1.0` User-Agent, had no
request budget, never backed off on 429 or 5xx, and could not see response headers at all.

## What Changes

- Credentials come only from the operator through `NewClient`/`NewDirectory`. The package reads no
  environment variable and compiles in no key; a blank or whitespace-only key or secret turns the
  Podcast Index leg off before any request.
- The User-Agent becomes `Beamfall-Podcasts/<bundle version> (+https://github.com/beamfall/plugin-podcasts)`.
- An optional `ResponseDoer` extension of `Doer` returns status and headers. With it, search results
  are cached in memory only for the lifetime `Cache-Control` (`s-maxage`, `max-age`, less `Age`) or
  `Expires` allows; `no-store`, `no-cache`, `private` or no header means no caching. A plain `Doer`
  gets no caching, since no header is visible.
- A process-wide request budget (30 Podcast Index requests per minute, retries included). A 429 or
  5xx retries up to three attempts with jittered exponential backoff, never sooner than
  `Retry-After`; a `Retry-After` beyond 10 seconds is not waited out in the request but holds every
  later request in the process until it passes.

## Non-goals

- No Core change. Core keeps passing a plain `Doer` until it implements `FetchResponse`; until then
  it gets the budget and the User-Agent but no header-driven caching or status-aware backoff.
- No change to the iTunes leg's budget or caching.

## Capabilities

### New Capabilities

- `podindex-terms`: credential, User-Agent, caching and rate-limit rules for the Podcast Index client.

### Modified Capabilities

None.

## Failure modes

- Budget exhausted or a long `Retry-After`: `Search` returns `ErrRateLimited` and `Discover` keeps
  the iTunes results.
- A non-retryable non-2xx status returns an error and caches nothing.

## Acceptance evidence

Focused tests against `httptest` fixtures, each shown to fail with its fix reverted:
`TestPodcastIndexNoCompiledInCredentials`, `TestPodcastIndexBlankCredentialsDisableLeg`,
`TestPodcastIndexUserAgentNamesProductAndVersion`, `TestPodcastIndexCacheHonoursHeaders`,
`TestPodcastIndexRequestBudget`, `TestPodcastIndexBackoffHonoursRetryAfter`,
`TestPodcastIndexLongRetryAfterHoldsProcess`.

## Rollback

Revert the change. `ResponseDoer`, `Response` and `ErrRateLimited` are additive exports; a host
using a plain `Doer` is unaffected beyond the new User-Agent and budget.
