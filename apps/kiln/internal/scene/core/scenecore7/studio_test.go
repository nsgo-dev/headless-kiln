package scenecore7

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestStudioPresets(t *testing.T) {
	if p, err := scenecore6.ParseStudioPreset(""); err != nil || p != scenecore3.StudioPreset3Point {
		t.Fatalf("ParseStudioPreset(\"\") = (%q, %v), want (%q, nil)", p, err, scenecore3.StudioPreset3Point)
	}
	if _, err := scenecore6.ParseStudioPreset("unknown"); err == nil {
		t.Fatalf("ParseStudioPreset(\"unknown\") succeeded, want error")
	}
	for _, preset := range scenecore5.StudioPresets {
		got, err := scenecore6.ParseStudioPreset(preset)
		if err != nil || got != preset {
			t.Fatalf("ParseStudioPreset(%q) = (%q, %v)", preset, got, err)
		}
		b := &scenemodel.Built{}
		restore := ApplyStudioLightingWith(b, scenecore3.StudioOptions{Preset: preset})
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
	defer ApplyStudioLightingWith(b0, scenecore3.StudioOptions{Preset: scenecore3.StudioPreset3Point, RotateDeg: 0})()
	b90 := &scenemodel.Built{}
	defer ApplyStudioLightingWith(b90, scenecore3.StudioOptions{Preset: scenecore3.StudioPreset3Point, RotateDeg: 90})()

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
