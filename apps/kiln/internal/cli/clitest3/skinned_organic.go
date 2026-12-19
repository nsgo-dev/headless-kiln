package clitest3

import (
	"image"
	"image/color"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func WriteSolidPNG(t *testing.T, path string, c color.RGBA) {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			im.SetRGBA(x, y, c)
		}
	}
	if err := mediaexr.WritePNG(path, im); err != nil {
		t.Fatal(err)
	}
}

// readOBJ returns the vertex positions and normals of an OBJ file.
func ReadOBJ(t *testing.T, path string) (pos, nrm [][3]float64) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) != 4 || (f[0] != "v" && f[0] != "vn") {
			continue
		}
		var v [3]float64
		for i := range 3 {
			if v[i], err = strconv.ParseFloat(f[i+1], 64); err != nil {
				t.Fatalf("%s: %q: %v", path, line, err)
			}
		}
		if f[0] == "v" {
			pos = append(pos, v)
		} else {
			nrm = append(nrm, v)
		}
	}
	return pos, nrm
}

// writeColoredSphereGLB writes a GLB holding one indexed UV sphere of radius 0.5 whose COLOR_0 is derived from the unit normal, so every channel lies in [0, 1] and alpha is 1.
func WriteColoredSphereGLB(t *testing.T, path string) {
	t.Helper()
	const seg, rings = 16, 10
	var m render3d.Mesh
	var vc []math3d.Vec4
	for i := 0; i <= rings; i++ {
		th := math.Pi * float64(i) / rings
		for j := 0; j <= seg; j++ {
			ph := 2 * math.Pi * float64(j) / seg
			n := math3d.Vec3{X: float32(math.Sin(th) * math.Cos(ph)), Y: float32(math.Cos(th)), Z: float32(math.Sin(th) * math.Sin(ph))}
			m.Positions = append(m.Positions, n.Scale(0.5))
			m.Normals = append(m.Normals, n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(j) / seg, Y: float32(i) / rings})
			vc = append(vc, math3d.Vec4{X: (n.X + 1) / 2, Y: (n.Y + 1) / 2, Z: (n.Z + 1) / 2, W: 1})
		}
	}
	for i := range uint32(rings) {
		for j := range uint32(seg) {
			a, b := i*(seg+1)+j, i*(seg+1)+j+1
			m.Indices = append(m.Indices, a, b, a+seg+1, b, b+seg+1, a+seg+1)
		}
	}
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)
	node := scene3d.NewNode("ball")
	_ = layer.AddChild(node)
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5}
	built := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "ball", Parts: []scenemodel.Part{{Mesh: m, MeshID: 1, Material: mat, MaterialID: 1, VertexColors: vc}}}},
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"ball": node},
	}
	data, err := sceneexportglb.EncodeGLBFull(built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// legCutscene kicks hero's foot to the goal with an ik track on the sculpt's bones.
const LegCutscene = `version: 2
kind: timeline
scene: leg.scene.yaml
length: 1s
tracks:
  - id: kick
    kind: ik
    upper: hero/hip
    lower: hero/knee
    end: hero/ankle
    clips:
      - {start: 0s, duration: 1s, easeIn: 500ms, target: goal, pole: [0, 0.6, -1]}
`
