package scenelighting

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func sampleMoodScene() *sceneformat.SceneDoc {
	sunIntensity := float32(3.0)
	torchIntensity := float32(1.8)
	scale := float32(2.0)
	fov := float32(40)
	return &sceneformat.SceneDoc{
		Version: sceneformat.CurrentVersion,
		Name:    "Test Arena",
		NavMesh: "levels/arena.navmesh.yaml",
		Environment: &sceneformat.EnvironmentDoc{
			Antialiasing: "msaa4x",
			SSAO: &sceneformat.SSAODoc{
				Intensity: 0.5,
				Radius:    0.25,
				Samples:   12,
			},
		},
		Layers: []sceneformat.LayerDoc{
			{
				Name: "main",
				Objects: []sceneformat.ObjectDoc{
					{
						ID:   "cam",
						X:    1.5,
						Y:    2.0,
						PosZ: 5.0,
						RotX: -0.2,
						Camera: &sceneformat.Camera3DDoc{
							FOV:     &fov,
							Current: true,
						},
					},
					{
						ID:   "old_sun",
						Y:    6.0,
						RotX: -0.9,
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightDirectional,
							Color:     "#ffffff",
							Intensity: &sunIntensity,
							Shadows:   true,
						},
					},
					{
						ID:   "torch_1",
						X:    -1.0,
						Y:    1.4,
						PosZ: 0.5,
						Light: &sceneformat.LightDoc{
							Kind:      sceneformat.LightPoint,
							Color:     "#ff7722",
							Intensity: &torchIntensity,
							Range:     4.0,
						},
					},
					{
						ID:       "hero",
						X:        0.25,
						Y:        0.0,
						PosZ:     -0.5,
						ScaleX:   &scale,
						Model:    "models/hero.glb",
						Material: "materials/hero.material.yaml",
					},
					{
						ID:       "floor",
						Mesh:     "plane",
						Material: "materials/floor.material.yaml",
					},
				},
			},
		},
	}
}

func TestApplyMoodAllPresetsRoundTripAndDeterministic(t *testing.T) {
	wantPresets := []string{"dungeon", "forest", "desert", "cyberpunk", "snow", "sunset", "horror"}
	gotNames := MoodPresetNames()
	if len(gotNames) != len(wantPresets) {
		t.Fatalf("got %d presets %v, want %d", len(gotNames), gotNames, len(wantPresets))
	}
	for i, name := range wantPresets {
		if gotNames[i] != name {
			t.Errorf("preset[%d] = %q, want %q", i, gotNames[i], name)
		}
	}

	for _, name := range wantPresets {
		t.Run(name, func(t *testing.T) {
			docA := sampleMoodScene()
			repA, err := ApplyMood(docA, name, DefaultMoodOptions())
			if err != nil {
				t.Fatalf("ApplyMood(%q): %v", name, err)
			}
			if repA.Preset != name {
				t.Errorf("report.Preset = %q, want %q", repA.Preset, name)
			}
			if repA.LightsReplaced != 1 {
				t.Errorf("report.LightsReplaced = %d, want 1", repA.LightsReplaced)
			}
			if len(repA.LightsAdded) != 3 {
				t.Errorf("report.LightsAdded = %v, want 3 lights", repA.LightsAdded)
			}
			if repA.TargetLayer != "main" {
				t.Errorf("report.TargetLayer = %q, want main", repA.TargetLayer)
			}

			encodedA, err := sceneformat.Encode(docA)
			if err != nil {
				t.Fatalf("Encode(%q): %v", name, err)
			}
			parsed, err := sceneformat.Parse(encodedA)
			if err != nil {
				t.Fatalf("Parse round-trip(%q): %v", name, err)
			}

			// Verify determinism on a second independent run.
			docB := sampleMoodScene()
			if _, err := ApplyMood(docB, name, DefaultMoodOptions()); err != nil {
				t.Fatalf("second ApplyMood(%q): %v", name, err)
			}
			encodedB, err := sceneformat.Encode(docB)
			if err != nil {
				t.Fatalf("second Encode(%q): %v", name, err)
			}
			if !bytes.Equal(encodedA, encodedB) {
				t.Errorf("ApplyMood(%q) is not deterministic", name)
			}

			// Verify metadata, non-mood environment fields, cameras, models, meshes and point lights are preserved.
			if parsed.Name != "Test Arena" || parsed.NavMesh != "levels/arena.navmesh.yaml" {
				t.Errorf("metadata altered: name=%q navMesh=%q", parsed.Name, parsed.NavMesh)
			}
			if parsed.Environment == nil || parsed.Environment.Antialiasing != "msaa4x" || parsed.Environment.SSAO == nil {
				t.Errorf("unrelated environment settings were not preserved: %+v", parsed.Environment)
			}
			if parsed.Environment.Sky == nil || parsed.Environment.Fog == nil || parsed.Environment.Exposure == nil {
				t.Fatalf("environment missing sky/fog/exposure: %+v", parsed.Environment)
			}
			if parsed.Environment.Fog.Mode == sceneformat.FogOff {
				t.Errorf("preset %q should enable fog by default", name)
			}

			byID := map[string]sceneformat.ObjectDoc{}
			for _, obj := range parsed.Layers[0].Objects {
				byID[obj.ID] = obj
			}
			if _, ok := byID["old_sun"]; ok {
				t.Errorf("old standalone directional light was not replaced")
			}
			for _, keep := range []string{"cam", "torch_1", "hero", "floor", "mood_key", "mood_fill", "mood_rim"} {
				if _, ok := byID[keep]; !ok {
					t.Errorf("expected object %q to exist in output scene", keep)
				}
			}
			if byID["hero"].Model != "models/hero.glb" || byID["hero"].Material != "materials/hero.material.yaml" || byID["hero"].X != 0.25 {
				t.Errorf("hero object altered: %+v", byID["hero"])
			}
			if byID["torch_1"].Light == nil || byID["torch_1"].Light.Kind != sceneformat.LightPoint {
				t.Errorf("practical point light altered: %+v", byID["torch_1"])
			}
		})
	}
}

func TestApplyMoodIntensityAndFogMultipliers(t *testing.T) {
	basePreset, err := LookupMoodPreset("dungeon")
	if err != nil {
		t.Fatal(err)
	}

	// Exp2 fog + intensity scaling.
	doc := sampleMoodScene()
	_, err = ApplyMood(doc, "dungeon", MoodOptions{Intensity: 2.0, Fog: 0.5})
	if err != nil {
		t.Fatalf("ApplyMood: %v", err)
	}
	wantAmb := roundFloat32(float64(basePreset.AmbientIntensity) * 2.0)
	if *doc.Environment.AmbientIntensity != wantAmb {
		t.Errorf("ambientIntensity = %v, want %v", *doc.Environment.AmbientIntensity, wantAmb)
	}
	wantDens := roundFloat32(float64(basePreset.Fog.Density) * 0.5)
	if doc.Environment.Fog.Density != wantDens {
		t.Errorf("fog density = %v, want %v", doc.Environment.Fog.Density, wantDens)
	}
	var keyLight *sceneformat.LightDoc
	for _, o := range doc.Layers[0].Objects {
		if o.ID == "mood_key" {
			keyLight = o.Light
		}
	}
	if keyLight == nil {
		t.Fatal("mood_key not found")
	}
	wantKey := roundFloat32(float64(basePreset.Lights[0].Intensity) * 2.0)
	if *keyLight.Intensity != wantKey {
		t.Errorf("key intensity = %v, want %v", *keyLight.Intensity, wantKey)
	}

	// Fog == 0 disables fog cleanly.
	docNoFog := sampleMoodScene()
	rep, err := ApplyMood(docNoFog, "horror", MoodOptions{Intensity: 1.0, Fog: 0})
	if err != nil {
		t.Fatalf("ApplyMood fog=0: %v", err)
	}
	if rep.FogMode != string(sceneformat.FogOff) || docNoFog.Environment.Fog.Mode != sceneformat.FogOff {
		t.Errorf("fog=0 got mode %q, want off", docNoFog.Environment.Fog.Mode)
	}

	// Linear fog scaling (desert): higher multiplier brings start/end closer.
	desertPreset, _ := LookupMoodPreset("desert")
	docLinear := sampleMoodScene()
	if _, err := ApplyMood(docLinear, "desert", MoodOptions{Intensity: 1.0, Fog: 2.0}); err != nil {
		t.Fatalf("ApplyMood desert fog=2: %v", err)
	}
	if docLinear.Environment.Fog.Start != roundFloat32(float64(desertPreset.Fog.Start)/2.0) {
		t.Errorf("linear fog start = %v, want %v", docLinear.Environment.Fog.Start, roundFloat32(float64(desertPreset.Fog.Start)/2.0))
	}
	if docLinear.Environment.Fog.End != roundFloat32(float64(desertPreset.Fog.End)/2.0) {
		t.Errorf("linear fog end = %v, want %v", docLinear.Environment.Fog.End, roundFloat32(float64(desertPreset.Fog.End)/2.0))
	}
}

func TestApplyMoodIdempotentSwapAndVersionUpgrade(t *testing.T) {
	doc := &sceneformat.SceneDoc{
		Version: 2,
		Name:    "Legacy",
	}
	rep1, err := ApplyMood(doc, "forest", DefaultMoodOptions())
	if err != nil {
		t.Fatalf("first ApplyMood: %v", err)
	}
	if !rep1.VersionUpgraded || doc.Version != sceneformat.CurrentVersion {
		t.Errorf("expected version upgrade to %d, got %d (upgraded=%v)", sceneformat.CurrentVersion, doc.Version, rep1.VersionUpgraded)
	}
	if len(doc.Layers) != 1 || len(doc.Layers[0].Objects) != 3 {
		t.Fatalf("expected 1 layer with 3 mood lights, got %+v", doc.Layers)
	}

	// Re-apply a different preset: old 3 mood lights should be cleanly replaced, not duplicated.
	rep2, err := ApplyMood(doc, "cyberpunk", DefaultMoodOptions())
	if err != nil {
		t.Fatalf("second ApplyMood: %v", err)
	}
	if rep2.LightsReplaced != 3 || len(doc.Layers[0].Objects) != 3 {
		t.Errorf("expected 3 replaced and 3 total lights, got replaced=%d total=%d", rep2.LightsReplaced, len(doc.Layers[0].Objects))
	}
}

func TestApplyMoodErrors(t *testing.T) {
	if _, err := ApplyMood(nil, "dungeon", DefaultMoodOptions()); err == nil {
		t.Error("expected error for nil doc")
	}
	if _, err := ApplyMood(sampleMoodScene(), "tropical", DefaultMoodOptions()); err == nil {
		t.Error("expected error for unknown preset")
	}
	if _, err := ApplyMood(sampleMoodScene(), "dungeon", MoodOptions{Intensity: -0.5, Fog: 1}); err == nil {
		t.Error("expected error for negative intensity")
	}
	if _, err := ApplyMood(sampleMoodScene(), "dungeon", MoodOptions{Intensity: 1, Fog: math.NaN()}); err == nil {
		t.Error("expected error for NaN fog")
	}
}
