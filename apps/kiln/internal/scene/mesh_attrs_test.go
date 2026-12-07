package scene

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// coloredSphere returns an indexed UV sphere of radius r centred at c, with smooth normals, UVs, and both kinds of vertex colour derived from the unit position, so every colour lies in [0, 1].
func coloredSphere(c math3d.Vec3, r float32, seg, rings int) (render3d.Mesh, []math3d.Vec4) {
	var m render3d.Mesh
	var vc []math3d.Vec4
	for i := 0; i <= rings; i++ {
		th := math.Pi * float64(i) / float64(rings)
		for j := 0; j <= seg; j++ {
			ph := 2 * math.Pi * float64(j) / float64(seg)
			n := math3d.Vec3{X: float32(math.Sin(th) * math.Cos(ph)), Y: float32(math.Cos(th)), Z: float32(math.Sin(th) * math.Sin(ph))}
			m.Positions = append(m.Positions, c.Add(n.Scale(r)))
			m.Normals = append(m.Normals, n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(j) / float32(seg), Y: float32(i) / float32(rings)})
			col := math3d.Vec4{X: (n.X + 1) / 2, Y: (n.Y + 1) / 2, Z: (n.Z + 1) / 2, W: 1}
			vc = append(vc, col)
			m.Colors = append(m.Colors, packColor(col))
		}
	}
	row := uint32(seg + 1)
	for i := range uint32(rings) {
		for j := range uint32(seg) {
			a, b := i*row+j, i*row+j+1
			c2, d := a+row, b+row
			m.Indices = append(m.Indices, a, b, c2, b, d, c2)
		}
	}
	return m, vc
}

func packColor(c math3d.Vec4) core.Color {
	q := func(v float32) core.Color { return core.Color(math.Round(float64(v) * 255)) }
	return q(c.X)<<24 | q(c.Y)<<16 | q(c.Z)<<8 | q(c.W)
}

func colorBuilt(m render3d.Mesh, vc []math3d.Vec4) *scenemodel.Built {
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)
	n := scene3d.NewNode("part")
	_ = layer.AddChild(n)
	d := &scenemodel.Drawable{Node: n, Object: "part", Parts: []scenemodel.Part{{Mesh: m, MeshID: 1, MaterialID: 1, VertexColors: vc}}}
	return &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{d},
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"part": n},
	}
}

func TestMirrorCutInterpolatesColors(t *testing.T) {
	// A strip of two triangles crossing x = 0; the +X side holds most of the geometry, so it is kept and edge 0-2 is cut at f = 1/1.5.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 1}, {X: 1, Y: 1}, {X: -0.5}, {X: -0.5, Y: 1}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		UVs:       []math3d.Vec2{{X: 1}, {X: 1, Y: 1}, {}, {Y: 1}},
		Indices:   []uint32{0, 2, 1, 1, 2, 3},
		Colors:    []core.Color{0xFF0000FF, 0x00FF00FF, 0x0000FF80, 0x10203040},
	}
	vc := []math3d.Vec4{{X: 1, W: 1}, {Y: 1, W: 1}, {Z: 1, W: 0.5}, {X: 0.25, Y: 0.5, Z: 0.75, W: 1}}
	out, ex := mirrorMesh(m, "x", vertexExtras{Colors: vc})
	if len(out.Colors) != len(out.Positions) || len(ex.Colors) != len(out.Positions) {
		t.Fatalf("mirror kept %d colors and %d vertex colors for %d positions", len(out.Colors), len(ex.Colors), len(out.Positions))
	}
	const f = float32(1 / 1.5)
	wantC := lerpColor(m.Colors[0], m.Colors[2], f)
	if wantC != 0x5500AAAA {
		t.Fatalf("lerpColor = %#08x, want 0x5500aaaa", uint32(wantC))
	}
	wantVC := lerpVec4(vc[0], vc[2], f)
	found := false
	for i, p := range out.Positions {
		switch p {
		case math3d.Vec3{}:
			found = true
			if out.Colors[i] != wantC {
				t.Errorf("seam Mesh.Colors = %#08x, want %#08x", uint32(out.Colors[i]), uint32(wantC))
			}
			if ex.Colors[i] != wantVC {
				t.Errorf("seam VertexColors = %v, want %v", ex.Colors[i], wantVC)
			}
		case math3d.Vec3{X: 1}, math3d.Vec3{X: -1}:
			// The kept corner and its reflection both carry the corner's colours.
			if out.Colors[i] != m.Colors[0] || ex.Colors[i] != vc[0] {
				t.Errorf("vertex %v colours = %#08x %v, want %#08x %v", p, uint32(out.Colors[i]), ex.Colors[i], uint32(m.Colors[0]), vc[0])
			}
		}
	}
	if !found {
		t.Fatalf("no seam vertex at the origin in %v", out.Positions)
	}

	// A part without vertex colours stays without them.
	if _, ex := mirrorMesh(m, "x", vertexExtras{}); ex.Colors != nil {
		t.Errorf("mirror invented vertex colors: %v", ex.Colors)
	}
}

func TestSubdivideExtrasBlendsParentCorners(t *testing.T) {
	// A flat quad of two triangles: Loop's boundary rules keep the corners and put edge vertices at edge midpoints, so the blended colours there are exact.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {X: 1, Y: 1}, {Y: 1}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	vc := []math3d.Vec4{{X: 1, W: 1}, {Y: 1, W: 1}, {Z: 1, W: 1}, {X: 1, Y: 1, W: 0}}
	sm, err := m.Subdivide(1)
	if err != nil {
		t.Fatal(err)
	}
	ex := subdivideExtras(m, sm, 1, vertexExtras{Colors: vc})
	if len(ex.Colors) != len(sm.Positions) {
		t.Fatalf("%d vertex colors for %d positions", len(ex.Colors), len(sm.Positions))
	}
	want := map[math3d.Vec3]math3d.Vec4{
		{}:               vc[0],
		{X: 1}:           vc[1],
		{X: 1, Y: 1}:     vc[2],
		{Y: 1}:           vc[3],
		{X: 0.5}:         lerpVec4(vc[0], vc[1], 0.5),
		{X: 1, Y: 0.5}:   lerpVec4(vc[1], vc[2], 0.5),
		{X: 0.5, Y: 1}:   lerpVec4(vc[2], vc[3], 0.5),
		{Y: 0.5}:         lerpVec4(vc[0], vc[3], 0.5),
		{X: 0.5, Y: 0.5}: lerpVec4(vc[0], vc[2], 0.5),
	}
	near := func(a, b math3d.Vec4) bool {
		return math.Abs(float64(a.X-b.X)) < 1e-5 && math.Abs(float64(a.Y-b.Y)) < 1e-5 && math.Abs(float64(a.Z-b.Z)) < 1e-5 && math.Abs(float64(a.W-b.W)) < 1e-5
	}
	for i, p := range sm.Positions {
		w, ok := want[p]
		if !ok {
			t.Errorf("unexpected subdivided vertex %v", p)
			continue
		}
		if !near(ex.Colors[i], w) {
			t.Errorf("vertex %v color = %v, want %v", p, ex.Colors[i], w)
		}
	}
}

func TestNearestSourceVerticesMatchesBruteForce(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	src := make([]math3d.Vec3, 500)
	for i := range src {
		src[i] = math3d.Vec3{X: rng.Float32()*4 - 2, Y: rng.Float32(), Z: rng.Float32() * 0.1}
	}
	// Duplicates test the lowest-index tie break, and points outside the source bounds test the shell limit.
	src[400], src[450] = src[10], src[10]
	dst := append([]math3d.Vec3{src[450], {X: 9, Y: -3}, {X: -5, Z: 7}}, src[:50]...)
	for range 200 {
		dst = append(dst, math3d.Vec3{X: rng.Float32()*5 - 2.5, Y: rng.Float32()*2 - 0.5, Z: rng.Float32() - 0.5})
	}
	got := nearestSourceVertices(src, dst)
	for di, q := range dst {
		best, bestD := -1, math.Inf(1)
		for si, p := range src {
			dx, dy, dz := float64(q.X-p.X), float64(q.Y-p.Y), float64(q.Z-p.Z)
			if d := dx*dx + dy*dy + dz*dz; d < bestD {
				best, bestD = si, d
			}
		}
		if got[di] != best {
			t.Errorf("dst %d %v: nearest = %d, want %d", di, q, got[di], best)
		}
	}
}

func TestOrganicDeformersKeepVertexColors(t *testing.T) {
	m, vc := coloredSphere(math3d.Vec3{X: 0.3}, 0.5, 12, 8)
	b := colorBuilt(m, vc)
	var next uint32 = 2
	applyOrganicModifiers(b, OrganicDeformOptions{SmoothIterations: 3, TaperAxis: "y", TaperFactor: -0.4, TwistAxis: "y", TwistDeg: 60, BendAxis: "y", BendDeg: 30}, &next)
	p := b.Drawables[0].Parts[0]
	if len(p.VertexColors) != len(vc) || len(p.Mesh.Colors) != len(m.Colors) {
		t.Fatalf("deformers left %d vertex colors and %d mesh colors, want %d", len(p.VertexColors), len(p.Mesh.Colors), len(vc))
	}
	for i := range vc {
		if p.VertexColors[i] != vc[i] || p.Mesh.Colors[i] != m.Colors[i] {
			t.Fatalf("vertex %d colours changed: %v %#08x, want %v %#08x", i, p.VertexColors[i], uint32(p.Mesh.Colors[i]), vc[i], uint32(m.Colors[i]))
		}
	}
}

func TestMeshModifiersKeepVertexColors(t *testing.T) {
	cases := []struct {
		name string
		opts MeshProcessOptions
	}{
		{"mirror", MeshProcessOptions{Organic: OrganicDeformOptions{MirrorAxis: "x"}}},
		{"subdivide", MeshProcessOptions{SubdivideLevels: 1}},
		{"decimate", MeshProcessOptions{DecimateRatio: 0.5}},
		{"unwrap", MeshProcessOptions{UnwrapUV: true}},
		{"all", MeshProcessOptions{SubdivideLevels: 1, DecimateRatio: 0.5, UnwrapUV: true, Ground: true, Organic: OrganicDeformOptions{MirrorAxis: "x", SmoothIterations: 2}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, vc := coloredSphere(math3d.Vec3{X: 0.3}, 0.5, 12, 8)
			m.Tangents = make([]math3d.Vec4, len(m.Positions))
			if err := m.GenerateTangents(); err != nil {
				t.Fatal(err)
			}
			b := colorBuilt(m, vc)
			if _, err := ApplyMeshModifiers(b, tc.opts); err != nil {
				t.Fatal(err)
			}
			p := b.Drawables[0].Parts[0]
			n := len(p.Mesh.Positions)
			if tc.name == "unwrap" && n != len(p.Mesh.Indices) {
				t.Fatalf("unwrap kept %d vertices for %d corners, want the per-corner rebuild a seamed sphere needs", n, len(p.Mesh.Indices))
			}
			if len(p.VertexColors) != n || len(p.Mesh.Colors) != n || len(p.Mesh.Tangents) != n {
				t.Fatalf("%d positions but %d vertex colors, %d mesh colors, %d tangents", n, len(p.VertexColors), len(p.Mesh.Colors), len(p.Mesh.Tangents))
			}
			for i, c := range p.VertexColors {
				for _, v := range [4]float32{c.X, c.Y, c.Z, c.W} {
					if v < -1e-6 || v > 1+1e-6 {
						t.Fatalf("vertex %d color %v outside the input range", i, c)
					}
				}
			}
			if err := p.Mesh.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCloneMeshCopiesColors(t *testing.T) {
	m := render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}}, Colors: []core.Color{1, 2, 3}}
	c := cloneMesh(m)
	c.Colors[0] = 9
	if m.Colors[0] != 1 {
		t.Error("cloneMesh shares the Colors backing array")
	}
}
