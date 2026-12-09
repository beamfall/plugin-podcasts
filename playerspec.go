package podcasts

import sdk "github.com/beamfall/plugin-sdk"

// playerSpecs declares how the player presents an episode (ADR-0246). The
// episode spec is the audio-long-form host preset with no overrides, so a
// podcast plays exactly as the tvOS podcast player did before Player Specs:
// 15/30 second skips, speed and sleep timer, chapters, and Left/Right as skip.
// It selects every play, since every Media this plugin owns is an episode.
func playerSpecs() []sdk.PlayerSpec {
	return []sdk.PlayerSpec{{
		SchemaVersion:        sdk.PlayerSpecSchemaVersion,
		ID:                   "episode",
		Extends:              "audio-long-form",
		RequiredCapabilities: []string{},
	}}
}
