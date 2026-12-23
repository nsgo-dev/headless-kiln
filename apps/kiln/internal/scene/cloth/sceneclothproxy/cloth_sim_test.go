package sceneclothproxy

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func clothSimF64(v float64) *float64 { return &v }

func makeClothTestBoxScene(t *testing.T, cx, cy, cz, sx, sy, sz float64) *sceneclothedit1.Scene {
	t.Helper()
	hx, hy, hz := float32(sx/2), float32(sy/2), float32(sz/2)
	ox, oy, oz := float32(cx), float32(cy), float32(cz)
	// 8 corners of an axis-aligned box with outward-facing CCW triangles.
	verts := []math3d.Vec3{
		{X: ox - hx, Y: oy - hy, Z: oz - hz}, // 0
		{X: ox + hx, Y: oy - hy, Z: oz - hz}, // 1
		{X: ox + hx, Y: oy + hy, Z: oz - hz}, // 2
		{X: ox - hx, Y: oy + hy, Z: oz - hz}, // 3
		{X: ox - hx, Y: oy - hy, Z: oz + hz}, // 4
		{X: ox + hx, Y: oy - hy, Z: oz + hz}, // 5
		{X: ox + hx, Y: oy + hy, Z: oz + hz}, // 6
		{X: ox - hx, Y: oy + hy, Z: oz + hz}, // 7
	}
	indices := []uint32{
		// +Z front
		4, 5, 6, 4, 6, 7,
		// -Z back
		1, 0, 3, 1, 3, 2,
		// +Y top
		7, 6, 2, 7, 2, 3,
		// -Y bottom
		0, 1, 5, 0, 5, 4,
		// +X right
		5, 1, 2, 5, 2, 6,
		// -X left
		0, 4, 7, 0, 7, 3,
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("box")
	if err := root.AddChild(node); err != nil {
		t.Fatalf("add box child: %v", err)
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "box",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: verts,
					Indices:   indices,
				},
				MeshID:     1,
				MaterialID: 1,
				Material: scenemodel.Material{
					BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1},
					Roughness: 0.8,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	return &sceneclothedit1.Scene{Path: "box.glb", Built: built}
}

func TestClothSimPresetsAndDeterminism(t *testing.T) {
	for _, preset := range []ClothPreset{ClothPresetFlag, ClothPresetBanner, ClothPresetDrape, ClothPresetCurtain} {
		t.Run(string(preset), func(t *testing.T) {
			opts := ClothSimOptions{
				Preset: preset,
				ResX:   10,
				ResY:   10,
				Frames: 12,
				Wind:   [3]float64{3.5, 0, 0.4},
				Seed:   42,
			}
			r1, err := SimulateCloth(opts)
			if err != nil {
				t.Fatalf("SimulateCloth(%s): %v", preset, err)
			}
			r2, err := SimulateCloth(opts)
			if err != nil {
				t.Fatalf("SimulateCloth(%s) second run: %v", preset, err)
			}
			if !bytes.Equal(r1.GLB, r2.GLB) {
				t.Fatalf("preset %s: output GLB is not deterministic across runs", preset)
			}
			if r1.Stats.Vertices != 121 || r1.Stats.Triangles != 200 {
				t.Fatalf("preset %s: got %d verts %d tris, want 121 verts 200 tris", preset, r1.Stats.Vertices, r1.Stats.Triangles)
			}
			if !r1.Stats.HasTangents || !r1.Stats.DoubleSided {
				t.Fatalf("preset %s: expected tangents and double-sided material", preset)
			}
			if r1.Stats.MaxDisplacement <= 0 {
				t.Fatalf("preset %s: expected non-zero cloth displacement", preset)
			}
			part := r1.Scene.Built.Drawables[0].Parts[0]
			if len(part.Mesh.UVs) != len(part.Mesh.Positions) {
				t.Fatalf("preset %s: missing UVs", preset)
			}
			for i, uv := range part.Mesh.UVs {
				if uv.X < -1e-5 || uv.X > 1+1e-5 || uv.Y < -1e-5 || uv.Y > 1+1e-5 {
					t.Fatalf("preset %s: uv[%d] = %v out of [0,1]^2", preset, i, uv)
				}
			}
		})
	}
}

func TestClothSimPinnedFlagAndWindTurbulence(t *testing.T) {
	baseOpts := ClothSimOptions{
		Preset:     ClothPresetFlag,
		ResX:       12,
		ResY:       8,
		Frames:     24,
		Wind:       [3]float64{6.0, 0, 0.2},
		Turbulence: clothSimF64(0.45),
		Seed:       7,
	}
	res1, err := SimulateCloth(baseOpts)
	if err != nil {
		t.Fatalf("SimulateCloth flag: %v", err)
	}
	if res1.Stats.PinnedParticles != 9 {
		t.Fatalf("flag left pin count = %d, want 9", res1.Stats.PinnedParticles)
	}
	// Verify left edge vertices remain pinned at x == 0.
	mesh := res1.Scene.Built.Drawables[0].Parts[0].Mesh
	nx := 13
	for iy := range 9 {
		p := mesh.Positions[iy*nx]
		if math.Abs(float64(p.X)) > 1e-5 || math.Abs(float64(p.Z)) > 1e-5 {
			t.Fatalf("pinned vertex (%d,0) moved to %v", iy, p)
		}
	}
	// Verify turbulence creates 3D billowing in Z.
	maxAbsZ := 0.0
	for _, p := range mesh.Positions {
		if az := math.Abs(float64(p.Z)); az > maxAbsZ {
			maxAbsZ = az
		}
	}
	if maxAbsZ < 0.01 {
		t.Fatalf("expected wind turbulence to billow flag in Z, got max |Z| = %v", maxAbsZ)
	}

	// Different seed should produce different flutter.
	altOpts := baseOpts
	altOpts.Seed = 99
	res2, err := SimulateCloth(altOpts)
	if err != nil {
		t.Fatalf("SimulateCloth flag seed 99: %v", err)
	}
	if bytes.Equal(res1.GLB, res2.GLB) {
		t.Fatalf("expected different turbulence seeds to produce different GLBs")
	}
}

// TestClothSimPinnedStretchIndependentOfResolution hangs the windless 2.2 m curtain at three grid sizes: its tethers must hold it within clothTetherSlack of its rest height and keep its columns' edges near their rest length, where the per-edge PBD stiffness alone let a 64x64 curtain stretch 47% and a 128x128 one 148% (#3115).
func TestClothSimPinnedStretchIndependentOfResolution(t *testing.T) {
	const height = 2.2
	for _, res := range []int{24, 64, 128} {
		r, err := SimulateCloth(ClothSimOptions{Preset: ClothPresetCurtain, ResX: res, ResY: res, Frames: 40})
		if err != nil {
			t.Fatal(err)
		}
		p := r.Scene.Built.Drawables[0].Parts[0].Mesh.Positions
		extent := float64(r.Stats.BoundsMax[1] - r.Stats.BoundsMin[1])
		// The mean stretch of the edges that run down the sheet's columns.
		nx, strain := res+1, 0.0
		for iy := range res {
			for ix := range nx {
				strain += float64(p[iy*nx+ix].Sub(p[(iy+1)*nx+ix]).Len())*float64(res)/height - 1
			}
		}
		strain /= float64(res * nx)
		t.Logf("%dx%d: height %.4f m, mean column edge stretch %.2f%%", res, res, extent, 100*strain)
		if extent > height*(1+clothTetherSlack)+1e-3 || strain > clothTetherSlack+1e-3 {
			t.Errorf("%dx%d curtain hangs %.3f m with its column edges %.1f%% past rest, want at most %.3f m and %.0f%%", res, res, extent, 100*strain, height*(1+clothTetherSlack), 100*clothTetherSlack)
		}
	}
}

func TestClothSimFloorAndObstacleBVHCollision(t *testing.T) {
	// 1. Floor collision test: unpinned drape falling onto y = 0.
	floorRes, err := SimulateCloth(ClothSimOptions{
		Preset:    ClothPresetDrape,
		SizeW:     1.2,
		SizeH:     1.2,
		ResX:      10,
		ResY:      10,
		Frames:    40,
		HasFloorY: true,
		FloorY:    0.0,
		Thickness: clothSimF64(0.02),
	})
	if err != nil {
		t.Fatalf("SimulateCloth floor: %v", err)
	}
	if floorRes.Stats.CollisionHits == 0 {
		t.Fatalf("expected floor collision hits > 0")
	}
	if floorRes.Stats.BoundsMin[1] < 0.02-1e-3 {
		t.Fatalf("cloth penetrated floor: minY = %v, want >= 0.02", floorRes.Stats.BoundsMin[1])
	}

	// 2. Obstacle BVH collision test: drape over a 0.6x0.6x0.6 table box centered at (0, 0.3, 0).
	box := makeClothTestBoxScene(t, 0, 0.3, 0, 0.6, 0.6, 0.6)
	drapeRes, err := SimulateCloth(ClothSimOptions{
		Preset:       ClothPresetDrape,
		SizeW:        1.6,
		SizeH:        1.6,
		ResX:         14,
		ResY:         14,
		Frames:       45,
		CollideScene: box,
		HasFloorY:    true,
		FloorY:       0.0,
		Thickness:    clothSimF64(0.015),
	})
	if err != nil {
		t.Fatalf("SimulateCloth obstacle: %v", err)
	}
	if drapeRes.Stats.CollideTriangles != 12 {
		t.Fatalf("collideTriangles = %d, want 12", drapeRes.Stats.CollideTriangles)
	}
	if drapeRes.Stats.CollisionHits == 0 {
		t.Fatalf("expected obstacle collision hits > 0")
	}
	// Center vertex should rest on top of the box (y >= 0.6 + 0.015 - eps), while corners hang lower!
	mesh := drapeRes.Scene.Built.Drawables[0].Parts[0].Mesh
	centerIdx := 7*15 + 7
	centerY := float64(mesh.Positions[centerIdx].Y)
	cornerY := float64(mesh.Positions[0].Y)
	if centerY < 0.60 {
		t.Fatalf("drape center penetrated box top: centerY = %v, want >= 0.60", centerY)
	}
	if cornerY >= centerY-0.15 {
		t.Fatalf("expected drape corners to hang below box top: centerY=%v cornerY=%v", centerY, cornerY)
	}
}

func TestClothSimInputMeshMode(t *testing.T) {
	// Generate a static cloth sheet first, then feed it back as InputScene.
	seedRes, err := SimulateCloth(ClothSimOptions{
		Preset:  ClothPresetBanner,
		ResX:    8,
		ResY:    8,
		Frames:  1,
		Gravity: clothSimF64(0),
	})
	if err != nil {
		t.Fatalf("seed banner: %v", err)
	}
	inRes, err := SimulateCloth(ClothSimOptions{
		InputScene: seedRes.Scene,
		Pin:        ClothPinTopCorners,
		Frames:     15,
		Wind:       [3]float64{0, 0, 2.5},
		Color:      "#336699",
	})
	if err != nil {
		t.Fatalf("SimulateCloth input mesh: %v", err)
	}
	if inRes.Stats.Preset != "" {
		t.Fatalf("expected empty preset for input mesh, got %q", inRes.Stats.Preset)
	}
	if inRes.Stats.PinnedParticles != 2 {
		t.Fatalf("top-corners pin count = %d, want 2", inRes.Stats.PinnedParticles)
	}
	if inRes.Stats.MaxDisplacement <= 0.01 {
		t.Fatalf("expected input cloth mesh to deform under wind+gravity, maxDisp=%v", inRes.Stats.MaxDisplacement)
	}
}

func TestClothSimAnimatedMorphAndVATRoundTrip(t *testing.T) {
	res, err := SimulateCloth(ClothSimOptions{
		Name:       "hero_flag",
		Preset:     ClothPresetFlag,
		ResX:       10,
		ResY:       6,
		Frames:     12,
		FPS:        24,
		Animate:    true,
		Loop:       true,
		Wind:       [3]float64{5.0, 0, 0.3},
		Turbulence: clothSimF64(0.4),
		Seed:       11,
	})
	if err != nil {
		t.Fatalf("SimulateCloth animated: %v", err)
	}
	if !res.Stats.Animated || !res.Stats.Loop || res.Stats.MorphTargets != 12 {
		t.Fatalf("unexpected animated stats: %+v", res.Stats)
	}

	// Verify GLB JSON contains morph targets frame_000..frame_011 and a weights animation channel.
	jLen := int(binary.LittleEndian.Uint32(res.GLB[12:16]))
	var doc struct {
		Meshes []struct {
			Extras struct {
				TargetNames []string `json:"targetNames"`
			} `json:"extras"`
			Primitives []struct {
				Targets []json.RawMessage `json:"targets"`
			} `json:"primitives"`
		} `json:"meshes"`
		Animations []struct {
			Name     string `json:"name"`
			Channels []struct {
				Target struct {
					Node int    `json:"node"`
					Path string `json:"path"`
				} `json:"target"`
			} `json:"channels"`
		} `json:"animations"`
	}
	if err := json.Unmarshal(res.GLB[20:20+jLen], &doc); err != nil {
		t.Fatalf("parse animated GLB JSON: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives[0].Targets) != 12 {
		t.Fatalf("expected 1 mesh with 12 morph targets, got %+v", doc.Meshes)
	}
	if len(doc.Animations) != 1 || doc.Animations[0].Name != "cloth_sim" || doc.Animations[0].Channels[0].Target.Path != "weights" {
		t.Fatalf("expected cloth_sim weights animation, got %+v", doc.Animations)
	}

	// Verify loop seam: last morph target delta is identical to first morph target delta (zero).
	targets := res.Scene.Built.Drawables[0].MorphTargets(0)
	if len(targets) != 12 {
		t.Fatalf("drawable morph targets = %d, want 12", len(targets))
	}
	for vi, dp := range targets[11].Positions {
		if dp.Len() > 1e-5 {
			t.Fatalf("loop seam mismatch at vertex %d: last frame delta = %v", vi, dp)
		}
	}

	// Feed the exported animated GLB straight into LoadModelFS + BakeVAT!
	fsys := fstest.MapFS{
		"flag_anim.glb": &fstest.MapFile{Data: res.GLB},
	}
	loaded, _, err := sceneclothedit1.LoadModelFS(fsys, "flag_anim.glb", scenecore2.ImportOptions{})
	if err != nil {
		t.Fatalf("LoadModelFS(flag_anim.glb): %v", err)
	}
	vatRes, err := BakeVAT(loaded.Built, VATBakeOptions{
		Clip:  "cloth_sim",
		FPS:   24,
		Delta: true,
	})
	if err != nil {
		t.Fatalf("BakeVAT on clothsim animated GLB: %v", err)
	}
	if vatRes.Metadata.FrameCount < 2 || vatRes.Metadata.VertexCount != 77 {
		t.Fatalf("unexpected VAT metadata: %+v", vatRes.Metadata)
	}
	// Ensure VAT captured actual non-zero vertex motion across frames.
	span := math.Abs(vatRes.Metadata.BoundsMax[0]-vatRes.Metadata.BoundsMin[0]) +
		math.Abs(vatRes.Metadata.BoundsMax[1]-vatRes.Metadata.BoundsMin[1]) +
		math.Abs(vatRes.Metadata.BoundsMax[2]-vatRes.Metadata.BoundsMin[2])
	if span < 1e-3 {
		t.Fatalf("expected non-zero VAT delta bounds span, got %v", span)
	}
}

func TestClothSimValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts ClothSimOptions
	}{
		{"bad preset", ClothSimOptions{Preset: "cape"}},
		{"bad pin", ClothSimOptions{Pin: "middle"}},
		{"bad stiffness", ClothSimOptions{Stiffness: clothSimF64(1.5)}},
		{"bad damping", ClothSimOptions{Damping: clothSimF64(0.001)}},
		{"bad substeps", ClothSimOptions{Substeps: -1}},
		{"bad frames", ClothSimOptions{Frames: 9999}},
		{"bad fps", ClothSimOptions{FPS: 500}},
		{"loop without animate", ClothSimOptions{Loop: true}},
		{"bad color", ClothSimOptions{Color: "not-a-color"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := SimulateCloth(tc.opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
