# Podcast Index setup validation

Ticket: CORE-4279 (`queue:core:main`), part of CORE-4274.

## Why

The podcasts Library type declares the Podcast Index key and secret as optional server-scoped setup
credentials (plugin-sdk v0.7.8), but nothing checks them. A mistyped key is stored silently and the
operator only sees search quietly fall back to iTunes.

## What Changes

- `NewSetupValidator(doer)` returns an `sdk.LibrarySetupValidator` for the `podcasts` Library type.
  With both credentials present it makes one signed Podcast Index call
  (`/search/byterm?q=beamfall&max=1`) through the caller's fetcher, inside the process request
  budget, and refuses `podcast-index-key` with `rejected` when Podcast Index answers 401 or 403 or
  `status:false`.
- One credential without the other refuses the missing field with `required`: search needs both.
- Neither credential: no request and no refusal, so the Library is created and search uses iTunes.
- `Client.Verify` makes the signed call; the policy reports 401 and 403 as `ErrCredentialsRejected`.

## Non-goals

- No core change here. Core registers the validator in its Library setup hooks once it pins a
  plugin release that carries it; tagging that release needs the owner's yes. Core's fetcher is a
  plain `Doer` that hides the status, so its adapter must wrap `scrape.ErrDocumentUnauthorized` as
  `ErrCredentialsRejected` (or implement `ResponseDoer`) for a bad key to be refused.
- No key or secret is compiled in, read from the environment, logged or echoed in a refusal.

## Capabilities

### New Capabilities

- `podindex-setup-validation`: how Library setup checks the operator's Podcast Index credentials.

### Modified Capabilities

None.

## Failure modes

- Network error, 429, 5xx or a spent request budget: not evidence of a bad key, so the input is not
  refused and search keeps its iTunes fallback.

## Acceptance evidence

Focused `httptest` tests, shown to fail before the code: `TestSetupValidator*`,
`TestClientVerify*`.

## Rollback

Revert the change. `NewSetupValidator`, `SetupValidator`, `Client.Verify` and
`ErrCredentialsRejected` are additive exports.
