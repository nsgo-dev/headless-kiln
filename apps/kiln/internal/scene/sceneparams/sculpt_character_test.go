package sceneparams

import (
	"math"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenestable"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenesubway"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// compileSculptYAML parses and compiles a sculpt written in YAML, failing the test on any problem.
func compileSculptYAML(t *testing.T, src string) *sceneclothedit2.SculptField {
	t.Helper()
	doc, ds := ParseSculpt("t.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatalf("parse: %v", ds)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	return f
}

// compileSculptErr compiles src and returns its error message, "" when it compiles.
func compileSculptErr(t *testing.T, src string) string {
	t.Helper()
	doc, ds := ParseSculpt("t.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		return ds[0].Message
	}
	if _, err := sceneclothedit2.CompileSculpt(doc, 0); err != nil {
		return err.Error()
	}
	return ""
}

// checkLipschitz samples f's distance in pairs of points about 2 mm apart throughout its box and fails when it changes faster than limit per metre anywhere, which brick pruning and sphere tracing rely on.
func checkLipschitz(t *testing.T, f *sceneclothedit2.SculptField, limit float64) {
	t.Helper()
	if worst := lipschitz(f); worst > limit {
		t.Errorf("the distance changes by %.3f per metre, more than %v", worst, limit)
	}
}

// lipschitz returns the steepest change of f's distance found between nearby pairs of points sampled in its box.
func lipschitz(f *sceneclothedit2.SculptField) float64 {
	rng := rand.New(rand.NewPCG(3, 5))
	lo, hi := f.MinB, [3]float64{f.MinB[0] + f.InternalVoxel*float64(f.Nx), f.MinB[1] + f.InternalVoxel*float64(f.Ny), f.MinB[2] + f.InternalVoxel*float64(f.Nz)}
	worst := 0.0
	for range 20000 {
		var p, q [3]float64
		for c := range 3 {
			p[c] = lo[c] + (hi[c]-lo[c])*rng.Float64()
			q[c] = p[c] + (rng.Float64()-0.5)*0.004
		}
		d := scenesculpt.Dist3(p, q)
		if d < 1e-6 {
			continue
		}
		worst = math.Max(worst, math.Abs(f.SDF(p[0], p[1], p[2])-f.SDF(q[0], q[1], q[2]))/d)
	}
	return worst
}

func meshBounds(m render3d.Mesh) (lo, hi [3]float64) {
	lo = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi = [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, v := range m.Positions {
		for c, x := range []float32{v.X, v.Y, v.Z} {
			lo[c], hi[c] = math.Min(lo[c], float64(x)), math.Max(hi[c], float64(x))
		}
	}
	return lo, hi
}

const jitterSculpt = `version: 1
seed: %SEED%
primitives:
  - {shape: sphere, radius: 0.05}
  - shape: capsule
    a: [0.1, 0, 0]
    b: [0.1, 0.1, 0]
    radius: 0.01
    repeat: {count: %COUNT%, offset: [0, 0, 0.3], jitter: {offset: [0.01, 0.02, 0.01], rot: [0.2, 0, 0.2], scale: 0.2, length: 0.3, seed: 4}}
`

func jitterDoc(seed, count string) string {
	return strings.NewReplacer("%SEED%", seed, "%COUNT%", count).Replace(jitterSculpt)
}

// TestSculptRepeatJitterDeterministic checks a repeat's jitter: the same file gives the same copies, each copy keeps its variation whatever the count of copies after it, the variation stays within its amounts, and another seed moves them.
func TestSculptRepeatJitterDeterministic(t *testing.T) {
	a := compileSculptYAML(t, jitterDoc("1", "4"))
	b := compileSculptYAML(t, jitterDoc("1", "4"))
	for i := range a.Prims {
		if a.Prims[i].A != b.Prims[i].A || a.Prims[i].B != b.Prims[i].B || a.Prims[i].R1 != b.Prims[i].R1 {
			t.Fatalf("copy %d differs between two compiles of one file", i)
		}
	}
	plain := compileSculptYAML(t, strings.Replace(jitterDoc("1", "4"), ", jitter: {offset: [0.01, 0.02, 0.01], rot: [0.2, 0, 0.2], scale: 0.2, length: 0.3, seed: 4}", "", 1))
	moved := false
	for i := 1; i < len(a.Prims); i++ {
		ja, pa := a.Prims[i], plain.Prims[i]
		// The capsule's start moves by the offset and by the scale and rotation about its midpoint, which reach at most 0.06 m of its 0.1 m length.
		if d := scenesculpt.Dist3(ja.A, pa.A); d > 0.08 {
			t.Errorf("copy %d moved %.3f m, more than its jitter allows", i-1, d)
		}
		if ja.R1 < 0.008-1e-12 || ja.R1 > 0.012+1e-12 {
			t.Errorf("copy %d radius %v outside the 20%% scale jitter of 0.01", i-1, ja.R1)
		}
		if l, l0 := scenesculpt.Dist3(ja.A, ja.B), scenesculpt.Dist3(pa.A, pa.B); l < l0*0.8*0.7-1e-9 || l > l0*1.2*1.3+1e-9 {
			t.Errorf("copy %d length %v outside the jittered range of %v", i-1, l, l0)
		}
		moved = moved || scenesculpt.Dist3(ja.A, pa.A) > 1e-4
	}
	if !moved {
		t.Error("the jitter moved no copy")
	}
	// Copy j hashes its own index: with an offset of zero length its place does not depend on how many copies follow it.
	fixed := func(count string) *sceneclothedit2.SculptField {
		return compileSculptYAML(t, strings.Replace(jitterDoc("1", count), "offset: [0, 0, 0.3], ", "", 1))
	}
	four, eight := fixed("4"), fixed("8")
	for i := 1; i < len(four.Prims); i++ {
		if four.Prims[i].A != eight.Prims[i].A {
			t.Errorf("copy %d moves when the repeat makes more copies", i-1)
		}
	}
	other := compileSculptYAML(t, jitterDoc("2", "4"))
	if other.Prims[2].A == a.Prims[2].A {
		t.Error("another document seed gives the same jitter")
	}
	if msg := compileSculptErr(t, strings.Replace(jitterDoc("1", "4"), "shape: capsule", "shape: ellipsoid\n    radii: [0.01, 0.01, 0.01]", 1)); !strings.Contains(msg, "length") {
		t.Errorf("a length jitter on an ellipsoid compiles (%q)", msg)
	}
}

const strandsSculpt = `version: 1
resolution: 64
primitives:
  - {shape: sphere, pos: [0, 0.1, 0], radius: 0.1}
  - shape: tube
    radius: [[0, 0.004], [1, 0.001]]
    width: 0.006
    gradient: [[0, '#202040'], [1, '#c0d0ff']]
    strands:
      count: 32
      clumps: %CLUMPS%
      clump: %CLUMP%
      seed: 2
      guides:
        - [[-0.1, 0.2, 0], [-0.12, 0.1, 0], [-0.12, -0.05, 0]]
        - [[0, 0.21, 0], [0, 0.14, 0.1], [0, 0.0, 0.12]]
        - [[0.1, 0.2, 0], [0.12, 0.1, 0], [0.12, -0.05, 0]]
`

// tipSpread is the mean distance of the strands' tips from their nearest neighbour's tip.
func tipSpread(f *sceneclothedit2.SculptField) float64 {
	var tips [][3]float64
	for i := 1; i < len(f.Prims); i++ {
		s := f.Prims[i].Tube.Segs
		tips = append(tips, s[len(s)-1].B)
	}
	sum := 0.0
	for i, p := range tips {
		best := math.Inf(1)
		for j, q := range tips {
			if i != j {
				best = math.Min(best, scenesculpt.Dist3(p, q))
			}
		}
		sum += best
	}
	return sum / float64(len(tips))
}

// TestSculptStrands checks a tube's strands: one tube per strand rooted on the guides' sheet, clumping pulls tips together into locks while the roots stay where the guides put them, and the gradient colours roots and tips.
func TestSculptStrands(t *testing.T) {
	src := func(clumps, clump string) string {
		return strings.NewReplacer("%CLUMPS%", clumps, "%CLUMP%", clump).Replace(strandsSculpt)
	}
	loose := compileSculptYAML(t, src("0", "0"))
	tight := compileSculptYAML(t, src("4", "0.9"))
	for _, f := range []*sceneclothedit2.SculptField{loose, tight} {
		if got := len(f.Prims) - 1; got != 32 {
			t.Fatalf("%d strands, want 32", got)
		}
		if p := f.Paths[5]; p != "primitives[1]#4" {
			t.Errorf("strand 4 is named %q", p)
		}
	}
	// Strand 0 lies on the first guide, its root at the guide's root.
	if r := loose.Prims[1].Tube.Segs[0].A; scenesculpt.Dist3(r, [3]float64{-0.1, 0.2, 0}) > 1e-9 {
		t.Errorf("strand 0 starts at %v, want the first guide's root", r)
	}
	for i := 1; i < len(loose.Prims); i++ {
		if d := scenesculpt.Dist3(loose.Prims[i].Tube.Segs[0].A, tight.Prims[i].Tube.Segs[0].A); d > 1e-9 {
			t.Fatalf("clumping moved strand %d's root by %v", i-1, d)
		}
	}
	if l, c := tipSpread(loose), tipSpread(tight); !(c < 0.5*l) {
		t.Errorf("clumped tips are %.4f m apart, loose ones %.4f m: clumping should gather them", c, l)
	}
	root := tight.BlendColorAt(onlyPrim(tight, 1), -0.1, 0.2, 0)
	tip := tight.Prims[1].Tube.Segs[len(tight.Prims[1].Tube.Segs)-1].B
	tipC := tight.BlendColorAt(onlyPrim(tight, 1), tip[0], tip[1], tip[2])
	if !(root[2] < tipC[2]) {
		t.Errorf("root colour %v is not darker than tip colour %v", root, tipC)
	}
	if m, _, err := tight.Polygonize(); err != nil || len(m.Indices) == 0 {
		t.Fatalf("strands mesh: %v", err)
	}
	if msg := compileSculptErr(t, strings.Replace(src("0", "0"), "count: 32", "count: 32\n      closed: true", 1)); msg != "" {
		t.Errorf("a loop of three guides does not compile: %s", msg)
	}
	if msg := compileSculptErr(t, strings.Replace(src("0", "0"), "    width: 0.006", "    width: 0.006\n    points: [{pos: [0, 0, 0]}, {pos: [0, 1, 0]}]", 1)); !strings.Contains(msg, "guides") {
		t.Errorf("strands with points compile (%q)", msg)
	}
}

// onlyPrim is a weight vector that gives all of f's colour to primitive i.
func onlyPrim(f *sceneclothedit2.SculptField, i int) []float64 {
	w := make([]float64, len(f.Prims))
	w[i] = 1
	return w
}

const frillSculpt = `version: 1
resolution: 128
primitives:
  - shape: tube
    closed: true
    up: [0, 0, 1]
    %GATHER%
    points:
      - {pos: [0, 0, 0.1], radius: 0.002, width: 0.02}
      - {pos: [0.1, 0, 0], radius: 0.002, width: 0.02}
      - {pos: [0, 0, -0.1], radius: 0.002, width: 0.02}
      - {pos: [-0.1, 0, 0], radius: 0.002, width: 0.02}
`

// TestSculptTubeGather checks a gathered frill: its mesh grows past the flat ribbon by no more than the gather's depth and flare, the waves move it by about the depth, its distance stays within 1 per metre, and a closed ribbon refuses a count that would leave a seam.
func TestSculptTubeGather(t *testing.T) {
	flat := compileSculptYAML(t, strings.Replace(frillSculpt, "%GATHER%", "", 1))
	g := compileSculptYAML(t, strings.Replace(frillSculpt, "%GATHER%", "gather: {count: 12, depth: 0.006, flare: 0.004, falloff: 1.5}", 1))
	fm, _, err := flat.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	gm, _, err := g.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	flo, fhi := meshBounds(fm)
	glo, ghi := meshBounds(gm)
	vox := g.InternalVoxel
	for c := range 3 {
		if grow := math.Max(flo[c]-glo[c], ghi[c]-fhi[c]); grow > 0.01+2*vox {
			t.Errorf("axis %d: the frill reaches %.4f m past the flat ribbon, more than its depth and flare", c, grow)
		}
	}
	// The ring's ribbon stands upright, its normal radial: the waves push it in and out by up to the depth plus the flare.
	rad := func(m render3d.Mesh) (lo, hi float64) {
		lo, hi = math.Inf(1), math.Inf(-1)
		for _, v := range m.Positions {
			r := math.Hypot(float64(v.X), float64(v.Z))
			lo, hi = math.Min(lo, r), math.Max(hi, r)
		}
		return lo, hi
	}
	frl, frh := rad(fm)
	grl, grh := rad(gm)
	if spread, flatSpread := grh-grl, frh-frl; spread < flatSpread+0.008 || spread > flatSpread+0.02+2*vox {
		t.Errorf("radial spread %.4f m, flat %.4f m: want the waves' 0.012 m on top", spread, flatSpread)
	}
	checkLipschitz(t, g, 1.02)
	if msg := compileSculptErr(t, strings.Replace(frillSculpt, "%GATHER%", "gather: {count: 12.5, depth: 0.006}", 1)); !strings.Contains(msg, "must meet") {
		t.Errorf("a closed ribbon takes a fractional count (%q)", msg)
	}
}

const panelSculpt = `version: 1
resolution: 160
primitives:
  - shape: panel
    thickness: 0.01
    outline: [[-0.1, -0.05], [0.1, -0.05], [0.1, 0.05], [-0.1, 0.05]]
`

// TestSculptPanel checks a panel keeps its outline: a flat rectangle meshes to its outline and thickness within a voxel, a rounded corner pulls the corner in, a wrapped panel lies on its meridian, the flat panel's distance changes by at most 1 per metre, and the wrapped panel's pruning bound holds, since its distance can overstate the true one.
func TestSculptPanel(t *testing.T) {
	f := compileSculptYAML(t, panelSculpt)
	m, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	lo, hi := meshBounds(m)
	want := [3]float64{0.1, 0.05, 0.005}
	for c := range 3 {
		if math.Abs(hi[c]-want[c]) > f.InternalVoxel || math.Abs(lo[c]+want[c]) > f.InternalVoxel {
			t.Errorf("axis %d spans [%.4f, %.4f], want ±%v within a voxel of %.4f", c, lo[c], hi[c], want[c], f.InternalVoxel)
		}
	}
	checkLipschitz(t, f, 1.001)
	// The outline's corner [0.1, 0.05] rounded by 0.03 leaves the corner point outside.
	r := compileSculptYAML(t, strings.Replace(panelSculpt, "[0.1, 0.05]", "[0.1, 0.05, 0.03]", 1))
	if d := r.SDF(0.098, 0.048, 0); d <= 0 {
		t.Errorf("the rounded corner still holds [0.098, 0.048] (distance %v)", d)
	}
	if d := r.SDF(0.06, 0.02, 0); d >= 0 {
		t.Errorf("the rounded panel lost its inside (distance %v)", d)
	}
	wrapped := compileSculptYAML(t, strings.Replace(panelSculpt, "    thickness: 0.01", "    thickness: 0.01\n    wrap: [[0.1, 0.05], [0.1, -0.05]]\n    aspect: 0.8", 1))
	// u runs around the cylinder of radius 0.1 from +Z, v down from y 0.05: the outline's centre (0, 0) is at the front, y 0.05, depth 0.08.
	if d := wrapped.SDF(0, 0.05, 0.08); d >= 0 {
		t.Errorf("the wrapped panel does not hold the front of its cylinder (distance %v)", d)
	}
	if d := wrapped.SDF(0, 0.05, -0.08); d <= 0 {
		t.Errorf("the wrapped panel reaches round to the back (distance %v)", d)
	}
	wm, _, err := wrapped.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	wlo, whi := meshBounds(wm)
	// The outline spans 0.2 m around a radius of 0.1: ±1 rad, so x reaches 0.1·sin 1.
	if x := 0.1 * math.Sin(1); math.Abs(whi[0]-x) > 2*wrapped.InternalVoxel+0.005 || math.Abs(wlo[0]+x) > 2*wrapped.InternalVoxel+0.005 {
		t.Errorf("wrapped panel spans x [%.4f, %.4f], want ±%.4f", wlo[0], whi[0], x)
	}
	checkPanelInterval(t, wrapped)
	if msg := compileSculptErr(t, strings.Replace(panelSculpt, "thickness: 0.01", "thickness: 0.01\n    radius: 0.1", 1)); !strings.Contains(msg, "radius") {
		t.Errorf("a panel takes a radius (%q)", msg)
	}
}

// checkPanelInterval checks the bound brick pruning takes of f's only primitive, a wrapped panel, at random balls throughout the sculpt's box, the axis included: it never exceeds the distance anywhere in the ball, and it never excludes a point of the sheet, found by placing a dense grid of its outline and keeping the points the field holds.
func checkPanelInterval(t *testing.T, f *sceneclothedit2.SculptField) {
	t.Helper()
	cp := &f.Prims[0]
	pn := cp.Panel
	ulo, uhi, vlo, vhi := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, c := range pn.Poly {
		ulo, uhi, vlo, vhi = math.Min(ulo, c[0]), math.Max(uhi, c[0]), math.Min(vlo, c[1]), math.Max(vhi, c[1])
	}
	const step = 0.002
	var sheet [][3]float64
	for u := ulo; u <= uhi; u += step {
		for v := vlo; v <= vhi; v += step {
			if q := pn.Place(u, v, 0); scenesculpt.EvalPrim(cp, q[0], q[1], q[2]) < 0 {
				sheet = append(sheet, q)
			}
		}
	}
	if len(sheet) == 0 {
		t.Fatal("no point of the sheet is inside its own field")
	}
	rng := rand.New(rand.NewPCG(7, 11))
	lo, hi := f.MinB, [3]float64{f.MinB[0] + f.InternalVoxel*float64(f.Nx), f.MinB[1] + f.InternalVoxel*float64(f.Ny), f.MinB[2] + f.InternalVoxel*float64(f.Nz)}
	for range 3000 {
		var c [3]float64
		for a := range 3 {
			c[a] = lo[a] + (hi[a]-lo[a])*rng.Float64()
		}
		if rng.IntN(4) == 0 {
			// A quarter of the balls sit near the axis, where measuring around it stretches most.
			c[0], c[2] = c[0]*0.1, c[2]*0.1
		}
		r := 0.005 + 0.06*rng.Float64()
		blo, _ := scenesculpt.PrimInterval(cp, c[0], c[1], c[2], r)
		near := math.Inf(1)
		for _, s := range sheet {
			near = math.Min(near, scenesculpt.Dist3(c, s))
		}
		// The grid's points lie within a step of every point of the sheet.
		if near < r-step && blo > 0 {
			t.Fatalf("the bound %.4f at %v radius %.3f excludes the sheet %.4f away", blo, c, r, near)
		}
		for range 8 {
			var q [3]float64
			for {
				for a := range 3 {
					q[a] = (rng.Float64()*2 - 1) * r
				}
				if q[0]*q[0]+q[1]*q[1]+q[2]*q[2] <= r*r {
					break
				}
			}
			q = [3]float64{c[0] + q[0], c[1] + q[1], c[2] + q[2]}
			if d := scenesculpt.EvalPrim(cp, q[0], q[1], q[2]); d < blo {
				t.Fatalf("the bound %.4f at %v radius %.3f exceeds the distance %.4f at %v", blo, c, r, d, q)
			}
		}
	}
}

const flaredPanelSculpt = `version: 1
resolution: 96
primitives:
  - shape: panel
    thickness: 0.01
    wrap: [[0.03, 0], [0.2, -0.05], [0.25, -0.3]]
    outline: [[-0.3, 0], [0.3, 0], [0.3, 0.3], [-0.3, 0.3]]
`

// TestSculptPanelFlaredBound checks the bound of a panel that flares from a narrow ring into a skirt, the case whose distance measured around the axis runs above the true one: behind the axis the sheet's narrow top is closer than the distance says, and the bound must still reach it.
func TestSculptPanelFlaredBound(t *testing.T) {
	f := compileSculptYAML(t, flaredPanelSculpt)
	cp := &f.Prims[0]
	if lo, _ := scenesculpt.PrimInterval(cp, 0.015, -0.12, -0.14, 0.11); lo > 0 {
		t.Errorf("the bound %.4f excludes the sheet's top ring within 0.105 m of (0.015, -0.12, -0.14)", lo)
	}
	checkPanelInterval(t, f)
	m, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	// v runs 0.3 m down the meridian: its first segment, 0.177 m long, to y -0.05, then 0.123 m of the second, to y -0.17.
	lo, hi := meshBounds(m)
	if hi[1] < -0.01 || math.Abs(lo[1]+0.17) > 0.01 {
		t.Errorf("the flared panel spans y [%.3f, %.3f], want about [-0.17, 0]", lo[1], hi[1])
	}
}

// TestSculptTubeChainAndPointColors checks per-point colours and bones along a tube: the surface near each keyed point takes that point's colour and bone, and between them both blend.
func TestSculptTubeChainAndPointColors(t *testing.T) {
	f := compileSculptYAML(t, `version: 1
resolution: 64
bones:
  - {name: a, head: [0, 0, 0], tail: [0, 0.1, 0]}
  - {name: b, parent: a, head: [0, 0.1, 0], tail: [0, 0.2, 0]}
  - {name: c, parent: b, head: [0, 0.2, 0], tail: [0, 0.3, 0]}
primitives:
  - shape: tube
    points:
      - {pos: [0, 0, 0], radius: 0.02, color: '#ff0000', bone: a}
      - {pos: [0, 0.15, 0], radius: 0.02, bone: b}
      - {pos: [0, 0.3, 0], radius: 0.02, color: '#0000ff', bone: c}
`)
	s := scenesubway.NewSculptWeightScratch(f)
	for _, c := range []struct {
		y    float64
		bone uint16
	}{{0.0, 0}, {0.15, 1}, {0.3, 2}} {
		idx, w := f.BoneWeights(0.02, c.y, 0, s)
		if idx[0] != c.bone || w.X < 0.99 {
			t.Errorf("at y %v the strongest bone is %d (%v), want %d alone", c.y, idx[0], w.X, c.bone)
		}
	}
	if idx, w := f.BoneWeights(0.02, 0.075, 0, s); w.X > 0.9 || (idx[0] != 0 && idx[0] != 1) {
		t.Errorf("halfway between a and b the weights are %v on %v, want a blend", w, idx)
	}
	w := onlyPrim(f, 0)
	if c := f.BlendColorAt(w, 0.02, 0, 0); c[0] < 0.99 || c[2] > 0.01 {
		t.Errorf("colour at the first point %v, want red", c)
	}
	if c := f.BlendColorAt(w, 0.02, 0.15, 0); math.Abs(c[0]-c[2]) > 0.05 || c[0] < 0.4 {
		t.Errorf("colour halfway %v, want an even blend", c)
	}
	if !f.ColorsVary() {
		t.Error("a tube with point colours reports one uniform colour")
	}
	if msg := compileSculptErr(t, `version: 1
mirror: x
bones: [{name: a, head: [0.3, 0, 0], tail: [0.3, 1, 0]}]
primitives:
  - {shape: tube, bones: [[0, a]], points: [{pos: [0.1, 0, 0], radius: 0.01}, {pos: [0.1, 1, 0], radius: 0.01}]}
`); !strings.Contains(msg, "mirror") {
		t.Errorf("a mirrored tube takes a chain of bones on one side whose names have no other side (%q)", msg)
	}
}

// TestSculptClosedTubeKeysWrap checks a closed tube's point colours and bones blend from its last keyed point round to its first, as between any other two, instead of holding the last up to a seam at the first point.
func TestSculptClosedTubeKeysWrap(t *testing.T) {
	f := compileSculptYAML(t, `version: 1
resolution: 64
bones:
  - {name: a, head: [0, 0, 0], tail: [0, 0.1, 0]}
  - {name: b, parent: a, head: [0, 0.1, 0], tail: [0, 0.2, 0]}
primitives:
  - shape: tube
    closed: true
    up: [0, 1, 0]
    points:
      - {pos: [0, 0, 0.1], radius: 0.01, color: '#ff0000', bone: a}
      - {pos: [0.1, 0, 0], radius: 0.01, color: '#0000ff', bone: b}
      - {pos: [0, 0, -0.1], radius: 0.01, color: '#ff0000', bone: a}
      - {pos: [-0.1, 0, 0], radius: 0.01, color: '#0000ff', bone: b}
`)
	w := onlyPrim(f, 0)
	s := scenesubway.NewSculptWeightScratch(f)
	// Halfway along the closing span, from the last point at -X to the first at +Z, and halfway along the first span for comparison.
	r := 0.1 / math.Sqrt2
	for _, p := range [][3]float64{{-r, 0, r}, {r, 0, r}} {
		if c := f.BlendColorAt(w, p[0], p[1], p[2]); math.Abs(c[0]-c[2]) > 0.1 || c[0] < 0.3 {
			t.Errorf("colour at %v is %v, want an even blend of red and blue", p, c)
		}
		if _, wt := f.BoneWeights(p[0], p[1], p[2], s); wt.X > 0.75 {
			t.Errorf("weights at %v are %v, want a blend of a and b", p, wt)
		}
	}
}

// TestSculptGatherTaperedWidth checks a gather on a ribbon whose width tapers to 0 keeps its distance within 1 per metre across the ribbon's mid-plane near the tip, where the half-width inside the last sub-segment falls below the one its slope was bounded by.
func TestSculptGatherTaperedWidth(t *testing.T) {
	f := compileSculptYAML(t, `version: 1
resolution: 96
primitives:
  - {shape: tube, from: [0, 0, 0], to: [0.1, 0, 0], up: [0, 1, 0], radius: 0.002, width: [[0, 0.03], [1, 0]], gather: {count: 3, depth: 0.01, flare: 0.005, phase: 1.5708}}
`)
	checkLipschitz(t, f, 1.02)
	// The side vector is cross(+X, +Y) = +Z, so the mid-plane is z = 0; step across it just short of the tip, where the half-width falls below the step and the waves (phase a quarter turn) are at their crest.
	const e = 1e-4
	for x := 0.0995; x < 0.1; x += 0.00002 {
		for _, y := range []float64{-0.004, 0, 0.004} {
			if d := math.Abs(f.SDF(x, y, e) - f.SDF(x, y, -e)); d > 1.02*2*e {
				t.Fatalf("at x %.4f, y %v the distance jumps by %v across the mid-plane", x, y, d)
			}
		}
	}
}

// TestSculptShapesMovePanelsAndStrands checks a shape can turn a panel, and that its move carries a strands tube's guides, so every strand moves with it.
func TestSculptShapesMovePanelsAndStrands(t *testing.T) {
	src := strings.NewReplacer("%CLUMPS%", "0", "%CLUMP%", "0", "  - shape: tube\n", "  - name: bob\n    shape: tube\n").Replace(strandsSculpt) +
		"  - {name: collar, shape: panel, pos: [0, 0.25, 0], thickness: 0.01, outline: [[-0.1, -0.05], [0.1, -0.05], [0.1, 0.05], [-0.1, 0.05]]}\n" +
		"shapes:\n  - {name: windy, primitives: {bob: {move: [0.02, 0, 0]}, collar: {rot: [0, 0.2, 0]}}}\n"
	doc, ds := ParseSculpt("shapes.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	shapes, err := scenestable.CompileSculptShapes(doc, 0, f)
	if err != nil {
		t.Fatal(err)
	}
	sf := shapes[0]
	for i := 1; i < len(f.Prims)-1; i++ {
		a, b := f.Prims[i].Tube.Segs[0].A, sf.Field.Prims[i].Tube.Segs[0].A
		if d := scenecore3.Sub3(b, a); math.Abs(d[0]-0.02) > 1e-9 || math.Abs(d[1]) > 1e-9 || math.Abs(d[2]) > 1e-9 {
			t.Fatalf("strand %d's root moved by %v, want [0.02, 0, 0]", i-1, d)
		}
	}
	if m := sf.Moves[len(f.Prims)-1]; m == nil || m.Rot == scenecore3.Identity3 {
		t.Errorf("the shape does not turn the panel (%v)", m)
	}
}

// TestAnimeFigureExampleCompiles compiles examples/sculpt/anime-figure.sculpt.yaml, the showcase of locks, conformed panels and gathered tiers, without meshing it: its 54 locks expand into their own primitives and, with the ahoge and the bow's tails, are the only tubes in a group without a gather, and the collar, sash and boot cuffs lay themselves on the body.
func TestAnimeFigureExampleCompiles(t *testing.T) {
	src, err := os.ReadFile("../../../examples/sculpt/anime-figure.sculpt.yaml")
	if err != nil {
		t.Fatal(err)
	}
	f := compileSculptYAML(t, string(src))
	strands, panels, conformed, gathers := 0, 0, 0, 0
	for i := range f.Prims {
		p := &f.Prims[i]
		switch {
		case p.Panel != nil:
			panels++
			if p.Panel.Body != nil {
				conformed++
			}
		case p.Tube != nil && p.Tube.Gather != nil:
			gathers++
		case p.Tube != nil && p.Group >= 0:
			strands++
		}
	}
	if strands != 54+2 || panels != 4 || conformed != 3 || gathers != 5 {
		t.Errorf("got %d locks and tails, %d panels (%d conformed) and %d gathered tubes, want 56, 4 (3) and 5", strands, panels, conformed, gathers)
	}
}
