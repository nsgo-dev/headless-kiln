package scenemeshops

import (
	"context"
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelodshell"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// addTurned adds to m the closed body that profile, radii and heights from bottom to top, makes when turned around the Y axis through at in n sides.
func addTurned(m *render3d.Mesh, at math3d.Vec3, n int, profile ...[2]float64) {
	quad := func(ps [4]math3d.Vec3, ns [4]math3d.Vec3) {
		base := uint32(len(m.Positions))
		for k := range 4 {
			m.Positions = append(m.Positions, ps[k].Add(at))
			m.Normals = append(m.Normals, ns[k])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	spot := func(p [2]float64, i int) math3d.Vec3 {
		a := 2 * math.Pi * float64(i%n) / float64(n)
		return math3d.Vec3{X: float32(p[0] * math.Cos(a)), Y: float32(p[1]), Z: float32(p[0] * math.Sin(a))}
	}
	for k := range len(profile) - 1 {
		lo, hi := profile[k], profile[k+1]
		l := math.Hypot(hi[1]-lo[1], lo[0]-hi[0])
		for i := range n {
			normal := func(i int) math3d.Vec3 {
				p := spot([2]float64{(hi[1] - lo[1]) / l, (lo[0] - hi[0]) / l}, i)
				return p
			}
			quad([4]math3d.Vec3{spot(lo, i), spot(hi, i), spot(hi, i+1), spot(lo, i+1)}, [4]math3d.Vec3{normal(i), normal(i), normal(i + 1), normal(i + 1)})
		}
	}
	for end, p := range [2][2]float64{profile[0], profile[len(profile)-1]} {
		base := uint32(len(m.Positions))
		for i := range n {
			m.Positions = append(m.Positions, spot(p, i).Add(at))
			m.Normals = append(m.Normals, math3d.Vec3{Y: float32(2*end - 1)})
		}
		for i := uint32(1); i+1 < uint32(n); i++ {
			if end == 0 {
				m.Indices = append(m.Indices, base, base+i, base+i+1)
			} else {
				m.Indices = append(m.Indices, base, base+i+1, base+i)
			}
		}
	}
}

const valveBolts = 12

// makeValve builds a valve of one mesh: a body of 48 sides with a flange, a neck and a cap, valveBolts bolts on the flange, a washer buried in the flange under each, and a disc inside the body.
func makeValve() *scenemodel.Built {
	var body, bolts render3d.Mesh
	addTurned(&body, math3d.Vec3{}, 48, [2]float64{0.5, 0}, [2]float64{0.5, 0.1}, [2]float64{0.3, 0.1}, [2]float64{0.3, 0.5}, [2]float64{0.31, 0.6}, [2]float64{0.3, 0.7}, [2]float64{0.18, 0.7}, [2]float64{0.18, 0.9}, [2]float64{0.3, 0.9}, [2]float64{0.3, 1})
	addTurned(&body, math3d.Vec3{Y: 0.3}, 24, [2]float64{0.2, 0}, [2]float64{0.2, 0.05})
	for i := range valveBolts {
		a := 2 * math.Pi * float64(i) / valveBolts
		at := math3d.Vec3{X: float32(0.41 * math.Cos(a)), Y: 0.08, Z: float32(0.41 * math.Sin(a))}
		addTurned(&bolts, at, 12, [2]float64{0.04, 0}, [2]float64{0.04, 0.06}, [2]float64{0.03, 0.07})
		addTurned(&bolts, math3d.Vec3{X: at.X, Y: 0.03, Z: at.Z}, 16, [2]float64{0.05, 0}, [2]float64{0.05, 0.02})
	}
	b := makeLODGenBuiltMesh("valve", body)
	b.Drawables[0].Parts[0].Material = scenemodel.Material{Name: "paint", DepthWrite: b.Drawables[0].Parts[0].Material.DepthWrite}
	b.Drawables[0].Parts = append(b.Drawables[0].Parts, scenemodel.Part{MeshID: 2, MaterialID: 2, Mesh: bolts, Material: scenemodel.Material{Name: "steel"}})
	return b
}

// levelShells returns the separate shells of a level's part and their mesh.
func levelShells(m render3d.Mesh) (*scenelodshell.Source, [][]int32) {
	s := &scenelodshell.Source{}
	for _, p := range m.Positions {
		s.Pos = append(s.Pos, vec64(p))
	}
	for i := 0; i+2 < len(m.Indices); i += 3 {
		s.Tris = append(s.Tris, [3]int32{int32(m.Indices[i]), int32(m.Indices[i+1]), int32(m.Indices[i+2])})
		s.Parts = append(s.Parts, 0)
	}
	return s, s.Shells()
}

func valveChain(t *testing.T, b *scenemodel.Built, opts scenelod.LODGenOptions) *scenelod.LODGenChain {
	t.Helper()
	chain, err := BuildLODChain(context.Background(), b, opts)
	if err != nil {
		t.Fatal(err)
	}
	return chain
}

// TestLODChainKeepsBolts holds the quarter of a model of many shells to keeping every bolt, closed and all alike, and a neck that stays a neck, while the shells buried in it go and are counted.
func TestLODChainKeepsBolts(t *testing.T) {
	b := makeValve()
	d := b.Drawables[0]
	chain := valveChain(t, b, scenelod.LODGenOptions{Ratios: []float64{1, 0.5, 0.25}})
	for _, lv := range chain.Levels[1:] {
		rep := lv.Report
		if rep.Triangles > rep.TargetTriangles {
			t.Errorf("LOD%d has %d triangles of the %d asked", rep.Level, rep.Triangles, rep.TargetTriangles)
		}
		if rep.Shells == nil || rep.Shells.Hidden != valveBolts+1 || rep.Shells.Dropped != 0 {
			t.Errorf("LOD%d leaves out %+v, want the %d hidden shells", rep.Level, rep.Shells, valveBolts+1)
		}
		if rep.MaxError > 0.011*chain.BoundingDiagonal {
			t.Errorf("LOD%d lies %.2f%% of the model's size from it", rep.Level, 100*rep.MaxError/chain.BoundingDiagonal)
		}
		s, shells := levelShells(lv.Parts[d][1].Mesh)
		if len(shells) != valveBolts {
			t.Errorf("LOD%d has %d bolts of %d", rep.Level, len(shells), valveBolts)
		}
		for _, sh := range shells {
			if len(sh) != len(shells[0]) || !s.Closed(sh) {
				t.Errorf("LOD%d has a bolt of %d triangles, closed %v, beside one of %d", rep.Level, len(sh), s.Closed(sh), len(shells[0]))
			}
		}
		s, shells = levelShells(lv.Parts[d][0].Mesh)
		if len(shells) != 1 || !s.Closed(shells[0]) {
			t.Errorf("LOD%d has a body of %d pieces, want one closed one", rep.Level, len(shells))
		}
		for _, p := range s.Pos {
			if r := math.Hypot(p[0], p[2]); p[1] > 0.72 && p[1] < 0.88 && (r < 0.16 || r > 0.2) {
				t.Errorf("LOD%d has a neck corner %.3f wide at height %.2f", rep.Level, r, p[1])
			}
		}
	}
	if again := valveChain(t, makeValve(), scenelod.LODGenOptions{Ratios: []float64{1, 0.5, 0.25}}); !reflect.DeepEqual(again.Reports, chain.Reports) {
		t.Error("the chain comes out differently the second time")
	}
}

// TestLODChainKeepsStraps holds the long links of a chain, which show as a line, to staying at a level whose budget the short ones leave to have the rest drawn finer.
func TestLODChainKeepsStraps(t *testing.T) {
	const chains = 3
	// Links a fifth apart in length are no row of one make, which would stay like the bolts of a flange.
	short := []float64{0.02, 0.026, 0.034, 0.044}
	b := makeValve()
	d := b.Drawables[0]
	bolts := &d.Parts[1].Mesh
	for c := range chains {
		a := 2 * math.Pi * (float64(c) + 0.5) / chains
		x, z := float32(0.31*math.Cos(a)), float32(0.31*math.Sin(a))
		addTurned(bolts, math3d.Vec3{X: x, Y: 0.35, Z: z}, 6, [2]float64{0.008, 0}, [2]float64{0.008, 0.25})
		for i, l := range short {
			addTurned(bolts, math3d.Vec3{X: x, Y: 0.15 + 0.045*float32(i), Z: z}, 6, [2]float64{0.008, 0}, [2]float64{0.008, l})
		}
	}
	chain := valveChain(t, b, scenelod.LODGenOptions{Ratios: []float64{1, 0.2}})
	lv := chain.Levels[1]
	s, shells := levelShells(lv.Parts[d][1].Mesh)
	straps := 0
	for _, sh := range shells {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, tri := range sh {
			for _, v := range s.Tris[tri] {
				lo, hi = min(lo, s.Pos[v][1]), max(hi, s.Pos[v][1])
			}
		}
		if hi-lo > 0.2 {
			straps++
		}
	}
	if straps != chains || lv.Report.Shells == nil || lv.Report.Shells.Dropped != chains*len(short) {
		t.Errorf("%d straps of %d stay, and %+v is left out, want the %d short links", straps, chains, lv.Report.Shells, chains*len(short))
	}
}

// TestLODChainHiddenShells holds what nothing sees to staying where someone may come to see it: with KeepHidden, under glass, and under another drawable, which may move away.
func TestLODChainHiddenShells(t *testing.T) {
	opts := scenelod.LODGenOptions{Ratios: []float64{1, 0.5}}
	hidden := func(b *scenemodel.Built, opts scenelod.LODGenOptions) int {
		if r := valveChain(t, b, opts).Levels[1].Report.Shells; r != nil {
			return r.Hidden
		}
		return 0
	}
	if n := hidden(makeValve(), opts); n != valveBolts+1 {
		t.Errorf("%d hidden shells, want %d", n, valveBolts+1)
	}
	keep := opts
	keep.KeepHidden = true
	if n := hidden(makeValve(), keep); n != 0 {
		t.Errorf("%d hidden shells gone though they are to stay", n)
	}
	glass := makeValve()
	glass.Drawables[0].Parts[0].Material.AlphaMode = render3d.AlphaBlend
	if n := hidden(glass, opts); n != 0 {
		t.Errorf("%d shells gone from behind glass", n)
	}
	moved := makeValve()
	d := moved.Drawables[0]
	moved.Drawables = append(moved.Drawables, makeLODGenBuiltMesh("bolts", d.Parts[1].Mesh).Drawables[0])
	d.Parts = d.Parts[:1]
	if n := hidden(moved, opts); n != 1 {
		t.Errorf("%d hidden shells of two drawables, want the disc in the body", n)
	}
}

// TestLODChainKeepsEveryPart holds a part whose shells are all too small to see at a level to keeping one of them, since a part with no geometry is no part.
func TestLODChainKeepsEveryPart(t *testing.T) {
	b := makeValve()
	chain := valveChain(t, b, scenelod.LODGenOptions{Ratios: []float64{1, 0.02}})
	for pi, p := range chain.Levels[1].Parts[b.Drawables[0]] {
		if len(p.Mesh.Indices) == 0 {
			t.Errorf("part %d is empty", pi)
		}
	}
}

// TestLODChainOneSurface holds a model of one closed surface that is no body of rings to what collapsing its edges as a whole makes of it.
func TestLODChainOneSurface(t *testing.T) {
	m := makeTestUVSphereMesh(20, 32, 0.5)
	for i, p := range m.Positions {
		bump := 1 + 0.15*math32(math.Sin(7*float64(p.X)+3*float64(p.Y)))*math32(math.Cos(5*float64(p.Z)))
		m.Positions[i] = math3d.Vec3{X: p.X * bump, Y: p.Y*bump + 0.2*p.X*p.X, Z: p.Z * bump}
	}
	b := makeLODGenBuiltMesh("rock", m)
	plan, err := newShellPlan(context.Background(), b, scenemesh.MeshProcessOptions{}, 1.5, nil)
	if err != nil || plan != nil {
		t.Errorf("a rock is taken apart: %v, %v", plan != nil, err)
	}
}

// TestLODChainMaxErrorKeepsDetails holds a level whose error is bounded to leaving out no piece that shows, however far the bound keeps it from its triangles.
func TestLODChainMaxErrorKeepsDetails(t *testing.T) {
	b := makeValve()
	chain := valveChain(t, b, scenelod.LODGenOptions{Ratios: []float64{1, 0.02}, MaxError: 0.0005})
	lv := chain.Levels[1]
	if _, shells := levelShells(lv.Parts[b.Drawables[0]][1].Mesh); len(shells) != valveBolts || lv.Report.Shells == nil || lv.Report.Shells.Dropped != 0 {
		t.Errorf("%d bolts of %d stay within an error of 0.0005", len(shells), valveBolts)
	}
}

// TestLODChainFlatThread holds triangles that all lie on one line, which are a shell without a width, to not stopping a level no step brings within its budget.
func TestLODChainFlatThread(t *testing.T) {
	b := makeValve()
	m := &b.Drawables[0].Parts[1].Mesh
	base := uint32(len(m.Positions))
	for k := range 4 {
		m.Positions, m.Normals = append(m.Positions, math3d.Vec3{X: 0.7, Y: 0.5 + 0.02*float32(k)}), append(m.Normals, math3d.Vec3{X: 1})
	}
	m.Indices = append(m.Indices, base, base+1, base+2, base+2, base+1, base+3)
	valveChain(t, b, scenelod.LODGenOptions{Ratios: []float64{1, 0.005}})
}

// TestLODChainKeepsVaryingSurfaces holds straight limbs whose joint influences, colours or morph targets change halfway to keeping corners there at a level that has the triangles for them: the surface is as good without them, but the elbow would not bend and the stripe would be gone.
func TestLODChainKeepsVaryingSurfaces(t *testing.T) {
	const rings = 20
	middle := func(p math3d.Vec3) bool { return math.Abs(float64(p.Y)-0.5) < 0.12 }
	for name, vary := range map[string]func(d *scenemodel.Drawable){
		"plain": func(*scenemodel.Drawable) {},
		"skin": func(d *scenemodel.Drawable) {
			d.Skin = &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{scene3d.NewNode("upper"), scene3d.NewNode("lower")}, InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Mat4Identity()}}
			ps := &scenemodel.PartSkin{}
			for _, p := range d.Parts[0].Mesh.Positions {
				w := min(max(5*(p.Y-0.4), 0), 1)
				ps.Joints, ps.Weights = append(ps.Joints, [4]uint16{0, 1}), append(ps.Weights, math3d.Vec4{X: 1 - w, Y: w})
			}
			d.Parts[0].Skin = ps
		},
		"color": func(d *scenemodel.Drawable) {
			for _, p := range d.Parts[0].Mesh.Positions {
				c := math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
				if middle(p) {
					c = math3d.Vec4{X: 1, W: 1}
				}
				d.Parts[0].VertexColors = append(d.Parts[0].VertexColors, c)
			}
		},
		"morph": func(d *scenemodel.Drawable) {
			var move []math3d.Vec3
			for _, p := range d.Parts[0].Mesh.Positions {
				move = append(move, math3d.Vec3{X: 0.1 * math32(math.Sin(math.Pi*float64(p.Y)))})
			}
			if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "bulge", Positions: move}}); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			var m render3d.Mesh
			var profile [][2]float64
			for k := range rings + 1 {
				profile = append(profile, [2]float64{0.06, float64(k) / rings})
			}
			for i := range 2 {
				addTurned(&m, math3d.Vec3{X: float32(i)}, 12, profile...)
			}
			b := makeLODGenBuiltMesh("limbs", m)
			d := b.Drawables[0]
			vary(d)
			lv := valveChain(t, b, scenelod.LODGenOptions{Ratios: []float64{1, 0.5}}).Levels[1]
			if lv.Report.Triangles > lv.Report.TargetTriangles {
				t.Errorf("%d triangles of the %d asked", lv.Report.Triangles, lv.Report.TargetTriangles)
			}
			var at [2]map[float32]bool
			for i := range at {
				at[i] = map[float32]bool{}
			}
			for _, p := range lv.Parts[d][0].Mesh.Positions {
				if middle(p) {
					at[int(math.Round(float64(p.X)))][p.Y] = true
				}
			}
			for i, heights := range at {
				if want := name != "plain"; len(heights) > 1 != want {
					t.Errorf("limb %d has corners at %d heights around its middle, of a level of %d triangles", i, len(heights), lv.Report.Triangles)
				}
			}
		})
	}
}

// TestLODChainStudsWithinBudget holds a dense plate under studs that all take a step at once to spending what they leave over once: the plate takes all of it, so none of the studs may have it too.
func TestLODChainStudsWithinBudget(t *testing.T) {
	const cells, studs = 40, 8
	var m render3d.Mesh
	for i := range cells + 1 {
		for k := range cells + 1 {
			m.Positions = append(m.Positions, math3d.Vec3{X: 2*float32(i)/cells - 1, Z: 2*float32(k)/cells - 1})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			if i < cells && k < cells {
				a := uint32(i*(cells+1) + k)
				m.Indices = append(m.Indices, a, a+1, a+cells+1, a+cells+1, a+1, a+cells+2)
			}
		}
	}
	for i := range studs {
		for k := range studs {
			addTurned(&m, math3d.Vec3{X: 0.2*float32(i) - 0.7, Y: 0.01, Z: 0.2*float32(k) - 0.7}, 16, [2]float64{0.03, 0}, [2]float64{0.03, 0.02}, [2]float64{0.02, 0.03})
		}
	}
	b := makeLODGenBuiltMesh("studs", m)
	for _, lv := range valveChain(t, b, scenelod.LODGenOptions{Ratios: []float64{1, 0.6, 0.5, 0.4, 0.3, 0.2}}).Levels[1:] {
		if lv.Report.Triangles > lv.Report.TargetTriangles {
			t.Errorf("LOD%d has %d triangles of the %d asked", lv.Report.Level, lv.Report.Triangles, lv.Report.TargetTriangles)
		}
	}
}

// TestLODChainWithinBudget holds the levels of models that spend what is left of a budget in different ways to no triangle more than asked: rows of studs that look alike but take different numbers of triangles, rows that a level leaves out but for the one its part keeps, limbs that vary and take a share, and seams that hold.
func TestLODChainWithinBudget(t *testing.T) {
	const row = 40
	// field is a plinth of few triangles, which leaves the budget to the studs on it, of the radii of radius and in a part of their own or not.
	field := func(own bool, radius func(i int) float64) *scenemodel.Built {
		var body, studs render3d.Mesh
		addTurned(&body, math3d.Vec3{}, 12, [2]float64{0.5, 0}, [2]float64{0.5, 0.1})
		to := &body
		if own {
			to = &studs
		}
		for i := range row {
			a, r := 2*math.Pi*float64(i)/row, radius(i)
			addTurned(to, math3d.Vec3{X: float32(0.41 * math.Cos(a)), Y: 0.101, Z: float32(0.41 * math.Sin(a))}, 24, [2]float64{r, 0}, [2]float64{r, 0.5 * r}, [2]float64{0.8 * r, 0.8 * r})
		}
		b := makeLODGenBuiltMesh("field", body)
		if own {
			b.Drawables[0].Parts = append(b.Drawables[0].Parts, scenemodel.Part{MeshID: 2, MaterialID: 2, Mesh: studs, Material: scenemodel.Material{Name: "steel"}})
		}
		return b
	}
	striped := func() *scenemodel.Built {
		b := makeValve()
		for pi := range b.Drawables[0].Parts {
			p := &b.Drawables[0].Parts[pi]
			for _, v := range p.Mesh.Positions {
				c := math3d.Vec4{X: 1, W: 1}
				if math.Mod(math.Abs(float64(v.Y)), 0.2) < 0.1 {
					c.Y = 1
				}
				p.VertexColors = append(p.VertexColors, c)
			}
		}
		return b
	}
	seamed := func() *scenemodel.Built {
		m := makeTestUVSphereMesh(24, 32, 0.5)
		for i := range 3 {
			o := makeTestUVSphereMesh(16, 24, 0.2)
			base := uint32(len(m.Positions))
			for _, p := range o.Positions {
				m.Positions = append(m.Positions, p.Add(math3d.Vec3{X: 0.9 + 0.5*float32(i)}))
			}
			m.Normals, m.UVs = append(m.Normals, o.Normals...), append(m.UVs, o.UVs...)
			for _, v := range o.Indices {
				m.Indices = append(m.Indices, base+v)
			}
		}
		return makeLODGenBuiltMesh("seamed", m)
	}
	for name, b := range map[string]*scenemodel.Built{
		"valve":   makeValve(),
		"unlike":  field(false, func(i int) float64 { return 0.025 + 0.005*float64(min(i, 1)) }),
		"left":    field(true, func(int) float64 { return 0.012 }),
		"striped": striped(),
		"seamed":  seamed(),
	} {
		t.Run(name, func(t *testing.T) {
			ratios := []float64{1}
			for r := 0.9; r > 0.03; r -= 0.04 {
				ratios = append(ratios, r)
			}
			for _, lv := range valveChain(t, b, scenelod.LODGenOptions{Ratios: ratios}).Levels[1:] {
				if lv.Report.Triangles > lv.Report.TargetTriangles {
					t.Errorf("a ratio of %.2f gives %d triangles of the %d asked", lv.Report.Ratio, lv.Report.Triangles, lv.Report.TargetTriangles)
				}
			}
		})
	}
}

func math32(v float64) float32 { return float32(v) }
