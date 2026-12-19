package sceneclothedit1

import (
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

func TestDefaultAssetEnvironmentMatchesImportedModel(t *testing.T) {
	defEnv, err := scenecore6.DefaultAssetEnvironment()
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
	sc, ds, err := LoadModelFS(fsys, "tri.obj", scenecore2.ImportOptions{Center: true, Ground: true})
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
