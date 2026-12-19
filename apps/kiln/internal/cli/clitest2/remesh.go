package clitest2

import (
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func WriteRemeshTestGLB(t *testing.T, path string, withColors bool) {
	t.Helper()
	h := float32(0.5)
	pos := []math3d.Vec3{
		{X: -h, Y: -h, Z: -h}, {X: +h, Y: -h, Z: -h}, {X: +h, Y: +h, Z: -h}, {X: -h, Y: +h, Z: -h},
		{X: -h, Y: -h, Z: +h}, {X: +h, Y: -h, Z: +h}, {X: +h, Y: +h, Z: +h}, {X: -h, Y: +h, Z: +h},
	}
	nrm := make([]math3d.Vec3, len(pos))
	for i, p := range pos {
		nrm[i] = p.Norm()
	}
	idx := []uint32{
		0, 2, 1, 0, 3, 2,
		4, 5, 6, 4, 6, 7,
		0, 4, 7, 0, 7, 3,
		1, 2, 6, 1, 6, 5,
		0, 1, 5, 0, 5, 4,
		3, 7, 6, 3, 6, 2,
	}
	part := scenemodel.Part{
		Mesh: render3d.Mesh{
			Positions: pos,
			Normals:   nrm,
			Indices:   idx,
		},
		Material: scenemodel.Material{
			BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
			Roughness: 0.5,
		},
	}
	if withColors {
		cols := make([]math3d.Vec4, len(pos))
		for i, p := range pos {
			if p.X >= 0 {
				cols[i] = math3d.Vec4{X: 1, Y: 0, Z: 0, W: 1}
			} else {
				cols[i] = math3d.Vec4{X: 0, Y: 0, Z: 1, W: 1}
			}
		}
		part.VertexColors = cols
	}
	sc := sceneclothedit2.WrapSculptAsScene("cube", []scenemodel.Part{part})
	data, err := sceneexportglb.EncodeGLBFull(sc.Built, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}
