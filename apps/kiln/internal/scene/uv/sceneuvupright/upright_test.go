package sceneuvupright

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// wall is an upright quad seen from +Z with the given UVs at its bottom left, bottom right, top right and top left.
func wall(uv ...math3d.Vec2) render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 2}, {X: 2, Y: 1}, {Y: 1}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		UVs:       uv,
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
}

func count(m render3d.Mesh) (mirrored, right int) {
	u := upright{m: m}
	for t := range len(m.Indices) / 3 {
		if a := u.area(t); a > 0 {
			mirrored++
		} else if a < 0 {
			right++
		}
	}
	return mirrored, right
}

func TestMeshQuads(t *testing.T) {
	reads := []math3d.Vec2{{X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}, {X: 0, Y: 0}}
	for name, c := range map[string]struct{ in, want []math3d.Vec2 }{
		"right already":        {reads, reads},
		"right, on its side":   {[]math3d.Vec2{{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}}, []math3d.Vec2{{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}}},
		"V grows with height":  {[]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}, reads},
		"U grows to the left":  {[]math3d.Vec2{{X: 1, Y: 1}, {X: 0, Y: 1}, {X: 0, Y: 0}, {X: 1, Y: 0}}, reads},
		"upside down":          {[]math3d.Vec2{{X: 1, Y: 0}, {X: 0, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}}, reads},
		"mirrored on its side": {[]math3d.Vec2{{X: 0, Y: 1}, {X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}}, []math3d.Vec2{{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}}},
		"in metres":            {[]math3d.Vec2{{X: 0, Y: 0}, {X: 2, Y: 0}, {X: 2, Y: 1.5}, {X: 0, Y: 1.5}}, []math3d.Vec2{{X: 0, Y: 2}, {X: 2, Y: 2}, {X: 2, Y: 0.5}, {X: 0, Y: 0.5}}},
		"in part of an atlas":  {[]math3d.Vec2{{X: 0.5, Y: 0.25}, {X: 1, Y: 0.25}, {X: 1, Y: 0.5}, {X: 0.5, Y: 0.5}}, []math3d.Vec2{{X: 0.5, Y: 0.75}, {X: 1, Y: 0.75}, {X: 1, Y: 0.5}, {X: 0.5, Y: 0.5}}},
		"without area":         {make([]math3d.Vec2, 4), make([]math3d.Vec2, 4)},
		"without UVs":          {nil, nil},
	} {
		in := wall(slices.Clone(c.in)...)
		got := Mesh(in)
		if !slices.Equal(got.UVs, c.want) {
			t.Errorf("%s: UVs %v, want %v", name, got.UVs, c.want)
		}
		if !slices.Equal(in.UVs, c.in) {
			t.Errorf("%s: the UVs passed in changed", name)
		}
		got.UVs, in.UVs = nil, nil
		if !reflect.DeepEqual(got, in) {
			t.Errorf("%s: more than the UVs changed", name)
		}
	}
}

// TestMeshRing turns round a tube whose last quads lead back to its first vertices, and so squeeze the whole texture, mirrored, into one strip: they carry on to the end of the texture instead.
func TestMeshRing(t *testing.T) {
	const segs = 12
	for name, clockwise := range map[string]bool{"clockwise": true, "counter-clockwise": false} {
		var m render3d.Mesh
		for r := range 3 {
			for s := range segs {
				sin, cos := math.Sincos(2 * math.Pi * float64(s) / segs)
				if clockwise {
					sin = -sin
				}
				p := math3d.Vec3{X: float32(sin), Y: float32(r), Z: float32(cos)}
				m.Positions = append(m.Positions, p)
				m.Normals = append(m.Normals, math3d.Vec3{X: p.X, Z: p.Z})
				uv := math3d.Vec2{X: float32(s) / segs, Y: float32(r) / 2}
				if clockwise {
					uv.Y = 1 - uv.Y // V runs down already, so U is the mirrored one
				}
				m.UVs = append(m.UVs, uv)
			}
		}
		for r := range uint32(2) {
			for s := range uint32(segs) {
				a, b := r*segs+s, r*segs+(s+1)%segs
				quad := []uint32{a, b, b + segs, a, b + segs, a + segs}
				if clockwise {
					slices.Reverse(quad)
				}
				m.Indices = append(m.Indices, quad...)
			}
		}
		before := slices.Clone(m.Indices)
		got := Mesh(m)
		if mirrored, right := count(got); mirrored != 0 || right != 4*segs {
			t.Errorf("%s: %d triangles are mirrored and %d right, want 0 and %d", name, mirrored, right, 4*segs)
		}
		if len(got.Positions) != len(m.Positions)+3 || len(got.Normals) != len(got.Positions) || len(got.UVs) != len(got.Positions) {
			t.Errorf("%s: %d positions, %d normals and %d UVs, want 3 more than %d", name, len(got.Positions), len(got.Normals), len(got.UVs), len(m.Positions))
		}
		if !slices.Equal(m.Indices, before) {
			t.Errorf("%s: the indices passed in changed", name)
		}
		for i := 0; i < len(got.Indices); i += 3 {
			for k := range 3 {
				a, b := got.Indices[i+k], got.Indices[i+(k+1)%3]
				if d := math.Abs(float64(got.UVs[a].X - got.UVs[b].X)); d > 1.01/segs {
					t.Fatalf("%s: triangle %d spans %.2f of the texture", name, i/3, d)
				}
				if got.Positions[got.Indices[i+k]] != m.Positions[m.Indices[i+k]] || got.Normals[got.Indices[i+k]] != m.Normals[m.Indices[i+k]] {
					t.Fatalf("%s: triangle %d moved", name, i/3)
				}
			}
			for _, v := range got.Indices[i : i+3] {
				if got.UVs[v].X < -1e-6 || got.UVs[v].X > 1+1e-6 {
					t.Fatalf("%s: U %.3f is outside the texture", name, got.UVs[v].X)
				}
				if up := got.Positions[v].Y; math.Abs(float64(got.UVs[v].Y)-(1-float64(up)/2)) > 1e-6 {
					t.Fatalf("%s: height %.1f has V %.2f", name, up, got.UVs[v].Y)
				}
			}
		}
	}
}

// TestMeshFold turns round the lining of a sheet that folds back over itself with the same UVs on both sides.
func TestMeshFold(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}, {X: 1, Z: -0.1}, {Z: -0.1}},
		UVs:       []math3d.Vec2{{X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}, {X: 0, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3, 2, 4, 5, 2, 5, 3},
	}
	if mirrored, right := count(m); mirrored != 2 || right != 2 {
		t.Fatalf("the sheet starts with %d mirrored and %d right", mirrored, right)
	}
	got := Mesh(m)
	if mirrored, right := count(got); mirrored != 0 || right != 4 {
		t.Errorf("%d triangles are mirrored and %d right, want 0 and 4", mirrored, right)
	}
	if !slices.Equal(got.UVs[:6], m.UVs) || len(got.Positions) != 10 {
		t.Errorf("UVs %v over %d vertices", got.UVs, len(got.Positions))
	}
}

// TestMeshCopiesAttributes checks that a vertex of its own keeps every attribute of the one it was split from, and that the mesh passed in keeps its slices.
func TestMeshCopiesAttributes(t *testing.T) {
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}, {X: 1, Z: -0.1}, {Z: -0.1}},
		UVs:       []math3d.Vec2{{X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}, {X: 0, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3, 2, 4, 5, 2, 5, 3},
	}
	var second []math3d.Vec2
	var ids []float32
	for i := range m.Positions {
		v := float32(i)
		m.LinearColors = append(m.LinearColors, math3d.Vec4{X: v, W: 1})
		second = append(second, math3d.Vec2{X: v})
		ids = append(ids, v, -v)
	}
	m.UV2s, m.ExtraUVs, m.ExtraColors = second, [][]math3d.Vec2{second}, [][]math3d.Vec4{m.LinearColors}
	m.Custom = map[string]render3d.VertexAttribute{"_ID": {Format: render3d.VertexAttributeFloat, Components: 2, Data: ids}}
	got := Mesh(m)
	if err := got.Validate(); err != nil {
		t.Fatal(err)
	}
	for i, v := range got.Indices {
		id := float32(m.Indices[i])
		if got.LinearColors[v].X != id || got.UV2s[v].X != id || got.ExtraUVs[0][v].X != id || got.ExtraColors[0][v].X != id || got.Custom["_ID"].Data[2*v] != id || got.Custom["_ID"].Data[2*v+1] != -id {
			t.Fatalf("index %d is vertex %d, which lost an attribute of vertex %v", i, v, id)
		}
	}
	if err := m.Validate(); err != nil {
		t.Errorf("the mesh passed in changed: %v", err)
	}
}

// TestMeshSeparateQuads turns a level pipe made of quads with vertices of their own as one: V runs up on one side of it and down on the other, and the image still goes round without a break.
func TestMeshSeparateQuads(t *testing.T) {
	const segs = 8
	for _, clockwise := range []bool{false, true} {
		var m render3d.Mesh
		for s := range uint32(segs) {
			for _, c := range [4][2]uint32{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
				turn := float32(s+c[1]) / segs
				sin, cos := math.Sincos(2 * math.Pi * float64(turn))
				m.Positions = append(m.Positions, math3d.Vec3{X: float32(c[0]), Y: float32(cos), Z: float32(sin)})
				if clockwise {
					turn = 1 - turn
				}
				m.UVs = append(m.UVs, math3d.Vec2{X: float32(c[0]), Y: turn})
			}
			m.Indices = append(m.Indices, s*4, s*4+2, s*4+1, s*4, s*4+3, s*4+2)
		}
		got := Mesh(m)
		if mirrored, _ := count(got); mirrored != 0 || len(got.Positions) != len(m.Positions) {
			t.Errorf("clockwise %v: %d triangles are mirrored, %d vertices", clockwise, mirrored, len(got.Positions))
		}
		for i := 4; i < len(got.UVs); i += 4 {
			if a, b := got.UVs[i-1], got.UVs[i]; math.Abs(float64(a.X-b.X))+math.Abs(float64(a.Y-b.Y)) > 1e-6 {
				t.Errorf("clockwise %v: quad %d starts at %v, the one before it ends at %v", clockwise, i/4, b, a)
			}
		}
	}
}

// TestMeshWithoutArea keeps a strip whose V stands still without a UV area where it shares one side with a wall that is turned round.
func TestMeshWithoutArea(t *testing.T) {
	m := wall(math3d.Vec2{}, math3d.Vec2{X: 1}, math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{Y: 1})
	m.Positions = append(m.Positions, math3d.Vec3{Z: -1}, math3d.Vec3{X: 2, Z: -1})
	m.Normals = append(m.Normals, math3d.Vec3{Y: -1}, math3d.Vec3{Y: -1})
	m.UVs = append(m.UVs, math3d.Vec2{}, math3d.Vec2{X: 1})
	m.Indices = append(m.Indices, 4, 5, 1, 4, 1, 0)
	got := Mesh(m)
	if mirrored, right := count(got); mirrored != 0 || right != 2 {
		t.Errorf("%d triangles are mirrored and %d right, want 0 and 2: %v", mirrored, right, got.UVs)
	}
}
