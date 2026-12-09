# player-spec Specification

## Purpose

The Player Specs this plugin declares, which tell core and the clients how the player presents its Media (ADR-0246).

## Requirements

### Requirement: The bundle declares its Player Spec

This plugin SHALL declare a Player Spec (`episode`) with `schemaVersion` 1 and an explicit `requiredCapabilities`: the `audio-long-form` host preset with no overrides, so a podcast plays exactly as the tvOS podcast player did before Player Specs (tvOS 2a3cab67): 15/30 second skips, speed and sleep timer, chapters, Left/Right as skip. The specs SHALL pass the plugin-sdk validator with no diagnostics.

#### Scenario: Play an episode

- **WHEN** a client resolves the Player Spec for a podcast episode
- **THEN** the resolved spec equals the `audio-long-form` golden vector
