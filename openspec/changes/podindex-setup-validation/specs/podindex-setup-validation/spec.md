## ADDED Requirements

### Requirement: Signed credential check at Library setup

The plugin SHALL check a `podcasts` Library's Podcast Index key and secret with one signed byterm
call made through the caller's fetcher and the process request budget, and SHALL refuse the
`podcast-index-key` field with code `rejected` when Podcast Index rejects the signed request. A
refusal SHALL carry no key, secret or response text.

#### Scenario: Bad key

- **WHEN** setup input carries a key and secret and Podcast Index answers 401
- **THEN** the validator returns one refusal `{Field: podcast-index-key, Index: -1, Code: rejected}`

#### Scenario: Good key

- **WHEN** setup input carries a key and secret and Podcast Index answers 200 with `status:true`
- **THEN** the validator returns no refusal after exactly one request to `/search/byterm?q=beamfall&max=1`

#### Scenario: Upstream unavailable

- **WHEN** the signed call fails with a network error, 429 or 5xx
- **THEN** the validator returns no refusal

### Requirement: Optional credentials

Skipping both credentials SHALL make no request and refuse nothing. Giving only one SHALL refuse the
other with code `required`.

#### Scenario: Skipped

- **WHEN** setup input carries neither credential
- **THEN** no request is made and no refusal is returned

#### Scenario: Half a pair

- **WHEN** setup input carries the key but not the secret
- **THEN** the validator refuses `podcast-index-secret` with `required` and makes no request
