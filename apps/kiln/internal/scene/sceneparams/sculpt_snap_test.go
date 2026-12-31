package sceneparams

import (
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// compileSnapSrc parses and compiles a sculpt source at resolution res (the file's when 0), failing the test on any problem.
func compileSnapSrc(t *testing.T, src string, res int) *sceneclothedit2.SculptField {
	t.Helper()
	doc, ds := ParseSculpt("snap.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, res)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// snapErr compiles src, requires an error, and returns its diagnostic.
func snapErr(t *testing.T, src string) (line int, msg, field string) {
	t.Helper()
	doc, ds := ParseSculpt("snap.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		return ds[0].Line, ds[0].Message, ds[0].Field
	}
	_, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err == nil {
		t.Fatal("compiled without an error")
	}
	d := scenesculpt.SculptDiagnostic("snap.sculpt.yaml", []byte(src), err)
	return d.Line, d.Message, d.Field
}

// TestSculptSnapSphereOntoSphere checks that a sphere snapped onto another with a gap ends up with its centre at radius plus gap from the other's centre, along its closest direction, with and without dir, and that -json's record holds it.
func TestSculptSnapSphereOntoSphere(t *testing.T) {
	const src = `version: 1
resolution: 24
primitives:
  - shape: sphere
    pos: [0.1, 0.2, -0.05]
    radius: 0.4
  - shape: sphere
    pos: [0.3, 0.9, 0.4]
    radius: 0.05
    k: 0
    snap: {gap: 0.03}
  - shape: sphere
    pos: [-0.2, 0.1, 0]
    radius: 0.05
    k: 0
    snap: {gap: 0.02, dir: [-1, 0, 0], to: body}
groups:
  - name: body
`
	// The third sphere snaps to a group with no members; make the first sphere its member.
	f := compileSnapSrc(t, strings.Replace(src, "    radius: 0.4\n", "    radius: 0.4\n    group: body\n", 1), 0)
	c := [3]float64{0.1, 0.2, -0.05}
	for k, want := range []float64{0.43, 0.42} {
		got := scenesculpt.Dist3(f.Prims[k+1].Pos, c)
		if math.Abs(got-want) > 1e-6 {
			t.Errorf("sphere %d: centre %v is %.9f m from the body's centre, want %.9f", k+1, f.Prims[k+1].Pos, got, want)
		}
	}
	// Without dir the sphere moves along the line through the body's centre.
	dir := scenesculpt.Unit3(scenecore3.Sub3([3]float64{0.3, 0.9, 0.4}, c))
	if moved := scenesculpt.Unit3(scenecore3.Sub3(f.Prims[1].Pos, c)); scenesculpt.Dist3(moved, dir) > 1e-6 {
		t.Errorf("sphere 1 left its line through the centre: direction %v, want %v", moved, dir)
	}
	// With dir the sphere moves only along x, here -x since onto takes the nearer root.
	if p := f.Prims[2].Pos; math.Abs(p[1]-0.1) > 1e-12 || math.Abs(p[2]) > 1e-12 || p[0] > -0.2 {
		t.Errorf("sphere 2 should move only along -x from x = -0.2, got %v", p)
	}
	snaps := f.Snaps()
	if len(snaps) != 2 || snaps[0].Field != "primitives[1].pos" || snaps[1].Field != "primitives[2].pos" || snaps[0].Pos != f.Prims[1].Pos {
		t.Fatalf("snaps = %+v", snaps)
	}
	if want := scenesculpt.Dist3([3]float64{0.3, 0.9, 0.4}, f.Prims[1].Pos); math.Abs(snaps[0].Moved-want) > 1e-12 {
		t.Errorf("moved = %v, want %v", snaps[0].Moved, want)
	}
}

// TestSculptSnapOutside checks that mode outside with a dir leaves a point already outside the gap where it is and moves one inside out along +dir to the gap.
func TestSculptSnapOutside(t *testing.T) {
	const src = `version: 1
resolution: 24
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.5
  - shape: sphere
    pos: [0.1, 0.2, 0.7]
    radius: 0.02
    snap: {gap: 0.05, dir: [0, 0, 1], mode: outside}
  - shape: sphere
    pos: [0.1, 0.2, 0.3]
    radius: 0.02
    snap: {gap: 0.05, dir: [0, 0, 1], mode: outside}
`
	f := compileSnapSrc(t, src, 0)
	if p := f.Prims[1].Pos; p != [3]float64{0.1, 0.2, 0.7} {
		t.Errorf("the point outside moved to %v", p)
	}
	p := f.Prims[2].Pos
	if p[0] != 0.1 || p[1] != 0.2 || p[2] <= 0.3 {
		t.Errorf("the point inside should move along +z only, got %v", p)
	}
	if d := scenesculpt.Norm3(p) - 0.5; math.Abs(d-0.05) > 1e-6 || d < 0.05-1e-12 {
		t.Errorf("the point inside ends %.9f m from the surface, want 0.05 and not inside it", d)
	}
	if want := math.Sqrt(0.55*0.55 - 0.05); math.Abs(p[2]-want) > 1e-6 {
		t.Errorf("z = %.9f, want %.9f", p[2], want)
	}
	// inside is the mirror image: a point already inside the gap stays, one outside moves in along +dir.
	inside := strings.ReplaceAll(src, "mode: outside", "mode: inside")
	inside = strings.Replace(strings.Replace(inside, "[0.1, 0.2, 0.3]", "[0.1, 0.2, -0.9]", 1), "[0.1, 0.2, 0.7]", "[0.1, 0.2, 0.3]", 1)
	g := compileSnapSrc(t, inside, 0)
	if p := g.Prims[1].Pos; p != [3]float64{0.1, 0.2, 0.3} {
		t.Errorf("inside: the point already inside moved to %v", p)
	}
	if d := scenesculpt.Norm3(g.Prims[2].Pos) - 0.5; math.Abs(d-0.05) > 1e-6 || g.Prims[2].Pos[2] >= 0 {
		t.Errorf("inside: the point ends at %v, %.9f m from the surface, want 0.05 on the -z side", g.Prims[2].Pos, d)
	}
}

// snapTubeSrc is a smooth union of two ellipsoids with a feather row snapped 4 mm off it along -x.
const snapTubeSrc = `version: 1
name: flank
resolution: 32
smoothness: 0.08
primitives:
  - shape: ellipsoid
    pos: [0, 0.4, 0]
    radii: [0.18, 0.2, 0.3]
  - shape: ellipsoid
    pos: [0.05, 0.55, 0.2]
    radii: [0.12, 0.13, 0.14]
    rot: [0.3, 0.2, 0]
  - shape: tube
    k: 0
    snap: {gap: 0.004}
    points:
      - {pos: [0.3, 0.35, -0.2], radius: 0.006}
      - {pos: [0.3, 0.45, 0], radius: 0.008}
      - {pos: [0.3, 0.55, 0.2], radius: 0.008}
      - {pos: [0.25, 0.62, 0.25], radius: 0.004}
`

// TestSculptSnapTubeOntoBlend checks that the tube's points end at the gap from the smooth union of two ellipsoids, measured with SDF on a sculpt of those two primitives alone, swell and approximate ellipsoid distance included, with and without dir.
func TestSculptSnapTubeOntoBlend(t *testing.T) {
	target := compileSnapSrc(t, snapTubeSrc[:strings.Index(snapTubeSrc, "  - shape: tube")], 0)
	for _, src := range []string{snapTubeSrc, strings.Replace(snapTubeSrc, "{gap: 0.004}", "{gap: 0.004, dir: [-1, 0, 0]}", 1)} {
		f := compileSnapSrc(t, src, 0)
		snaps := f.Snaps()
		if len(snaps) != 4 {
			t.Fatalf("snaps = %+v", snaps)
		}
		for j, s := range snaps {
			if want := "primitives[2].points[" + string(rune('0'+j)) + "].pos"; s.Field != want {
				t.Errorf("snap %d field %q, want %q", j, s.Field, want)
			}
			if d := target.SDF(s.Pos[0], s.Pos[1], s.Pos[2]); math.Abs(d-0.004) > 1e-6 {
				t.Errorf("point %d at %v is %.9f m from the blend, want 0.004", j, s.Pos, d)
			}
		}
		// The compiled tube runs through the snapped points: its first sub-segment starts at the first.
		if a := f.Prims[2].Tube.Segs[0].A; scenesculpt.Dist3(a, snaps[0].Pos) > 1e-12 {
			t.Errorf("tube starts at %v, not at the snapped first point %v", a, snaps[0].Pos)
		}
	}
}

// TestSculptSnapToGroup checks that to: <group> snaps to the group's own field alone, ignoring a primitive outside the group that is nearer.
func TestSculptSnapToGroup(t *testing.T) {
	const src = `version: 1
resolution: 24
groups:
  - name: head
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.3
  - shape: sphere
    pos: [1, 0, 0]
    radius: 0.2
    group: head
  - shape: sphere
    pos: [0.45, 0, 0]
    radius: 0.01
    snap: {gap: 0.01, to: head}
`
	f := compileSnapSrc(t, src, 0)
	if d := scenesculpt.Dist3(f.Prims[2].Pos, [3]float64{1, 0, 0}); math.Abs(d-0.21) > 1e-6 {
		t.Errorf("snapped to %v, %.9f m from the head's centre, want 0.21", f.Prims[2].Pos, d)
	}
	g := compileSnapSrc(t, strings.Replace(src, ", to: head}", "}", 1), 0)
	if d := scenesculpt.Norm3(g.Prims[2].Pos); math.Abs(d-0.31) > 1e-6 {
		t.Errorf("without to it should snap to the nearer body: %v, %.9f m from the origin, want 0.31", g.Prims[2].Pos, d)
	}
}

// TestSculptSnapErrors checks each snap error lands on the line at fault: no root within reach, a snap on the first primitive, an unknown to, a group with no members yet, a bad mode and a misspelt key.
func TestSculptSnapErrors(t *testing.T) {
	const base = `version: 1
resolution: 24
groups:
  - name: later
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.3
  - shape: sphere
    pos: [0, 1, 0]
    radius: 0.05
    snap: {gap: 0.01, dir: [1, 0, 0]}
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.05
    group: later
`
	for _, tc := range []struct {
		name, src, lineHas, msgHas string
	}{
		{"no root", base, "snap: {gap: 0.01, dir: [1, 0, 0]}", "finds no point 0.01 m from the target's surface along [1, 0, 0] either way"},
		{"short reach", strings.Replace(base, "dir: [1, 0, 0]}", "dir: [0, -1, 0], reach: 0.2}", 1), "reach: 0.2", "the closest |d - gap| it found was 0.49"},
		{"first primitive", strings.Replace(base, "    radius: 0.3\n", "    radius: 0.3\n    snap: {gap: 0}\n", 1), "snap: {gap: 0}", "nothing before it to snap to"},
		{"unknown to", strings.Replace(base, "dir: [1, 0, 0]}", "to: wing}", 1), "to: wing", `unknown group "wing"`},
		{"empty group", strings.Replace(base, "dir: [1, 0, 0]}", "to: later}", 1), "to: later", `group "later" has no members before this primitive`},
		{"bad mode", strings.Replace(base, "dir: [1, 0, 0]}", "mode: onn}", 1), "mode: onn", `unknown snap mode "onn"`},
		{"zero dir", strings.Replace(base, "dir: [1, 0, 0]}", "dir: [0, 0, 0]}", 1), "dir: [0, 0, 0]", "must not be zero length"},
		{"misspelt key", strings.Replace(base, "dir: [1, 0, 0]}", "gpa: 1}", 1), "gpa: 1", `unknown key "gpa"`},
		{"false on primitive", strings.Replace(base, "snap: {gap: 0.01, dir: [1, 0, 0]}", "snap: false", 1), "snap: false", "on a primitive that is no paint it means nothing"},
		{"true", strings.Replace(base, "snap: {gap: 0.01, dir: [1, 0, 0]}", "snap: true", 1), "snap: true", "snap must be a mapping"},
		{"duplicate key", strings.Replace(base, "dir: [1, 0, 0]}", "gap: 0.3}", 1), "gap: 0.3}", `mapping key "gap" already defined at line 12`},
		{"duplicate merge", strings.Replace(base, "{gap: 0.01, dir: [1, 0, 0]}", "{<<: {gap: 0.01}, <<: {dir: [1, 0, 0]}}", 1), "<<: {gap: 0.01}", `mapping key "<<" already defined at line 12`},
		{"merge of a scalar", strings.Replace(base, "dir: [1, 0, 0]}", "<<: 1}", 1), "<<: 1", "map merge requires map or sequence of maps"},
		{"misspelt merged key", strings.Replace(base, "dir: [1, 0, 0]}", "<<: {gpa: 1}}", 1), "gpa: 1", `unknown key "gpa"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line, msg, _ := snapErr(t, tc.src)
			if want := paintLineOf(t, tc.src, tc.lineHas); line != want {
				t.Errorf("line %d, want %d (%s)", line, want, msg)
			}
			if !strings.Contains(msg, tc.msgHas) {
				t.Errorf("message %q lacks %q", msg, tc.msgHas)
			}
		})
	}
}

// TestSculptSnapPointOptOut checks that snap: false on a tube point keeps it exactly where it is written while the tube's other points snap, and that a point's own snap overrides the tube's.
func TestSculptSnapPointOptOut(t *testing.T) {
	const src = `version: 1
resolution: 24
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.3
  - shape: tube
    snap: {gap: 0}
    points:
      - {pos: [0.2, 0, 0], radius: 0.01, snap: false}
      - {pos: [0.5, 0.1, 0], radius: 0.01}
      - {pos: [0.6, 0.3, 0], radius: 0.01, snap: {gap: 0.1}}
`
	f := compileSnapSrc(t, src, 0)
	if a := f.Prims[1].Tube.Segs[0].A; a != [3]float64{0.2, 0, 0} {
		t.Errorf("the opted-out point moved to %v", a)
	}
	snaps := f.Snaps()
	if len(snaps) != 2 || snaps[0].Field != "primitives[1].points[1].pos" || snaps[1].Field != "primitives[1].points[2].pos" {
		t.Fatalf("snaps = %+v", snaps)
	}
	if d := scenesculpt.Norm3(snaps[0].Pos); math.Abs(d-0.3) > 1e-6 {
		t.Errorf("point 1 at %.9f m from the centre, want 0.3", d)
	}
	if d := scenesculpt.Norm3(snaps[1].Pos); math.Abs(d-0.4) > 1e-6 {
		t.Errorf("point 2 at %.9f m from the centre, want 0.4 (its own gap)", d)
	}
}

// TestSculptSnapCapsuleKeepsShape checks that a capsule snaps by its a and carries b by the same offset, after rot has turned it.
func TestSculptSnapCapsuleKeepsShape(t *testing.T) {
	const src = `version: 1
resolution: 24
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.3
  - shape: capsule
    a: [0.5, 0, 0]
    b: [0.8, 0, 0]
    radius: 0.02
    rot: [0, 0, 0.4]
    snap: {gap: 0.01}
`
	f := compileSnapSrc(t, src, 0)
	cp := &f.Prims[1]
	if d := scenesculpt.Norm3(cp.A); math.Abs(d-0.31) > 1e-6 {
		t.Errorf("a at %v, %.9f m from the centre, want 0.31", cp.A, d)
	}
	rot := scenesculpt.SculptRotation([3]float64{0, 0, 0.4})
	mid := [3]float64{0.65, 0, 0}
	want := scenecore3.Sub3(scenesculpt.RotateAbout(rot, mid, [3]float64{0.8, 0, 0}), scenesculpt.RotateAbout(rot, mid, [3]float64{0.5, 0, 0}))
	if got := scenecore3.Sub3(cp.B, cp.A); scenesculpt.Dist3(got, want) > 1e-12 {
		t.Errorf("b - a = %v, want the rotated segment %v", got, want)
	}
}

// TestSculptSnapMirror checks that a mirrored primitive snapped onto a mirrored target comes out symmetric: the field is the same at every point and its reflection, and the reflection sits at the gap from the target's reflection.
func TestSculptSnapMirror(t *testing.T) {
	const src = `version: 1
resolution: 32
smoothness: 0.04
mirror: x
primitives:
  - shape: ellipsoid
    pos: [0, 0.4, 0]
    radii: [0.2, 0.25, 0.3]
  - shape: capsule
    a: [0.2, 0.5, 0]
    b: [0.45, 0.35, 0.1]
    radius: 0.05
  - shape: sphere
    pos: [0.5, 0.5, 0.2]
    radius: 0.03
    k: 0
    snap: {gap: 0.01}
`
	f := compileSnapSrc(t, src, 0)
	target := compileSnapSrc(t, src[:strings.Index(src, "  - shape: sphere")], 0)
	p := f.Prims[2].Pos
	for _, q := range [][3]float64{p, {-p[0], p[1], p[2]}} {
		if d := target.SDF(q[0], q[1], q[2]); math.Abs(d-0.01) > 1e-6 {
			t.Errorf("%v is %.9f m from the target, want 0.01", q, d)
		}
	}
	rng := rand.New(rand.NewPCG(7, 11))
	for range 2000 {
		x, y, z := rng.Float64()*1.2-0.6, rng.Float64(), rng.Float64()*0.8-0.4
		if a, b := f.SDF(x, y, z), f.SDF(-x, y, z); a != b {
			t.Fatalf("SDF(%v, %v, %v) = %v but its reflection gives %v", x, y, z, a, b)
		}
	}
	mesh, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	var sx float64
	for _, v := range mesh.Positions {
		sx += float64(v.X)
	}
	if c := sx / float64(len(mesh.Positions)); math.Abs(c) > 1e-4 {
		t.Errorf("the mesh's mean x is %v, not on the mirror plane", c)
	}
}

// TestSculptSnapIndependentOfResolution checks that the snapped positions and the compiled primitives are identical at every resolution.
func TestSculptSnapIndependentOfResolution(t *testing.T) {
	var first *sceneclothedit2.SculptField
	for _, res := range []int{12, 48, 200} {
		f := compileSnapSrc(t, snapTubeSrc, res)
		if first == nil {
			first = f
			continue
		}
		if !reflect.DeepEqual(f.Snaps(), first.Snaps()) {
			t.Errorf("resolution %d snaps %+v, resolution 12 %+v", res, f.Snaps(), first.Snaps())
		}
		if !reflect.DeepEqual(f.Prims[2].Tube, first.Prims[2].Tube) {
			t.Errorf("resolution %d compiled a different tube", res)
		}
	}
}

// TestSculptSnapMergeKeys checks that a snap resolves YAML merge keys as yaml.v3 does elsewhere in the file: its own keys override the merged ones, and an earlier mapping of a merged sequence overrides a later one.
func TestSculptSnapMergeKeys(t *testing.T) {
	const src = `version: 1
resolution: 24
primitives:
  - shape: sphere
    pos: [0, 0, 0]
    radius: 0.5
  - shape: sphere
    pos: [1, 0, 0]
    radius: 0.01
    k: 0
    snap: &s {gap: 0.3, dir: [-1, 0, 0]}
  - shape: sphere
    pos: [0, 1, 0]
    radius: 0.01
    k: 0
    snap: {<<: *s, dir: [0, -1, 0]}
  - shape: sphere
    pos: [0, 0, 0.6]
    radius: 0.01
    k: 0
    snap: {<<: [{gap: 0.2}, {gap: 0.9, dir: [0, 0, 1], mode: outside}]}
`
	f := compileSnapSrc(t, src, 0)
	for i, want := range map[int][3]float64{1: {0.8, 0, 0}, 2: {0, 0.8, 0}, 3: {0, 0, 0.7}} {
		if d := scenesculpt.Dist3(f.Prims[i].Pos, want); d > 1e-6 {
			t.Errorf("primitives[%d] snapped to %v, want %v", i, f.Prims[i].Pos, want)
		}
	}
}
