package scenespline

import (
	"bytes"
	"encoding/json"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/landscape/landtest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// buildSlopedEcosystemTestTerrain constructs a deterministic 64x64m terrain Scene with:
//   - a low basin (y < 2.0) for water-level exclusion testing,
//   - a gentle forested plateau/slope (0..18 deg),
//   - a steep rocky slope/ridge (22..44 deg),
//   - a sheer cliff face (> 65 deg).
func buildSlopedEcosystemTestTerrain(t *testing.T) *sceneclothedit1.Scene {
	t.Helper()
	const (
		resX  = 65
		resZ  = 65
		sizeX = 64.0
		sizeZ = 64.0
	)

	heightAt := func(x, z float64) float64 {
		// Low water basin on the west side (x < -16).
		if x < -16 {
			return 0.5 + 0.08*(x+32)
		}
		// Gentle rolling meadow/forest from x in [-16, 8].
		if x < 8 {
			u := (x + 16) / 24.0
			return 1.8 + 4.5*u + 0.6*math.Sin(z*0.18)*math.Cos(x*0.15)
		}
		// Steep rocky slope (~30-38 deg) from x in [8, 22].
		if x < 22 {
			u := (x - 8) / 14.0
			return 6.3 + 9.2*u + 0.35*math.Sin(z*0.25)
		}
		// Sheer cliff (> 65 deg) from x in [22, 26], then high ledge.
		if x < 26 {
			u := (x - 22) / 4.0
			return 15.5 + 11.5*u
		}
		return 27.0 + 0.2*math.Sin(z*0.2)
	}

	positions := make([]math3d.Vec3, 0, resX*resZ)
	normals := make([]math3d.Vec3, 0, resX*resZ)
	uvs := make([]math3d.Vec2, 0, resX*resZ)
	for iz := range resZ {
		fz := float64(iz) / float64(resZ-1)
		z := (fz - 0.5) * sizeZ
		for ix := range resX {
			fx := float64(ix) / float64(resX-1)
			x := (fx - 0.5) * sizeX
			y := heightAt(x, z)
			positions = append(positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
			normals = append(normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
			uvs = append(uvs, math3d.Vec2{X: float32(fx), Y: float32(fz)})
		}
	}

	indices := make([]uint32, 0, (resX-1)*(resZ-1)*6)
	for iz := range resZ - 1 {
		for ix := range resX - 1 {
			v00 := uint32(iz*resX + ix)
			v10 := v00 + 1
			v01 := v00 + uint32(resX)
			v11 := v01 + 1
			indices = append(indices, v00, v01, v11, v00, v11, v10)
		}
	}

	mesh := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("terrain")
	if err := root.AddChild(node); err != nil {
		t.Fatalf("add terrain node: %v", err)
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"terrain": node},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "terrain",
				Node:   node,
				Parts: []scenemodel.Part{
					{
						MeshID:     1,
						MaterialID: 1,
						Mesh:       mesh,
						Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 0.45, Y: 0.48, Z: 0.36, W: 1}, Roughness: 0.9},
					},
				},
			},
		},
	}
	return &sceneclothedit1.Scene{Built: built}
}

func TestBuildEcosystemAllPresets(t *testing.T) {
	terrain := buildSlopedEcosystemTestTerrain(t)
	const waterLevel = 2.0

	presets := EcosystemPresets()
	if len(presets) != 6 {
		t.Fatalf("expected 6 ecosystem presets, got %d: %v", len(presets), presets)
	}

	for _, name := range presets {
		t.Run(name, func(t *testing.T) {
			p, err := ParseEcosystemPreset(name)
			if err != nil {
				t.Fatalf("ParseEcosystemPreset(%q): %v", name, err)
			}

			res, err := BuildEcosystem(terrain, EcosystemOptions{
				Preset:        p,
				Density:       1.2,
				HasWaterLevel: true,
				WaterLevel:    waterLevel,
				MaxInstances:  240,
				Seed:          42,
			})
			if err != nil {
				t.Fatalf("BuildEcosystem(%s): %v", name, err)
			}

			if len(res.Assets) != 4 {
				t.Fatalf("expected 4 prototype assets, got %d", len(res.Assets))
			}
			if res.Manifest.Stats.TotalInstances == 0 {
				t.Fatalf("preset %s placed zero instances", name)
			}
			if res.Manifest.Stats.TotalInstances > 240 {
				t.Fatalf("total instances %d exceeded max-instances 240", res.Manifest.Stats.TotalInstances)
			}
			if res.Manifest.WaterLevel == nil || *res.Manifest.WaterLevel != waterLevel {
				t.Fatalf("expected waterLevel=%.2f in manifest, got %v", waterLevel, res.Manifest.WaterLevel)
			}
			if res.Manifest.Stats.DrawCallBatches < 1 {
				t.Fatalf("expected >= 1 draw-call batch, got %d", res.Manifest.Stats.DrawCallBatches)
			}

			// Verify all 4 layers are present in manifest and valid JSON round-trips.
			var decoded EcosystemManifest
			if err := json.Unmarshal(res.ManifestJSON, &decoded); err != nil {
				t.Fatalf("unmarshal ecosystem.json: %v", err)
			}
			if len(decoded.Layers) != 4 {
				t.Fatalf("expected 4 layers in manifest, got %d", len(decoded.Layers))
			}

			// Validate ecosystem.scene.yaml via sceneformat.ParseWith + Validate.
			sceneDoc, err := sceneformat.ParseWith(res.SceneYAML, sceneformat.ParseOptions{File: "ecosystem.scene.yaml"})
			if err != nil {
				t.Fatalf("parse ecosystem.scene.yaml: %v", err)
			}
			if err := sceneformat.Validate(sceneDoc); err != nil {
				t.Fatalf("validate ecosystem.scene.yaml: %v", err)
			}

			sampler, err := newEcosystemTerrainSampler(terrain, true, waterLevel)
			if err != nil {
				t.Fatal(err)
			}
			ground := func(x, z float64) float64 {
				if y, _, _, ok := sampler.Sample(x, z); ok {
					return y
				}
				return math.Inf(1) // the land goes on beyond the terrain
			}
			models := map[string]*scenemodel.Built{}
			for _, a := range append(slices.Clone(res.Assets), res.Extras...) {
				models[a.Name] = a.Scene.Built
			}
			for _, o := range res.SceneDoc.Layers[0].Objects {
				if o.Model != "" && o.Model != "terrain.glb" && models[o.Model] == nil {
					t.Errorf("%s uses %s, which was not made", o.ID, o.Model)
				}
			}
			if res.Terrain == nil {
				t.Error("a terrain without an image was not painted")
			}

			// Collect per-layer instances to verify ecological competition rules.
			var canopies, shrubs, rocks, grasses []EcosystemInstance
			for _, inst := range res.Instances {
				if inst.Layer == EcosystemLayerCanopy || inst.Layer == EcosystemLayerRock {
					landtest.Standing(t, inst.ID, models[inst.Prototype], inst.Position, inst.turn, inst.Scale[0], 25, ground)
				}
				// Every single instance must be strictly above water level.
				if inst.Position[1] <= waterLevel {
					t.Errorf("%s (%s) placed at or below waterline: y=%.3f <= %.3f", inst.ID, inst.Layer, inst.Position[1], waterLevel)
				}
				// Every instance rotation must be a unit quaternion.
				qLen := math.Sqrt(inst.Rotation[0]*inst.Rotation[0] + inst.Rotation[1]*inst.Rotation[1] + inst.Rotation[2]*inst.Rotation[2] + inst.Rotation[3]*inst.Rotation[3])
				if math.Abs(qLen-1.0) > 1e-3 {
					t.Errorf("%s non-unit quaternion length=%.5f", inst.ID, qLen)
				}
				switch inst.Layer {
				case EcosystemLayerCanopy:
					canopies = append(canopies, inst)
				case EcosystemLayerShrub:
					shrubs = append(shrubs, inst)
				case EcosystemLayerRock:
					rocks = append(rocks, inst)
				case EcosystemLayerGrass:
					grasses = append(grasses, inst)
				}
			}

			if len(canopies) == 0 || len(shrubs) == 0 || len(rocks) == 0 || len(grasses) == 0 {
				t.Errorf("preset %s missing layer instances: canopy=%d shrub=%d rock=%d grass=%d",
					name, len(canopies), len(shrubs), len(rocks), len(grasses))
			}

			// Layer 1: Canopy trees must avoid steep slopes (> 28 deg).
			var canopySlopeSum float64
			for _, c := range canopies {
				if c.SlopeDeg > 28.001 {
					t.Errorf("canopy %s exceeded 28 deg slope limit: %.2f deg", c.ID, c.SlopeDeg)
				}
				if c.CanopyRadius <= 0 {
					t.Errorf("canopy %s missing positive CanopyRadius", c.ID)
				}
				canopySlopeSum += c.SlopeDeg
			}

			// Layer 3: Boulders must favor steeper slopes (15..55 deg) on sloped terrain.
			var rockSlopeSum float64
			for _, r := range rocks {
				if r.SlopeDeg < 14.99 || r.SlopeDeg > 55.01 {
					t.Errorf("rock %s outside expected steep slope band [15, 55]: %.2f deg", r.ID, r.SlopeDeg)
				}
				rockSlopeSum += r.SlopeDeg
			}
			if len(canopies) > 0 && len(rocks) > 0 {
				meanCanopy := canopySlopeSum / float64(len(canopies))
				meanRock := rockSlopeSum / float64(len(rocks))
				if meanRock <= meanCanopy {
					t.Errorf("expected rocks to favor steeper slopes than canopy trees: meanRock=%.2f <= meanCanopy=%.2f", meanRock, meanCanopy)
				}
			}

			// Layer 4: Grass must avoid steep cliffs (> 34 deg) and boulder footprints.
			cfg := ecosystemConfigFor(p)
			for _, g := range grasses {
				if g.SlopeDeg > 34.01 {
					t.Errorf("grass %s placed on steep cliff: %.2f deg", g.ID, g.SlopeDeg)
				}
				for _, r := range rocks {
					dx := g.Position[0] - r.Position[0]
					dz := g.Position[2] - r.Position[2]
					minR := cfg.rockFootprint * r.Scale[0]
					if math.Hypot(dx, dz) < minR-1e-3 {
						t.Errorf("grass %s overlaps rock %s footprint (dist=%.3f < %.3f)", g.ID, r.ID, math.Hypot(dx, dz), minR)
					}
				}
			}
		})
	}
}

func TestBuildEcosystemDeterminismAndMaxInstances(t *testing.T) {
	terrain := buildSlopedEcosystemTestTerrain(t)
	opts := EcosystemOptions{
		Preset:        EcosystemPresetTemperateForest,
		Density:       1.5,
		HasWaterLevel: true,
		WaterLevel:    2.0,
		MaxInstances:  80,
		Seed:          1337,
	}

	a, err := BuildEcosystem(terrain, opts)
	if err != nil {
		t.Fatalf("BuildEcosystem run A: %v", err)
	}
	b, err := BuildEcosystem(terrain, opts)
	if err != nil {
		t.Fatalf("BuildEcosystem run B: %v", err)
	}

	if !bytes.Equal(a.SceneYAML, b.SceneYAML) {
		t.Fatalf("ecosystem.scene.yaml is not deterministic across identical runs")
	}
	if !bytes.Equal(a.ManifestJSON, b.ManifestJSON) {
		t.Fatalf("ecosystem.json is not deterministic across identical runs")
	}
	if a.Manifest.Stats.TotalInstances > opts.MaxInstances {
		t.Fatalf("total instances %d > max-instances %d", a.Manifest.Stats.TotalInstances, opts.MaxInstances)
	}
}
