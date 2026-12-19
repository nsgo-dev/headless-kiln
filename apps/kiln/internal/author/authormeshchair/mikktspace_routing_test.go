package authormeshchair

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// mikkRouteStripBuilt is a 4x2-quad grid in the XY plane facing +Z whose left half is laid out as glTF reads an image (u along +X, v down -Y) and whose right half mirrors U back across x = 2 on its own vertices, so its glTF tangents have W = -1.
func mikkRouteStripBuilt() *scenemodel.Built {
	const cols, rows = 2, 2
	var m render3d.Mesh
	half := func(x0 float32, mirror bool) {
		base := uint32(len(m.Positions))
		for j := 0; j <= rows; j++ {
			for i := 0; i <= cols; i++ {
				u := float32(i) / cols
				x := x0 + u*2
				if mirror {
					u = 1 - u
				}
				y := float32(j) / rows
				m.Positions = append(m.Positions, math3d.Vec3{X: x, Y: y})
				m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
				m.UVs = append(m.UVs, math3d.Vec2{X: u, Y: 1 - y})
			}
		}
		row := uint32(cols + 1)
		for j := range uint32(rows) {
			for i := range uint32(cols) {
				a, b, c, d := base+j*row+i, base+j*row+i+1, base+(j+1)*row+i+1, base+(j+1)*row+i
				m.Indices = append(m.Indices, a, b, c, a, c, d)
			}
		}
	}
	half(0, false)
	half(2, true)
	_ = authorcore.GenerateGLTFAwareTangents(&m)

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("strip")
	root.AddChild(node)
	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"strip": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "strip", Parts: []scenemodel.Part{{Mesh: m}}}},
		Meshes:    1,
	}
}

// mikkRouteCheck asserts that m's tangents are exactly MikkTSpace's on m, and that every vertex whose triangles agree on handedness carries glTF's W: the bitangent cross(normal, tangent) * W points toward decreasing V. It returns how many vertices had W = -1.
func mikkRouteCheck(t *testing.T, label string, m *render3d.Mesh) int {
	t.Helper()
	n := len(m.Positions)
	if n == 0 || len(m.Tangents) != n {
		t.Fatalf("%s: %d tangents for %d vertices", label, len(m.Tangents), n)
	}
	want := render3d.Mesh{Positions: m.Positions, Normals: m.Normals, UVs: m.UVs, Indices: m.Indices}
	if err := scenemesh.MikkTSpaceTangents(&want); err != nil {
		t.Fatalf("%s: MikkTSpaceTangents: %v", label, err)
	}
	for i := range n {
		if m.Tangents[i] != want.Tangents[i] {
			t.Fatalf("%s vertex %d: tangent %+v, MikkTSpace gives %+v", label, i, m.Tangents[i], want.Tangents[i])
		}
	}

	// Per vertex: 0 unseen, +1 or -1 the handedness its triangles agree on, 2 when they disagree.
	hand := make([]int, n)
	tris := len(m.Indices) / 3
	for f := range tris {
		ia, ib, ic := m.Indices[3*f], m.Indices[3*f+1], m.Indices[3*f+2]
		e1, e2 := m.Positions[ib].Sub(m.Positions[ia]), m.Positions[ic].Sub(m.Positions[ia])
		du1, dv1 := float64(m.UVs[ib].X-m.UVs[ia].X), float64(m.UVs[ib].Y-m.UVs[ia].Y)
		du2, dv2 := float64(m.UVs[ic].X-m.UVs[ia].X), float64(m.UVs[ic].Y-m.UVs[ia].Y)
		det := du1*dv2 - du2*dv1
		if math.Abs(det) < 1e-12 {
			continue
		}
		dpdu := e1.Scale(float32(dv2 / det)).Sub(e2.Scale(float32(dv1 / det)))
		dpdv := e2.Scale(float32(du1 / det)).Sub(e1.Scale(float32(du2 / det)))
		for _, v := range [3]uint32{ia, ib, ic} {
			s := m.Normals[v].Cross(dpdu).Dot(dpdv.Scale(-1))
			h := 1
			if s < 0 {
				h = -1
			}
			switch hand[v] {
			case 0:
				hand[v] = h
			case -h:
				hand[v] = 2
			}
		}
	}
	mirrored := 0
	for i, h := range hand {
		if h == 1 || h == -1 {
			if m.Tangents[i].W != float32(h) {
				t.Fatalf("%s vertex %d: W = %g, glTF handedness is %d", label, i, m.Tangents[i].W, h)
			}
			if h == -1 {
				mirrored++
			}
		}
	}
	return mirrored
}

func TestMikkRouteStripFixture(t *testing.T) {
	b := mikkRouteStripBuilt()
	if got := mikkRouteCheck(t, "strip", &b.Drawables[0].Parts[0].Mesh); got != 9 {
		t.Fatalf("strip: %d mirrored vertices, want 9", got)
	}
}

func TestMikkRouteTwistModifier(t *testing.T) {
	b := mikkRouteStripBuilt()
	opts := DefaultMeshTwistOptions()
	opts.Axis = "x"
	opts.Angle = 60
	if _, err := TwistMeshBuilt(b, opts); err != nil {
		t.Fatal(err)
	}
	if mikkRouteCheck(t, "twist", &b.Drawables[0].Parts[0].Mesh) == 0 {
		t.Fatal("twist: no mirrored vertex kept W = -1")
	}
}

func TestMikkRouteRemesh(t *testing.T) {
	b := mikkRouteStripBuilt()
	opts := DefaultMeshRemeshOptions()
	opts.TargetEdge = 0.3
	if _, err := RemeshMeshBuilt(b, opts); err != nil {
		t.Fatal(err)
	}
	if mikkRouteCheck(t, "remesh", &b.Drawables[0].Parts[0].Mesh) == 0 {
		t.Fatal("remesh: no mirrored vertex kept W = -1")
	}
}

func TestMikkRouteChairGenerator(t *testing.T) {
	b, _, err := BuildMeshChair(DefaultMeshChairOptions())
	if err != nil {
		t.Fatal(err)
	}
	parts := 0
	for _, d := range b.Drawables {
		for pi := range d.Parts {
			mikkRouteCheck(t, "chair "+d.Parts[pi].Material.Name, &d.Parts[pi].Mesh)
			parts++
		}
	}
	if parts == 0 {
		t.Fatal("chair: no parts")
	}
}

// TestMikkRouteRobotGenerator covers a generator with its own tangent fallback, which now tries MikkTSpace first.
func TestMikkRouteRobotGenerator(t *testing.T) {
	b, _, err := BuildMeshRobotBuilt(DefaultMeshRobotOptions())
	if err != nil {
		t.Fatal(err)
	}
	parts := 0
	for _, d := range b.Drawables {
		for pi := range d.Parts {
			if len(d.Parts[pi].Mesh.Tangents) == 0 {
				continue
			}
			mikkRouteCheck(t, "robot "+d.Parts[pi].Material.Name, &d.Parts[pi].Mesh)
			parts++
		}
	}
	if parts == 0 {
		t.Fatal("robot: no tangent-carrying parts")
	}
}
