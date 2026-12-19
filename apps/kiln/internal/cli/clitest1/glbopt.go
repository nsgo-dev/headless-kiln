package clitest1

import (
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func WriteMultiPartTestGLB(t *testing.T, path string, sameMaterial bool) {
	t.Helper()
	root := scene3d.NewNode("root")
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}

	makeSoupGrid := func(cols, rows int, xOff float32) render3d.Mesh {
		// Build unshared triangle soup (3 vertices per triangle -> huge vertex duplication)
		// plus shuffled triangle order and 2 degenerate triangles.
		tris := make([][3]math3d.Vec3, 0, cols*rows*2)
		uvTris := make([][3]math3d.Vec2, 0, cols*rows*2)
		for r := range rows {
			for c := range cols {
				p00 := math3d.Vec3{X: xOff + float32(c), Y: 0, Z: float32(r)}
				p10 := math3d.Vec3{X: xOff + float32(c+1), Y: 0, Z: float32(r)}
				p01 := math3d.Vec3{X: xOff + float32(c), Y: 0, Z: float32(r + 1)}
				p11 := math3d.Vec3{X: xOff + float32(c+1), Y: 0, Z: float32(r + 1)}
				u00 := math3d.Vec2{X: float32(c) / float32(cols), Y: float32(r) / float32(rows)}
				u10 := math3d.Vec2{X: float32(c+1) / float32(cols), Y: float32(r) / float32(rows)}
				u01 := math3d.Vec2{X: float32(c) / float32(cols), Y: float32(r+1) / float32(rows)}
				u11 := math3d.Vec2{X: float32(c+1) / float32(cols), Y: float32(r+1) / float32(rows)}
				tris = append(tris, [3]math3d.Vec3{p00, p01, p10}, [3]math3d.Vec3{p10, p01, p11})
				uvTris = append(uvTris, [3]math3d.Vec2{u00, u01, u10}, [3]math3d.Vec2{u10, u01, u11})
			}
		}
		// Deterministic shuffle so ACMR before optimization is poor.
		state := uint64(0x9e3779b97f4a7c15)
		for i := len(tris) - 1; i > 0; i-- {
			state = state*6364136223846793005 + 1442695040888963407
			j := int((state >> 33) % uint64(i+1))
			tris[i], tris[j] = tris[j], tris[i]
			uvTris[i], uvTris[j] = uvTris[j], uvTris[i]
		}

		pos := make([]math3d.Vec3, 0, len(tris)*3+6)
		nrm := make([]math3d.Vec3, 0, len(tris)*3+6)
		uvs := make([]math3d.Vec2, 0, len(tris)*3+6)
		idx := make([]uint32, 0, len(tris)*3+6)
		for i := range tris {
			base := uint32(len(pos))
			pos = append(pos, tris[i][0], tris[i][1], tris[i][2])
			nrm = append(nrm, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1})
			uvs = append(uvs, uvTris[i][0], uvTris[i][1], uvTris[i][2])
			idx = append(idx, base, base+1, base+2)
		}
		// Add one zero-area collinear triangle and one index-degenerate triangle.
		base := uint32(len(pos))
		pos = append(pos,
			math3d.Vec3{X: xOff, Y: 0, Z: 0},
			math3d.Vec3{X: xOff + 0.5, Y: 0, Z: 0},
			math3d.Vec3{X: xOff + 1, Y: 0, Z: 0},
		)
		nrm = append(nrm, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{Y: 1})
		uvs = append(uvs, math3d.Vec2{}, math3d.Vec2{}, math3d.Vec2{})
		idx = append(idx, base, base+1, base+2, 0, 0, 1)

		return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
	}

	matA := scenemodel.Material{
		Name:      "metal_a",
		BaseColor: math3d.Vec4{X: 0.7, Y: 0.72, Z: 0.75, W: 1},
		Metallic:  0.9,
		Roughness: 0.25,
	}
	matB := scenemodel.Material{
		Name:      "metal_b",
		BaseColor: math3d.Vec4{X: 0.7, Y: 0.72, Z: 0.75, W: 1},
		Metallic:  0.9,
		Roughness: 0.25,
	}
	if !sameMaterial {
		matB.BaseColor = math3d.Vec4{X: 0.2, Y: 0.4, Z: 0.8, W: 1}
		matB.Roughness = 0.85
	}

	for i, spec := range []struct {
		name string
		xOff float32
		mat  scenemodel.Material
	}{
		{"part_a", 0, matA},
		{"part_b", 12, matB},
		{"part_c", 24, matA},
	} {
		n := scene3d.NewNode(spec.name)
		n.SetParent(root, false)
		b.Objects[spec.name] = n
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{
			Node:   n,
			Object: spec.name,
			Parts: []scenemodel.Part{{
				MeshID:     uint32(i + 1),
				MaterialID: uint32(i + 1),
				Material:   spec.mat,
				Mesh:       makeSoupGrid(8, 8, spec.xOff),
			}},
		})
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("export test GLB: %v", err)
	}
	if err := os.WriteFile(path, glbBytes, 0o644); err != nil {
		t.Fatalf("write test GLB: %v", err)
	}
}
