package authormeshglobe

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestMeshFlagNSGoClothSimulates writes every style's .glb and cloth scene, parses the scene strictly and builds it with NSGo Game, and steps the cloth three seconds in its wind: the pinned edge sits on the .glb cloth's hoist or rod edge and stays put, and the rest of the sheet moves downwind, staying finite and within reach of its pins.
func TestMeshFlagNSGoClothSimulates(t *testing.T) {
	for _, style := range []string{"flagpole", "banner", "pennant", "tapestry", "stand"} {
		t.Run(style, func(t *testing.T) {
			dir := t.TempDir()
			opts := DefaultMeshFlagOptions()
			opts.Style = style
			glb := filepath.Join(dir, style+".glb")
			if _, err := WriteMeshFlagGLB(glb, opts); err != nil {
				t.Fatal(err)
			}
			rep, err := WriteMeshFlagNSGo(glb, opts)
			if err != nil {
				t.Fatal(err)
			}
			if rep.Scene != filepath.Join(dir, style+".cloth.scene.yaml") || rep.Model != style+".glb" || len(rep.Notes) == 0 {
				t.Fatalf("report = %+v", rep)
			}
			raw, err := os.ReadFile(rep.Scene)
			if err != nil {
				t.Fatal(err)
			}
			doc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: filepath.Base(rep.Scene), Components: sceneformat.PhysicsComponentRegistry()})
			if err != nil {
				t.Fatalf("strict parse:\n%s\n%v", raw, err)
			}
			built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS(dir)))
			if err != nil {
				t.Fatal(err)
			}
			if built.Objects[MeshFlagPoleNode] == nil {
				t.Fatalf("no %s object", MeshFlagPoleNode)
			}
			cloth := built.Cloths[MeshFlagClothObject]
			if cloth == nil || cloth.Grid.Cols != rep.Cols || cloth.Grid.Rows != rep.Rows {
				t.Fatalf("cloth = %+v, report %dx%d", cloth, rep.Cols, rep.Rows)
			}

			cfg, err := mflgNormalizeOptions(opts)
			if err != nil {
				t.Fatal(err)
			}
			_, glbCloth := mflgBuildParts(cfg)
			ps := cloth.SoftWorld.Particles
			rest := make([]physics3d.Vec3, len(ps))
			var pinned []int
			for i, p := range ps {
				rest[i] = p.Pos
				if p.Pinned {
					pinned = append(pinned, i)
				}
			}
			wantPinned := rep.Rows + 1
			if rep.Pins[0] == "top" {
				wantPinned = rep.Cols + 1
			}
			if len(pinned) != wantPinned {
				t.Fatalf("%d pinned particles, want %d along %s", len(pinned), wantPinned, rep.Pins[0])
			}
			// Each pinned particle sits on a vertex of the .glb cloth's attached edge, where it has no ripple or droop.
			for _, i := range pinned {
				best := math.Inf(1)
				for _, v := range glbCloth.positions {
					best = min(best, mflgDist(ps[i].Pos, physics3d.Vec3{X: v.X, Y: v.Y, Z: v.Z}))
				}
				if best > 1e-3 {
					t.Fatalf("pinned particle %d at %+v is %g m from the .glb cloth", i, ps[i].Pos, best)
				}
			}

			built.SimulateTo(3 * time.Second)
			if cloth.Steps() != 180 {
				t.Fatalf("steps = %d, want 180", cloth.Steps())
			}
			for _, i := range pinned {
				if ps[i].Pos != rest[i] {
					t.Fatalf("pinned particle %d moved from %+v to %+v", i, rest[i], ps[i].Pos)
				}
			}
			reach := math.Hypot(rep.Width, rep.Height) * 1.05
			wind := rep.Wind
			var moved, downwind float64
			for i, p := range ps {
				for _, c := range []float32{p.Pos.X, p.Pos.Y, p.Pos.Z} {
					if math.IsNaN(float64(c)) || math.IsInf(float64(c), 0) {
						t.Fatalf("particle %d is not finite: %+v", i, p.Pos)
					}
				}
				near := math.Inf(1)
				for _, j := range pinned {
					near = min(near, mflgDist(p.Pos, rest[j]))
				}
				if near > reach {
					t.Fatalf("particle %d at %+v is %g m from the pinned edge, beyond the %g m the sheet reaches", i, p.Pos, near, reach)
				}
				if p.Pinned {
					continue
				}
				d := physics3d.Vec3{X: p.Pos.X - rest[i].X, Y: p.Pos.Y - rest[i].Y, Z: p.Pos.Z - rest[i].Z}
				moved = max(moved, math.Sqrt(float64(d.X*d.X+d.Y*d.Y+d.Z*d.Z)))
				downwind += float64(d.X)*wind[0] + float64(d.Y)*wind[1] + float64(d.Z)*wind[2]
			}
			if moved < 0.1 {
				t.Fatalf("free particles moved at most %g m in 3 s of wind %v", moved, wind)
			}
			if downwind <= 0 {
				t.Fatalf("free particles moved against the wind %v (%g)", wind, downwind)
			}
		})
	}
}

func mflgDist(a, b physics3d.Vec3) float64 {
	dx, dy, dz := float64(a.X-b.X), float64(a.Y-b.Y), float64(a.Z-b.Z)
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// TestMeshFlagNSGoCalmTapestryHangs checks that a tapestry at -wave 0 has no wind and hangs at rest, as a sheet pinned along its top in still air does.
func TestMeshFlagNSGoCalmTapestryHangs(t *testing.T) {
	opts := DefaultMeshFlagOptions()
	opts.Style = "tapestry"
	opts.WaveAmp = 0
	data, rep, err := MeshFlagNSGo(opts, "tapestry.glb", "tapestry.cloth.scene.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if rep.Wind != [3]float64{} {
		t.Fatalf("calm wind = %v", rep.Wind)
	}
	for _, n := range rep.Notes {
		if n.Value == "restPose" || n.Value == "shape" {
			t.Fatalf("calm tapestry note %+v", n)
		}
	}
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{Components: sceneformat.PhysicsComponentRegistry()})
	if err != nil {
		t.Fatal(err)
	}
	doc.Layers[0].Objects = doc.Layers[0].Objects[1:]
	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), nil)
	if err != nil {
		t.Fatal(err)
	}
	cloth := built.Cloths[MeshFlagClothObject]
	rest := append([]physics3d.Particle(nil), cloth.SoftWorld.Particles...)
	built.SimulateTo(2 * time.Second)
	for i, p := range cloth.SoftWorld.Particles {
		if d := mflgDist(p.Pos, rest[i].Pos); d > 0.02 {
			t.Fatalf("particle %d drifted %g m in still air", i, d)
		}
	}
}
