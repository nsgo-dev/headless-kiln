package scene

import (
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func TestDefaultAssetEnvironmentMatchesImportedModel(t *testing.T) {
	defEnv, err := DefaultAssetEnvironment()
	if err != nil {
		t.Fatalf("DefaultAssetEnvironment: %v", err)
	}
	if !defEnv.Present {
		t.Fatalf("expected DefaultAssetEnvironment.Present == true")
	}
	if defEnv.ToneMap.Exposure != 1 {
		t.Fatalf("ToneMap.Exposure = %v, want 1", defEnv.ToneMap.Exposure)
	}
	if defEnv.SkyCubemap == nil {
		t.Fatalf("expected DefaultAssetEnvironment.SkyCubemap != nil")
	}

	const minimalOBJ = "v 0 0 0\nv 1 0 0\nv 0 1 0\nf 1 2 3\n"
	fsys := fstest.MapFS{"tri.obj": {Data: []byte(minimalOBJ)}}
	sc, ds, err := LoadModelFS(fsys, "tri.obj", ImportOptions{Center: true, Ground: true})
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("LoadModelFS: err=%v ds=%v", err, ds)
	}
	impEnv := sc.Built.Environment

	if defEnv.Present != impEnv.Present ||
		defEnv.SkyKind != impEnv.SkyKind ||
		defEnv.Ambient != impEnv.Ambient ||
		defEnv.IBLIntensity != impEnv.IBLIntensity ||
		defEnv.ToneMap != impEnv.ToneMap ||
		(defEnv.SkyCubemap == nil) != (impEnv.SkyCubemap == nil) {
		t.Fatalf("DefaultAssetEnvironment drifted from LoadModelFS:\n got: %+v\nwant: %+v", defEnv, impEnv)
	}
}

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
	env, err := BuildEnvironment(&sceneformat.EnvironmentDoc{Exposure: &zero})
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
