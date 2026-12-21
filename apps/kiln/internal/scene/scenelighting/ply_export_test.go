package scenelighting

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportsolid"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// plyExportScene is a quad with normals, texture coordinates and vertex colours on a node moved and turned, and a red triangle without colours on a mirrored node, whose winding the export turns back.
func plyExportScene() *scenemodel.Built {
	layer := scene3d.NewNode("main")
	quadNode := scene3d.NewNode("quad")
	quadNode.SetPosition(math3d.Vec3{X: 2, Y: 1})
	quadNode.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, math.Pi/2))
	triNode := scene3d.NewNode("tri")
	triNode.SetScale(math3d.Vec3{X: -1, Y: 1, Z: 1})
	_ = layer.AddChild(quadNode)
	_ = layer.AddChild(triNode)
	up := math3d.Vec3{Z: 1}
	colors := []math3d.Vec4{{X: 1, W: 1}, {Y: 1, W: 1}, {Z: 0.5, W: 1}, {X: 0.2, Y: 0.2, Z: 0.2, W: 0.5}}
	quad := render3d.Mesh{
		Positions:    []math3d.Vec3{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}},
		Normals:      []math3d.Vec3{up, up, up, up},
		UVs:          []math3d.Vec2{{X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}, {X: 0, Y: 0.25}},
		Indices:      []uint32{0, 1, 2, 0, 2, 3},
		LinearColors: colors,
	}
	tri := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}},
		Normals:   []math3d.Vec3{up, up, up},
		UVs:       []math3d.Vec2{{}, {X: 0.5}, {Y: 0.5}},
		Indices:   []uint32{0, 1, 2},
	}
	white := scenemodel.Material{Name: "white", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}
	red := scenemodel.Material{Name: "red", BaseColor: math3d.Vec4{X: 1, W: 1}}
	return &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": layer},
		Objects: map[string]*scene3d.Node{"quad": quadNode, "tri": triNode},
		Drawables: []*scenemodel.Drawable{
			{Node: quadNode, Object: "quad", Parts: []scenemodel.Part{{Mesh: quad, VertexColors: colors, Material: white, MaterialID: 1}}},
			{Node: triNode, Object: "tri", Parts: []scenemodel.Part{{Mesh: tri, Material: red, MaterialID: 2}}},
		},
	}
}

// plyCorner is one triangle corner of a built scene in world space.
type plyCorner struct {
	pos, nrm math3d.Vec3
	uv       math3d.Vec2
	col      math3d.Vec4
}

// plyCorners lists the world corners of b's triangles in order, colour times base colour, with the corners of a mirrored drawable's triangles in turned-back order.
func plyCorners(b *scenemodel.Built) []plyCorner {
	var out []plyCorner
	for _, d := range b.Drawables {
		w := d.Node.WorldMatrix()
		flip := scenecore1.Mat3Det(w) < 0
		for _, p := range d.Parts {
			m := p.Mesh
			for t := 0; t+2 < len(m.Indices); t += 3 {
				order := []uint32{m.Indices[t], m.Indices[t+1], m.Indices[t+2]}
				if flip {
					order[1], order[2] = order[2], order[1]
				}
				for _, i := range order {
					c := plyCorner{pos: w.TransformPoint(m.Positions[i]), nrm: w.TransformDir(m.Normals[i]).Norm(), col: p.Material.BaseColor}
					if len(m.UVs) > 0 {
						c.uv = m.UVs[i]
					}
					if len(p.VertexColors) > 0 {
						v := p.VertexColors[i]
						c.col = math3d.Vec4{X: c.col.X * v.X, Y: c.col.Y * v.Y, Z: c.col.Z * v.Z, W: c.col.W * v.W}
					}
					out = append(out, c)
				}
			}
		}
	}
	return out
}

func nearVec3(a, b math3d.Vec3, tol float64) bool {
	return math.Abs(float64(a.X-b.X)) <= tol && math.Abs(float64(a.Y-b.Y)) <= tol && math.Abs(float64(a.Z-b.Z)) <= tol
}

// TestEncodePLYRoundTrip writes a scene as ASCII and binary PLY, reads each back with ReadPLY and finds the same world corners, normals, texture coordinates and colours (to 8-bit sRGB); writing what it read gives the same bytes, and writing twice too.
func TestEncodePLYRoundTrip(t *testing.T) {
	for _, ascii := range []bool{true, false} {
		opts := sceneexportsolid.SolidOptions{PLYASCII: ascii}
		src := plyExportScene()
		data, tris, err := sceneexportmesh.EncodePLY(src, opts)
		if err != nil {
			t.Fatal(err)
		}
		if tris != 3 {
			t.Errorf("ascii=%t: %d triangles, want 3", ascii, tris)
		}
		head := "format binary_little_endian 1.0\n"
		if ascii {
			head = "format ascii 1.0\n"
		}
		if !bytes.HasPrefix(data, []byte("ply\n"+head)) || !bytes.Contains(data, []byte("property list uchar uint vertex_indices\n")) {
			t.Errorf("ascii=%t: header %q", ascii, data[:min(len(data), 300)])
		}
		again, _, err := sceneexportmesh.EncodePLY(plyExportScene(), opts)
		if err != nil || !bytes.Equal(again, data) {
			t.Errorf("ascii=%t: two encodings differ (%v)", ascii, err)
		}
		got, rep, err := ReadPLY(data)
		if err != nil {
			t.Fatal(err)
		}
		if !rep.Normals || !rep.UVs || !rep.Colors || rep.Vertices != 7 || rep.Triangles != 3 || len(rep.Ignored) != 0 {
			t.Errorf("ascii=%t: report %+v", ascii, rep)
		}
		want, have := plyCorners(src), plyCorners(got)
		if len(have) != len(want) {
			t.Fatalf("ascii=%t: %d corners, want %d", ascii, len(have), len(want))
		}
		for i := range want {
			w, h := want[i], have[i]
			if !nearVec3(h.pos, w.pos, 1e-6) || !nearVec3(h.nrm, w.nrm, 1e-6) || math.Abs(float64(h.uv.X-w.uv.X)) > 1e-6 || math.Abs(float64(h.uv.Y-w.uv.Y)) > 1e-6 {
				t.Errorf("ascii=%t: corner %d = %+v, want %+v", ascii, i, h, w)
			}
			for k, ch := range [4]float32{h.col.X - w.col.X, h.col.Y - w.col.Y, h.col.Z - w.col.Z, h.col.W - w.col.W} {
				if math.Abs(float64(ch)) > 0.01 {
					t.Errorf("ascii=%t: corner %d colour channel %d = %v, want %v", ascii, i, k, h.col, w.col)
					break
				}
			}
		}
		// The faces wind as the scene's do, the mirrored triangle's turned back: each faces its normal.
		for i := 0; i+2 < len(have); i += 3 {
			if n := have[i+1].pos.Sub(have[i].pos).Cross(have[i+2].pos.Sub(have[i].pos)); n.Dot(have[i].nrm) <= 0 {
				t.Errorf("ascii=%t: triangle %d faces away from its normal", ascii, i/3)
			}
		}
		round, _, err := sceneexportmesh.EncodePLY(got, opts)
		if err != nil || !bytes.Equal(round, data) {
			t.Errorf("ascii=%t: writing the file read back gives other bytes (%v)", ascii, err)
		}
	}
}

// TestEncodePLYFrame writes in the unit and up axis asked for: -unit cm -up z puts world (2, 1, 0) at (200, 0, 100).
func TestEncodePLYFrame(t *testing.T) {
	data, _, err := sceneexportmesh.EncodePLY(plyExportScene(), sceneexportsolid.SolidOptions{PLYASCII: true, Unit: "cm", Up: "z"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "\n200 0 100 ") {
		t.Errorf("the quad's first corner is not at (200, 0, 100):\n%s", data)
	}
}
