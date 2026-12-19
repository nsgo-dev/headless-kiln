package clitest2

import (
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func WriteMorphTestHeadGLB(t *testing.T, path string, withExistingTarget bool) {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("head")
	_ = root.AddChild(n)

	const rings, segs = 16, 20
	const radius, cy = 0.5, 1.0
	var pos, nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		y := math.Cos(phi)
		sinP := math.Sin(phi)
		for s := 0; s < segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			x := sinP * math.Sin(theta)
			z := sinP * math.Cos(theta)
			if math.Abs(x) < 1e-12 {
				x = 0
			}
			pos = append(pos, math3d.Vec3{X: float32(x * radius), Y: float32(cy + y*radius), Z: float32(z * radius)})
			nrm = append(nrm, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}.Norm())
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			sNext := (s + 1) % segs
			a := uint32(r*segs + s)
			b := uint32((r+1)*segs + s)
			c := uint32((r+1)*segs + sNext)
			d := uint32(r*segs + sNext)
			idx = append(idx, a, b, c, a, c, d)
		}
	}

	d := &scenemodel.Drawable{
		Node:   n,
		Object: "head",
		Parts: []scenemodel.Part{{
			Mesh:       render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx},
			MeshID:     1,
			Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 0.85, Y: 0.72, Z: 0.62, W: 1}, Roughness: 0.5},
			MaterialID: 1,
		}},
	}
	if withExistingTarget {
		deltas := make([]math3d.Vec3, len(pos))
		deltas[0] = math3d.Vec3{Y: 0.02}
		if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "preexisting", Positions: deltas}}); err != nil {
			t.Fatal(err)
		}
	}

	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"head": n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
