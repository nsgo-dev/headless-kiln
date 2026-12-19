package clitest2

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func MdefcliWriteGLB(t *testing.T, path, name string, pos []math3d.Vec3, idx []uint32, anims func(*scene3d.Node) []scenemodel.GLBAnimation) {
	t.Helper()
	nrm := make([]math3d.Vec3, len(pos))
	for i, p := range pos {
		nrm[i] = p.Norm()
	}
	root := scene3d.NewNode("root")
	node := scene3d.NewNode(name)
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: name,
			Parts: []scenemodel.Part{{
				Mesh:     render3d.Mesh{Positions: pos, Normals: nrm, Indices: idx},
				Material: scenemodel.Material{Name: "clay", BaseColor: math3d.Vec4{X: 0.7, Y: 0.6, Z: 0.5, W: 1}, Roughness: 0.6},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	var a []scenemodel.GLBAnimation
	if anims != nil {
		a = anims(node)
	}
	glb, _, err := sceneexportglb.ExportGLB(built, a)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func MdefcliSphere(r float64, rings, segs int) ([]math3d.Vec3, []uint32) {
	var pos []math3d.Vec3
	for i := 0; i <= rings; i++ {
		th := math.Pi * float64(i) / float64(rings)
		for j := 0; j <= segs; j++ {
			ph := 2 * math.Pi * float64(j) / float64(segs)
			pos = append(pos, math3d.Vec3{X: float32(r * math.Sin(th) * math.Cos(ph)), Y: float32(r * math.Cos(th)), Z: float32(r * math.Sin(th) * math.Sin(ph))})
		}
	}
	var idx []uint32
	for i := range rings {
		for j := range segs {
			a := uint32(i*(segs+1) + j)
			b := a + uint32(segs+1)
			idx = append(idx, a, b, a+1, a+1, b, b+1)
		}
	}
	return pos, idx
}

// mdefcliBox is the cube [-1, 1]^3 with 2x2 quads per face, moved by f.
func MdefcliBox(f func([3]float64) [3]float64) ([]math3d.Vec3, []uint32) {
	const k = 2
	var pos []math3d.Vec3
	var idx []uint32
	for axis := range 3 {
		for _, sgn := range []float64{-1, 1} {
			b, c := (axis+1)%3, (axis+2)%3
			base := uint32(len(pos))
			for i := 0; i <= k; i++ {
				for j := 0; j <= k; j++ {
					var p [3]float64
					p[axis], p[b], p[c] = sgn, -1+2*float64(i)/k, -1+2*float64(j)/k
					if f != nil {
						p = f(p)
					}
					pos = append(pos, math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
				}
			}
			for i := range k {
				for j := range k {
					a := base + uint32(i*(k+1)+j)
					bb := a + k + 1
					if sgn > 0 {
						idx = append(idx, a, bb, bb+1, a, bb+1, a+1)
					} else {
						idx = append(idx, a, bb+1, bb, a, a+1, bb+1)
					}
				}
			}
		}
	}
	return pos, idx
}

func MdefcliRun(t *testing.T, args ...string) (int, clipose.MeshdeformResult, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"meshdeform"}, args...), nil, &stdout, &stderr)
	var doc clipose.MeshdeformResult
	if strings.Contains(strings.Join(args, " "), "-json") {
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
	}
	return code, doc, stderr.String()
}
