package scenecore8

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestApplyStudioLightingSeedsZeroEnvironment(t *testing.T) {
	b := &scenemodel.Built{}
	restore := ApplyStudioLighting(b)
	if !b.Environment.Present {
		t.Fatalf("expected Present == true under studio lighting")
	}
	if b.Environment.ToneMap.Exposure != 1 {
		t.Fatalf("ToneMap.Exposure = %v, want 1", b.Environment.ToneMap.Exposure)
	}
	restore()
	if b.Environment.Present || b.Environment.ToneMap.Exposure != 0 {
		t.Fatalf("restore did not recover original zero environment: %+v", b.Environment)
	}
}

func TestApplyStudioLightingPreservesExplicitZeroExposure(t *testing.T) {
	zero := float32(0)
	env, err := scenecore3.BuildEnvironment(&sceneformat.EnvironmentDoc{Exposure: &zero})
	if err != nil {
		t.Fatalf("BuildEnvironment: %v", err)
	}
	b := &scenemodel.Built{Environment: env}
	restore := ApplyStudioLighting(b)
	defer restore()
	if b.Environment.ToneMap.Exposure != 0 {
		t.Fatalf("ToneMap.Exposure = %v, want 0 (explicitly authored)", b.Environment.ToneMap.Exposure)
	}
}
