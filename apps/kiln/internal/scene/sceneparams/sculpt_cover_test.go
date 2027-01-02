package sceneparams

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// coverHump is a shell that is no ellipsoid: a slab with two humps, cut flat below.
const coverHump = `version: 1
smoothness: .05
groups: [{name: shell, k: .06}]
primitives:
- {group: shell, shape: box, pos: [0, .12, 0], size: [.5, .1, .9], round: .1}
- {group: shell, shape: ellipsoid, pos: [0, .22, .15], radii: [.22, .25, .28]}
- {group: shell, shape: ellipsoid, pos: [0, .2, -.3], radii: [.2, .16, .2]}
- {group: shell, shape: box, op: subtract, pos: [0, -.02, 0], size: [2, .2, 2], k: 0}
- {shape: panel, thickness: .035, k: 0, cover: {on: shell, size: .14, jitter: .2}}
`

// coverSnake is a tube bending from side to side and up, its scales on a bone chain.
const coverSnake = `version: 1
smoothness: .02
bones:
- {name: A, head: [0, .05, -.6], tail: [.1, .05, -.2]}
- {name: B, head: [.1, .05, -.2], tail: [-.1, .05, .2], parent: A}
- {name: C, head: [-.1, .05, .2], tail: [0, .2, .5], parent: B}
primitives:
- {name: body, shape: tube, bones: [[0, A], [.5, B], [1, C]], points: [{pos: [0, .05, -.6], radius: .03}, {pos: [.12, .06, -.3], radius: .05}, {pos: [-.12, .06, 0], radius: .055}, {pos: [.1, .07, .25], radius: .05}, {pos: [0, .2, .45], radius: .04}]}
- {name: scales, shape: panel, thickness: .008, k: 0, cover: {on: body, form: scale, size: .045, jitter: .05}}
`

// plates lists the primitives of f a cover laid, and body the distance to the others.
func plates(f *sceneclothedit2.SculptField) (list []int, body func(p [3]float64) float64) {
	var rest []int
	for i := range f.Prims {
		if f.Prims[i].Plate {
			list = append(list, i)
		} else {
			rest = append(rest, i)
		}
	}
	return list, func(p [3]float64) float64 {
		d := math.Inf(1)
		for n, i := range rest {
			dp := f.PrimDistanceOf(i, nil, p[0], p[1], p[2])
			if n == 0 {
				d = dp
			} else {
				d = scenesculpt.SculptCombine(d, dp, f.Prims[i].Op, f.Prims[i].K)
			}
		}
		return d
	}
}

// checkPlatesTouch fails for a plate none of which lies inside the body or another plate: it floats.
func checkPlatesTouch(t *testing.T, f *sceneclothedit2.SculptField) {
	t.Helper()
	list, body := plates(f)
	for _, i := range list {
		cp := &f.Prims[i]
		lo, hi := scenesculpt.PrimBounds(cp)
		best := math.Inf(1)
		const n = 16
		for a := 0; a <= n && best > 0; a++ {
			for b := range n + 1 {
				for c := range n + 1 {
					p := [3]float64{lo[0] + (hi[0]-lo[0])*float64(a)/n, lo[1] + (hi[1]-lo[1])*float64(b)/n, lo[2] + (hi[2]-lo[2])*float64(c)/n}
					if best > 0 && scenesculpt.EvalPrim(cp, p[0], p[1], p[2]) < 0 {
						best = math.Min(best, body(p))
						for _, o := range list {
							if o != i {
								best = math.Min(best, scenesculpt.EvalPrim(&f.Prims[o], p[0], p[1], p[2]))
							}
						}
					}
				}
			}
		}
		if best > 0 {
			t.Errorf("%s floats %.4f m off everything", f.Paths[i], best)
		}
	}
}

// uncovered counts the rays that come in from 2 m out along dirs to the points and meet the body before any plate, and all that meet either.
func uncovered(f *sceneclothedit2.SculptField, to [][3]float64, dirs [][3]float64) (bare, all int) {
	list, body := plates(f)
	for k, c := range to {
		d := dirs[k]
		for s := 2.0; s > 0; {
			p := [3]float64{c[0] + d[0]*s, c[1] + d[1]*s, c[2] + d[2]*s}
			bed, plate := body(p), math.Inf(1)
			for _, i := range list {
				plate = math.Min(plate, scenesculpt.EvalPrim(&f.Prims[i], p[0], p[1], p[2]))
			}
			if near := math.Min(bed, plate); near > 5e-4 {
				s -= .8 * near
				continue
			}
			all++
			if bed < plate {
				bare++
			}
			break
		}
	}
	return bare, all
}

// checkLowCameras fails where cameras round the body see it between the plates: low down they look through the notches of a row, over the top of the one below.
func checkLowCameras(t *testing.T, f *sceneclothedit2.SculptField) {
	t.Helper()
	var from, dirs [][3]float64
	for _, el := range []float64{.12, .4, .9} {
		from, dirs = nil, nil
		for a := range 12 {
			az := 2 * math.Pi * float64(a) / 12
			d := [3]float64{math.Cos(el) * math.Sin(az), math.Sin(el), math.Cos(el) * math.Cos(az)}
			right, up := [3]float64{math.Cos(az), 0, -math.Sin(az)}, [3]float64{-math.Sin(el) * math.Sin(az), math.Cos(el), -math.Sin(el) * math.Cos(az)}
			for n := range 20 * 12 {
				u, v := .05*(float64(n%20)-9.5), .05*(float64(n/20)-5.5)
				var p [3]float64
				for k := range 3 {
					p[k] = u*right[k] + v*up[k] - .6*d[k]
				}
				if p[1] += .2; p[1]+.6*d[1] > .1 {
					from, dirs = append(from, p), append(dirs, d)
				}
			}
		}
		if bare, all := uncovered(f, from, dirs); bare > all/500 {
			t.Errorf("from %.2f rad up %d of %d rays see the bed between the plates", el, bare, all)
		}
	}
}

// TestSculptCoverDome checks that thick plates hide a steep dome from low cameras too.
func TestSculptCoverDome(t *testing.T) {
	f := compileSculptYAML(t, "version: 1\nsmoothness: .02\nprimitives:\n- {name: dome, shape: ellipsoid, pos: [0, .05, 0], radii: [.3, .26, .36]}\n- {shape: box, op: subtract, pos: [0, -.1, 0], size: [1, .3, 1], k: 0}\n- {shape: panel, thickness: .035, k: 0, cover: {on: dome, size: .15, jitter: .2}}\n")
	checkPlatesTouch(t, f)
	checkLowCameras(t, f)
}

// TestSculptCoverThinTube checks that scales wider than a thin tube still go round it in enough plates to lie on it.
func TestSculptCoverThinTube(t *testing.T) {
	f := compileSculptYAML(t, "version: 1\nprimitives:\n- {name: tail, shape: tube, points: [{pos: [0, .1, -.3], radius: .05}, {pos: [.12, .08, -.5], radius: .035}, {pos: [0, .06, -.7], radius: .018}]}\n- {shape: panel, thickness: .01, k: 0, cover: {on: tail, form: scale, size: .045}}\n")
	checkPlatesTouch(t, f)
	if p := f.CoverPlans[1]; len(p) != 1 || len(p[0].Rings) < 4 {
		t.Fatalf("the plan is %+v, want rows on one body", p)
	}
	rings := f.CoverPlans[1][0].Rings
	for r, n := range rings[1 : len(rings)-1] {
		if n < 7 {
			t.Errorf("row %d of %v has %d plates, too few to go round", r+1, rings, n)
		}
	}
}

// TestSculptCoverShell checks plates over a shell that is no ellipsoid: they hide it from every side above its rim, none floats, and each row stands half a plate off the next.
func TestSculptCoverShell(t *testing.T) {
	f := compileSculptYAML(t, coverHump)
	checkPlatesTouch(t, f)
	var from, dirs [][3]float64
	for a := range 24 {
		for b := range 8 {
			az, el := 2*math.Pi*float64(a)/24, .12+1.4*float64(b)/7
			from = append(from, [3]float64{0, .12, 0})
			dirs = append(dirs, [3]float64{math.Cos(el) * math.Sin(az), math.Sin(el), math.Cos(el) * math.Cos(az)})
		}
	}
	if bare, all := uncovered(f, from, dirs); bare > 0 {
		t.Errorf("%d of %d rays see the bed between the plates", bare, all)
	}
	checkLowCameras(t, f)
	if p := f.CoverPlans[4]; len(p) != 1 || !p[0].Cap || len(p[0].Rings) < 2 {
		t.Errorf("the plan is %+v, want rows and a cap on one body", p)
	}
}

// TestSculptCoverTube checks scales on a tube that bends: they cover it all round, lie along it with their free edges towards its rear, and ride its bones as rigid pieces.
func TestSculptCoverTube(t *testing.T) {
	f := compileSculptYAML(t, coverSnake)
	checkPlatesTouch(t, f)
	tb := f.Prims[0].Tube
	var from, dirs [][3]float64
	for k := 2; k < len(tb.Segs)-2; k++ {
		s := &tb.Segs[k]
		t := scenesculpt.Unit3(s.Ba)
		u := scenesculpt.Unit3([3]float64{t[2], 0, -t[0]})
		v := [3]float64{t[1]*u[2] - t[2]*u[1], t[2]*u[0] - t[0]*u[2], t[0]*u[1] - t[1]*u[0]}
		for a := range 12 {
			c, n := math.Cos(2*math.Pi*float64(a)/12), math.Sin(2*math.Pi*float64(a)/12)
			from = append(from, s.A)
			dirs = append(dirs, [3]float64{u[0]*c + v[0]*n, u[1]*c + v[1]*n, u[2]*c + v[2]*n})
		}
	}
	if bare, all := uncovered(f, from, dirs); bare > all/200 {
		t.Errorf("%d of %d rays see the skin between the scales", bare, all)
	}
	list, _ := plates(f)
	rides := map[[2]int]bool{}
	for _, i := range list {
		cp := &f.Prims[i]
		if cp.Ride == nil {
			t.Fatalf("%s rides no bones", f.Paths[i])
		}
		rides[[2]int{cp.Ride.B0, cp.Ride.B1}] = true
		face := scenesculpt.PlateFace(cp)
		at, _ := tb.ParamAt(face[0], face[1], face[2])
		if at < .05 || at > .95 {
			continue
		}
		var along [3]float64
		for k := range tb.Segs {
			if t := float64(k) / float64(len(tb.Segs)); t <= at {
				along = scenesculpt.Unit3(tb.Segs[k].Ba)
			}
		}
		if dot := cp.Rot[0][1]*along[0] + cp.Rot[1][1]*along[1] + cp.Rot[2][1]*along[2]; dot < .6 {
			t.Errorf("%s points %.2f along the tube, want nearly 1", f.Paths[i], dot)
		}
	}
	if len(rides) < 2 {
		t.Errorf("the scales ride the bones %v, want the whole chain", rides)
	}
	np, nb := len(f.Prims), len(f.Bones)
	s := &scenesculpt.SculptWeightScratch{Prim: make([]float64, np), Mirrored: make([]bool, np), Bone: make([]float64, nb), Env: make([]float64, nb), Dists: make([]float64, nb)}
	mid := f.Prims[list[len(list)/2]]
	face := scenesculpt.PlateFace(&mid)
	joints, w := f.BoneWeights(face[0], face[1], face[2], s)
	if j := int(joints[0]); w.X < .4 || j != mid.Ride.B0 && j != mid.Ride.B1 {
		t.Errorf("a scale on bones %+v is weighted %v %v", *mid.Ride, joints, w)
	}
}

// TestSculptCoverMirror checks how plates meet the mirror: they go all round a body that spans the plane, those beyond it on the reflected bone, and are reflected with a leg.
func TestSculptCoverMirror(t *testing.T) {
	const src = `version: 1
mirror: x
bones: [{name: Hip, head: [0, .5, 0], tail: [0, .6, 0]}, {name: LeftLeg, head: [.3, .4, 0], tail: [.3, 0, 0], parent: Hip}, {name: RightLeg, head: [-.3, .4, 0], tail: [-.3, 0, 0], parent: Hip}]
primitives:
- {name: trunk, shape: ellipsoid, pos: [0, .6, 0], radii: [.2, .15, .3], bone: Hip}
- {name: leg, shape: capsule, a: [.3, .4, 0], b: [.3, .05, 0], radius: .06, bone: LeftLeg, mirrorBone: RightLeg}
- {name: big, shape: panel, thickness: .02, cover: {on: trunk, size: .1}}
- {name: small, shape: panel, thickness: .01, cover: {on: leg, size: .05}}
`
	f := compileSculptYAML(t, src)
	left, right := 0, 0
	for _, i := range first(plates(f)) {
		cp := &f.Prims[i]
		switch {
		case f.Srcs[i] == 2:
			if cp.MirrorAxis != "" || cp.Bone != 0 {
				t.Fatalf("%s mirrors over %q on bone %d, want the hip's and no reflection", f.Paths[i], cp.MirrorAxis, cp.Bone)
			}
			if x := scenesculpt.PlateFace(cp)[0]; x > .01 {
				left++
			} else if x < -.01 {
				right++
			}
		case cp.MirrorAxis != "x" || cp.Bone != 1 || cp.MirrorBone != 2:
			t.Fatalf("%s mirrors over %q on bones %d and %d, want the leg's", f.Paths[i], cp.MirrorAxis, cp.Bone, cp.MirrorBone)
		}
	}
	if left == 0 || left != right {
		t.Errorf("the trunk has %d plates left and %d right, want as many on both", left, right)
	}
	g := compileSculptYAML(t, strings.Replace(src, "{name: big, shape: panel,", "{name: big, shape: panel, bone: LeftLeg, mirrorBone: RightLeg,", 1))
	for _, i := range first(plates(g)) {
		cp := &g.Prims[i]
		if x := scenesculpt.PlateFace(cp)[0]; g.Srcs[i] == 2 && math.Abs(x) > .05 && (cp.Bone == 1) != (x > 0) {
			t.Errorf("%s at x %.2f is on bone %d", g.Paths[i], x, cp.Bone)
		}
	}
}

func first[A, B any](a A, _ B) A { return a }

// TestSculptCoverKeys checks what the cover's keys do to the number, size and place of its plates.
func TestSculptCoverKeys(t *testing.T) {
	compile := func(plate, cover string) *sceneclothedit2.SculptField {
		return compileSculptYAML(t, fmt.Sprintf("version: 1\nseed: 1\nprimitives:\n- {name: ball, shape: ellipsoid, pos: [0, .5, 0], radii: [.4, .5, .4]}\n- {name: neck, shape: capsule, a: [0, .5, .3], b: [0, .5, .8], radius: .15, k: 0}\n- {name: cut, shape: box, op: subtract, pos: [0, -.3, 0], size: [2, 1, 2], k: 0}\n- {%s, cover: {on: ball, %s}}\n", plate, cover))
	}
	count := func(f *sceneclothedit2.SculptField) int { return len(first(plates(f))) }
	const panel = "shape: panel, thickness: .03"
	base := compile(panel, "size: .2")
	if small := compile(panel, "size: .1"); count(small) < 3*count(base) {
		t.Errorf("plates half as wide number %d against %d", count(small), count(base))
	}
	if p := compile(panel, "rows: 7").CoverPlans[3][0]; len(p.Rings) != 6 || !p.Cap {
		t.Errorf("rows: 7 lays %d rows and a cap %v, want 6 and one", len(p.Rings), p.Cap)
	}
	for _, i := range first(plates(base)) {
		c := scenesculpt.PlateFace(&base.Prims[i])
		if c[1] < .15 {
			t.Errorf("%s lies at %v, below the cut", base.Paths[i], c)
		}
		if math.Hypot(c[0], c[1]-.5) < .11 && c[2] > .3 {
			t.Errorf("%s lies at %v, inside the neck", base.Paths[i], c)
		}
	}
	upper := compile(panel, "size: .1, from: .5")
	for _, i := range first(plates(upper)) {
		if c := scenesculpt.PlateFace(&upper.Prims[i]); c[1] < .55 {
			t.Errorf("%s lies at %v, below from", upper.Paths[i], c)
		}
	}
	quarter := compile(panel, "size: .1, around: [0, 1.5707963]")
	for _, i := range first(plates(quarter)) {
		if c := scenesculpt.PlateFace(&quarter.Prims[i]); c[0] < -.08 || c[2] < -.08 {
			t.Errorf("%s lies at %v, outside the quarter from +z to +x", quarter.Paths[i], c)
		}
	}
	// One plate a row, each in the middle of the stretch, or a quarter of a plate to either side of it.
	column := func(stagger string) []float64 {
		f := compile(panel, "rows: 3, size: .9, from: .2, to: .8, around: [1.2, 1.9415926]"+stagger)
		var at []float64
		for _, i := range first(plates(f)) {
			c := scenesculpt.PlateFace(&f.Prims[i])
			at = append(at, math.Atan2(c[0], c[2])-math.Pi/2)
		}
		return at
	}
	if at := column(", stagger: 0"); len(at) != 3 || slices.ContainsFunc(at, func(a float64) bool { return math.Abs(a) > 1e-3 }) {
		t.Errorf("without a stagger the plates of a column lie %v off its middle", at)
	}
	if at := column(""); len(at) != 3 || at[0]*at[1] >= 0 || math.Abs(at[0]) < .1 {
		t.Errorf("the plates of a column lie %v off its middle, want either side in turn", at)
	}
	studs := compile("shape: ellipsoid, radii: [.02, .02, .01]", "overlap: -1")
	for _, i := range first(plates(studs)) {
		if r := studs.Prims[i].Radii; scenesculpt.Dist3(r, [3]float64{.02, .02, .01}) > 1e-12 {
			t.Fatalf("%s has radii %v, want the file's", studs.Paths[i], r)
		}
	}
	// How far the way up a plate of the first rows leans, which its lift tips back.
	lean := func(lift string) float64 {
		f := compile(panel, "size: .2"+lift)
		return f.Prims[first(plates(f))[9]].Rot[1][1]
	}
	if rest := lean(""); lean(", lift: .05") != rest || lean(", lift: 0") == rest || lean(", lift: .8") == rest {
		t.Errorf("a plate leans %.3f at rest, %.3f with a lift too small to clear the row below, %.3f flat and %.3f with a large one", rest, lean(", lift: .05"), lean(", lift: 0"), lean(", lift: .8"))
	}
	rough := compile(panel, "size: .2, jitter: .3, colors: ['#ff0000', '#00ff00']")
	again := compile(panel, "size: .2, jitter: .3, colors: ['#ff0000', '#00ff00']")
	if !reflect.DeepEqual(rough.Prims[3:], again.Prims[3:]) {
		t.Error("the same file lays other plates the second time")
	}
	if other := compile(panel, "size: .2, jitter: .3, seed: 2, colors: ['#ff0000', '#00ff00']"); reflect.DeepEqual(rough.Prims[4].Rot, other.Prims[4].Rot) {
		t.Error("another seed lays the same plates")
	}
}

// TestSculptCoverErrors checks that a mistake in a cover names its key.
func TestSculptCoverErrors(t *testing.T) {
	const src = "version: 1\nmirror: x\ngroups: [{name: later}]\nprimitives:\n- {name: ball, shape: sphere, radius: .3}\n- {name: hole, shape: sphere, op: subtract, pos: [1, 0, 0], radius: .1}\n- {name: ring, shape: tube, closed: true, points: [{pos: [2, 0, 0], radius: .02}, {pos: [2.2, 0, 0], radius: .02}, {pos: [2, 0, .2], radius: .02}]}\n- {%s}\n- {name: last, shape: sphere, group: later, radius: .1}\n"
	for _, c := range []struct{ prim, want string }{
		{"shape: capsule, radius: .1, a: [0, 0, 0], b: [0, 1, 0], cover: {on: ball, size: .1}", "cover: a panel, ellipsoid, box or sphere covers a body, not a capsule"},
		{"shape: panel, thickness: .01, cover: {size: .1}", "cover.on: the cover has no body"},
		{"shape: panel, thickness: .01, cover: {on: bal, size: .1}", `cover.on: no primitive or group is named "bal"`},
		{"shape: panel, thickness: .01, cover: {on: hole, size: .1}", "is a subtract, not a solid"},
		{"shape: panel, thickness: .01, cover: {on: ring, size: .1}", "cover.on: a closed tube has no end"},
		{"shape: panel, thickness: .01, cover: {on: ball}", "cover: the plates have no size"},
		{"shape: panel, cover: {on: ball, size: .1}", "thickness: a panel needs a positive thickness"},
		{"shape: panel, thickness: .01, cover: {on: ball, size: .1, form: petal}", "cover.form: unknown form"},
		{"shape: sphere, radius: .01, cover: {on: ball, form: scale}", "cover.form: form is a panel's outline"},
		{"shape: panel, thickness: .01, cover: {on: ball, size: .1, from: .6, to: .4}", "cover.from: covers from 0.6 to 0.4"},
		{"shape: panel, thickness: .01, cover: {on: ball, size: .1, overlap: 1}", "cover.overlap: must be between"},
		{"shape: panel, thickness: .01, cover: {on: ball, size: .1, along: up}", "cover.along: must be x, y, z"},
		{"shape: panel, thickness: .01, cover: {on: ball, size: .1, colors: [mud]}", "cover.colors[0]"},
		{"shape: panel, thickness: .01, op: subtract, cover: {on: ball, size: .1}", "op: the plates of a cover are solids"},
		{"shape: panel, thickness: .01, repeat: {count: 3}, cover: {on: ball, size: .1}", "repeat: a primitive with cover has no repeat"},
		{"shape: panel, thickness: .001, cover: {on: ball, size: .002}", "more than the 4096 primitives"},
	} {
		if got := compileSculptErr(t, fmt.Sprintf(src, c.prim)); !strings.Contains(got, c.want) {
			t.Errorf("%s\n got %q\nwant %q", c.prim, got, c.want)
		}
	}
}

// TestSculptCoverDiagnostics checks that a warning about a plate stands on the cover's line, names the plate, and comes once for all of them.
func TestSculptCoverDiagnostics(t *testing.T) {
	const src = "version: 1\nresolution: 32\nprimitives:\n- {name: ball, shape: sphere, radius: .3}\n- name: scales\n  shape: panel\n  thickness: .004\n  cover: {on: ball, size: .1}\n"
	f := compileSculptYAML(t, src)
	ds := sceneclothedit2.SculptThinDiagnostics("t.sculpt.yaml", []byte(src), f)
	if len(ds) != 1 || ds[0].Code != diag.CodeSculptThinFeature || ds[0].Line != 8 || ds[0].Field != "primitives[1]#0" || !strings.Contains(ds[0].Message, "more of its plates") {
		t.Errorf("the diagnostics are %+v, want one on line 8", ds)
	}
}

// TestSculptCoverFit checks that kiln fit can vary a cover's size, and refuses the count of its rows.
func TestSculptCoverFit(t *testing.T) {
	src := []byte("version: 1\nprimitives:\n- {name: ball, shape: sphere, radius: .3}\n- {shape: panel, thickness: .02, cover: {on: ball, size: 0.1, rows: 5}}\n")
	doc, ds := ParseSculpt("t.sculpt.yaml", src)
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	ps, err := scenesculpt.ResolveSculptParams(doc, src, "primitives[1].cover.size")
	if err != nil || len(ps) != 1 || ps[0].Value != "0.1" || ps[0].Line != 4 {
		t.Errorf("cover.size resolves to %+v, %v", ps, err)
	}
	if ps, err := scenesculpt.ResolveSculptParams(doc, src, "primitives[1].cover.rows"); err == nil {
		t.Errorf("cover.rows resolves to %+v, want an error", ps)
	}
}

// TestSculptCoverCap checks that the plate that closes a cover at its pole is no larger than what it lies among.
func TestSculptCoverCap(t *testing.T) {
	for _, form := range []string{"plate", "scale", "feather", "shingle"} {
		f := compileSculptYAML(t, `version: 1
groups: [{name: plates, surface: separate}]
primitives:
- {name: body, shape: ellipsoid, pos: [0, .3, 0], radii: [.2, .22, .35]}
- {name: cover, shape: panel, group: plates, thickness: .006, cover: {on: body, form: `+form+`, size: .07, along: z}}
`)
		list, _ := plates(f)
		size := func(i int) float64 {
			lo, hi := scenesculpt.PrimBounds(&f.Prims[i])
			return scenesculpt.Dist3(lo, hi)
		}
		largest := 0.0
		for _, i := range list[:len(list)-1] {
			largest = max(largest, size(i))
		}
		if last := size(list[len(list)-1]); last > largest {
			t.Errorf("%s: the plate at the pole is %.3f m across and the largest of the others %.3f m", form, last, largest)
		}
	}
}

// TestSculptCoverCutEdge checks that the first row hangs as low all round a body cut flat below: it starts at the edge of the cut, not at the last step of the map before it.
func TestSculptCoverCutEdge(t *testing.T) {
	f := compileSculptYAML(t, `version: 1
smoothness: .03
groups: [{name: dome}, {name: plates, surface: separate, shells: member}]
primitives:
- {group: dome, shape: ellipsoid, pos: [0, .12, 0], radii: [.33, .42, .425]}
- {group: dome, shape: ellipsoid, pos: [0, .115, 0], radii: [.36, .07, .455], k: .06}
- {group: dome, shape: box, op: subtract, pos: [0, -.375, 0], size: [2, 1, 2]}
- {group: plates, shape: panel, thickness: .03, k: 0, outline: [[-1, -1], [1, -1], [1, 1], [-1, 1]], cover: {on: dome, size: .1, rows: 1, from: 0, to: .3, lift: 0, overlap: 0}}
`)
	list, _ := plates(f)
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, i := range list {
		b, _ := scenesculpt.PrimBounds(&f.Prims[i])
		lo, hi = min(lo, b[1]), max(hi, b[1])
	}
	if len(list) < 16 || hi-lo > .012 {
		t.Errorf("%d plates reach down to between %.4f and %.4f", len(list), lo, hi)
	}
}
