package sceneparams

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenesubway"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// bandLimb is a bent, tapering arm on a bone chain with a band round it, and a belly across the mirror plane with a belt.
const bandLimb = `version: 1
mirror: x
bones:
- {name: Spine, head: [0, 0, 0], tail: [0, .3, 0]}
- {name: Upper.L, head: [.15, .3, 0], tail: [.35, .2, 0], parent: Spine}
- {name: Lower.L, head: [.35, .2, 0], tail: [.5, 0, .1], parent: Upper.L}
- {name: Upper.R, head: [-.15, .3, 0], tail: [-.35, .2, 0], parent: Spine}
- {name: Lower.R, head: [-.35, .2, 0], tail: [-.5, 0, .1], parent: Upper.R}
groups: [{name: straps, surface: separate, shells: member}]
primitives:
- {name: belly, shape: ellipsoid, bone: Spine, mirror: false, pos: [0, .1, 0], radii: [.12, .2, .08]}
- {name: arm, shape: tube, bones: [[0, Upper.L], [1, Lower.L]], points: [{pos: [.1, .3, 0], radius: .06}, {pos: [.35, .2, 0], radius: .045}, {pos: [.5, 0, .1], radius: .03}]}
- {name: belt, group: straps, shape: band, on: belly, pos: [0, .05, 0], width: .04, thickness: .01}
- {name: cuff, group: straps, shape: band, on: arm, pos: [.35, .2, 0], rot: [0, 0, -2.2], width: .04, thickness: .006}
`

func primNamed(t *testing.T, f *sceneclothedit2.SculptField, name string) *scenesculpt.CompiledPrim {
	t.Helper()
	for i := range f.Prims {
		if f.Names[f.Srcs[i]] == name {
			return &f.Prims[i]
		}
	}
	t.Fatalf("no primitive is named %s", name)
	return nil
}

func TestSculptBandHugsABentTube(t *testing.T) {
	f := compileSculptYAML(t, bandLimb)
	arm, cuff := primNamed(t, f, "arm"), primNamed(t, f, "cuff")
	if cuff.MirrorAxis == "" {
		t.Error("the cuff of a mirrored arm is not mirrored")
	}
	if primNamed(t, f, "belt").MirrorAxis != "" {
		t.Error("the belt round a body across the mirror plane is mirrored, so it is made twice")
	}
	// The outer face of the cuff stands its thickness off the arm all round, measured to points over the whole arm.
	n := [3]float64{cuff.Rot[0][1], cuff.Rot[1][1], cuff.Rot[2][1]}
	u := scenesculpt.Unit3([3]float64{-n[1], n[0], 0})
	v := [3]float64{n[1]*u[2] - n[2]*u[1], n[2]*u[0] - n[0]*u[2], n[0]*u[1] - n[1]*u[0]}
	at := func(r, a float64) [3]float64 {
		s, c := math.Sincos(a)
		var p [3]float64
		for k := range 3 {
			p[k] = cuff.Pos[k] + r*(c*u[k]+s*v[k])
		}
		return p
	}
	edge := func(cp *scenesculpt.CompiledPrim, a float64) float64 {
		lo, hi := 0.0, .2
		for range 50 {
			mid := (lo + hi) / 2
			if p := at(mid, a); scenesculpt.EvalPrim(cp, p[0], p[1], p[2]) < 0 {
				lo = mid
			} else {
				hi = mid
			}
		}
		return lo
	}
	// How far p is from the arm: the smallest ball about it that reaches in, over directions spread evenly.
	off := func(p [3]float64) float64 {
		lo, hi := 0.0, .05
		for range 24 {
			r, in := (lo+hi)/2, false
			for i := 0; i < 3000 && !in; i++ {
				z := 1 - (2*float64(i)+1)/3000
				s, c := math.Sincos(float64(i) * 2.399963)
				w := math.Sqrt(1 - z*z)
				in = scenesculpt.EvalPrim(arm, p[0]+r*w*c, p[1]+r*w*s, p[2]+r*z) <= 0
			}
			if in {
				hi = r
			} else {
				lo = r
			}
		}
		return hi
	}
	for k := range 32 {
		a := 2 * math.Pi * float64(k) / 32
		if got := off(at(edge(cuff, a), a)); math.Abs(got/.006-1) > .05 {
			t.Errorf("at %d of 32 the cuff stands %.5f off the arm, want .006 within 5 %%", k, got)
		}
	}
}

func TestSculptBandMovesWithItsBody(t *testing.T) {
	f := compileSculptYAML(t, bandLimb)
	s := scenesubway.NewSculptWeightScratch(f)
	weights := func(p [3]float64) map[string]float64 {
		idx, w := f.BoneWeights(p[0], p[1], p[2], s)
		m := map[string]float64{}
		for k, v := range []float32{w.X, w.Y, w.Z, w.W} {
			if v > 0 {
				m[f.Bones[idx[k]].Name] += float64(v)
			}
		}
		return m
	}
	if w := weights([3]float64{0, .05, .09}); w["Spine"] < .95 {
		t.Errorf("the belt follows %v, want the belly's bone", w)
	}
	// Either side of the elbow the cuff follows the arm's own mix of bones, and its reflection the other arm's.
	for _, p := range [][3]float64{{.37, .248, 0}, {.39, .234, 0}} {
		l, r := weights(p), weights([3]float64{-p[0], p[1], p[2]})
		if l["Upper.L"] == 0 || l["Lower.L"] == 0 || l["Spine"] > .05 {
			t.Errorf("the cuff at %v follows %v, want both bones of the arm", p, l)
		}
		if math.Abs(l["Upper.L"]-r["Upper.R"]) > .01 || math.Abs(l["Lower.L"]-r["Lower.R"]) > .01 {
			t.Errorf("the cuff follows %v, its reflection %v", l, r)
		}
	}
}

func TestSculptBandMeshIsClosed(t *testing.T) {
	// A peanut: the belt dips into its waist. A beard on a head, and one that hangs over the chest of a whole body.
	f := compileSculptYAML(t, `version: 1
resolution: 96
groups: [{name: straps, surface: separate}, {name: body, k: .01}]
primitives:
- {group: body, shape: sphere, pos: [.07, 0, 0], radius: .08}
- {group: body, shape: sphere, pos: [-.07, 0, 0], radius: .08}
- {group: straps, shape: band, on: body, width: .04, thickness: .012}
- {group: straps, shape: band, on: body, pos: [.07, 0, 0], rot: [0, 0, 1.2], width: .03, thickness: .008, roll: .004, around: [-1, 2]}
`)
	g := compileSculptYAML(t, `version: 1
resolution: 96
mirror: x
groups: [{name: head, surface: separate}, {name: body, surface: separate, k: .02}]
primitives:
- {name: head, shape: ellipsoid, mirror: false, pos: [0, .7, -.011], radii: [.13, .175, .109]}
- {group: head, shape: beard, on: head, line: [[.125, .65, -.04], [.115, .63, .015], [.075, .614, .075], [0, .612, .1]], tips: [[0, .45, .108]], thickness: .014}
- {name: all, group: body, shape: sphere, mirror: false, pos: [1, .7, 0], radius: .1}
- {group: body, shape: capsule, mirror: false, a: [1, .6, 0], b: [1, .2, 0], radius: .12}
- {group: body, shape: beard, mirror: false, on: body, line: [[1.09, .7, 0], [1.07, .66, .05], [1, .65, .09], [.93, .66, .05], [.91, .7, 0]], tips: [[1.05, .45, .18], [.95, .45, .18]], thickness: .012}
`)
	f.Shells = append(f.Shells, g.Shells...)
	for _, sh := range f.Shells {
		m, _, err := sh.Field.Polygonize()
		if err != nil {
			t.Fatal(err)
		}
		edges := map[[2]uint32]int{}
		for k := 0; k+2 < len(m.Indices); k += 3 {
			for c := range 3 {
				a, b := m.Indices[k+c], m.Indices[k+(c+1)%3]
				edges[[2]uint32{a, b}]++
				edges[[2]uint32{b, a}]--
			}
		}
		open := 0
		for _, n := range edges {
			if n != 0 {
				open++
			}
		}
		if len(m.Indices) == 0 || open > 0 {
			t.Errorf("the band's mesh has %d triangles and %d open edges", len(m.Indices)/3, open)
		}
	}
}

func TestSculptSnapAlign(t *testing.T) {
	f := compileSculptYAML(t, `version: 1
groups: [{name: cap, surface: separate}]
primitives:
- {shape: sphere, radius: .01}
- {group: cap, shape: sphere, pos: [0, 1, 0], radius: .3}
- {name: spot, group: cap, shape: ellipsoid, radii: [.05, .01, .05], k: 0, snap: {to: cap, align: true}, repeat: {at: [[.4, 1, 0], [0, 1.1, .4, .5], [0, .6, 0], [-.2, 1.2, -.2]]}}
- {name: buckle, shape: torus, pos: [.4, 1, .1], radius: .03, tubeRadius: .005, snap: {to: cap, align: true}}
- {name: badge, shape: panel, pos: [0, 1, .5], thickness: .004, outline: [[-.02, -.02], [.02, -.02], [0, .03]], snap: {to: cap, align: true}}
- {name: thorn, shape: capsule, a: [-.3, 1.2, 0], b: [-.3, 1.3, 0], radius: .01, snap: {to: cap, align: true}}
`)
	copies := 0
	for i := range f.Prims {
		cp := &f.Prims[i]
		name := f.Names[f.Srcs[i]]
		if name == "" {
			continue
		}
		p, axis := cp.Pos, 1
		if name == "badge" {
			axis = 2
		}
		up := [3]float64{cp.Rot[0][axis], cp.Rot[1][axis], cp.Rot[2][axis]}
		if name == "thorn" {
			p, up = cp.A, scenesculpt.Unit3([3]float64{cp.B[0] - cp.A[0], cp.B[1] - cp.A[1], cp.B[2] - cp.A[2]})
			if l := scenesculpt.Dist3(cp.A, cp.B); math.Abs(l-.1) > 1e-9 {
				t.Errorf("the thorn is %v long after turning, want .1", l)
			}
		}
		out := scenesculpt.Unit3([3]float64{p[0], p[1] - 1, p[2]})
		if dot := up[0]*out[0] + up[1]*out[1] + up[2]*out[2]; dot < .999 {
			t.Errorf("%s at %v points along %v, want out along %v", name, p, up, out)
		}
		if name == "spot" {
			if copies++; copies == 2 && math.Abs(cp.Radii[0]-.025) > 1e-9 {
				t.Errorf("the second spot is %v across, want half of the first", cp.Radii[0])
			}
		}
	}
	if copies != 4 {
		t.Errorf("repeat.at made %d copies, want 4", copies)
	}
}

func TestSculptBandErrors(t *testing.T) {
	const head = "version: 1\ngroups: [{name: bent, deform: [{type: twist, angle: 1}]}]\nprimitives:\n- {name: ball, shape: sphere, radius: .1}\n- {name: in, group: bent, shape: sphere, radius: .1}\n"
	for _, c := range []struct{ prim, want string }{
		{"{shape: band, width: .02, thickness: .01}", "needs the body it lies on"},
		{"{shape: band, on: bal, width: .02, thickness: .01}", `no primitive or group is named "bal"`},
		{"{shape: band, on: ball, thickness: .01}", "needs a width"},
		{"{shape: band, on: ball, width: .02}", "needs a positive thickness"},
		{"{shape: band, on: ball, width: .02, thickness: .01, pos: [0, .5, 0]}", "does not pass through the body"},
		{"{shape: band, on: ball, width: .02, thickness: .01, around: [2, 1]}", "from a first angle to a larger one"},
		{"{shape: band, on: ball, op: subtract, width: .02, thickness: .01}", "not a subtract"},
		{"{shape: band, on: ball, width: .02, thickness: .01, radius: .1}", "a band takes no radius"},
		{"{shape: band, on: in, width: .02, thickness: .01}", "has a deform"},
		{"{shape: sphere, radius: .1, on: ball}", "only a band, a beard, a layer, an eye, a garment, feathers or crystals has on, not a sphere"},
		{"{shape: box, size: [1, 1, 1], width: .1}", "only a tube has width"},
		{"{shape: beard, on: ball, thickness: .01, tips: [[0, -.3, .1]]}", "line needs at least 3 points"},
		{"{shape: beard, on: ball, thickness: .01, line: [[.09, 0, 0], [.05, 0, .09], [0, 0, .1]]}", "needs a tip"},
		{"{shape: beard, on: ball, thickness: .01, line: [[.09, 0, 0], [0, 0, .1], [-.09, 0, 0]], tips: [[0, -.3, .1]], tufts: 1}", "between 3 and 64"},
		{"{shape: sphere, radius: .1, trim: {stitch: {}}}", "has an edge to trim"},
		{"{shape: band, on: ball, width: .02, thickness: .01, trim: {stitch: {length: -1}}}", "must be positive"},
		{"{shape: tube, points: [{pos: [0, 0, 0], radius: .1}, {pos: [0, 1, 0], radius: .1}], snap: {align: true}}", "align turns a whole primitive"},
		{"{shape: sphere, radius: .1, repeat: {at: [[0, 0]]}}", "3 or 4 numbers"},
		{"{shape: sphere, radius: .1, repeat: {count: 3, at: [[0, 0, 0]]}}", "at lists 1 places"},
	} {
		if got := compileSculptErr(t, head+"- "+c.prim+"\n"); !strings.Contains(got, c.want) {
			t.Errorf("%s:\n got %q\nwant %q", c.prim, got, c.want)
		}
	}
}

func TestSculptStitchKeysAndMaps(t *testing.T) {
	f := compileSculptYAML(t, `version: 1
primitives:
- {name: ball, shape: sphere, radius: .1, color: '#335533'}
- {name: belt, shape: band, on: ball, width: .04, thickness: .01, color: '#553311', trim: {stitch: {length: .01, color: '#ffffff'}}}
- {name: hem, shape: band, on: ball, pos: [0, .06, 0], width: .02, thickness: .01, trim: {width: .003, color: '#ff0000'}}
`)
	if !f.HasLooks() {
		t.Error("a stitched belt bakes no maps")
	}
	st := primNamed(t, f, "belt").Trim.Stitch
	if st == nil || st.Length != .01 || st.Width <= 0 || st.Inset <= st.Width/2 {
		t.Errorf("the stitch is %+v, want .01 long with the rest from the belt's width", st)
	}
	if d := f.LookDensity(); d < 2/st.Width {
		t.Errorf("the maps get %.0f texels a metre, too few for a thread %.4f wide", d, st.Width)
	}
	hem := primNamed(t, f, "hem")
	if d, _ := hem.EdgeDepth(.1*.6, .0685, .1*.6); hem.Trim.Share(d) < .99 {
		t.Errorf("no stripe %.4f in from the hem's edge", d)
	}
}

// TestSculptStiffBand warns of a cuff that a bone of its own holds straight over an elbow, and of none without a bone or on a belly of that one bone.
func TestSculptStiffBand(t *testing.T) {
	for _, c := range []struct {
		band, as string
		want     bool
	}{
		{"pos: [.35, .2, 0], rot: [0, 0, -2.2], width: .04", "pos: [.35, .2, 0], rot: [0, 0, -2.2], width: .12, bone: Upper.L", true},
		{"pos: [.35, .2, 0], rot: [0, 0, -2.2], width: .04", "pos: [.35, .2, 0], rot: [0, 0, -2.2], width: .12", false},
		{"pos: [0, .05, 0], width: .04", "pos: [0, .05, 0], width: .04, bone: Spine", false},
	} {
		src := strings.Replace(bandLimb, c.band, c.as, 1)
		found := false
		for _, d := range sceneclothedit2.SculptNoteDiagnostics("arm.sculpt.yaml", []byte(src), compileSculptYAML(t, src)) {
			if d.Code == diag.CodeSculptBandBone {
				found = true
				if line := strings.Count(src[:strings.Index(src, c.as)], "\n") + 1; d.Severity != diag.Warning || d.Line != line {
					t.Errorf("the band {%s} gets a %s on line %d, want a warning on %d", c.as, d.Severity, d.Line, line)
				}
			}
		}
		if found != c.want {
			t.Errorf("the band {%s} is warned of %v, want %v", c.as, found, c.want)
		}
	}
}

// TestSculptBoxRound tells the size outside of a box its round makes more than a tenth larger, and keeps quiet about a slight bevel.
func TestSculptBoxRound(t *testing.T) {
	for round, want := range map[string]string{".02": "0.34 x 0.14 x 0.24 m", ".004": ""} {
		src := "version: 1\nprimitives:\n- {shape: box, size: [.3, .1, .2], round: " + round + "}\n"
		ds := sceneclothedit2.SculptRoundDiagnostics("b.sculpt.yaml", []byte(src), compileSculptYAML(t, src))
		switch {
		case want == "" && len(ds) > 0, want != "" && len(ds) != 1:
			t.Errorf("round %s: %+v", round, ds)
		case want != "" && (ds[0].Severity != diag.Info || ds[0].Line != 3 || !strings.Contains(ds[0].Message, want)):
			t.Errorf("round %s: %+v, want %s", round, ds[0], want)
		}
	}
}
