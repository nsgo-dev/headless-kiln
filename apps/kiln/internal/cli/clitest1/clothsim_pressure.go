package clitest1

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeClothTestBallGLB writes a closed UV ball of radius 0.3 at the origin.
func WriteClothTestBallGLB(t *testing.T, path string) {
	t.Helper()
	const rings, segs, r = 6, 8, 0.3
	verts := []math3d.Vec3{{Y: r}}
	for i := 1; i < rings; i++ {
		th := math.Pi * float64(i) / rings
		for j := range segs {
			ph := 2 * math.Pi * float64(j) / segs
			verts = append(verts, math3d.Vec3{X: float32(r * math.Sin(th) * math.Cos(ph)), Y: float32(r * math.Cos(th)), Z: float32(r * math.Sin(th) * math.Sin(ph))})
		}
	}
	south := uint32(len(verts))
	verts = append(verts, math3d.Vec3{Y: -r})
	ring := func(i, j int) uint32 { return uint32(1 + (i-1)*segs + j%segs) }
	var idx []uint32
	for j := range segs {
		idx = append(idx, 0, ring(1, j+1), ring(1, j), south, ring(rings-1, j), ring(rings-1, j+1))
	}
	for i := 1; i < rings-1; i++ {
		for j := range segs {
			a, b, c, d := ring(i, j), ring(i, j+1), ring(i+1, j), ring(i+1, j+1)
			idx = append(idx, a, b, d, a, d, c)
		}
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ball")
	if err := root.AddChild(node); err != nil {
		t.Fatal(err)
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ball": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "ball", Parts: []scenemodel.Part{{
			Mesh: render3d.Mesh{Positions: verts, Indices: idx}, MeshID: 1, MaterialID: 1,
			Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 0.8, Y: 0.2, Z: 0.2, W: 1}, Roughness: 0.6},
		}}}},
		Meshes: 1, Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export ball: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func RunClothSimJSON(t *testing.T, args ...string) clirestored.ClothSimResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"clothsim"}, append(args, "-json")...), strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("clothsim %v exit %d: %s %s", args, code, stderr.String(), stdout.String())
	}
	var doc clirestored.ClothSimResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return doc
}
