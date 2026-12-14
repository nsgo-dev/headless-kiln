package scene

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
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

func TestStudioPresets(t *testing.T) {
	if p, err := ParseStudioPreset(""); err != nil || p != StudioPreset3Point {
		t.Fatalf("ParseStudioPreset(\"\") = (%q, %v), want (%q, nil)", p, err, StudioPreset3Point)
	}
	if _, err := ParseStudioPreset("unknown"); err == nil {
		t.Fatalf("ParseStudioPreset(\"unknown\") succeeded, want error")
	}
	for _, preset := range StudioPresets {
		got, err := ParseStudioPreset(preset)
		if err != nil || got != preset {
			t.Fatalf("ParseStudioPreset(%q) = (%q, %v)", preset, got, err)
		}
		b := &scenemodel.Built{}
		restore := ApplyStudioLightingWith(b, StudioOptions{Preset: preset})
		if len(b.Lights) == 0 {
			t.Fatalf("preset %q produced no lights", preset)
		}
		if !b.Environment.Present {
			t.Fatalf("preset %q did not mark Environment.Present", preset)
		}
		if b.Environment.SkyKind != sceneformat.SkyColor {
			t.Fatalf("preset %q SkyKind = %q, want %q", preset, b.Environment.SkyKind, sceneformat.SkyColor)
		}
		restore()
		if len(b.Lights) != 0 || b.Environment.Present {
			t.Fatalf("preset %q restore failed", preset)
		}
	}
}

func TestStudioRotate(t *testing.T) {
	b0 := &scenemodel.Built{}
	defer ApplyStudioLightingWith(b0, StudioOptions{Preset: StudioPreset3Point, RotateDeg: 0})()
	b90 := &scenemodel.Built{}
	defer ApplyStudioLightingWith(b90, StudioOptions{Preset: StudioPreset3Point, RotateDeg: 90})()

	if len(b0.Lights) != len(b90.Lights) || len(b0.Lights) == 0 {
		t.Fatalf("light count mismatch: %d vs %d", len(b0.Lights), len(b90.Lights))
	}
	dir0 := b0.Lights[0].Node.WorldTransform().Rot.RotateVec3(math3d.Vec3Forward())
	dir90 := b90.Lights[0].Node.WorldTransform().Rot.RotateVec3(math3d.Vec3Forward())
	// Rotating around Y by 90 deg rotates horizontal (X, Z) by 90 deg and preserves Y.
	if math.Abs(float64(dir0.Y-dir90.Y)) > 1e-4 {
		t.Fatalf("Y component changed under Y rotation: %v vs %v", dir0.Y, dir90.Y)
	}
	dotXZ := float64(dir0.X*dir90.X + dir0.Z*dir90.Z)
	if math.Abs(dotXZ) > 1e-4 {
		t.Fatalf("horizontal directions not orthogonal after 90 deg Y rotation: dir0=%v dir90=%v dotXZ=%v", dir0, dir90, dotXZ)
	}
}

func TestStudioHDRIOverride(t *testing.T) {
	// Build a small equirectangular HDR with a bright directional peak.
	const w, h = 32, 16
	hdr, err := render3d.NewHDRImage(w, h)
	if err != nil {
		t.Fatalf("NewHDRImage: %v", err)
	}
	// Paint left half warm bright and right half cool dim so any 90/180-deg rotation changes directional samples.
	for y := range h {
		for x := range w {
			if x < w/2 {
				hdr.RGB[y*w+x] = [3]float32{8.0, 4.0, 1.0}
			} else {
				hdr.RGB[y*w+x] = [3]float32{0.2, 0.4, 1.2}
			}
		}
	}

	var buf bytes.Buffer
	if err := render3d.EncodeHDR(&buf, hdr); err != nil {
		t.Fatalf("EncodeHDR: %v", err)
	}
	hdrPath := filepath.Join(t.TempDir(), "test.hdr")
	if err := os.WriteFile(hdrPath, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	b := &scenemodel.Built{}
	restore0, err := ApplyHDRIOverride(b, HDRIOptions{
		Path:        hdrPath,
		RotateDeg:   0,
		Strength:    1.75,
		StrengthSet: true,
	})
	if err != nil {
		t.Fatalf("ApplyHDRIOverride: %v", err)
	}
	if b.Environment.SkyKind != sceneformat.SkyHDR {
		t.Fatalf("SkyKind = %q, want %q", b.Environment.SkyKind, sceneformat.SkyHDR)
	}
	if b.Environment.SkyCubemap == nil || b.Environment.IBLPrefilter == nil {
		t.Fatalf("expected non-nil SkyCubemap and IBLPrefilter")
	}
	if b.Environment.IBLIntensity != 1.75 {
		t.Fatalf("IBLIntensity = %v, want 1.75", b.Environment.IBLIntensity)
	}
	sample0 := b.Environment.SkyCubemap.Sample(math3d.Vec3{X: 1, Y: 0, Z: 0})
	restore0()
	if b.Environment.Present || b.Environment.SkyCubemap != nil {
		t.Fatalf("restore did not recover original environment")
	}

	// Rotating by 90 degrees should change the sampled radiance along +X.
	restore90, err := ApplyHDRIOverride(b, HDRIOptions{
		Path:      hdrPath,
		RotateDeg: 90,
	})
	if err != nil {
		t.Fatalf("ApplyHDRIOverride(90): %v", err)
	}
	defer restore90()
	if b.Environment.IBLIntensity != 1.0 {
		t.Fatalf("default IBLIntensity = %v, want 1.0", b.Environment.IBLIntensity)
	}
	sample90 := b.Environment.SkyCubemap.Sample(math3d.Vec3{X: 1, Y: 0, Z: 0})
	if sample0 == sample90 {
		t.Fatalf("expected rotated HDRI sample to differ from unrotated: both %v", sample0)
	}

	// Missing file returns an error.
	if _, err := ApplyHDRIOverride(b, HDRIOptions{Path: filepath.Join(t.TempDir(), "missing.hdr")}); err == nil {
		t.Fatalf("expected error for missing HDRI file")
	}
}
