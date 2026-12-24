## ADDED Requirements
### Requirement: Podcast discovery and import safety
The plugin SHALL bound retry and cache durations, discard unsafe artwork and skip local or unidentified AntennaPod records with missing identifiers.

#### Scenario: Artwork includes credentials
- **WHEN** a safe directory result references artwork with embedded credentials
- **THEN** the result remains available with its artwork URL cleared.
