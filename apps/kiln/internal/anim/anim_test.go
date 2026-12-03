package anim

import (
	"math"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/resource"
	"github.com/nsgo-dev/game/pkg/scene3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

const rigScene = "testdata/rig.scene.yaml"

// load loads the rig scene and compiles spec against it, failing on any diagnostic error.
func load(t *testing.T, spec string) (*scene.Scene, *Rig) {
	t.Helper()
	s, err := Parse([]byte(spec), "test.anim.yaml")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	sc, ds, err := scene.Load(rigScene, scene.LoadOptions{})
	if err != nil {
		t.Fatalf("scene.Load: %v %v", err, ds)
	}
	r, ds := Compile(s, sc)
	if diag.HasErrors(ds) {
		t.Fatalf("Compile: %v", ds)
	}
	return sc, r
}

func readFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// lineOf returns the 1-based line of the first line of text containing marker.
func lineOf(t *testing.T, text, marker string) int {
	t.Helper()
	for i, l := range strings.Split(text, "\n") {
		if strings.Contains(l, marker) {
			return i + 1
		}
	}
	t.Fatalf("marker %q not found", marker)
	return 0
}

func TestParseValid(t *testing.T) {
	s, err := Parse([]byte(readFile(t, "testdata/leg.anim.yaml")), "leg.anim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if s.FPS != 12 || s.Frames != 24 || !s.Loop || len(s.Spin) != 3 || len(s.Keys) != 1 || len(s.IK) != 1 {
		t.Fatalf("spec = %+v", s)
	}
	if s.Spin[2].Symmetry != 6 || s.Spin[0].Axis != (Vec3{0, 0, 1}) || s.Spin[0].DegPerSec != -360 {
		t.Errorf("spin = %+v", s.Spin)
	}
	if k := s.Keys[0]; k.Prop != "pos.y" || k.Cycle != 1 || len(k.Keys) != 3 || k.Keys[1].Interp != resource.InterpSineInOut || k.Keys[1].Value != 0.02 {
		t.Errorf("keys = %+v", k)
	}
	ik := s.IK[0]
	if ik.Target.Node != "pedal_foot" || ik.Target.Point != nil || *ik.Pole != (Vec3{0.6, 0.8, 0.1}) {
		t.Errorf("ik = %+v", ik)
	}
	if s.File != "leg.anim.yaml" || s.Data == nil {
		t.Errorf("File/Data not kept")
	}

	pt, err := Parse([]byte("version: 1\nfps: 1\nframes: 1\nik: [{name: a, upper: u, lower: l, end: e, target: [1, 2, 3], pole: [0, 1, 0]}]\n"), "")
	if err != nil {
		t.Fatal(err)
	}
	if p := pt.IK[0].Target; p.Node != "" || p.Point == nil || *p.Point != (Vec3{1, 2, 3}) {
		t.Errorf("point target = %+v", p)
	}
}

func TestParseErrors(t *testing.T) {
	const head = "version: 1\nfps: 12\nframes: 24\n"
	ik := func(fields string) string {
		return head + "ik:\n  - {name: a, upper: u, lower: l, end: e" + fields + "}\n"
	}
	tests := []struct {
		name, data string
		field      string // "" means the document; a field the file does not write is placed on its object's line
		line       int
		problem    string
	}{
		{"unknown top field", head + "fsp: 3\n", "fsp", 4, "unknown field"},
		{"unknown nested field", head + "spin:\n  - node: crank\n    axs: [0, 0, 1]\n", "spin[0].axs", 6, "unknown field"},
		{"unknown key field", head + "keys:\n  - node: a\n    prop: pos.x\n    keys:\n      - {time: 0, value: 0, ease: x}\n", "keys[0].keys[0].ease", 8, "unknown field"},
		{"second document", head + "---\nversion: 1\n", "", 5, "second YAML document"},
		{"empty", "  \n", "", 1, "empty document"},
		{"version", "version: 2\nfps: 12\nframes: 1\n", "version", 1, "unsupported version"},
		{"fps", "version: 1\nfps: 0\nframes: 1\n", "fps", 2, "fps 0"},
		{"frames", "version: 1\nfps: 12\n", "frames", 1, "frames 0"},
		{"fps fraction", "version: 1\nfps: 12.5\nframes: 1\n", "fps", 2, "whole number"},
		{"frames type", "version: 1\nfps: 12\nframes: many\n", "frames", 3, "cannot use"},
		{"symmetry fraction", head + "spin:\n  - {node: c, axis: [0, 0, 1], degPerSec: 1, symmetry: 1.5}\n", "spin[0].symmetry", 5, "whole number"},
		{"axis length", head + "spin:\n  - node: c\n    axis: [0, 1]\n    degPerSec: 1\n", "spin[0].axis", 6, "list of 2 items"},
		{"axis zero", head + "spin:\n  - node: c\n    axis: [0, 0, 0]\n    degPerSec: 1\n", "spin[0].axis", 6, "axis is zero"},
		{"axis type", head + "spin:\n  - node: c\n    axis: [0, a, 1]\n    degPerSec: 1\n", "spin[0].axis[1]", 6, "cannot use"},
		{"spin rate", head + "spin:\n  - node: c\n    axis: [0, 0, 1]\n", "spin[0].degPerSec", 5, "non-zero"},
		{"spin node", head + "spin:\n  - axis: [0, 0, 1]\n    degPerSec: 1\n", "spin[0].node", 5, "no node"},
		{"negative symmetry", head + "spin:\n  - node: c\n    axis: [0, 0, 1]\n    degPerSec: 1\n    symmetry: -2\n", "spin[0].symmetry", 8, "negative"},
		{"negative cycle", head + "keys:\n  - node: a\n    prop: pos.x\n    cycle: -1\n    keys: [{time: 0, value: 0}]\n", "keys[0].cycle", 7, "cycle"},
		{"track prop", head + "keys:\n  - node: a\n    keys: [{time: 0, value: 0}]\n", "keys[0].prop", 5, "no prop"},
		{"ik target map", ik(", target: {x: 1}, pole: [0, 1, 0]"), "ik[0].target", 5, "cannot use a mapping"},
		{"ik target missing", ik(", pole: [0, 1, 0]"), "ik[0].target", 5, "no target"},
		{"ik pole missing", ik(", target: foot"), "ik[0].pole", 5, "no pole"},
		{"ik pole nan", ik(", target: foot, pole: [.nan, 1, 0]"), "ik[0].pole", 5, "not finite"},
		{"ik duplicate name", head + "ik:\n  - {name: a, upper: u, lower: l, end: e, target: f, pole: [0, 1, 0]}\n  - {name: a, upper: u, lower: l, end: e, target: f, pole: [0, 1, 0]}\n", "ik[1].name", 6, "used twice"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(tc.data), "x.anim.yaml")
			e, ok := loaderr.As(err)
			if !ok {
				t.Fatalf("err = %v, want a *loaderr.Error", err)
			}
			if e.File != "x.anim.yaml" {
				t.Errorf("File = %q", e.File)
			}
			if tc.field != "" && e.Field != tc.field {
				t.Errorf("Field = %q, want %q (%v)", e.Field, tc.field, e)
			}
			if e.Line != tc.line || e.Column == 0 && tc.field != "" {
				t.Errorf("Line:Column = %d:%d, want line %d (%v)", e.Line, e.Column, tc.line, e)
			}
			if !strings.Contains(e.Error(), tc.problem) {
				t.Errorf("error %q does not mention %q", e.Error(), tc.problem)
			}
			d, ok := diag.FromLoadErr(err, diag.StageAnim)
			if !ok || d.Code != diag.CodeAnimParse || d.Line != tc.line {
				t.Errorf("diagnostic = %+v", d)
			}
		})
	}
}

func TestTime(t *testing.T) {
	for _, fps := range []int{1, 12, 24, 25, 30, 60} {
		s := &Spec{FPS: fps, Frames: 1}
		for n := 1; n <= 10000; n++ {
			if got, want := s.Time(n), float64(n-1)/float64(fps); got != want {
				t.Fatalf("fps %d: Time(%d) = %v, want %v", fps, n, got, want)
			}
		}
	}
	if s := (&Spec{FPS: 12, Frames: 24}); s.Duration() != 2 || s.Time(1) != 0 {
		t.Errorf("Duration = %v, Time(1) = %v", s.Duration(), s.Time(1))
	}
}

func TestSpin(t *testing.T) {
	_, r := load(t, "version: 1\nfps: 12\nframes: 1\nspin:\n  - {node: crank, axis: [0, 0, 1], degPerSec: 360}\n")
	n := r.nodes[0].node
	rest := r.nodes[0].rest

	r.Pose(0.25)
	want := rest.Rot.Mul(math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math.Pi/2))
	if n.Local.Rot != want {
		t.Errorf("t=0.25: rot %v, want %v", n.Local.Rot, want)
	}
	if v := n.Local.Rot.RotateVec3(math3d.Vec3{X: 1}); !v.ApproxEqual(math3d.Vec3{Y: 1}, 1e-6) {
		t.Errorf("t=0.25 turns x to %v, want +y", v)
	}
	if n.Local.Pos != rest.Pos || n.Local.Scale != rest.Scale {
		t.Errorf("a spin moved or scaled the node")
	}

	// 360*1000.5 = 360180 degrees: the float64 reduction gives exactly 180.
	sp := r.spec.Spin[0]
	if d := sp.DegreesAt(1000.5); d != 180 {
		t.Errorf("DegreesAt(1000.5) = %v, want 180", d)
	}
	r.Pose(1000.5)
	want = rest.Rot.Mul(math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(math.Mod(360*1000.5, 360)*math.Pi/180)))
	if n.Local.Rot != want {
		t.Errorf("t=1000.5: rot %v, want %v", n.Local.Rot, want)
	}
	if v := n.Local.Rot.RotateVec3(math3d.Vec3{X: 1}); !v.ApproxEqual(math3d.Vec3{X: -1}, 1e-6) {
		t.Errorf("t=1000.5 turns x to %v, want -x", v)
	}

	if d := (Spin{DegPerSec: -720, PhaseDeg: 30}).DegreesAt(0.5); d != math.Mod(30-360, 360) {
		t.Errorf("DegreesAt with phase = %v", d)
	}
}

func TestKeys(t *testing.T) {
	_, r := load(t, readFile(t, "testdata/leg.anim.yaml"))
	i := r.index["pelican"]
	n, rest := r.nodes[i].node, r.nodes[i].rest
	tr := r.spec.Keys[0]
	curve := resource.Curve{Keys: tr.Keys}
	for _, tc := range []struct{ t, sample float64 }{
		{0, 0}, {0.25, 0.25}, {0.5, 0.5}, {0.8, 0.8}, {1, 0}, {1.25, 0.25}, {3.75, 0.75}, {-0.25, 0.75},
	} {
		r.Pose(tc.t)
		want := curve.Eval(float32(tc.sample))
		if got := tr.Eval(tc.t); got != want {
			t.Errorf("Eval(%v) = %v, want Curve.Eval(%v) = %v", tc.t, got, tc.sample, want)
		}
		if n.Local.Pos.Y != rest.Pos.Y+want || n.Local.Pos.X != rest.Pos.X || n.Local.Rot != rest.Rot {
			t.Errorf("t=%v: local %+v, want y %v", tc.t, n.Local, rest.Pos.Y+want)
		}
	}
	// Without a cycle the curve holds its last value.
	hold := Track{Keys: []resource.Key{{Time: 0, Value: 1}, {Time: 1, Value: 3}}}
	if hold.Eval(5) != 3 || hold.Eval(0.5) != 2 {
		t.Errorf("hold = %v %v", hold.Eval(5), hold.Eval(0.5))
	}
}

func TestComposition(t *testing.T) {
	_, r := load(t, `version: 1
fps: 12
frames: 1
spin:
  - {node: wheel, axis: [0, 0, 1], degPerSec: 90}
keys:
  - {node: wheel, prop: rot.x, keys: [{time: 0, value: 30}]}
  - {node: wheel, prop: rot.y, keys: [{time: 0, value: -20}]}
  - {node: wheel, prop: pos.x, keys: [{time: 0, value: 0.1}]}
  - {node: wheel, prop: pos.z, keys: [{time: 0, value: -0.2}]}
  - {node: wheel, prop: scale.y, keys: [{time: 0, value: 2}]}
`)
	i := r.index["wheel"]
	n, rest := r.nodes[i].node, r.nodes[i].rest
	if rest.Rot == math3d.QuatIdentity() {
		t.Fatal("the fixture's wheel should have a rest rotation")
	}
	r.Pose(1)
	rad := func(d float64) float32 { return float32(d * math.Pi / 180) }
	keys := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, 0).
		Mul(math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, rad(-20))).
		Mul(math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, rad(30)))
	spin := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, rad(90))
	want := math3d.Transform{
		Pos:   rest.Pos.Add(math3d.Vec3{X: 0.1, Z: -0.2}),
		Rot:   rest.Rot.Mul(keys).Mul(spin),
		Scale: rest.Scale.Mul(math3d.Vec3{X: 1, Y: 2, Z: 1}),
	}
	if n.Local != want {
		t.Errorf("local = %+v\nwant    %+v", n.Local, want)
	}
	// Rest·Keys·Spin is not Rest·Spin·Keys: the order matters and is pinned.
	if other := rest.Rot.Mul(spin).Mul(keys); other.ApproxEqual(n.Local.Rot, 1e-3) {
		t.Errorf("the composition order is not observable in this fixture")
	}
	if got := r.AnimatedBy("wheel"); !slices.Equal(got, []string{BySpin, ByKeys}) {
		t.Errorf("AnimatedBy = %v", got)
	}
	r.Reset()
	if n.Local != rest {
		t.Errorf("Reset left %+v", n.Local)
	}
}

// worldTransforms returns every node's world transform under the scene root, in tree order.
func worldTransforms(sc *scene.Scene) []math3d.Transform {
	var out []math3d.Transform
	sc.World.Root().Walk(func(n *scene3d.Node) bool {
		out = append(out, n.WorldTransform())
		return true
	})
	return out
}

func bitEqual(a, b []math3d.Transform) bool {
	if len(a) != len(b) {
		return false
	}
	bits := func(t math3d.Transform) [10]uint32 {
		f := math.Float32bits
		return [10]uint32{f(t.Pos.X), f(t.Pos.Y), f(t.Pos.Z), f(t.Rot.X), f(t.Rot.Y), f(t.Rot.Z), f(t.Rot.W), f(t.Scale.X), f(t.Scale.Y), f(t.Scale.Z)}
	}
	for i := range a {
		if bits(a[i]) != bits(b[i]) {
			return false
		}
	}
	return true
}

func TestPosePure(t *testing.T) {
	spec := readFile(t, "testdata/leg.anim.yaml")
	sc, r := load(t, spec)
	r.Pose(0.7)
	r.Pose(1.3)
	after := worldTransforms(sc)

	fresh, rf := load(t, spec)
	resFresh := rf.Pose(1.3)
	if !bitEqual(after, worldTransforms(fresh)) {
		t.Error("Pose(1.3) after Pose(0.7) differs from a fresh Pose(1.3)")
	}
	if res := r.Pose(1.3); !slices.Equal(res, resFresh) {
		t.Errorf("IK results differ: %+v vs %+v", res, resFresh)
	}
	r.Pose(5.9)
	r.Pose(1.3)
	if !bitEqual(after, worldTransforms(sc)) {
		t.Error("Pose(1.3) is not repeatable")
	}
}

func TestDocumentOrder(t *testing.T) {
	// The spec names the nodes out of scene order; the rig writes them in scene order.
	_, r := load(t, `version: 1
fps: 12
frames: 1
keys:
  - {node: knee, prop: rot.z, keys: [{time: 0, value: 5}]}
  - {node: pelican, prop: pos.y, keys: [{time: 0, value: 0.1}]}
spin:
  - {node: wheel, axis: [0, 0, 1], degPerSec: 10}
  - {node: crank, axis: [0, 0, 1], degPerSec: 10}
`)
	if got, want := r.Animated(), []string{"crank", "wheel", "pelican", "knee"}; !slices.Equal(got, want) {
		t.Errorf("Animated = %v, want %v", got, want)
	}
}

func TestIKReachesTarget(t *testing.T) {
	sc, r := load(t, readFile(t, "testdata/leg.anim.yaml"))
	obj := sc.Built.Objects
	pole := vec{0.6, 0.8, 0.1}
	firstBend := float32(0)
	for k := range 32 {
		tt := float64(k) / 32 // the crank turns once a second
		res := r.Pose(tt)
		if len(res) != 1 || res[0].Name != "leg" {
			t.Fatalf("results = %+v", res)
		}
		ir := res[0]
		hip, knee, ankle, foot := pos(obj["hip"]), pos(obj["knee"]), pos(obj["ankle"]), pos(obj["pedal_foot"])
		if d := ankle.sub(foot).len(); d > 1e-4 {
			t.Errorf("t=%v: ankle is %.3g from the pedal", tt, d)
		}
		if ir.Clamped || ir.Error > 1e-4 {
			t.Errorf("t=%v: %+v", tt, ir)
		}
		if math.Abs(float64(ir.Dist)-foot.sub(hip).len()) > 1e-5 || math.Abs(float64(ir.Reach)-2*math.Hypot(0.1, 0.38)) > 1e-5 {
			t.Errorf("t=%v: dist %v reach %v", tt, ir.Dist, ir.Reach)
		}
		// The bones keep their lengths.
		if l1, l2 := knee.sub(hip).len(), ankle.sub(knee).len(); math.Abs(l1-math.Hypot(0.1, 0.38)) > 1e-5 || math.Abs(l2-math.Hypot(0.1, 0.38)) > 1e-5 {
			t.Errorf("t=%v: bone lengths %v %v", tt, l1, l2)
		}
		// The knee is on the pole's side of the hip-to-foot line.
		dir := foot.sub(hip).norm()
		if s := reject(knee.sub(hip), dir).dot(reject(pole.sub(hip), dir)); s <= 0 {
			t.Errorf("t=%v: knee is on the far side of the pole (%v)", tt, s)
		}
		if k == 0 {
			firstBend = ir.Bend
		}
		if ir.Bend == 0 || (ir.Bend > 0) != (firstBend > 0) {
			t.Errorf("t=%v: bend %v changed side from %v", tt, ir.Bend, firstBend)
		}
	}
}

func TestIKUnreachable(t *testing.T) {
	sc, r := load(t, "version: 1\nfps: 12\nframes: 1\nik:\n  - {name: far, upper: hip, lower: knee, end: ankle, target: [3, 1, 0.1], pole: [0, 2, 0.1]}\n")
	res := r.Pose(0)[0]
	if !res.Clamped || res.Dist <= res.Reach {
		t.Fatalf("result = %+v, want clamped", res)
	}
	if res.Error > 1e-4 {
		t.Errorf("the end missed the nearest reachable point by %v", res.Error)
	}
	hip, ankle := pos(sc.Built.Objects["hip"]), pos(sc.Built.Objects["ankle"])
	want := hip.add(vec{3, 1, 0.1}.sub(hip).norm().scale(float64(res.Reach)))
	if d := ankle.sub(want).len(); d > 1e-4 {
		t.Errorf("the stretched leg ends %.3g from the point at full reach towards the target", d)
	}
	if math.Abs(float64(res.Bend)) > 1e-3 {
		t.Errorf("a fully stretched leg should be straight, bend %v", res.Bend)
	}
}

func TestCompileDiagnostics(t *testing.T) {
	text := readFile(t, "testdata/bad.anim.yaml")
	s, err := Parse([]byte(text), "bad.anim.yaml")
	if err != nil {
		t.Fatal(err)
	}
	sc, _, err := scene.Load(rigScene, scene.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	r, ds := Compile(s, sc)
	want := []struct {
		code, field, object, marker string
	}{
		{diag.CodeAnimNodeMissing, "spin[0].node", "crnak", "crnak"},
		{diag.CodeAnimDuplicate, "spin[2].node", "wheel", "degPerSec: 720"},
		{diag.CodeAnimBadProp, "keys[0].prop", "pelican", "pos.w"},
		{diag.CodeAnimDuplicate, "keys[2].prop", "pelican", "value: 1}]}"},
		{diag.CodeKeysInvalid, "keys[3].keys[1].time", "pelican", "time: 0.5"},
		{diag.CodeIKChainBroken, "ik[0].lower", "ankle", "name: broken"},
		{diag.CodeIKChainBroken, "ik[0].end", "knee", "name: broken"},
		{diag.CodeIKTargetInChain, "ik[1].target", "ankle", "name: inchain"},
		{diag.CodeScaledJoint, "ik[2].upper", "squashed", "name: scaled"},
	}
	if len(ds) != len(want) {
		for _, d := range ds {
			t.Log(d.String())
		}
		t.Fatalf("got %d diagnostics, want %d", len(ds), len(want))
	}
	for _, w := range want {
		i := slices.IndexFunc(ds, func(d diag.Diagnostic) bool { return d.Code == w.code && d.Field == w.field })
		if i < 0 {
			t.Errorf("no %s on %s", w.code, w.field)
			continue
		}
		d := ds[i]
		if d.Severity != diag.Error || d.Stage != diag.StageAnim || d.File != "bad.anim.yaml" || d.Object != w.object || d.Message == "" || d.Fix == "" {
			t.Errorf("%s: %+v", w.code, d)
		}
		if line := lineOf(t, text, w.marker); d.Line != line || d.Column == 0 {
			t.Errorf("%s on %s at %d:%d, want line %d", w.code, w.field, d.Line, d.Column, line)
		}
	}
	if d := ds[slices.IndexFunc(ds, func(d diag.Diagnostic) bool { return d.Code == diag.CodeAnimNodeMissing })]; !strings.Contains(d.Fix, `"crank"`) {
		t.Errorf("node-missing fix %q does not name the nearest id", d.Fix)
	}
	if !slices.IsSortedFunc(ds, func(a, b diag.Diagnostic) int { return a.Line - b.Line }) {
		t.Error("diagnostics are not sorted")
	}
	// The valid channels still pose: the first wheel spin and the first pos.y track; nothing else.
	if got := r.Animated(); !slices.Equal(got, []string{"wheel", "pelican"}) {
		t.Errorf("Animated = %v", got)
	}
	if res := r.Pose(0.5); len(res) != 0 {
		t.Errorf("broken chains were solved: %+v", res)
	}
}

func TestCompileSkippedAndUnbuilt(t *testing.T) {
	sc, _, err := scene.Load(rigScene, scene.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	sc.Skipped = append(sc.Skipped, "gone")
	s, err := Parse([]byte("version: 1\nfps: 1\nframes: 1\nspin: [{node: gone, axis: [0, 1, 0], degPerSec: 1}]\n"), "a.yaml")
	if err != nil {
		t.Fatal(err)
	}
	_, ds := Compile(s, sc)
	if len(ds) != 1 || ds[0].Code != diag.CodeAnimNodeMissing || !strings.Contains(ds[0].Message, "left out of the build") {
		t.Errorf("diagnostics = %v", ds)
	}
	if r, ds := Compile(s, &scene.Scene{}); r != nil || ds != nil {
		t.Errorf("Compile on an unbuilt scene = %v, %v", r, ds)
	}
}

func TestEditDistance(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		d    int
	}{{"", "", 0}, {"crnak", "crank", 2}, {"knee", "knee", 0}, {"hip", "ship", 1}, {"a", "", 1}} {
		if got := editDistance(tc.a, tc.b); got != tc.d {
			t.Errorf("editDistance(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.d)
		}
	}
	if got := nearest("PEDAL", []string{"crank", "pedal_foot", "pedal"}); got != "pedal" {
		t.Errorf("nearest = %q", got)
	}
}
