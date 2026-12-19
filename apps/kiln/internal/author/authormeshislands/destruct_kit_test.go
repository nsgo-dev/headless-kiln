package authormeshislands

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

func TestDestructKitAllMaterialPresets(t *testing.T) {
	box, err := cadcore.Box(1, 1, 1) // volume = 1.0 m^3
	if err != nil {
		t.Fatalf("cad.Box: %v", err)
	}

	masses := make(map[string]float64, len(DestructMaterialNames))
	impulses := make(map[string]float64, len(DestructMaterialNames))

	for _, matName := range DestructMaterialNames {
		kit, err := BuildDestructibleKit(box, DestructKitOptions{
			Name:     "crate_" + matName,
			Chunks:   6,
			Material: matName,
			Seed:     11,
		})
		if err != nil {
			t.Fatalf("BuildDestructibleKit(%s): %v", matName, err)
		}
		m := kit.Manifest
		if m.MaterialPreset.Name != matName {
			t.Errorf("%s: preset name = %q", matName, m.MaterialPreset.Name)
		}
		if m.MaterialPreset.DensityKgM3 <= 0 || m.MaterialPreset.Friction <= 0 || m.MaterialPreset.BreakThreshold <= 0 {
			t.Errorf("%s: non-positive physical params: %+v", matName, m.MaterialPreset)
		}
		if m.MaterialPreset.Restitution < 0 || m.MaterialPreset.Restitution > 1 {
			t.Errorf("%s: restitution out of [0,1]: %v", matName, m.MaterialPreset.Restitution)
		}
		if math.Abs(m.TotalVolume-1.0) > 1e-3 {
			t.Errorf("%s: TotalVolume = %v, want 1.0", matName, m.TotalVolume)
		}
		wantMass := m.TotalVolume * m.MaterialPreset.DensityKgM3
		if math.Abs(m.TotalMassKg-wantMass) > 1.0 {
			t.Errorf("%s: TotalMassKg = %v, want ~%v", matName, m.TotalMassKg, wantMass)
		}
		if m.RecommendedSwapImpulse <= 0 || math.IsNaN(m.RecommendedSwapImpulse) || math.IsInf(m.RecommendedSwapImpulse, 0) {
			t.Errorf("%s: invalid RecommendedSwapImpulse = %v", matName, m.RecommendedSwapImpulse)
		}
		masses[matName] = m.TotalMassKg
		impulses[matName] = m.RecommendedSwapImpulse
	}

	// Verify realistic mass scaling across presets: wood < ceramic < concrete < glass < stone < metal.
	if !(masses["wood"] < masses["ceramic"] &&
		masses["ceramic"] < masses["concrete"] &&
		masses["concrete"] < masses["glass"] &&
		masses["glass"] < masses["stone"] &&
		masses["stone"] < masses["metal"]) {
		t.Errorf("unexpected mass scaling across presets: %+v", masses)
	}

	// Verify swap impulse scales realistically: glass < ceramic < wood < concrete < stone < metal.
	if !(impulses["glass"] < impulses["ceramic"] &&
		impulses["ceramic"] < impulses["wood"] &&
		impulses["wood"] < impulses["concrete"] &&
		impulses["concrete"] < impulses["stone"] &&
		impulses["stone"] < impulses["metal"]) {
		t.Errorf("unexpected swap impulse scaling across presets: %+v", impulses)
	}
}

func TestDestructKitImpactRadialBiasAndExplosionDir(t *testing.T) {
	box, err := cadcore.Box(2, 2, 2)
	if err != nil {
		t.Fatalf("cad.Box: %v", err)
	}
	impact := cadcore.Vec3{X: 0.9, Y: 0.9, Z: 0.9}

	biased, err := BuildDestructibleKit(box, DestructKitOptions{
		Chunks:     16,
		Material:   "glass",
		Impact:     &impact,
		RadialBias: 0.9,
		Seed:       7,
	})
	if err != nil {
		t.Fatalf("biased BuildDestructibleKit: %v", err)
	}
	uniform, err := BuildDestructibleKit(box, DestructKitOptions{
		Chunks:     16,
		Material:   "glass",
		Impact:     &impact,
		RadialBias: 0.0,
		Seed:       7,
	})
	if err != nil {
		t.Fatalf("uniform BuildDestructibleKit: %v", err)
	}

	avgDist := func(chunks []DestructChunkRecord) float64 {
		var sum float64
		for _, ch := range chunks {
			d := cadcore.Vec3{X: ch.CenterOfMass[0], Y: ch.CenterOfMass[1], Z: ch.CenterOfMass[2]}.Sub(impact).Len()
			sum += d
		}
		return sum / float64(len(chunks))
	}
	if avgDist(biased.Manifest.Chunks) >= avgDist(uniform.Manifest.Chunks) {
		t.Errorf("radial bias did not cluster shards closer to impact: biased=%v uniform=%v",
			avgDist(biased.Manifest.Chunks), avgDist(uniform.Manifest.Chunks))
	}

	// Verify explosionDir points outward from impact point.
	for _, ch := range biased.Manifest.Chunks {
		delta := cadcore.Vec3{X: ch.CenterOfMass[0], Y: ch.CenterOfMass[1], Z: ch.CenterOfMass[2]}.Sub(impact)
		if delta.Len() < 1e-6 {
			continue
		}
		wantDir := delta.Norm()
		gotDir := cadcore.Vec3{X: ch.ExplosionDir[0], Y: ch.ExplosionDir[1], Z: ch.ExplosionDir[2]}
		if dot := wantDir.Dot(gotDir); dot < 0.999 {
			t.Errorf("%s explosionDir=%v does not align with outward vector from impact %v (dot=%v)",
				ch.Name, gotDir, wantDir, dot)
		}
	}
}

func TestDestructKitDeterminism(t *testing.T) {
	box, err := cadcore.Box(1.5, 2.0, 1.0)
	if err != nil {
		t.Fatalf("cad.Box: %v", err)
	}
	impact := cadcore.Vec3{X: 0.2, Y: 0.4, Z: -0.1}
	opts := DestructKitOptions{
		Name:           "pillar",
		Chunks:         10,
		Material:       "stone",
		Impact:         &impact,
		RadialBias:     0.65,
		ExplodePreview: 0.15,
		Seed:           99,
	}
	a, err := BuildDestructibleKit(box, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	b, err := BuildDestructibleKit(box, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(a.IntactGLB, b.IntactGLB) {
		t.Errorf("IntactGLB is not deterministic")
	}
	if !bytes.Equal(a.FracturedGLB, b.FracturedGLB) {
		t.Errorf("FracturedGLB is not deterministic")
	}
	if !bytes.Equal(a.ManifestJSON, b.ManifestJSON) {
		t.Errorf("ManifestJSON is not deterministic")
	}
}

func TestDestructKitInvalidOptions(t *testing.T) {
	box, err := cadcore.Box(1, 1, 1)
	if err != nil {
		t.Fatalf("cad.Box: %v", err)
	}
	if _, err := BuildDestructibleKit(nil, DestructKitOptions{}); err == nil {
		t.Errorf("expected error for nil mesh")
	}
	if _, err := BuildDestructibleKit(box, DestructKitOptions{Chunks: -1}); err == nil {
		t.Errorf("expected error for negative chunks")
	}
	if _, err := BuildDestructibleKit(box, DestructKitOptions{Material: "unobtanium"}); err == nil {
		t.Errorf("expected error for unknown material")
	}
	if _, err := BuildDestructibleKit(box, DestructKitOptions{RadialBias: 1.5}); err == nil {
		t.Errorf("expected error for radial-bias > 1")
	}
	if _, err := BuildDestructibleKit(box, DestructKitOptions{ExplodePreview: -0.1}); err == nil {
		t.Errorf("expected error for negative explode-preview")
	}
	badRough := 1.2
	if _, err := BuildDestructibleKit(box, DestructKitOptions{InnerRoughness: &badRough}); err == nil {
		t.Errorf("expected error for inner-roughness > 1")
	}
}
