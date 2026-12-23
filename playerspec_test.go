package podcasts_test

import (
	"encoding/json"
	"reflect"
	"testing"

	podcasts "github.com/beamfall/plugin-podcasts"
	sdk "github.com/beamfall/plugin-sdk"
)

// TestBundlePlayerSpecs pins the Player Specs the bundle declares
// (ADR-0246) and requires them to validate with no diagnostics at all,
// warnings included, against the bundle's own kinds, classes and actions.
func TestBundlePlayerSpecs(t *testing.T) {
	b := podcasts.Bundle()
	ctx := sdk.PlayerSpecContext{MediaClasses: b.MediaClasses}
	for _, kind := range b.EntityKinds {
		ctx.EntityKinds = append(ctx.EntityKinds, kind.Name)
	}
	for _, action := range b.Actions {
		ctx.Actions = append(ctx.Actions, action.ID)
	}
	raws := make([]json.RawMessage, 0, len(b.PlayerSpecs))
	for _, spec := range b.PlayerSpecs {
		if spec.SchemaVersion != sdk.PlayerSpecSchemaVersion {
			t.Errorf("spec %q schemaVersion = %d, want %d", spec.ID, spec.SchemaVersion, sdk.PlayerSpecSchemaVersion)
		}
		raw, err := json.Marshal(spec)
		if err != nil {
			t.Fatalf("marshal spec %q: %v", spec.ID, err)
		}
		raws = append(raws, raw)
	}
	accepted, diags := sdk.ValidatePlayerSpecs(raws, ctx)
	if len(diags) != 0 {
		t.Fatalf("ValidatePlayerSpecs diagnostics = %+v, want none", diags)
	}
	if want := []string{"episode"}; !reflect.DeepEqual(accepted, want) {
		t.Fatalf("accepted Player Specs = %v, want %v", accepted, want)
	}
	if got := b.PlayerSpecs[0].Inputs; got == nil || got.Horizontal != "skip-interval-scrubber" {
		t.Fatalf("episode inputs = %+v, want horizontal skip-interval-scrubber", got)
	}
	spec := b.PlayerSpecs[0]
	if spec.Skip == nil || spec.Skip.Back == nil || *spec.Skip.Back != 15 || spec.Skip.Forward == nil || *spec.Skip.Forward != 30 {
		t.Fatalf("episode skip = %+v, want back=15 forward=30", spec.Skip)
	}
	if spec.PlaybackOptions == nil {
		t.Fatalf("episode playbackOptions = nil, want speed, sleep-timer, trim-silence")
	}
	opts := spec.PlaybackOptions
	if opts.Speed == nil || opts.Speed.Offered == nil || !*opts.Speed.Offered ||
		opts.Speed.Default == nil || *opts.Speed.Default != 1 || opts.Speed.Remember != "per-container" ||
		!reflect.DeepEqual(opts.Speed.Steps, []float64{0.75, 1, 1.25, 1.5, 1.75, 2}) {
		t.Fatalf("episode playbackOptions.speed = %+v", opts.Speed)
	}
	if opts.SleepTimer == nil || opts.SleepTimer.Offered == nil || !*opts.SleepTimer.Offered ||
		opts.SleepTimer.EndOfItem == nil || !*opts.SleepTimer.EndOfItem ||
		opts.SleepTimer.EndOfChapter == nil || !*opts.SleepTimer.EndOfChapter ||
		!reflect.DeepEqual(opts.SleepTimer.PresetsMinutes, []int{5, 15, 30, 45, 60}) {
		t.Fatalf("episode playbackOptions.sleep-timer = %+v", opts.SleepTimer)
	}
	if opts.TrimSilence == nil || opts.TrimSilence.Offered == nil || !*opts.TrimSilence.Offered {
		t.Fatalf("episode playbackOptions.trim-silence = %+v, want offered=true", opts.TrimSilence)
	}
}
