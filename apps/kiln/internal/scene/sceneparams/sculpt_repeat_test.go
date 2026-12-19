package sceneparams

import (
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// num formats v so it parses back to exactly v.
func rnum(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

func rvec(v [3]float64) string { return "[" + rnum(v[0]) + ", " + rnum(v[1]) + ", " + rnum(v[2]) + "]" }

// copyXform is the spec's transform of copy j of count, computed independently of sculpt_repeat.go: t = j/(count-1) (linear), scale lerp(1, s, t) and rotation t·rot about pivot, then t·off.
func copyXform(j, count int, s float64, rot, pivot, off [3]float64) (t, sc float64, r [3][3]float64, point func([3]float64) [3]float64) {
	t = float64(j) / float64(count-1)
	sc = 1 + (s-1)*t
	r = scenesculpt.SculptRotation([3]float64{rot[0] * t, rot[1] * t, rot[2] * t})
	point = func(p [3]float64) [3]float64 {
		var d [3]float64
		for k := range 3 {
			d[k] = (p[k] - pivot[k]) * sc
		}
		var q [3]float64
		for k := range 3 {
			q[k] = pivot[k] + r[k][0]*d[0] + r[k][1]*d[1] + r[k][2]*d[2] + off[k]*t
		}
		return q
	}
	return
}

// compareSculpts checks that two compiled sculpts agree: the same primitive count, the same distance at sampled points within 1e-9 m, and the same mesh, vertex positions within 1e-6 m.
func compareSculpts(t *testing.T, got, want *sceneclothedit2.SculptField) {
	t.Helper()
	if len(got.Prims) != len(want.Prims) {
		t.Fatalf("%d primitives, want %d", len(got.Prims), len(want.Prims))
	}
	rng := rand.New(rand.NewPCG(7, 11))
	for range 2000 {
		p := randomPoint(rng, want)
		if a, b := got.SDF(p[0], p[1], p[2]), want.SDF(p[0], p[1], p[2]); math.Abs(a-b) > 1e-9 {
			t.Fatalf("SDF at %v is %.12f, hand-written gives %.12f", p, a, b)
		}
	}
	gm, _, err := got.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	wm, _, err := want.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	if len(gm.Positions) != len(wm.Positions) || len(gm.Indices) != len(wm.Indices) {
		t.Fatalf("mesh has %d vertices and %d indices, hand-written %d and %d", len(gm.Positions), len(gm.Indices), len(wm.Positions), len(wm.Indices))
	}
	for i := range gm.Indices {
		if gm.Indices[i] != wm.Indices[i] {
			t.Fatalf("index %d is %d, hand-written %d", i, gm.Indices[i], wm.Indices[i])
		}
	}
	for i := range gm.Positions {
		if d := gm.Positions[i].Sub(wm.Positions[i]).Len(); d > 1e-6 {
			t.Fatalf("vertex %d is %v, hand-written %v", i, gm.Positions[i], wm.Positions[i])
		}
	}
}

// TestSculptRepeatMatchesHandWritten checks that a capsule (turned by its own rot first), an ellipsoid and a ribbon tube, each repeated three times, give the same field and mesh as the nine primitives written out by hand with the computed transforms.
func TestSculptRepeatMatchesHandWritten(t *testing.T) {
	const src = `version: 1
resolution: 40
smoothness: 0.02
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.3
  - shape: capsule
    a: [0.3, 0, 0]
    b: [0.6, 0.1, 0]
    radius: 0.05
    radiusB: 0.03
    rot: [0.1, 0.2, 0.3]
    repeat: {count: 3, offset: [0, 0.2, 0], rot: [0, 0, 0.6], scale: 0.7, pivot: [0.2, 0, 0]}
  - shape: ellipsoid
    pos: [0, 0.3, 0.2]
    radii: [0.1, 0.05, 0.08]
    repeat: {count: 3, offset: [0.1, 0, 0], rot: [0, 0.5, 0], scale: 1.3}
  - shape: tube
    up: [0, 1, 0]
    repeat: {count: 3, offset: [0, -0.1, 0], rot: [0.4, 0, 0], scale: 0.8}
    points:
      - {pos: [-0.3, 0, 0.25], radius: 0.02, width: 0.03}
      - {pos: [-0.4, 0.05, 0.35], radius: 0.015, width: 0.04}
      - {pos: [-0.5, 0.05, 0.45], radius: 0.01}
`
	var b strings.Builder
	b.WriteString("version: 1\nresolution: 40\nsmoothness: 0.02\nprimitives:\n  - shape: sphere\n    pos: [0, 0, 0]\n    radius: 0.3\n")
	own := scenesculpt.SculptRotation([3]float64{0.1, 0.2, 0.3})
	mid := [3]float64{0.45, 0.05, 0}
	a0, b0 := scenesculpt.RotateAbout(own, mid, [3]float64{0.3, 0, 0}), scenesculpt.RotateAbout(own, mid, [3]float64{0.6, 0.1, 0})
	for j := range 3 {
		_, s, _, pt := copyXform(j, 3, 0.7, [3]float64{0, 0, 0.6}, [3]float64{0.2, 0, 0}, [3]float64{0, 0.2, 0})
		if j == 0 {
			// The first copy is the authored primitive as written.
			fmt.Fprintf(&b, "  - {shape: capsule, a: [0.3, 0, 0], b: [0.6, 0.1, 0], radius: 0.05, radiusB: 0.03, rot: [0.1, 0.2, 0.3]}\n")
			continue
		}
		fmt.Fprintf(&b, "  - {shape: capsule, a: %s, b: %s, radius: %s, radiusB: %s}\n", rvec(pt(a0)), rvec(pt(b0)), rnum(0.05*s), rnum(0.03*s))
	}
	for j := range 3 {
		tt, s, _, pt := copyXform(j, 3, 1.3, [3]float64{0, 0.5, 0}, [3]float64{0, 0.3, 0.2}, [3]float64{0.1, 0, 0})
		fmt.Fprintf(&b, "  - {shape: ellipsoid, pos: %s, radii: %s, rot: [0, %s, 0]}\n", rvec(pt([3]float64{0, 0.3, 0.2})), rvec([3]float64{0.1 * s, 0.05 * s, 0.08 * s}), rnum(0.5*tt))
	}
	pts := [][3]float64{{-0.3, 0, 0.25}, {-0.4, 0.05, 0.35}, {-0.5, 0.05, 0.45}}
	radii, widths := []float64{0.02, 0.015, 0.01}, []float64{0.03, 0.04, 0}
	var centroid [3]float64
	for _, p := range pts {
		for k := range 3 {
			centroid[k] += p[k] / 3
		}
	}
	for j := range 3 {
		_, s, r, pt := copyXform(j, 3, 0.8, [3]float64{0.4, 0, 0}, centroid, [3]float64{0, -0.1, 0})
		up := scenesculpt.RotateAbout(r, [3]float64{}, [3]float64{0, 1, 0})
		if j == 0 {
			up = [3]float64{0, 1, 0}
		}
		fmt.Fprintf(&b, "  - shape: tube\n    up: %s\n    points:\n", rvec(up))
		for k, p := range pts {
			q := pt(p)
			if j == 0 {
				q = p
			}
			fmt.Fprintf(&b, "      - {pos: %s, radius: %s, width: %s}\n", rvec(q), rnum(radii[k]*s), rnum(widths[k]*s))
		}
	}
	compareSculpts(t, compileSnapSrc(t, src, 0), compileSnapSrc(t, b.String(), 0))
}

// TestSculptRepeatFan checks a rotation fan about a pivot: copy j of a sphere at distance 1 from the pivot lies on the unit circle about it at angle j/(N-1) of the fan.
func TestSculptRepeatFan(t *testing.T) {
	const src = `version: 1
resolution: 24
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.2
  - shape: sphere
    pos: [1.5, 0.5, 0]
    radius: 0.05
    repeat: {count: 5, rot: [0, 0, 1.5707963267948966], pivot: [0.5, 0.5, 0]}
`
	f := compileSnapSrc(t, src, 0)
	if len(f.Prims) != 6 {
		t.Fatalf("%d primitives, want 6", len(f.Prims))
	}
	for j := range 5 {
		c := f.Prims[1+j].Pos
		ang := float64(j) / 4 * math.Pi / 2
		want := [3]float64{0.5 + math.Cos(ang), 0.5 + math.Sin(ang), 0}
		if d := scenesculpt.Dist3(c, want); d > 1e-6 {
			t.Errorf("copy %d centre %v, want %v on the arc (off by %g)", j, c, want, d)
		}
		if f.Paths[1+j] != fmt.Sprintf("primitives[1]#%d", j) || f.Srcs[1+j] != 1 {
			t.Errorf("copy %d is named %q from %d", j, f.Paths[1+j], f.Srcs[1+j])
		}
	}
}

// TestSculptRepeatScaleGrading checks that copy j's lengths are lerp(1, s, t) times the authored ones, t eased: a sphere's radius, and a tube's point radii and widths.
func TestSculptRepeatScaleGrading(t *testing.T) {
	const src = `version: 1
resolution: 24
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.2
    repeat: {count: 4, offset: [1, 0, 0], scale: 0.4, ease: in}
  - shape: tube
    repeat: {count: 3, offset: [0, 0, 1], scale: 2, ease: inOut}
    points:
      - {pos: [0, 0.5, 0], radius: 0.02, width: 0.05}
      - {pos: [0, 0.8, 0], radius: 0.03}
`
	f := compileSnapSrc(t, src, 0)
	for j := range 4 {
		u := float64(j) / 3
		want := (1 + (0.4-1)*u*u) * 0.2
		if got := f.Prims[j].R1; math.Abs(got-want) > 1e-15 {
			t.Errorf("sphere copy %d radius %.17g, want %.17g", j, got, want)
		}
		if got := f.Prims[j].Pos[0]; math.Abs(got-u*u) > 1e-15 {
			t.Errorf("sphere copy %d at x %.17g, want %.17g", j, got, u*u)
		}
	}
	for j, tt := range []float64{0, 0.5, 1} {
		s := 1 + tt
		tb := f.Prims[4+j].Tube
		if math.Abs(tb.Rmax-0.03*s) > 1e-12 {
			t.Errorf("tube copy %d thickest radius %.17g, want %.17g", j, tb.Rmax, 0.03*s)
		}
		wmax := 0.0
		for _, sg := range tb.Segs {
			wmax = math.Max(wmax, math.Max(sg.Wa, sg.Wb))
		}
		if math.Abs(wmax-0.05*s) > 1e-12 {
			t.Errorf("tube copy %d widest half-width %.17g, want %.17g", j, wmax, 0.05*s)
		}
	}
}

// TestSculptRepeatColorFade checks that the first and last copies take exactly the start and end colours, whether the start is the primitive's own color or its material's, and that a middle copy mixes them in linear space.
func TestSculptRepeatColorFade(t *testing.T) {
	const src = `version: 1
resolution: 24
materials:
  - name: tip
    color: '#204060'
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.2
    color: '#336699'
    repeat: {count: 5, offset: [1, 0, 0], color: '#ffcc00'}
  - shape: sphere
    pos: [0, 1, 0]
    radius: 0.2
    material: tip
    repeat: {count: 3, offset: [1, 0, 0], color: '#808080'}
`
	f := compileSnapSrc(t, src, 0)
	col := func(s string) [4]float32 {
		c, err := scenesculpt.ParseSculptColor("color", s)
		if err != nil {
			t.Fatal(err)
		}
		return [4]float32{c.X, c.Y, c.Z, c.W}
	}
	got := func(i int) [4]float32 { c := f.Prims[i].Color; return [4]float32{c.X, c.Y, c.Z, c.W} }
	for _, tc := range []struct {
		i    int
		want [4]float32
	}{{0, col("#336699")}, {4, col("#ffcc00")}, {5, col("#204060")}, {7, col("#808080")}} {
		if got(tc.i) != tc.want {
			t.Errorf("primitive %d (%s) colour %v, want exactly %v", tc.i, f.Paths[tc.i], got(tc.i), tc.want)
		}
	}
	a, b := col("#336699"), col("#ffcc00")
	mid := got(2)
	for k := range 3 {
		if want := float32(0.5*float64(a[k]) + 0.5*float64(b[k])); mid[k] != want {
			t.Errorf("middle copy channel %d is %v, want the linear mean %v", k, mid[k], want)
		}
	}
	if f.Prims[6].Mat != f.Prims[5].Mat {
		t.Error("a fading copy lost its material")
	}
}

// TestSculptRepeatInGroup checks that copies inside a group blend within the group, as the same copies written by hand do, and differently from the same copies outside it.
func TestSculptRepeatInGroup(t *testing.T) {
	const src = `version: 1
resolution: 40
smoothness: 0.04
groups:
  - name: fins
    k: 0
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.3
  - shape: sphere
    pos: [0, 0.35, -0.1]
    radius: 0.06
    group: fins
    repeat: {count: 3, offset: [0, 0, 0.2]}
`
	const hand = `version: 1
resolution: 40
smoothness: 0.04
groups:
  - name: fins
    k: 0
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.3
  - {shape: sphere, pos: [0, 0.35, -0.1], radius: 0.06, group: fins}
  - {shape: sphere, pos: [0, 0.35, 0], radius: 0.06, group: fins}
  - {shape: sphere, pos: [0, 0.35, 0.1], radius: 0.06, group: fins}
`
	got := compileSnapSrc(t, src, 0)
	compareSculpts(t, got, compileSnapSrc(t, hand, 0))
	if m := got.Groups[0].Members; len(m) != 3 || m[0] != 1 || m[2] != 3 {
		t.Errorf("group members %v, want [1 2 3]", m)
	}
	loose := compileSnapSrc(t, strings.Replace(src, "    group: fins\n", "", 1), 0)
	// Between two fins and the head the group's k: 0 keeps a crisp seam that the ungrouped copies' k: 0.04 fills.
	p := [3]float64{0, 0.3, 0.05}
	if a, b := got.SDF(p[0], p[1], p[2]), loose.SDF(p[0], p[1], p[2]); !(b < a-1e-4) {
		t.Errorf("ungrouped copies give %.5f at %v, grouped %.5f; want the ungrouped blend to fill more", b, p, a)
	}
}

// TestSculptRepeatErrors checks that a bad count, scale, ease or key, and the expanded-primitive cap, are errors on the repeat's lines, and that a copy thinner than two voxels is warned about by its own path on the repeat's line.
func TestSculptRepeatErrors(t *testing.T) {
	const base = `version: 1
resolution: 24
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.3
  - shape: sphere
    pos: [0.4, 0, 0]
    radius: 0.05
    repeat:
      count: 3
      scale: 0.5
      offset: [0, 0.2, 0]
`
	compileSnapSrc(t, base, 0)
	var many strings.Builder
	many.WriteString("version: 1\nresolution: 24\nprimitives:\n")
	for i := range 17 {
		fmt.Fprintf(&many, "  - shape: sphere\n    pos: [%d, 0, 0]\n    radius: 0.3\n    repeat: {count: 241, offset: [0, 0, 1]}\n", i)
	}
	for _, tc := range []struct {
		name, src, lineHas, msgHas string
	}{
		{"count 1", strings.Replace(base, "count: 3", "count: 1", 1), "count: 1", "a repeat makes 2 to 256 copies, got 1"},
		{"count missing", strings.Replace(base, "      count: 3\n", "", 1), "repeat:", "got 0"},
		{"count 257", strings.Replace(base, "count: 3", "count: 257", 1), "count: 257", "got 257"},
		{"zero scale", strings.Replace(base, "scale: 0.5", "scale: 0", 1), "scale: 0", "must be positive, got 0"},
		{"negative scale", strings.Replace(base, "scale: 0.5", "scale: -1", 1), "scale: -1", "must be positive, got -1"},
		{"bad ease", strings.Replace(base, "scale: 0.5", "ease: bounce", 1), "ease: bounce", `unknown ease "bounce"`},
		{"bad colour", strings.Replace(base, "scale: 0.5", "color: red", 1), "color: red", "must be an sRGB '#rrggbb'"},
		{"misspelt key", strings.Replace(base, "scale: 0.5", "scael: 0.5", 1), "scael: 0.5", `unknown key "scael"`},
		{"cap", many.String(), "pos: [16, 0, 0]", "expands to 4097 primitives"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line, msg, _ := snapErr(t, tc.src)
			want := paintLineOf(t, tc.src, tc.lineHas)
			if tc.name == "cap" {
				// The 17th primitive's repeat is the line after its pos and radius.
				want += 2
			}
			if line != want {
				t.Errorf("line %d, want %d (%s)", line, want, msg)
			}
			if !strings.Contains(msg, tc.msgHas) {
				t.Errorf("message %q lacks %q", msg, tc.msgHas)
			}
		})
	}

	// The copies shrink to 0.05·0.1 = 5 mm radius, well under two voxels of the 24-voxel grid.
	thin := strings.Replace(base, "scale: 0.5", "scale: 0.1", 1)
	f := compileSnapSrc(t, thin, 0)
	var thinFields []string
	for _, d := range sceneclothedit2.SculptThinDiagnostics("snap.sculpt.yaml", []byte(thin), f) {
		if d.Code != diag.CodeSculptThinFeature || d.Severity != diag.Warning {
			continue
		}
		thinFields = append(thinFields, d.Field)
		if want := paintLineOf(t, thin, "repeat:"); d.Line != want {
			t.Errorf("%s warned on line %d, want the repeat's line %d", d.Field, d.Line, want)
		}
		// An unnamed copy is labelled by its shape and copy index.
		if want := d.Field + "(sphere#" + strings.TrimPrefix(d.Field, "primitives[1]#") + ") "; !strings.HasPrefix(d.Message, want) {
			t.Errorf("message %q does not start %q", d.Message, want)
		}
	}
	if strings.Join(thinFields, " ") != "primitives[1]#1 primitives[1]#2" {
		t.Errorf("thin copies %v, want primitives[1]#1 and #2", thinFields)
	}
}

// TestSculptRepeatSnap checks that each copy of a repeated, snapped primitive snaps on its own: a fan of small spheres around a body each ends up with its centre on the body's surface, and -json records each copy's anchor.
func TestSculptRepeatSnap(t *testing.T) {
	const src = `version: 1
resolution: 24
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.4
  - shape: sphere
    pos: [0.7, 0, 0]
    radius: 0.04
    k: 0
    snap: {gap: 0}
    repeat: {count: 4, rot: [0, 0, 1.2], pivot: [0, 0, 0]}
`
	f := compileSnapSrc(t, src, 0)
	snaps := f.Snaps()
	if len(snaps) != 4 {
		t.Fatalf("%d snaps, want 4", len(snaps))
	}
	for j := range 4 {
		c := f.Prims[1+j].Pos
		if d := scenesculpt.Norm3(c); math.Abs(d-0.4) > 1e-5 {
			t.Errorf("copy %d centre %v is %.6f m from the body's centre, want 0.4", j, c, d)
		}
		ang := float64(j) / 3 * 1.2
		if a := math.Atan2(c[1], c[0]); math.Abs(a-ang) > 1e-5 {
			t.Errorf("copy %d snapped to angle %.6f, want %.6f, along its own fan direction", j, a, ang)
		}
		if want := fmt.Sprintf("primitives[1]#%d.pos", j); snaps[j].Field != want || snaps[j].Pos != c {
			t.Errorf("snap %d is %+v, want field %s at %v", j, snaps[j], want, c)
		}
	}
	// A snap error on a copy names the copy and lands on the snap's line.
	bad := strings.Replace(src, "snap: {gap: 0}", "snap: {gap: 0, dir: [0, 0, 1]}", 1)
	line, msg, field := snapErr(t, bad)
	if want := paintLineOf(t, bad, "snap: {gap: 0"); line != want || field != "primitives[1]#0.snap" || !strings.Contains(msg, "of primitives[1]#0 finds no point") {
		t.Errorf("snap error on line %d (want %d), field %q: %s", line, want, field, msg)
	}
}

// TestSculptRepeatDocsTailFan checks the guide's tail fan: five feathers from one root, each shorter than the one before down to 0.7 of the first, fanned through 1.2 rad and fading to exactly the end grey.
func TestSculptRepeatDocsTailFan(t *testing.T) {
	f := compileSnapSrc(t, docsSculptBlock(t, "tailfan.sculpt.yaml"), 0)
	if len(f.Prims) != 6 {
		t.Fatalf("%d primitives, want the body and 5 feathers", len(f.Prims))
	}
	root := [3]float64{0, 0.32, -0.15}
	end, err := scenesculpt.ParseSculptColor("color", "#707070")
	if err != nil {
		t.Fatal(err)
	}
	first := 0.0
	for j := range 5 {
		tb := f.Prims[1+j].Tube
		a, b := tb.Segs[0].A, tb.Segs[len(tb.Segs)-1].B
		if d := scenesculpt.Dist3(a, root); d > 1e-12 {
			t.Errorf("feather %d starts %g m from the root", j, d)
		}
		l := scenesculpt.Dist3(a, b)
		if j == 0 {
			first = l
		}
		if want := first * (1 - 0.3*float64(j)/4); math.Abs(l-want) > 1e-9 {
			t.Errorf("feather %d spans %.6f m, want %.6f", j, l, want)
		}
		ang := math.Atan2(b[0]-a[0], -(b[2] - a[2]))
		if want := math.Atan2(0.209, 0.305) - 1.2*float64(j)/4; math.Abs(ang-want) > 1e-6 {
			t.Errorf("feather %d points at %.6f rad, want %.6f", j, ang, want)
		}
	}
	if c := f.Prims[5].Color; c != end {
		t.Errorf("last feather colour %v, want exactly %v", c, end)
	}
}

// TestSculptRepeatColorBlend checks that a repeated primitive's colorBlend is warned about only when no copy's colour edge follows it: copy #0 of a repeated first primitive or first group member starts the solid, but the later copies blend over the key, so neither is warned about, while a repeated subtract that does not paint gets one warning whose reason covers every copy.
func TestSculptRepeatColorBlend(t *testing.T) {
	for _, tc := range []struct {
		name, src, want string
	}{
		{"first primitive", `version: 1
resolution: 32
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.2, color: '#ff0000', colorBlend: 0.1, repeat: {count: 3, offset: [0.3, 0, 0], color: '#0000ff'}}
`, ""},
		{"first group member", `version: 1
resolution: 32
groups:
  - name: fins
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.3, color: '#ffffff'}
  - {shape: sphere, pos: [0, 0.3, -0.1], radius: 0.08, color: '#ff0000', colorBlend: 0.05, group: fins, repeat: {count: 3, offset: [0, 0, 0.2], color: '#0000ff'}}
`, ""},
		{"unpainted subtract", `version: 1
resolution: 32
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.3, color: '#ffffff'}
  - {shape: sphere, pos: [0.25, 0, -0.1], radius: 0.05, op: subtract, colorBlend: 0.05, repeat: {count: 3, offset: [0, 0, 0.2]}}
`, "primitives[1]#0.colorBlend: primitives[1]#0(sphere#0).colorBlend has no effect: a subtract that sets neither"},
		{"first member of an unpainted cut group", `version: 1
resolution: 32
groups:
  - name: cut
    op: subtract
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.3, color: '#ffffff'}
  - {shape: sphere, pos: [0.25, 0, -0.1], radius: 0.05, colorBlend: 0.05, group: cut, repeat: {count: 3, offset: [0, 0, 0.2]}}
`, "primitives[1]#1.colorBlend: primitives[1]#1(cut.sphere#1).colorBlend has no effect: no member of the subtract group"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := compileSnapSrc(t, tc.src, 0)
			var got []string
			for _, d := range sceneclothedit2.SculptColorBlendDiagnostics("snap.sculpt.yaml", []byte(tc.src), f) {
				if d.Code == diag.CodeSculptColorBlendIgnored {
					got = append(got, d.Field+": "+d.Message)
				}
			}
			switch {
			case tc.want == "" && len(got) != 0:
				t.Errorf("warned %q, want no warning: a later copy blends over the key", got)
			case tc.want != "" && (len(got) != 1 || !strings.HasPrefix(got[0], tc.want)):
				t.Errorf("warned %q, want one warning starting %q", got, tc.want)
			}
		})
	}
}
