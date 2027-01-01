package clitests15

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeSkinnedPost writes a post 2 m high of 18 quads on two joints. Its red, the weight of its upper joint and its V all rise with the height, from 0 at the foot to 1 at the top.
func writeSkinnedPost(t *testing.T, path string) {
	t.Helper()
	const rows, half = 4, 0.3
	var part scenemodel.Part
	part.MeshID, part.MaterialID, part.Skin = 1, 1, &scenemodel.PartSkin{}
	var b meshfaces.Builder
	vertex := func(x, y, z float32, n math3d.Vec3, u float32) uint32 {
		m := &part.Mesh
		m.Positions = append(m.Positions, math3d.Vec3{X: x, Y: y, Z: z})
		m.Normals = append(m.Normals, n)
		m.UVs = append(m.UVs, math3d.Vec2{X: u, Y: y / 2})
		part.VertexColors = append(part.VertexColors, math3d.Vec4{X: y / 2, Y: 1, Z: 1, W: 1})
		part.Skin.Joints = append(part.Skin.Joints, [4]uint16{0, 1})
		part.Skin.Weights = append(part.Skin.Weights, math3d.Vec4{X: 1 - y/2, Y: y / 2})
		return uint32(len(m.Positions) - 1)
	}
	corners := [5][2]float32{{-half, half}, {half, half}, {half, -half}, {-half, -half}, {-half, half}}
	for s := range 4 {
		p, q := corners[s], corners[s+1]
		n := math3d.Vec3{X: (p[0] + q[0]) / (2 * half), Z: (p[1] + q[1]) / (2 * half)}
		var below [2]uint32
		for r := range rows + 1 {
			y := 2 * float32(r) / rows
			row := [2]uint32{vertex(p[0], y, p[1], n, float32(s)/5), vertex(q[0], y, q[1], n, float32(s)/5+0.15)}
			if r > 0 {
				b.Quad(below[0], below[1], row[1], row[0])
			}
			below = row
		}
	}
	for _, y := range []float32{0, 2} {
		var c [4]uint32
		for i := range c {
			c[i] = vertex(corners[i][0], y, corners[i][1], math3d.Vec3{Y: y - 1}, 0.8+0.1*float32(i%2))
		}
		if y == 0 {
			c[1], c[3] = c[3], c[1]
		}
		b.Quad(c[0], c[1], c[2], c[3])
	}
	b.Into(&part.Mesh)

	layer, root := scene3d.NewNode("main"), scene3d.NewNode("post")
	lower, upper, body := scene3d.NewNode("lower"), scene3d.NewNode("upper"), scene3d.NewNode("body")
	upper.SetPosition(math3d.Vec3{Y: 1})
	for _, link := range [][2]*scene3d.Node{{layer, root}, {root, lower}, {lower, upper}, {root, body}} {
		if err := link[0].AddChild(link[1]); err != nil {
			t.Fatal(err)
		}
	}
	skin := &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{lower, upper}}
	for _, j := range skin.Joints {
		inverse, _ := j.WorldMatrix().Inverse()
		skin.InverseBind = append(skin.InverseBind, inverse)
	}
	part.Material = scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5}
	data, err := sceneexportglb.EncodeGLBFull(&scenemodel.Built{
		Drawables: []*scenemodel.Drawable{{Object: "post", Node: body, Skin: skin, Parts: []scenemodel.Part{part}}},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"post": root},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestPolygonEditsKeepAttributes edits the post step by step: every vertex must have the colour, weights and UV of the height it is at.
func TestPolygonEditsKeepAttributes(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "post.glb")
	writeSkinnedPost(t, in)
	for i, args := range [][]string{
		nil,
		{"loopcut", "-axis", "y", "-at", "0.3"},
		{"inset", "-thickness", "0.2"},
		{"bevel", "-width", "0.02"},
		{"subdiv", "-scheme", "simple", "-levels", "1"},
	} {
		name := "post"
		if args != nil {
			name = args[0]
			out := filepath.Join(dir, name+".glb")
			args = append([]string{name, "-o", out}, args[1:]...)
			if code, stdout, stderr := clitest1.RunCapture(t, append(args, in)...); code != clicore.ExitOK {
				t.Fatalf("%v: exit %d: %s%s", args, code, stdout, stderr)
			}
			in = out
		}
		c, _ := countFaces(t, in)
		t.Logf("%s: %+v", name, c)
		if want := []int{18, 22}; i < len(want) && (c.quads != want[i] || c.tris != 0) {
			t.Errorf("%s leaves %+v, want %d quads", name, c, want[i])
		}
		if c.quads < 5*c.tris || c.flat > 0 {
			t.Errorf("%s leaves %+v, want nearly all quads", name, c)
		}
		sc, _, err := climesh.LoadMeshInput(in)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range sc.Built.Drawables {
			for pi := range d.Parts {
				checkPostPart(t, name, &d.Parts[pi])
			}
		}
	}
}

func checkPostPart(t *testing.T, name string, p *scenemodel.Part) {
	t.Helper()
	m := &p.Mesh
	n := len(m.Positions)
	if len(m.UVs) != n || len(p.VertexColors) != n || p.Skin == nil || len(p.Skin.Weights) != n {
		t.Fatalf("%s: a part of %d vertices lost UVs, colours or weights", name, n)
	}
	bad := 0
	for v, pos := range m.Positions {
		var upper float32
		for k, w := range [4]float32{p.Skin.Weights[v].X, p.Skin.Weights[v].Y, p.Skin.Weights[v].Z, p.Skin.Weights[v].W} {
			if p.Skin.Joints[v][k] == 1 {
				upper += w
			}
		}
		for _, got := range []float32{upper, p.VertexColors[v].X, m.UVs[v].Y} {
			if math.Abs(float64(got-pos.Y/2)) > 0.03 {
				bad++
				break
			}
		}
	}
	if bad > 0 {
		t.Errorf("%s: %d of %d vertices have another colour, weight or UV than their height gives", name, bad, n)
	}
}
