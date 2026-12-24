package authormeshglobe

import (
	"container/heap"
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

// mflgBuildNSGo writes the .glb and cloth scene of opts into a temporary directory, parses the scene strictly and builds it with NSGo Game.
func mflgBuildNSGo(t *testing.T, opts MeshFlagOptions) (*MeshFlagNSGoReport, *scenemodel.Built) {
	t.Helper()
	dir := t.TempDir()
	opts.ClothMaxDistance = true
	glb := filepath.Join(dir, opts.Style+".glb")
	if _, err := WriteMeshFlagGLB(glb, opts); err != nil {
		t.Fatal(err)
	}
	rep, err := WriteMeshFlagNSGo(glb, opts)
	if err != nil {
		t.Fatal(err)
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
		t.Fatalf("build:\n%s\n%v", raw, err)
	}
	return rep, built
}

// TestMeshFlagNSGoClothSimulates writes every style's .glb and cloth scene, builds it with NSGo Game and steps the cloth five seconds: the cloth simulates the .glb's own cloth mesh, so a pennant is its triangle and a banner its swallowtail, its hoist or rod edge stays put, and no vertex gets further from that edge than its way along the drawn cloth.
func TestMeshFlagNSGoClothSimulates(t *testing.T) {
	for _, style := range []string{"flagpole", "banner", "pennant", "tapestry", "stand"} {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshFlagOptions()
			opts.Style = style
			rep, built := mflgBuildNSGo(t, opts)
			if rep.Model != style+".glb" || rep.Mesh != MeshFlagModelObject+"/"+MeshFlagClothNode || rep.Turbulence <= 0 || rep.Drag <= 0 {
				t.Fatalf("report = %+v", rep)
			}
			for _, n := range rep.Notes {
				if n.Value != "restPose" {
					t.Fatalf("note %+v, want only restPose", n)
				}
			}
			cloth := built.Cloths[MeshFlagClothObject]
			if cloth == nil || len(cloth.Grid.Particles) != 0 {
				t.Fatalf("cloth = %+v, want a mesh cloth", cloth)
			}

			// The cloth draws and simulates the .glb cloth's own triangles and vertices.
			cfg, err := mflgNormalizeOptions(opts)
			if err != nil {
				t.Fatal(err)
			}
			_, glbCloth := mflgBuildParts(cfg)
			mesh := cloth.Drawable.Parts[0].Mesh
			if len(mesh.Indices) != len(glbCloth.indices) || len(mesh.Positions) != len(glbCloth.positions) {
				t.Fatalf("cloth draws %d indices over %d vertices, the .glb cloth has %d over %d", len(mesh.Indices), len(mesh.Positions), len(glbCloth.indices), len(glbCloth.positions))
			}
			ps := cloth.SoftWorld.Particles
			rest := make([]physics3d.Vec3, len(ps))
			var pinned []int
			for i, p := range ps {
				rest[i] = p.Pos
				if p.Pinned {
					pinned = append(pinned, i)
				}
			}
			if len(ps) != len(glbCloth.positions) {
				t.Fatalf("%d particles, want one per .glb cloth vertex (%d)", len(ps), len(glbCloth.positions))
			}
			glbPinned := glbCloth.pinned()
			for i := range ps {
				near, at := math.Inf(1), -1
				for v, pos := range glbCloth.positions {
					if d := mflgDist(ps[i].Pos, physics3d.Vec3{X: pos.X, Y: pos.Y, Z: pos.Z}); d < near {
						near, at = d, v
					}
				}
				if near > 1e-5 || ps[i].Pinned != glbPinned[at] {
					t.Fatalf("particle %d at %+v (pinned %v) is %g m from .glb cloth vertex %d (pinned %v)", i, ps[i].Pos, ps[i].Pinned, near, at, glbPinned[at])
				}
			}
			if len(pinned) != rep.PinnedVertices || len(pinned) < 2 {
				t.Fatalf("%d pinned particles, report %d", len(pinned), rep.PinnedVertices)
			}
			reach := mflgGeodesic(cloth, rest, pinned)

			built.SimulateTo(5 * time.Second)
			if cloth.Steps() != 300 {
				t.Fatalf("steps = %d, want 300", cloth.Steps())
			}
			var moved float64
			for i, p := range ps {
				if p.Pinned && p.Pos != rest[i] {
					t.Fatalf("pinned particle %d moved from %+v to %+v", i, rest[i], p.Pos)
				}
				for _, c := range []float32{p.Pos.X, p.Pos.Y, p.Pos.Z} {
					if math.IsNaN(float64(c)) || math.IsInf(float64(c), 0) {
						t.Fatalf("particle %d is not finite: %+v", i, p.Pos)
					}
				}
				near := math.Inf(1)
				for _, j := range pinned {
					near = min(near, mflgDist(p.Pos, rest[j]))
				}
				if near > reach[i]*1.05+0.01 {
					t.Fatalf("particle %d at %+v is %g m from the pinned edge, beyond its %g m way along the cloth", i, p.Pos, near, reach[i])
				}
				moved = max(moved, mflgDist(p.Pos, rest[i]))
			}
			if moved < 0.05 {
				t.Fatalf("free particles moved at most %g m in 5 s of wind %v", moved, rep.Wind)
			}
		})
	}
}

// TestMeshFlagNSGoShapedClothArea checks that a pennant's and a banner's cloth weighs its drawn shape: a triangle and a forked rectangle, not the rectangle around them.
func TestMeshFlagNSGoShapedClothArea(t *testing.T) {
	for _, tc := range []struct {
		style string
		share float64
	}{{"pennant", 0.5}, {"banner", 1 - 0.22/2}} {
		opts := DefaultMeshFlagOptions()
		opts.Style, opts.WaveAmp = tc.style, 0
		_, rep, err := MeshFlagNSGo(opts, tc.style+".glb", tc.style+".cloth.scene.yaml")
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := mflgNormalizeOptions(opts)
		if err != nil {
			t.Fatal(err)
		}
		_, cloth := mflgBuildParts(cfg)
		density, _ := mflgClothFabric(tc.style)
		want := density * cloth.panel.width * cloth.panel.height * tc.share
		if math.Abs(rep.Mass-want) > want*0.02 {
			t.Fatalf("%s mass = %g kg, want %g for %g of its rectangle", tc.style, rep.Mass, want, tc.share)
		}
	}
}

// TestMeshFlagNSGoFlutters checks that with -wave set the free edge keeps moving after 10 s instead of settling, and that two runs with the same seed give the same positions.
func TestMeshFlagNSGoFlutters(t *testing.T) {
	for _, style := range []string{"flagpole", "banner"} {
		t.Run(style, func(t *testing.T) {
			opts := DefaultMeshFlagOptions()
			opts.Style = style
			opts.WaveAmp = 0.3
			_, a := mflgBuildNSGo(t, opts)
			_, b := mflgBuildNSGo(t, opts)
			ca, cb := a.Cloths[MeshFlagClothObject], b.Cloths[MeshFlagClothObject]
			a.SimulateTo(10 * time.Second)
			b.SimulateTo(10 * time.Second)
			at10 := append([]physics3d.Particle(nil), ca.SoftWorld.Particles...)
			for i, p := range cb.SoftWorld.Particles {
				if p.Pos != at10[i].Pos {
					t.Fatalf("particle %d at %+v in one run and %+v in the other", i, at10[i].Pos, p.Pos)
				}
			}
			var moved float64
			for f := 1; f <= 60; f++ {
				a.SimulateTo(10*time.Second + time.Duration(f)*16666667)
				for i, p := range ca.SoftWorld.Particles {
					moved = max(moved, mflgDist(p.Pos, at10[i].Pos))
				}
			}
			if moved < 0.02 {
				t.Fatalf("the cloth moved at most %g m in the second after 10 s", moved)
			}
		})
	}
}

func mflgDist(a, b physics3d.Vec3) float64 {
	dx, dy, dz := float64(a.X-b.X), float64(a.Y-b.Y), float64(a.Z-b.Z)
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// mflgGeodesic returns each particle's shortest way from a pinned particle along the edges of the cloth's drawn triangles at their rest positions rest.
func mflgGeodesic(cloth *scenemodel.Cloth, rest []physics3d.Vec3, pinned []int) []float64 {
	adj := make([][]int, len(rest))
	idx := cloth.Drawable.Parts[0].Mesh.Indices
	for i := 0; i+2 < len(idx); i += 3 {
		for e := range 3 {
			a, b := cloth.Particles[idx[i+e]], cloth.Particles[idx[i+(e+1)%3]]
			adj[a] = append(adj[a], b)
			adj[b] = append(adj[b], a)
		}
	}
	dist := make([]float64, len(rest))
	for i := range dist {
		dist[i] = math.Inf(1)
	}
	q := &mflgQueue{}
	for _, p := range pinned {
		dist[p] = 0
		heap.Push(q, mflgItem{p, 0})
	}
	for q.Len() > 0 {
		it := heap.Pop(q).(mflgItem)
		if it.d > dist[it.v] {
			continue
		}
		for _, w := range adj[it.v] {
			if d := it.d + mflgDist(rest[it.v], rest[w]); d < dist[w] {
				dist[w] = d
				heap.Push(q, mflgItem{w, d})
			}
		}
	}
	return dist
}

type mflgItem struct {
	v int
	d float64
}

type mflgQueue []mflgItem

func (q mflgQueue) Len() int           { return len(q) }
func (q mflgQueue) Less(i, j int) bool { return q[i].d < q[j].d }
func (q mflgQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *mflgQueue) Push(x any)        { *q = append(*q, x.(mflgItem)) }
func (q *mflgQueue) Pop() any {
	old := *q
	it := old[len(old)-1]
	*q = old[:len(old)-1]
	return it
}

// TestMeshFlagNSGoCalmTapestryHangs checks that a tapestry at -wave 0 has no wind and no gusts and hangs at rest, as a sheet pinned along its top in still air does.
func TestMeshFlagNSGoCalmTapestryHangs(t *testing.T) {
	opts := DefaultMeshFlagOptions()
	opts.Style = "tapestry"
	opts.WaveAmp = 0
	rep, built := mflgBuildNSGo(t, opts)
	if rep.Wind != [3]float64{} || rep.Turbulence != 0 {
		t.Fatalf("calm wind = %v, turbulence %g", rep.Wind, rep.Turbulence)
	}
	if len(rep.Notes) != 0 {
		t.Fatalf("calm tapestry notes %+v", rep.Notes)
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
