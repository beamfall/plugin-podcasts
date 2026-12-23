package podcasts

import sdk "github.com/beamfall/plugin-sdk"

// playerSpecs declares how the player presents an episode (ADR-0246). The
// episode spec extends the audio-long-form host preset with explicit skip
// intervals (15s back, 30s forward), playback options (speed, sleep timer,
// trim silence), and the skip-interval-scrubber horizontal input override, which
// keeps Left/Right skipping while the scrubber is focused (owner decision
// 2026-12-09). It lists no required capability, so a client that predates a
// field falls back to the preset. It selects every play, since every Media
// this plugin owns is an episode.
func playerSpecs() []sdk.PlayerSpec {
	return []sdk.PlayerSpec{{
		SchemaVersion: sdk.PlayerSpecSchemaVersion,
		ID:            "episode",
		Extends:       "audio-long-form",
		Skip: &sdk.PlayerSpecSkip{
			Back:    intPtr(15),
			Forward: intPtr(30),
		},
		Inputs: &sdk.PlayerSpecInputs{Horizontal: "skip-interval-scrubber"},
		PlaybackOptions: &sdk.PlayerSpecPlaybackOptions{
			Speed: &sdk.PlayerSpecSpeedOption{
				Offered:  boolPtr(true),
				Steps:    []float64{0.75, 1, 1.25, 1.5, 1.75, 2},
				Default:  floatPtr(1),
				Remember: "per-container",
			},
			SleepTimer: &sdk.PlayerSpecSleepTimerOption{
				Offered:        boolPtr(true),
				PresetsMinutes: []int{5, 15, 30, 45, 60},
				EndOfItem:      boolPtr(true),
				EndOfChapter:   boolPtr(true),
			},
			TrimSilence: &sdk.PlayerSpecOption{Offered: boolPtr(true)},
		},
		RequiredCapabilities: []string{},
	}}
}

func intPtr(v int) *int           { return &v }
func floatPtr(v float64) *float64 { return &v }
