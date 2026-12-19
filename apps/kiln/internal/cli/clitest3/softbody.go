package clitest3

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeSoftBodyTestCube writes a unit cube resting on y = 0 with each face's four vertices unshared.
func WriteSoftBodyTestCube(t *testing.T, path string) {
	t.Helper()
	var positions, normals []math3d.Vec3
	var indices []uint32
	for axis := range 3 {
		for _, sign := range []float32{-1, 1} {
			u, v := (axis+1)%3, (axis+2)%3
			if sign < 0 {
				u, v = v, u
			}
			base := uint32(len(positions))
			for _, c := range [][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
				var p [3]float32
				p[axis], p[u], p[v] = sign*0.5, c[0]*0.5, c[1]*0.5
				positions = append(positions, math3d.Vec3{X: p[0], Y: p[1] + 0.5, Z: p[2]})
				var n [3]float32
				n[axis] = sign
				normals = append(normals, math3d.Vec3{X: n[0], Y: n[1], Z: n[2]})
			}
			indices = append(indices, base, base+1, base+2, base, base+2, base+3)
		}
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("jelly")
	if err := root.AddChild(node); err != nil {
		t.Fatal(err)
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"jelly": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "jelly",
			Parts: []scenemodel.Part{{
				Mesh:       render3d.Mesh{Positions: positions, Normals: normals, Indices: indices},
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 0.2, Y: 0.8, Z: 0.3, W: 1}, Roughness: 0.4},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func RunSoftBody(t *testing.T, args ...string) (int, cliuv.SoftBodyResult, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"softbody"}, args...), strings.NewReader(""), &stdout, &stderr)
	var doc cliuv.SoftBodyResult
	if code == clicore.ExitOK {
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, stdout.String())
		}
	}
	return code, doc, stderr.String() + stdout.String()
}
