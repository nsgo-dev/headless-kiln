package scenevfx

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestBuildEmitterAllPresetsDeterminismAndGLBRoundTrip(t *testing.T) {
	dir := t.TempDir()
	presets := EmitterPresets()
	if len(presets) != 8 {
		t.Fatalf("expected 8 emitter presets, got %d (%v)", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			resA, err := BuildEmitter(EmitterSpec{Preset: preset, Seed: 7})
			if err != nil {
				t.Fatalf("BuildEmitter(%s) failed: %v", preset, err)
			}
			resB, err := BuildEmitter(EmitterSpec{Preset: preset, Seed: 7})
			if err != nil {
				t.Fatalf("second BuildEmitter(%s) failed: %v", preset, err)
			}

			jsonA, err := json.Marshal(resA.Definition)
			if err != nil {
				t.Fatalf("marshal def A: %v", err)
			}
			jsonB, err := json.Marshal(resB.Definition)
			if err != nil {
				t.Fatalf("marshal def B: %v", err)
			}
			if !bytes.Equal(jsonA, jsonB) {
				t.Fatalf("emitter definition for %s is not deterministic", preset)
			}

			def := resA.Definition
			if def.Version != EmitterSpecVersion || def.Preset != preset || def.Name == "" {
				t.Fatalf("invalid definition header: %+v", def)
			}
			if def.BlendMode != EmitterBlendAdditive && def.BlendMode != EmitterBlendAlpha {
				t.Fatalf("unexpected blend mode %q", def.BlendMode)
			}
			if def.Alignment != EmitterAlignBillboard && def.Alignment != EmitterAlignVelocity {
				t.Fatalf("unexpected alignment %q", def.Alignment)
			}
			if len(def.ColorOverLife) < 2 || len(def.SizeOverLife) < 2 {
				t.Fatalf("expected at least 2 color and size stops, got color=%d size=%d", len(def.ColorOverLife), len(def.SizeOverLife))
			}
			if def.ActiveParticles <= 0 || def.ActiveParticles != len(resA.Particles) {
				t.Fatalf("expected active particles > 0, got def=%d slice=%d", def.ActiveParticles, len(resA.Particles))
			}
			if def.ActiveParticles > def.Emission.MaxParticles {
				t.Fatalf("active particles %d exceeded maxParticles %d", def.ActiveParticles, def.Emission.MaxParticles)
			}

			// Verify finite values and bounding box containment for every simulated particle.
			for i, p := range resA.Particles {
				for k := 0; k < 3; k++ {
					if !isFiniteF64(p.Position[k]) || !isFiniteF64(p.Velocity[k]) {
						t.Fatalf("particle %d has non-finite kinematics: pos=%v vel=%v", i, p.Position, p.Velocity)
					}
					if p.Position[k] < def.Bounds.Min[k]-1e-4 || p.Position[k] > def.Bounds.Max[k]+1e-4 {
						t.Fatalf("particle %d axis %d (%v) outside bounds [%v, %v]", i, k, p.Position[k], def.Bounds.Min[k], def.Bounds.Max[k])
					}
				}
				if !isFiniteF64(p.Size) || p.Size < 0 {
					t.Fatalf("particle %d invalid size %v", i, p.Size)
				}
				for ch := 0; ch < 4; ch++ {
					if !isFiniteF64(p.Color[ch]) || p.Color[ch] < 0 || p.Color[ch] > 1 {
						t.Fatalf("particle %d invalid color channel %d: %v", i, ch, p.Color)
					}
				}
			}

			// Bake preview GLB and verify determinism, geometry attributes, and round-trip load.
			scA, stA, err := BuildEmitterPreviewMesh(resA)
			if err != nil {
				t.Fatalf("BuildEmitterPreviewMesh A(%s): %v", preset, err)
			}
			scB, stB, err := BuildEmitterPreviewMesh(resB)
			if err != nil {
				t.Fatalf("BuildEmitterPreviewMesh B(%s): %v", preset, err)
			}
			if stA != stB {
				t.Fatalf("preview stats not deterministic: %+v vs %+v", stA, stB)
			}
			if stA.Particles != def.ActiveParticles || stA.Vertices != def.ActiveParticles*4 || stA.Triangles != def.ActiveParticles*2 {
				t.Fatalf("unexpected quad topology: %+v (active=%d)", stA, def.ActiveParticles)
			}
			if !stA.HasUVs || !stA.HasNormals || !stA.HasTangents || !stA.HasVertexColors {
				t.Fatalf("missing preview mesh attributes: %+v", stA)
			}

			part := scA.Built.Drawables[0].Parts[0]
			if part.Material.AlphaMode != render3d.AlphaBlend || !part.Material.DoubleSided || !part.Material.Unlit {
				t.Fatalf("unexpected preview material flags: alpha=%v doubleSided=%v unlit=%v",
					part.Material.AlphaMode, part.Material.DoubleSided, part.Material.Unlit)
			}
			for i, uv := range part.Mesh.UVs {
				if uv.X < -1e-5 || uv.X > 1+1e-5 || uv.Y < -1e-5 || uv.Y > 1+1e-5 {
					t.Fatalf("vertex %d UV out of [0,1]^2: %v", i, uv)
				}
			}
			for i, n := range part.Mesh.Normals {
				l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
				if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
					t.Fatalf("vertex %d non-unit normal %v (len=%v)", i, n, l)
				}
			}

			glbA, rep, err := sceneexportglb.ExportGLB(scA.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB A(%s): %v", preset, err)
			}
			glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB B(%s): %v", preset, err)
			}
			if !bytes.Equal(glbA, glbB) {
				t.Fatalf("GLB preview for %s is not byte-identical", preset)
			}
			if rep.Meshes != 1 || rep.Materials != 1 {
				t.Fatalf("expected 1 mesh and 1 material, got meshes=%d materials=%d", rep.Meshes, rep.Materials)
			}

			// Write and reload the GLB to verify valid glTF 2.0 round-trip.
			glbName := preset + ".glb"
			if err := os.WriteFile(filepath.Join(dir, glbName), glbA, 0o644); err != nil {
				t.Fatalf("write glb: %v", err)
			}
			reloaded, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(dir), glbName, scenecore2.ImportOptions{})
			if err != nil {
				t.Fatalf("reload %s: %v (diags: %v)", glbName, err, ds)
			}
			var reloadedTris int
			for _, d := range reloaded.Built.Drawables {
				for _, p := range d.Parts {
					reloadedTris += len(p.Mesh.Indices) / 3
				}
			}
			if reloadedTris != stA.Triangles {
				t.Fatalf("reloaded GLB triangles = %d, want %d", reloadedTris, stA.Triangles)
			}
		})
	}
}

func TestEvaluateColorAndSizeOverLife(t *testing.T) {
	colorStops := []EmitterColorStop{
		{T: 0.0, RGBA: [4]float64{1.0, 0.0, 0.0, 1.0}},
		{T: 0.5, RGBA: [4]float64{0.0, 1.0, 0.0, 0.5}},
		{T: 1.0, RGBA: [4]float64{0.0, 0.0, 1.0, 0.0}},
	}
	// Clamping below 0 and above 1.
	if got := EvaluateColorOverLife(colorStops, -0.5); got != [4]float64{1, 0, 0, 1} {
		t.Fatalf("t=-0.5 color = %v, want [1 0 0 1]", got)
	}
	if got := EvaluateColorOverLife(colorStops, 1.5); got != [4]float64{0, 0, 1, 0} {
		t.Fatalf("t=1.5 color = %v, want [0 0 1 0]", got)
	}
	// Midpoint between 0.0 and 0.5.
	mid := EvaluateColorOverLife(colorStops, 0.25)
	wantMid := [4]float64{0.5, 0.5, 0.0, 0.75}
	for i := 0; i < 4; i++ {
		if math.Abs(mid[i]-wantMid[i]) > 1e-9 {
			t.Fatalf("t=0.25 color[%d] = %v, want %v", i, mid[i], wantMid[i])
		}
	}
	// Empty stops default to opaque white.
	if got := EvaluateColorOverLife(nil, 0.5); got != [4]float64{1, 1, 1, 1} {
		t.Fatalf("empty color stops = %v, want [1 1 1 1]", got)
	}

	sizeStops := []EmitterSizeStop{
		{T: 0.0, Scale: 0.2},
		{T: 0.5, Scale: 1.0},
		{T: 1.0, Scale: 0.4},
	}
	if got := EvaluateSizeOverLife(sizeStops, -1); math.Abs(got-0.2) > 1e-9 {
		t.Fatalf("t=-1 size = %v, want 0.2", got)
	}
	if got := EvaluateSizeOverLife(sizeStops, 0.25); math.Abs(got-0.6) > 1e-9 {
		t.Fatalf("t=0.25 size = %v, want 0.6", got)
	}
	if got := EvaluateSizeOverLife(sizeStops, 0.75); math.Abs(got-0.7) > 1e-9 {
		t.Fatalf("t=0.75 size = %v, want 0.7", got)
	}
	if got := EvaluateSizeOverLife(sizeStops, 2.0); math.Abs(got-0.4) > 1e-9 {
		t.Fatalf("t=2.0 size = %v, want 0.4", got)
	}
	if got := EvaluateSizeOverLife(nil, 0.5); got != 1.0 {
		t.Fatalf("empty size stops = %v, want 1.0", got)
	}
}

func TestBuildEmitterOverridesAndValidation(t *testing.T) {
	// Test all emitter shapes and explicit physics overrides.
	simT := 0.8
	rate := 60.0
	speed := 3.0
	grav := -4.5
	spread := 22.0
	for _, shape := range EmitterShapes() {
		res, err := BuildEmitter(EmitterSpec{
			Preset:   EmitterPresetFire,
			Shape:    shape,
			Time:     &simT,
			Count:    40,
			Rate:     &rate,
			Lifetime: 1.2,
			Speed:    &speed,
			Gravity:  &grav,
			Spread:   &spread,
			Scale:    1.5,
			Seed:     99,
		})
		if err != nil {
			t.Fatalf("BuildEmitter shape=%s failed: %v", shape, err)
		}
		if res.Definition.Shape.Type != shape {
			t.Fatalf("expected shape %q, got %q", shape, res.Definition.Shape.Type)
		}
		if res.Definition.ActiveParticles == 0 || res.Definition.ActiveParticles > 40 {
			t.Fatalf("shape=%s unexpected active particles %d", shape, res.Definition.ActiveParticles)
		}
		if math.Abs(res.Definition.Physics.Gravity[1]-(-4.5*1.5)) > 1e-5 {
			t.Fatalf("shape=%s gravity Y = %v, want %v", shape, res.Definition.Physics.Gravity[1], -4.5*1.5)
		}
	}

	// Validation error cases.
	negTime := -0.1
	negRate := -5.0
	negSpeed := -1.0
	badSpread := 400.0
	cases := []EmitterSpec{
		{Preset: "unknown-preset"},
		{Preset: EmitterPresetSparks, Shape: "pyramid"},
		{Preset: EmitterPresetSparks, Time: &negTime},
		{Preset: EmitterPresetSparks, Count: -1},
		{Preset: EmitterPresetSparks, Rate: &negRate},
		{Preset: EmitterPresetSparks, Lifetime: -0.5},
		{Preset: EmitterPresetSparks, Speed: &negSpeed},
		{Preset: EmitterPresetSparks, Spread: &badSpread},
		{Preset: EmitterPresetSparks, Scale: -1.0},
	}
	for i, spec := range cases {
		if _, err := BuildEmitter(spec); err == nil {
			t.Errorf("case %d (%+v): expected validation error, got nil", i, spec)
		}
	}

	// Muzzle flash after its lifetime expires produces 0 active particles and refuses preview mesh bake.
	lateTime := 2.0
	lateRes, err := BuildEmitter(EmitterSpec{Preset: EmitterPresetMuzzleFlash, Time: &lateTime})
	if err != nil {
		t.Fatalf("BuildEmitter late muzzle-flash: %v", err)
	}
	if lateRes.Definition.ActiveParticles != 0 {
		t.Fatalf("expected 0 active particles after muzzle-flash expires, got %d", lateRes.Definition.ActiveParticles)
	}
	if _, _, err := BuildEmitterPreviewMesh(lateRes); err == nil {
		t.Fatalf("expected error baking preview mesh with 0 active particles")
	}
}
