package sceneparams

import (
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// checkPrimBound samples balls throughout f's box and points in them, and fails where primitive i's interval does not hold its distance at a point of the ball, which brick pruning relies on.
func checkPrimBound(t *testing.T, f *sceneclothedit2.SculptField, i int) {
	t.Helper()
	cp := &f.Prims[i]
	rng := rand.New(rand.NewPCG(13, 17))
	lo, hi := f.MinB, [3]float64{f.MinB[0] + f.InternalVoxel*float64(f.Nx), f.MinB[1] + f.InternalVoxel*float64(f.Ny), f.MinB[2] + f.InternalVoxel*float64(f.Nz)}
	for range 3000 {
		var c [3]float64
		for k := range 3 {
			c[k] = lo[k] + (hi[k]-lo[k])*rng.Float64()
		}
		r := 0.002 + 0.03*rng.Float64()
		blo, bhi := scenesculpt.PrimInterval(cp, c[0], c[1], c[2], r)
		for range 8 {
			var q [3]float64
			for k := range 3 {
				q[k] = c[k] + (rng.Float64()*2-1)*r/math.Sqrt(3)
			}
			if d := scenesculpt.EvalPrim(cp, q[0], q[1], q[2]); d < blo-1e-9 || d > bhi+1e-9 {
				t.Fatalf("at %v the distance %.5f lies outside the bound [%.5f, %.5f] of the ball of %.4f about %v", q, d, blo, bhi, r, c)
			}
		}
	}
}

const crescentSculpt = `version: 1
resolution: 160
primitives:
  - shape: tube
    up: [0, 1, 0]
    %SECTION%
    points: [{pos: [-0.1, 0, 0], radius: 0.003, width: 0.02}, {pos: [0.1, 0, 0], radius: 0.003, width: 0.02}]
`

// TestSculptTubeCrescent checks a crescent ribbon: its edges curl towards -up by edge times the half-width while its middle stays on the centre line, its distance keeps within 1 per metre, and its bound holds it.
func TestSculptTubeCrescent(t *testing.T) {
	flat := compileSculptYAML(t, strings.Replace(crescentSculpt, "%SECTION%", "", 1))
	cr := compileSculptYAML(t, strings.Replace(crescentSculpt, "%SECTION%", "section: crescent\n    edge: 0.5", 1))
	fm, _, err := flat.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	cm, _, err := cr.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	flo, fhi := meshBounds(fm)
	clo, chi := meshBounds(cm)
	vox := cr.InternalVoxel
	if math.Abs(fhi[1]-chi[1]) > vox || math.Abs(clo[1]-(flo[1]-0.01)) > 1.5*vox {
		t.Errorf("crescent spans y [%.4f, %.4f], flat [%.4f, %.4f]: want the edges 0.01 m lower and the top unchanged", clo[1], chi[1], flo[1], fhi[1])
	}
	if d := cr.SDF(0, 0, 0); d > -0.001 {
		t.Errorf("the middle of the centre line is %.4f from the surface, want inside", d)
	}
	if d := cr.SDF(0, -0.01, 0.02); d > 0.001 {
		t.Errorf("the curled edge at (0, -0.01, 0.02) is %.4f from the surface, want on it", d)
	}
	checkLipschitz(t, cr, 1.02)
	checkPrimBound(t, cr, 0)
	// Across its back, from the middle into the rounded rim, the normal turns steadily: a crease where the width ends would show as a line along every lock of hair.
	var last [3]float64
	for z := 0.0; z < 0.0224; z += 5e-5 {
		lo, hi := 0.01, 0.01
		for cr.SDF(0, lo, z) > 0 && lo > -0.03 {
			lo, hi = lo-1e-4, lo
		}
		for range 30 {
			if mid := (lo + hi) / 2; cr.SDF(0, mid, z) > 0 {
				hi = mid
			} else {
				lo = mid
			}
		}
		const h = 1e-6
		n := scenesculpt.Unit3([3]float64{0, cr.SDF(0, lo+h, z) - cr.SDF(0, lo-h, z), cr.SDF(0, lo, z+h) - cr.SDF(0, lo, z-h)})
		if d := scenesculpt.Dist3(n, last); z > 0 && d > 0.07 {
			t.Errorf("%.5f m across the crescent its normal turns by %.1f degrees within 0.05 mm, want no crease", z, d*180/math.Pi)
			break
		}
		last = n
	}
	if msg := compileSculptErr(t, strings.Replace(crescentSculpt, "%SECTION%", "section: stadium\n    edge: 0.5", 1)); !strings.Contains(msg, "no edge") {
		t.Errorf("a stadium takes an edge (%q)", msg)
	}
	// An edge by itself asks for the section that has one.
	if msg := compileSculptErr(t, strings.Replace(crescentSculpt, "%SECTION%", "edge: 0.5", 1)); msg != "" {
		t.Errorf("an edge without a section: %q", msg)
	}
}

const locksSculpt = `version: 1
resolution: 128
seed: %SEED%
primitives:
  - {shape: ellipsoid, pos: [0, 0, 0], radii: [0.08, 0.09, 0.085]}
  - shape: tube
    k: 0
    section: crescent
    radius: [[0, 0.003], [1, 0.001]]
    width: [[0, 0.006], [0.5, 0.015], [1, 0.001]]
    gradient: [[0, '#000000'], [1, '#ffffff']]
    locks: {pos: [0, 0, 0], radii: [0.085, 0.095, 0.09], around: [1, 5.28], count: 9, length: [0.16, 0.2], lift: 0.004, flare: 0.2, flick: 0.02, sway: [0.01, 1], seed: 3}
`

// TestSculptLocks checks the locks a tube lays over a scalp: one tube per lock rooted lift above the scalp near its crown, as long as its drawn length, hanging below its root, coloured root to tip, the same on every compile and different for another seed.
func TestSculptLocks(t *testing.T) {
	src := func(seed string) string { return strings.Replace(locksSculpt, "%SEED%", seed, 1) }
	f := compileSculptYAML(t, src("1"))
	if got := len(f.Prims) - 1; got != 9 {
		t.Fatalf("%d locks, want 9", got)
	}
	if p := f.Paths[4]; p != "primitives[1]#3" {
		t.Errorf("lock 3 is named %q", p)
	}
	for i := 1; i < len(f.Prims); i++ {
		segs := f.Prims[i].Tube.Segs
		root, tip := segs[0].A, segs[len(segs)-1].B
		// The root lies on the scalp grown by the lift, near the crown at its top.
		e := math.Sqrt(scenesculpt.Sq(root[0]/0.085) + scenesculpt.Sq(root[1]/0.095) + scenesculpt.Sq(root[2]/0.09))
		if math.Abs(e-1) > 0.06 || root[1] < 0.08 {
			t.Errorf("lock %d starts at %v (scalp radius %.3f), want on the scalp near its top", i-1, root, e)
		}
		length := 0.0
		for _, s := range segs {
			length += math.Sqrt(s.B2)
		}
		// The sway and flick lengthen the centre line a little beyond the drawn length.
		if length < 0.16*0.97 || length > 0.2*1.25 {
			t.Errorf("lock %d is %.4f m long, want within [0.16, 0.2] and its sway", i-1, length)
		}
		if tip[1] > root[1]-0.1 {
			t.Errorf("lock %d runs from %v to %v, want it to hang down over the scalp", i-1, root, tip)
		}
	}
	tip := f.Prims[1].Tube.Segs[len(f.Prims[1].Tube.Segs)-1].B
	if root, end := f.BlendColorAt(onlyPrim(f, 1), f.Prims[1].Tube.Segs[0].A[0], f.Prims[1].Tube.Segs[0].A[1], f.Prims[1].Tube.Segs[0].A[2]), f.BlendColorAt(onlyPrim(f, 1), tip[0], tip[1], tip[2]); !(root[0] < end[0]) {
		t.Errorf("root colour %v is not darker than tip colour %v", root, end)
	}
	again := compileSculptYAML(t, src("1"))
	other := compileSculptYAML(t, src("2"))
	moved := false
	for i := 1; i < len(f.Prims); i++ {
		a, b, c := f.Prims[i].Tube.Segs, again.Prims[i].Tube.Segs, other.Prims[i].Tube.Segs
		if len(a) != len(b) || a[len(a)-1].B != b[len(b)-1].B {
			t.Fatalf("lock %d differs between two compiles of one file", i-1)
		}
		moved = moved || scenesculpt.Dist3(a[len(a)-1].B, c[len(c)-1].B) > 1e-4
	}
	if !moved {
		t.Error("another document seed draws the same locks")
	}
	// A lock's width swells and thins along it, which tilts any section's gradient by that slope (TestSculptTubeLensExact); the crescent's curl adds nothing to it.
	stadium := compileSculptYAML(t, strings.Replace(src("1"), "    section: crescent\n", "", 1))
	if g, s := lipschitz(f), lipschitz(stadium); g > s+0.01 || g > 1.05 {
		t.Errorf("crescent locks change by %.3f per metre, stadium locks by %.3f", g, s)
	}
	if m, _, err := f.Polygonize(); err != nil || len(m.Indices) == 0 {
		t.Fatalf("locks mesh: %v", err)
	}
	for _, c := range []struct{ from, to, want string }{
		{"count: 9", "count: 0", "count"},
		{"radii: [0.085, 0.095, 0.09]", "radii: [0.085, 0, 0.09]", "radii"},
		{"length: [0.16, 0.2]", "length: [0.2, 0.16]", "length"},
		{"sway: [0.01, 1]", "sway: [-0.01, 1]", "sway"},
		{"    k: 0\n", "    k: 0\n    closed: true\n", "closed"},
		{"locks: {", "strands: {guides: [[[0, 0, 0], [0, 1, 0]], [[1, 0, 0], [1, 1, 0]]], count: 2}\n    locks: {", "strands"},
	} {
		if msg := compileSculptErr(t, strings.Replace(src("1"), c.from, c.to, 1)); !strings.Contains(msg, c.want) {
			t.Errorf("%s -> %s: got %q, want an error naming %s", c.from, c.to, msg, c.want)
		}
	}
}

const conformSculpt = `version: 1
resolution: 160
primitives:
  - {shape: sphere, radius: 0.1}
  - shape: panel
    k: 0
    thickness: 0.004
    conform: 0.006
    %ROLL%
    wrap: [[%R%, 0.05], [%R%, -0.05]]
    outline: [[-0.5, 0], [0.5, 0], [0.5, 0.06], [-0.5, 0.06]]
`

// TestSculptPanelConform checks a panel laid on the solid before it: a band whose outline is wider than the wrap's circumference closes round a sphere conform metres off its surface, wherever the wrap is, its bound holds it, and a wrap too far from the solid is refused.
func TestSculptPanelConform(t *testing.T) {
	src := func(r, roll string) string {
		return strings.NewReplacer("%R%", r, "%ROLL%", roll).Replace(conformSculpt)
	}
	for _, r := range []string{"0.11", "0.125"} {
		f := compileSculptYAML(t, src(r, ""))
		checkPrimBound(t, f, 1)
		checkLipschitz(t, f, 1.001)
		// The sheet lies 0.006 m off the sphere, half its thickness either side, all the way round; its distance is scaled by inv to change by at most 1 per metre.
		cp := &f.Prims[1]
		inv := cp.Panel.Body.Inv
		for k := range 64 {
			a := 2 * math.Pi * float64(k) / 64
			for _, y := range []float64{0, 0.02, 0.04} {
				rho := math.Sqrt(scenesculpt.Sq(0.106) - y*y)
				if d := scenesculpt.EvalPrim(cp, rho*math.Sin(a), y, rho*math.Cos(a)); d > -0.0015*inv {
					t.Fatalf("wrap radius %s: the sheet's middle at angle %.2f, y %v is %.4f from its surface, want inside", r, a, y, d)
				}
				in := math.Sqrt(scenesculpt.Sq(0.095) - y*y)
				if d := scenesculpt.EvalPrim(cp, in*math.Sin(a), y, in*math.Cos(a)); d < 0.006*inv {
					t.Fatalf("wrap radius %s: inside the sphere at angle %.2f the sheet is %.4f away, want clear of it", r, a, d)
				}
			}
		}
	}
	rolled := compileSculptYAML(t, src("0.11", "roll: 0.004"))
	plain := compileSculptYAML(t, src("0.11", ""))
	// The rolled rim stands out past the sheet's outer face near the outline's top edge.
	reach := func(f *sceneclothedit2.SculptField) float64 {
		far := 0.0
		for e := 0.2; e < 0.7; e += 0.005 {
			for r := 0.1; r < 0.125; r += 0.0002 {
				if scenesculpt.EvalPrim(&f.Prims[1], 0, r*math.Sin(e), r*math.Cos(e)) < 0 {
					far = math.Max(far, r)
				}
			}
		}
		return far
	}
	if a, b := reach(rolled), reach(plain); a < b+0.003 {
		t.Errorf("the rolled panel reaches %.4f from the centre and the plain one %.4f, want the bead about 2 roll - thickness further", a, b)
	}
	checkPrimBound(t, rolled, 1)
	checkLipschitz(t, rolled, 1.001)
	if msg := compileSculptErr(t, src("0.6", "")); !strings.Contains(msg, "never meets") {
		t.Errorf("a wrap far from the body conforms (%q)", msg)
	}
	if msg := compileSculptErr(t, strings.Replace(src("0.11", ""), "  - {shape: sphere, radius: 0.1}\n", "", 1)); msg == "" {
		t.Error("a first primitive conforms to nothing")
	}
}

// TestSculptPanelConformsToGroup lays a panel on a separate group, as a patch on a hat, where the main solid is out of its reach.
func TestSculptPanelConformsToGroup(t *testing.T) {
	src := strings.NewReplacer("%R%", "0.11", "%ROLL%", "").Replace(conformSculpt)
	onGroup := strings.Replace(src, "primitives:\n  - {shape: sphere, radius: 0.1}\n", "groups:\n  - {name: far, surface: separate}\n  - {name: hat, surface: separate}\nprimitives:\n  - {shape: sphere, radius: 0.1, pos: [0, -1, 0]}\n  - {shape: sphere, radius: 0.1, pos: [0, 1, 0], group: far}\n  - {shape: sphere, radius: 0.1, group: hat}\n", 1)
	if onGroup == src {
		t.Fatal("the source has no sphere to put in a group")
	}
	want, got := &compileSculptYAML(t, src).Prims[1], &compileSculptYAML(t, onGroup).Prims[3]
	for k := range 32 {
		a := 2 * math.Pi * float64(k) / 32
		x, z := 0.106*math.Sin(a), 0.106*math.Cos(a)
		if d, w := scenesculpt.EvalPrim(got, x, 0.02, z), scenesculpt.EvalPrim(want, x, 0.02, z); math.Abs(d-w) > 1e-9 {
			t.Fatalf("at angle %.2f the sheet on the group is %.5f away, on the main solid %.5f", a, d, w)
		}
	}
	none := strings.ReplaceAll(strings.ReplaceAll(onGroup, "radius: 0.1, group: hat", "radius: 0.1, pos: [0, 0.6, 0], group: hat"), "0.11", "0.12")
	if msg := compileSculptErr(t, none); !strings.Contains(msg, `the nearest group, "hat"`) {
		t.Errorf("a panel out of reach of everything says %q", msg)
	}
}

// TestSculptTrim checks a trim's band: on a ribbon it colours from inset to inset plus width in from the edge its side vector points to and not the middle, on a panel the same distance inside its outline, and a sphere refuses one.
func TestSculptTrim(t *testing.T) {
	f := compileSculptYAML(t, `version: 1
resolution: 64
color: '#0000ff'
primitives:
  - shape: tube
    up: [0, 1, 0]
    trim: {width: 0.004, inset: 0.002, color: '#ff0000'}
    points: [{pos: [-0.1, 0, 0], radius: 0.002, width: 0.02}, {pos: [0.1, 0, 0], radius: 0.002, width: 0.02}]
  - shape: panel
    pos: [0, 0.2, 0]
    thickness: 0.004
    trim: {width: 0.004, inset: 0.002, color: '#ff0000'}
    outline: [[-0.1, -0.05], [0.1, -0.05], [0.1, 0.05], [-0.1, 0.05]]
`)
	// The ribbon's side vector is cross(+X, +Y) = +Z, so its trimmed edge is at z = 0.022 (half-width and radius).
	for _, c := range []struct {
		i       int
		p       [3]float64
		trimmed bool
	}{
		{0, [3]float64{0, 0.002, 0.018}, true},
		{0, [3]float64{0, 0.002, 0.0}, false},
		{0, [3]float64{0, 0.002, -0.018}, false},
		{0, [3]float64{0, 0.002, 0.0215}, false},
		{1, [3]float64{0, 0.246, 0.002}, true},
		{1, [3]float64{0.096, 0.2, 0.002}, true},
		{1, [3]float64{0, 0.2, 0.002}, false},
	} {
		col := f.BlendColorAt(onlyPrim(f, c.i), c.p[0], c.p[1], c.p[2])
		if red := col[0] > 0.99 && col[2] < 0.01; red != c.trimmed {
			t.Errorf("primitive %d at %v is %v, want trimmed %v", c.i, c.p, col, c.trimmed)
		}
	}
	if !f.ColorsVary() {
		t.Error("a trimmed sculpt reports one uniform colour")
	}
	if msg := compileSculptErr(t, "version: 1\nprimitives:\n  - {shape: sphere, radius: 0.1, trim: {width: 0.01, color: '#ffffff'}}\n"); !strings.Contains(msg, "edge to trim") {
		t.Errorf("a sphere takes a trim (%q)", msg)
	}
}
