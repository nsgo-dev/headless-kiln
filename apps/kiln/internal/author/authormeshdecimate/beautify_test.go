package authormeshdecimate

import (
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// bfTestFan is an n-gon inscribed in a 2:1 ellipse in XZ fan-triangulated from its first rim vertex, as an n-gon fill leaves it; lift sets each rim vertex's height from its angle.
func bfTestFan(n int, lift func(theta float64) float64) render3d.Mesh {
	var m render3d.Mesh
	for i := range n {
		th := -2 * math.Pi * float64(i) / float64(n)
		x, z := 2*math.Cos(th), math.Sin(th)
		m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Y: float32(lift(th)), Z: float32(z)})
		m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
		m.UVs = append(m.UVs, math3d.Vec2{X: float32(x+2) / 4, Y: float32(z+1) / 2})
	}
	for i := 1; i+1 < n; i++ {
		m.Indices = append(m.Indices, 0, uint32(i), uint32(i+1))
	}
	return m
}

// bfTestRhombus is a flat rhombus split along its long diagonal (0,0,0)-(2,0,0); split gives each triangle its own vertices, the second shifted by edit.
func bfTestRhombus(split bool, edit func(m *render3d.Mesh)) render3d.Mesh {
	up := math3d.Vec3{Y: 1}
	if !split {
		return render3d.Mesh{
			Positions: []math3d.Vec3{{}, {X: 2}, {X: 1, Z: -0.3}, {X: 1, Z: 0.3}},
			Normals:   []math3d.Vec3{up, up, up, up},
			UVs:       []math3d.Vec2{{}, {X: 1}, {X: 0.5}, {X: 0.5, Y: 0.3}},
			Indices:   []uint32{0, 1, 2, 1, 0, 3},
		}
	}
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 2}, {X: 1, Z: -0.3}, {X: 2}, {}, {X: 1, Z: 0.3}},
		Normals:   []math3d.Vec3{up, up, up, up, up, up},
		UVs:       []math3d.Vec2{{}, {X: 1}, {X: 0.5}, {X: 1}, {}, {X: 0.5, Y: 0.3}},
		Indices:   []uint32{0, 1, 2, 3, 4, 5},
	}
	if edit != nil {
		edit(&m)
	}
	return m
}

// bfTestTwistedGrid is a 4x4 grid of sheared cells, each split along its long diagonal, on the saddle y = twist*x*z, whose cells bend well beyond 5 degrees across that diagonal.
func bfTestTwistedGrid(twist float32) render3d.Mesh {
	const n, h = 4, 0.5
	var m render3d.Mesh
	for iz := range n + 1 {
		for ix := range n + 1 {
			x, z := float32(ix)*h, float32(iz)*h
			m.Positions = append(m.Positions, math3d.Vec3{X: x + 0.6*z, Y: twist * x * z, Z: z})
		}
	}
	for iz := range n {
		for ix := range n {
			v00 := uint32(iz*(n+1) + ix)
			v10, v01 := v00+1, v00+n+1
			v11 := v01 + 1
			m.Indices = append(m.Indices, v00, v01, v11, v00, v11, v10)
		}
	}
	return m
}

func bfTestNormals(t *testing.T, m render3d.Mesh) {
	t.Helper()
	for i := 0; i < len(m.Indices); i += 3 {
		n, area := authormeshchair.TriNormal64(m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]])
		if area <= 0 || n[1] < 0.99 {
			t.Fatalf("triangle %d folded or degenerate: normal %v area %v", i/3, n, area)
		}
	}
}

func TestBeautifyFanDisc(t *testing.T) {
	for _, method := range []BeautifyMethod{BeautifyBeauty, BeautifyShortest} {
		t.Run(string(method), func(t *testing.T) {
			run := func() (BeautifyReport, render3d.Mesh) {
				b := qfTestBuilt(scenemodel.Part{Mesh: bfTestFan(16, func(float64) float64 { return 0 })})
				rep, err := BeautifyBuilt(b, BeautifyOptions{AngleDeg: DefaultBeautifyAngleDeg, Method: method})
				if err != nil {
					t.Fatal(err)
				}
				return rep, b.Drawables[0].Parts[0].Mesh
			}
			rep, m := run()
			if rep.Flipped == 0 || rep.Triangles != 14 || rep.Vertices != 16 || len(m.Indices) != 42 || len(m.Positions) != 16 {
				t.Fatalf("report = %+v, %d indices", rep, len(m.Indices))
			}
			if rep.MeanMinAngleAfterDeg <= rep.MeanMinAngleBeforeDeg+1 || (method == BeautifyBeauty && rep.MinAngleAfterDeg < rep.MinAngleBeforeDeg) {
				t.Fatalf("minimum angle %.3f -> %.3f, mean %.3f -> %.3f", rep.MinAngleBeforeDeg, rep.MinAngleAfterDeg, rep.MeanMinAngleBeforeDeg, rep.MeanMinAngleAfterDeg)
			}
			bfTestNormals(t, m)
			rep2, m2 := run()
			if !reflect.DeepEqual(rep, rep2) || !slices.Equal(m.Indices, m2.Indices) {
				t.Fatal("beautify is not deterministic")
			}
		})
	}
}

func TestBeautifyCurvedSurfaceBeyondAngleUnchanged(t *testing.T) {
	orig := bfTestTwistedGrid(1)
	b := qfTestBuilt(scenemodel.Part{Mesh: bfTestTwistedGrid(1)})
	rep, err := BeautifyBuilt(b, DefaultBeautifyOptions())
	if err != nil {
		t.Fatal(err)
	}
	if rep.Flipped != 0 || rep.Blocked.Angle == 0 || !reflect.DeepEqual(b.Drawables[0].Parts[0].Mesh, orig) {
		t.Fatalf("twisted grid beyond 5 degrees changed: %+v", rep)
	}
	// The same surface flips once the limit allows it, so the test above is not vacuous.
	b = qfTestBuilt(scenemodel.Part{Mesh: bfTestTwistedGrid(1)})
	if rep, err = BeautifyBuilt(b, BeautifyOptions{AngleDeg: 90}); err != nil || rep.Flipped == 0 {
		t.Fatalf("twisted grid at 90 degrees: %+v, %v", rep, err)
	}
	// Flat, the same grid flips every cell to its short diagonal.
	b = qfTestBuilt(scenemodel.Part{Mesh: bfTestTwistedGrid(0)})
	if rep, err = BeautifyBuilt(b, DefaultBeautifyOptions()); err != nil || rep.Flipped != 16 {
		t.Fatalf("flat grid: %+v, %v", rep, err)
	}
}

func TestBeautifyRhombusFlips(t *testing.T) {
	for _, split := range []bool{false, true} {
		for _, method := range []BeautifyMethod{BeautifyBeauty, BeautifyShortest} {
			b := qfTestBuilt(scenemodel.Part{Mesh: bfTestRhombus(split, nil)})
			rep, err := BeautifyBuilt(b, BeautifyOptions{AngleDeg: 5, Method: method})
			if err != nil {
				t.Fatal(err)
			}
			m := b.Drawables[0].Parts[0].Mesh
			if rep.Flipped != 1 || rep.InteriorEdges != 1 {
				t.Fatalf("split=%v %s: %+v", split, method, rep)
			}
			bfTestNormals(t, m)
			// The new diagonal joins the two apexes (1,0,-0.3) and (1,0,0.3).
			for i := 0; i < 6; i += 3 {
				var apexes int
				for _, v := range m.Indices[i : i+3] {
					if m.Positions[v].X == 1 {
						apexes++
					}
				}
				if apexes != 2 {
					t.Fatalf("split=%v %s: triangle %v does not use the short diagonal", split, method, m.Indices[i:i+3])
				}
			}
		}
	}
	// A pair already on its short diagonal stays.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 1, Z: -0.3}, {X: 1, Z: 0.3}, {X: 2}, {}},
		Indices:   []uint32{0, 1, 2, 1, 0, 3},
	}
	b := qfTestBuilt(scenemodel.Part{Mesh: m})
	if rep, err := BeautifyBuilt(b, DefaultBeautifyOptions()); err != nil || rep.Flipped != 0 {
		t.Fatalf("short diagonal flipped: %+v, %v", rep, err)
	}
}

func TestBeautifySeams(t *testing.T) {
	cases := []struct {
		name    string
		edit    func(m *render3d.Mesh)
		blocked func(BeautifyBlocked) int
	}{
		{"uvs", func(m *render3d.Mesh) { m.UVs[3].Y = 0.5 }, func(b BeautifyBlocked) int { return b.UVs }},
		{"sharp", func(m *render3d.Mesh) { m.Normals[4] = math3d.Vec3{X: 0.6, Y: 0.8} }, func(b BeautifyBlocked) int { return b.Sharp }},
		{"vcols", func(m *render3d.Mesh) {
			m.LinearColors = []math3d.Vec4{{W: 1}, {W: 1}, {W: 1}, {X: 1, W: 1}, {W: 1}, {W: 1}}
		}, func(b BeautifyBlocked) int { return b.VColors }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			orig := bfTestRhombus(true, c.edit)
			b := qfTestBuilt(scenemodel.Part{Mesh: bfTestRhombus(true, c.edit)})
			rep, err := BeautifyBuilt(b, DefaultBeautifyOptions())
			if err != nil {
				t.Fatal(err)
			}
			if rep.Flipped != 0 || c.blocked(rep.Blocked) != 1 || !reflect.DeepEqual(b.Drawables[0].Parts[0].Mesh, orig) {
				t.Fatalf("%+v", rep)
			}
		})
	}
	t.Run("borders", func(t *testing.T) {
		sq := bfTestRhombus(true, nil)
		half := func(i int) render3d.Mesh {
			return render3d.Mesh{Positions: sq.Positions[3*i : 3*i+3], Normals: sq.Normals[3*i : 3*i+3], UVs: sq.UVs[3*i : 3*i+3], Indices: []uint32{0, 1, 2}}
		}
		b := qfTestBuilt(scenemodel.Part{Mesh: half(0), MaterialID: 1}, scenemodel.Part{Mesh: half(1), MaterialID: 2})
		rep, err := BeautifyBuilt(b, DefaultBeautifyOptions())
		if err != nil {
			t.Fatal(err)
		}
		if rep.Flipped != 0 || rep.Blocked.Borders != 1 || rep.Parts != 2 {
			t.Fatalf("%+v", rep)
		}
	})
}

func TestBeautifyNeverFolds(t *testing.T) {
	// A dart: the other diagonal of this pair runs outside it.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 2}, {X: 1, Z: -1}, {X: -1, Z: 0.5}},
		Indices:   []uint32{0, 1, 2, 1, 0, 3},
	}
	orig := m
	orig.Indices = slices.Clone(m.Indices)
	b := qfTestBuilt(scenemodel.Part{Mesh: m})
	for _, method := range []BeautifyMethod{BeautifyBeauty, BeautifyShortest} {
		rep, err := BeautifyBuilt(b, BeautifyOptions{AngleDeg: 180, Method: method})
		if err != nil {
			t.Fatal(err)
		}
		if rep.Flipped != 0 || !slices.Equal(b.Drawables[0].Parts[0].Mesh.Indices, orig.Indices) {
			t.Fatalf("%s flipped a dart: %+v", method, rep)
		}
	}
}

func TestBeautifyRejectsBadOptions(t *testing.T) {
	for _, o := range []BeautifyOptions{{AngleDeg: -1}, {AngleDeg: 181}, {AngleDeg: math.NaN()}, {AngleDeg: 5, Method: "long"}} {
		if _, err := BeautifyBuilt(qfTestBuilt(), o); err == nil {
			t.Fatalf("options %+v accepted", o)
		}
	}
	if _, err := BeautifyBuilt(nil, DefaultBeautifyOptions()); err == nil {
		t.Fatal("nil built accepted")
	}
}
