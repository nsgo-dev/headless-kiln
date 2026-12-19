package clitest3

import (
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// sdefSphere is a UV sphere of radius r with normals and UVs, every position passed through f.
func SdefSphere(r float64, rings, sectors int, f func(math3d.Vec3) math3d.Vec3) render3d.Mesh {
	var m render3d.Mesh
	for i := 0; i <= rings; i++ {
		th := math.Pi * float64(i) / float64(rings)
		for j := 0; j <= sectors; j++ {
			ph := 2 * math.Pi * float64(j) / float64(sectors)
			n := math3d.Vec3{X: float32(math.Sin(th) * math.Cos(ph)), Y: float32(math.Cos(th)), Z: float32(math.Sin(th) * math.Sin(ph))}
			m.Positions = append(m.Positions, f(n.Scale(float32(r))))
			m.Normals = append(m.Normals, n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(j) / float32(sectors), Y: float32(i) / float32(rings)})
		}
	}
	for i := range rings {
		for j := range sectors {
			a := uint32(i*(sectors+1) + j)
			b := a + uint32(sectors+1)
			m.Indices = append(m.Indices, a, a+1, b, a+1, b+1, b)
		}
	}
	return m
}

func SdefIdentity(p math3d.Vec3) math3d.Vec3 { return p }

// sdefWriteGLB writes the meshes as one drawable each, giving the first the morph targets and the animations.
func SdefWriteGLB(t *testing.T, path string, meshes []render3d.Mesh, targets []scenemodel.MorphTarget, anim func(*scene3d.Node) []scenemodel.GLBAnimation) {
	t.Helper()
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	var first *scene3d.Node
	for i, m := range meshes {
		name := []string{"body", "extra"}[i]
		n := scene3d.NewNode(name)
		_ = root.AddChild(n)
		if first == nil {
			first = n
		}
		d := &scenemodel.Drawable{Node: n, Object: name, Parts: []scenemodel.Part{{
			Mesh: m, MeshID: uint32(i + 1), MaterialID: 1,
			Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
		}}}
		if i == 0 && len(targets) > 0 {
			if err := d.SetMorphTargets(0, targets); err != nil {
				t.Fatal(err)
			}
		}
		b.Objects[name] = n
		b.Drawables = append(b.Drawables, d)
		b.Meshes++
	}
	b.Materials = 1
	var anims []scenemodel.GLBAnimation
	if anim != nil {
		anims = anim(first)
	}
	data, _, err := sceneexportglb.ExportGLB(b, anims)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func SdefLoadParts(t *testing.T, path string) []*scenemodel.Drawable {
	t.Helper()
	sc, ds, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v %v", path, err, ds)
	}
	return sc.Built.Drawables
}

func SdefDist(a, b math3d.Vec3) float64 { return float64(a.Sub(b).Len()) }
