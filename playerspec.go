package podcasts

import sdk "github.com/beamfall/plugin-sdk"

// playerSpecs declares how the player presents an episode (ADR-0246). The
// episode spec is the audio-long-form host preset with one override, so a
// podcast plays as the tvOS podcast player did before Player Specs: 15/30
// second skips, speed and sleep timer, chapters, Down for the queue, and
// Left/Right as skip. The override, skip-interval-scrubber, keeps Left/Right
// skipping while the scrubber is focused (owner decision 2026-12-09); the
// preset's own skip-interval would scrub there. It lists no required
// capability, so a client that predates the value falls back to the preset.
// It selects every play, since every Media this plugin owns is an episode.
func playerSpecs() []sdk.PlayerSpec {
	return []sdk.PlayerSpec{{
		SchemaVersion:        sdk.PlayerSpecSchemaVersion,
		ID:                   "episode",
		Extends:              "audio-long-form",
		Inputs:               &sdk.PlayerSpecInputs{Horizontal: "skip-interval-scrubber"},
		RequiredCapabilities: []string{},
	}}
}
