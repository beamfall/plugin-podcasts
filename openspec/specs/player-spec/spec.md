# player-spec Specification

## Purpose

The Player Specs this plugin declares, which tell core and the clients how the player presents its Media (ADR-0246).

## Requirements

### Requirement: The bundle declares its Player Spec

The plugin SHALL declare an `episode` Player Spec with `schemaVersion` 1 and explicit `requiredCapabilities`. Use the `audio-long-form` host preset with one override, `inputs.horizontal: skip-interval-scrubber`. Preserve tvOS 2a3cab67 playback (owner decision 2026-12-09, CORE-3872) with 15/30 second skips, speed and sleep timer, chapters, Down for the queue and Left/Right to skip even when the scrubber has focus. The specs SHALL pass the plugin-sdk validator with no diagnostics.

#### Scenario: Play an episode

- **WHEN** a client resolves the Player Spec for a podcast episode
- **THEN** the resolved spec equals the `audio-long-form` resolution with `inputs.horizontal` `skip-interval-scrubber`
