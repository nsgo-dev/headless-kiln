package scene

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// addRandomGroups declares up to four blend groups on doc, with mixed ops, ks and colorBlends, puts about half the primitives in them, interleaved in file order, gives some primitives colours and some no mirror, and then makes the result valid: a group's first member is a union, and a group holding the first primitive is a union.
func addRandomGroups(rng *rand.Rand, doc *SculptDoc) {
	u := func(lo, hi float64) float64 { return lo + (hi-lo)*rng.Float64() }
	ops := []string{"union", "union", "subtract", "intersect"}
	n := 1 + rng.IntN(4)
	for g := range n {
		grp := SculptGroup{Name: fmt.Sprintf("g%d", g), Op: ops[rng.IntN(len(ops))]}
		if rng.IntN(3) > 0 {
			grp.K = new(u(0, 0.2))
		}
		if rng.IntN(3) == 0 {
			grp.ColorBlend = new(u(0, 0.1))
		}
		doc.Groups = append(doc.Groups, grp)
	}
	colours := []string{"", "#c03020", "#2050c0"}
	first := make([]int, n)
	for g := range first {
		first[g] = -1
	}
	for i := range doc.Primitives {
		p := &doc.Primitives[i]
		p.Color = colours[rng.IntN(len(colours))]
		if doc.Mirror != "" && rng.IntN(4) == 0 {
			p.Mirror = new(false)
		}
		if rng.IntN(2) == 0 {
			continue
		}
		g := rng.IntN(n)
		p.Group = doc.Groups[g].Name
		if first[g] < 0 {
			first[g] = i
			p.Op = "union"
			if i == 0 {
				doc.Groups[g].Op = "union"
			}
		}
	}
}

// legacySDF is the flat fold SDF computed before blend groups, kept to check that a sculpt without groups gives bit for bit the same field.
func legacySDF(f *SculptField, x, y, z float64) float64 {
	d := 1e9
	for i := range f.prims {
		cp := &f.prims[i]
		dp, _ := f.primDistance(i, x, y, z)
		if i == 0 {
			d = dp
			continue
		}
		switch cp.op {
		case "subtract":
			d = smax(d, -dp, cp.k)
		case "intersect":
			d = smax(d, dp, cp.k)
		default:
			d = smin(d, dp, cp.k)
		}
	}
	return d
}

// legacyBlend is Blend's flat fold before blend groups.
func legacyBlend(f *SculptField, x, y, z, minK float64, w []float64, weights bool) {
	clear(w)
	d := 1e9
	for i := range f.prims {
		cp := &f.prims[i]
		dp, _ := f.primDistance(i, x, y, z)
		if i == 0 {
			d = dp
			w[0] = 1
			continue
		}
		a, b := d, dp
		isMax := cp.op != "union"
		if cp.op == "subtract" {
			b = -dp
		}
		if (weights && cp.weighs) || (!weights && cp.paints) {
			band := cp.cb
			if weights {
				band = cp.k
			}
			band = math.Max(band, minK)
			var own float64
			solidWins := a <= b
			if isMax {
				solidWins = a >= b
			}
			if band <= 1e-6 {
				if (isMax && b > a) || (!isMax && b < a) {
					own = 1
				}
			} else {
				h := math.Max(band-math.Abs(a-b), 0) / band
				m := h * h * 0.5
				own = m
				if !solidWins {
					own = 1 - m
				}
			}
			if own != 0 {
				for j := range i {
					w[j] *= 1 - own
				}
				w[i] = own
			}
		}
		if isMax {
			d = smax(a, b, cp.k)
		} else {
			d = smin(a, b, cp.k)
		}
	}
}

// randomPoint is a point in and around the sculpt's sampled box.
func randomPoint(rng *rand.Rand, f *SculptField) [3]float64 {
	var p [3]float64
	for a := range 3 {
		lo := f.minB[a]
		if a == f.mirAx {
			lo = -float64(f.half) * f.voxel
		}
		span := float64([3]int{f.nx, f.ny, f.nz}[a]) * f.voxel
		p[a] = lo - 0.1*span + 1.2*span*rng.Float64()
	}
	return p
}

// TestSculptGroupsAbsentKeepsFold checks that a sculpt without groups gives bit for bit the field and the colour and bone weights the flat fold gave before groups existed.
func TestSculptGroupsAbsentKeepsFold(t *testing.T) {
	rng := rand.New(rand.NewPCG(21, 8))
	for n := range 60 {
		doc := randomSculptDoc(rng, 32)
		for i := range doc.Primitives {
			doc.Primitives[i].Color = []string{"", "#c03020"}[rng.IntN(2)]
		}
		f, err := CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatalf("sculpt %d: %v", n, err)
		}
		w, want := make([]float64, f.Primitives()), make([]float64, f.Primitives())
		for range 200 {
			p := randomPoint(rng, f)
			if got, old := f.SDF(p[0], p[1], p[2]), legacySDF(f, p[0], p[1], p[2]); got != old {
				t.Fatalf("sculpt %d at %v: SDF %v, the flat fold %v", n, p, got, old)
			}
			for _, weights := range []bool{false, true} {
				minK := 0.0
				if weights {
					minK = 0.03
				}
				f.Blend(p[0], p[1], p[2], minK, w, nil, weights)
				legacyBlend(f, p[0], p[1], p[2], minK, want, weights)
				if !slices.Equal(w, want) {
					t.Fatalf("sculpt %d at %v (weights %v): Blend %v, the flat fold %v", n, p, weights, w, want)
				}
			}
		}
	}
}

// TestSculptOneMemberGroup checks that a primitive alone in a group carrying its op and k is the same field as the primitive carrying them itself, at 10,000 random points, whatever op and k the member has of its own.
func TestSculptOneMemberGroup(t *testing.T) {
	rng := rand.New(rand.NewPCG(4, 40))
	points := 0
	for n := 0; points < 10000; n++ {
		doc := randomSculptDoc(rng, 32)
		i := rng.IntN(len(doc.Primitives))
		p := &doc.Primitives[i]
		k := doc.Smoothness
		if p.K != nil {
			k = *p.K
		}
		doc.Groups = []SculptGroup{{Name: "solo", Op: p.Op, K: new(k)}}
		plain, err := CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatalf("sculpt %d: %v", n, err)
		}
		p.Group, p.Op, p.K = "solo", "union", new(0.5*rng.Float64())
		grouped, err := CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatalf("sculpt %d grouped: %v", n, err)
		}
		for range 100 {
			q := randomPoint(rng, plain)
			a, b := plain.SDF(q[0], q[1], q[2]), grouped.SDF(q[0], q[1], q[2])
			if math.Abs(a-b) > 1e-12 {
				t.Fatalf("sculpt %d, primitive %d (%s) alone in a group: SDF %v at %v, the plain primitive %v", n, i, doc.Groups[0].Op, b, q, a)
			}
			points++
		}
	}
}

// featherSculpt is a body sphere with two overlapping feather ellipsoids on top, folded into a group that blends them into each other over 0.03 m and joins the body over the group k.
func featherSculpt(groupK float64) *SculptDoc {
	return &SculptDoc{Version: SculptVersion, Resolution: 48, Smoothness: 0.05,
		Groups: []SculptGroup{{Name: "feathers", K: new(groupK)}},
		Primitives: []SculptPrimitive{
			{Shape: "sphere", Radius: 0.3},
			{Shape: "ellipsoid", Pos: [3]float64{-0.06, 0.32, 0}, Radii: [3]float64{0.12, 0.04, 0.08}, Group: "feathers"},
			{Shape: "ellipsoid", Pos: [3]float64{0.06, 0.32, 0}, Radii: [3]float64{0.12, 0.04, 0.08}, Group: "feathers", K: new(0.03)},
		}}
}

// TestSculptGroupCrispContact checks the nested fold: with group k 0, the field is exactly min(body, smin(feather1, feather2, 0.03)) everywhere, so the feathers flow into each other softly while the group meets the body with a crisp seam.
func TestSculptGroupCrispContact(t *testing.T) {
	f, err := CompileSculpt(featherSculpt(0), 0)
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(2, 2))
	blended := 0
	for range 5000 {
		// Points about the contact between the body and the feathers.
		p := [3]float64{rng.Float64()*0.4 - 0.2, 0.2 + rng.Float64()*0.2, rng.Float64()*0.2 - 0.1}
		body := evalPrim(&f.prims[0], p[0], p[1], p[2])
		f1, f2 := evalPrim(&f.prims[1], p[0], p[1], p[2]), evalPrim(&f.prims[2], p[0], p[1], p[2])
		g := smin(f1, f2, 0.03)
		if got, want := f.SDF(p[0], p[1], p[2]), math.Min(body, g); got != want {
			t.Fatalf("at %v the field is %v, want min(body %v, feathers %v) = %v", p, got, body, g, want)
		}
		if g < math.Min(f1, f2) {
			blended++
		}
	}
	if blended < 100 {
		t.Errorf("only %d points lay where the feathers blend", blended)
	}
	// Ungrouped, the second feather blends into the body over the same 0.03 m and the first into the body over the 0.05 m smoothness, so the field differs near the contact.
	flat := featherSculpt(0)
	flat.Groups = nil
	for i := range flat.Primitives {
		flat.Primitives[i].Group = ""
	}
	ff, err := CompileSculpt(flat, 0)
	if err != nil {
		t.Fatal(err)
	}
	if a, b := f.SDF(0, 0.29, 0), ff.SDF(0, 0.29, 0); a == b {
		t.Errorf("at the contact the grouped and ungrouped fields agree (%v); the group should keep the seam crisp", a)
	}
}

// TestSculptGroupWeights checks the blend weights over groups: at random points of random grouped sculpts the colour and bone weights are non-negative and sum to 1, and a group bound to one bone hands its whole share, as its field joins the body over max(k, skinBlend), to that bone.
func TestSculptGroupWeights(t *testing.T) {
	rng := rand.New(rand.NewPCG(6, 13))
	for n := range 80 {
		doc := randomSculptDoc(rng, 32)
		addRandomGroups(rng, &doc)
		f, err := CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatalf("sculpt %d: %v", n, err)
		}
		w := make([]float64, f.Primitives())
		for range 200 {
			p := randomPoint(rng, f)
			for _, weights := range []bool{false, true} {
				f.Blend(p[0], p[1], p[2], 0.02, w, nil, weights)
				sum := 0.0
				for i, wi := range w {
					if wi < 0 || math.IsNaN(wi) {
						t.Fatalf("sculpt %d at %v: weight %d is %v", n, p, i, wi)
					}
					sum += wi
				}
				if math.Abs(sum-1) > 1e-9 {
					t.Fatalf("sculpt %d at %v (weights %v): the weights %v sum to %v", n, p, weights, w, sum)
				}
			}
		}
	}

	doc := featherSculpt(0.02)
	doc.Bones = []SculptBone{{Name: "body", Head: [3]float64{0, -0.3, 0}, Tail: [3]float64{0, 0.3, 0}}, {Name: "wing", Parent: "body", Head: [3]float64{0, 0.3, 0}, Tail: [3]float64{0, 0.4, 0}}}
	doc.SkinBlend = new(0.04)
	doc.Primitives[0].Bone = "body"
	doc.Primitives[1].Bone, doc.Primitives[2].Bone = "wing", "wing"
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	s := newSculptWeightScratch(f)
	for range 2000 {
		p := [3]float64{rng.Float64()*0.4 - 0.2, 0.2 + rng.Float64()*0.2, rng.Float64()*0.2 - 0.1}
		body := evalPrim(&f.prims[0], p[0], p[1], p[2])
		g := smin(evalPrim(&f.prims[1], p[0], p[1], p[2]), evalPrim(&f.prims[2], p[0], p[1], p[2]), 0.03)
		own := blendShare(body, g, 0.04, false)
		f.boneWeights(p[0], p[1], p[2], s)
		if math.Abs(s.bone[1]-own) > 1e-12 || math.Abs(s.bone[0]-(1-own)) > 1e-12 {
			t.Fatalf("at %v the bones weigh %v, want body %v and wing %v", p, s.bone, 1-own, own)
		}
	}
}

// TestSculptGroupBoundHolds checks the sparse grid's bound with groups: the field lies within it, folding only the kept primitives gives exactly SDF, and the colour weights over colorBound's keep equal Blend's exactly.
func TestSculptGroupBoundHolds(t *testing.T) {
	rng := rand.New(rand.NewPCG(31, 7))
	pruned, groupsPruned := 0, 0
	for n := range 150 {
		doc := randomSculptDoc(rng, 48)
		addRandomGroups(rng, &doc)
		f, err := CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatalf("sculpt %d: %v", n, err)
		}
		w, full := make([]float64, f.Primitives()), make([]float64, f.Primitives())
		for range 20 {
			c := [3]float64{rng.Float64()*3 - 1.5, rng.Float64()*3 - 1.5, rng.Float64()*3 - 1.5}
			r := []float64{0.002, 0.02, 0.1, 0.5}[rng.IntN(4)]
			var keep, ckeep sculptKeep
			lo, hi := f.bound(c[0], c[1], c[2], r, &keep)
			f.colorBound(c[0], c[1], c[2], r, &ckeep)
			pruned += len(f.prims) - len(keep.prims)
			for gi := range f.groups {
				if len(f.groups[gi].members) > 0 && !slices.Contains(keep.prims, f.groups[gi].members[0]) {
					groupsPruned++
				}
			}
			for range 30 {
				var d [3]float64
				for {
					d = [3]float64{rng.Float64()*2 - 1, rng.Float64()*2 - 1, rng.Float64()*2 - 1}
					if l := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2]); l <= 1 && l > 1e-9 {
						break
					}
				}
				x, y, z := c[0]+d[0]*r, c[1]+d[1]*r, c[2]+d[2]*r
				whole := f.SDF(x, y, z)
				if whole < lo || whole > hi {
					t.Fatalf("sculpt %d: field %v outside its bound [%v, %v]", n, whole, lo, hi)
				}
				if got := f.sdfOf(&keep, x, y, z); got != whole {
					t.Fatalf("sculpt %d: the %d kept of %d primitives give %v, the whole fold %v", n, len(keep.prims), len(f.prims), got, whole)
				}
				f.blendOf(&ckeep, x, y, z, 0, w, nil, blendColour)
				f.Blend(x, y, z, 0, full, nil, false)
				if !slices.Equal(w, full) {
					t.Fatalf("sculpt %d at %v: the colour weights over the %d kept primitives %v differ from Blend's %v", n, [3]float64{x, y, z}, len(ckeep.prims), w, full)
				}
			}
		}
	}
	t.Logf("balls dropped %d primitives and %d whole groups", pruned, groupsPruned)
	if pruned == 0 || groupsPruned == 0 {
		t.Errorf("balls dropped %d primitives and %d whole groups, so the pruning was not exercised", pruned, groupsPruned)
	}
}

// groupedSculptSrc is a valid sculpt with two groups, for the error tests to break one key at a time.
const groupedSculptSrc = `version: 1
name: duo
smoothness: 0.04
groups:
  - name: fins
    op: union
    k: 0.01
  - name: cut
    op: subtract
primitives:
  - shape: sphere
    radius: 0.3
  - shape: sphere
    pos: [0.3, 0, 0]
    radius: 0.1
    group: fins
  - shape: sphere
    pos: [0, 0.3, 0]
    radius: 0.05
    group: cut
`

// TestSculptGroupErrors checks that every invalid group is an error on the key at fault, with its line, and that a group key on a group is a schema error.
func TestSculptGroupErrors(t *testing.T) {
	for _, c := range []struct {
		name, old, new, field string
		line                  int
	}{
		{"no name", "  - name: cut\n", "  - name: ''\n", "groups[1].name", 8},
		{"twice", "  - name: cut\n", "  - name: fins\n", "groups[1].name", 8},
		{"op", "    op: subtract\n", "    op: xor\n", "groups[1].op", 9},
		{"negative k", "    k: 0.01\n", "    k: -0.01\n", "groups[0].k", 7},
		{"infinite k", "    k: 0.01\n", "    k: .inf\n", "groups[0].k", 7},
		{"negative colorBlend", "    k: 0.01\n", "    k: 0.01\n    colorBlend: -1\n", "groups[0].colorBlend", 8},
		{"NaN colorBlend", "    k: 0.01\n", "    k: 0.01\n    colorBlend: .nan\n", "groups[0].colorBlend", 8},
		{"undeclared", "    group: cut\n", "    group: mouth\n", "primitives[2].group", 20},
		{"first member a cut", "    group: cut\n", "    group: cut\n    op: subtract\n", "primitives[2].op", 21},
		{"first primitive in a cut", "    radius: 0.3\n", "    radius: 0.3\n    group: cut\n", "groups[1].op", 9},
	} {
		src := strings.Replace(groupedSculptSrc, c.old, c.new, 1)
		doc, diags := ParseSculpt("duo.sculpt.yaml", []byte(src))
		if len(diags) > 0 {
			t.Fatalf("%s: %v", c.name, diags)
		}
		_, err := CompileSculpt(doc, 0)
		if err == nil {
			t.Errorf("%s: compiled", c.name)
			continue
		}
		if d := SculptDiagnostic("duo.sculpt.yaml", []byte(src), err); d.Field != c.field || d.Line != c.line {
			t.Errorf("%s: diagnostic on %s line %d (%s), want %s line %d", c.name, d.Field, d.Line, d.Message, c.field, c.line)
		}
	}

	src := strings.Replace(groupedSculptSrc, "    op: subtract\n", "    op: subtract\n    group: fins\n", 1)
	if _, diags := ParseSculpt("duo.sculpt.yaml", []byte(src)); len(diags) != 1 || diags[0].Code != diag.CodeSchema || diags[0].Line != 10 {
		t.Errorf("a group key on a group gives %v, want one schema error on line 10", diags)
	}

	var many SculptDoc
	if doc, _ := ParseSculpt("duo.sculpt.yaml", []byte(groupedSculptSrc)); doc != nil {
		many = *doc
	}
	for i := range SculptMaxGroups {
		many.Groups = append(many.Groups, SculptGroup{Name: fmt.Sprintf("extra%d", i)})
	}
	if _, err := CompileSculpt(&many, 0); err == nil || err.(*SculptFieldError).Field != "groups" {
		t.Errorf("%d groups: err = %v, want an error on groups", len(many.Groups), err)
	}
}

// TestSculptGroupDiagnostics checks that a group no primitive joins is a sculpt-empty-group warning on its line, a group colorBlend with no edge is sculpt-color-blend-ignored, and the valid groups report nothing.
func TestSculptGroupDiagnostics(t *testing.T) {
	data := []byte(groupedSculptSrc)
	doc, _ := ParseSculpt("duo.sculpt.yaml", data)
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ds := append(SculptGroupDiagnostics("duo.sculpt.yaml", data, f), SculptColorBlendDiagnostics("duo.sculpt.yaml", data, f)...); len(ds) != 0 {
		t.Errorf("the valid groups report %v", ds)
	}

	data = []byte(strings.Replace(groupedSculptSrc, "    group: cut\n", "", 1) + "  - shape: sphere\n    pos: [0, -0.3, 0]\n    radius: 0.05\n    group: fins\n    colorBlend: 0.01\n")
	data = []byte(strings.Replace(string(data), "    op: subtract\n", "    op: subtract\n    colorBlend: 0.02\n", 1))
	doc, diags := ParseSculpt("duo.sculpt.yaml", data)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	if f, err = CompileSculpt(doc, 0); err != nil {
		t.Fatal(err)
	}
	ds := SculptGroupDiagnostics("duo.sculpt.yaml", data, f)
	if len(ds) != 1 || ds[0].Code != diag.CodeSculptEmptyGroup || ds[0].Field != "groups[1]" || ds[0].Line != 8 || ds[0].Severity != diag.Warning {
		t.Errorf("an empty group gives %v, want one sculpt-empty-group warning on groups[1], line 8", ds)
	}
	// The empty cut group's colorBlend is not reported twice; the second fins member's colorBlend has an edge against the first.
	if ds := SculptColorBlendDiagnostics("duo.sculpt.yaml", data, f); len(ds) != 0 {
		t.Errorf("colorBlend diagnostics %v, want none", ds)
	}

	data = []byte(strings.Replace(groupedSculptSrc, "    op: subtract\n", "    op: subtract\n    colorBlend: 0.02\n", 1))
	doc, _ = ParseSculpt("duo.sculpt.yaml", data)
	if f, err = CompileSculpt(doc, 0); err != nil {
		t.Fatal(err)
	}
	ds = SculptColorBlendDiagnostics("duo.sculpt.yaml", data, f)
	if len(ds) != 1 || ds[0].Field != "groups[1].colorBlend" || ds[0].Line != 10 {
		t.Errorf("a cut group that does not paint gives %v, want sculpt-color-blend-ignored on groups[1].colorBlend, line 10", ds)
	}

	// A union member of a subtract group that sets colorBlend but no colour: ignored, with the group as the reason, when no member paints, and kept when one does, since it then bounds that member's colour.
	member := groupedSculptSrc + "  - shape: sphere\n    pos: [0, 0.35, 0]\n    radius: 0.03\n    group: cut\n    colorBlend: 0.02\n"
	for _, paints := range []bool{false, true} {
		src := member
		if paints {
			src = strings.Replace(src, "    radius: 0.05\n    group: cut\n", "    radius: 0.05\n    group: cut\n    color: '#ff0000'\n", 1)
		}
		data = []byte(src)
		doc, diags = ParseSculpt("duo.sculpt.yaml", data)
		if len(diags) > 0 {
			t.Fatal(diags)
		}
		if f, err = CompileSculpt(doc, 0); err != nil {
			t.Fatal(err)
		}
		ds = SculptColorBlendDiagnostics("duo.sculpt.yaml", data, f)
		switch {
		case paints && len(ds) != 0:
			t.Errorf("a plain member of a painting cut group gives %v, want none", ds)
		case !paints && (len(ds) != 1 || ds[0].Field != "primitives[3].colorBlend" || !strings.Contains(ds[0].Message, `subtract group "cut"`) || strings.Contains(ds[0].Message, "a union")):
			t.Errorf("a plain member of a cut group that does not paint gives %v, want one warning on primitives[3].colorBlend naming the subtract group \"cut\"", ds)
		}
	}
}

// TestSculptGroupCutMemberColour checks that inside a subtract group a union member that sets no colour (or bone) gives the surface it cuts the colour (and bone) of the body it cuts, not that of an earlier member that paints, whichever of the two comes first in the file.
func TestSculptGroupCutMemberColour(t *testing.T) {
	for _, swap := range []bool{false, true} {
		red := SculptPrimitive{Shape: "sphere", Pos: [3]float64{0.5, 0.2, 0}, Radius: 0.1, Color: "#ff0000", Group: "mouth", Bone: "jaw"}
		plain := SculptPrimitive{Shape: "sphere", Pos: [3]float64{0.5, -0.2, 0}, Radius: 0.1, Group: "mouth"}
		redAt, plainAt := 1, 2
		members := []SculptPrimitive{red, plain}
		if swap {
			members = []SculptPrimitive{plain, red}
			redAt, plainAt = 2, 1
		}
		doc := &SculptDoc{Version: SculptVersion, Resolution: 48,
			Bones:      []SculptBone{{Name: "body", Head: [3]float64{0, -0.5, 0}, Tail: [3]float64{0, 0.5, 0}}, {Name: "jaw", Parent: "body", Head: [3]float64{0.3, 0, 0}, Tail: [3]float64{0.5, 0, 0}}},
			Groups:     []SculptGroup{{Name: "mouth", Op: "subtract", K: new(0.0)}},
			Primitives: append([]SculptPrimitive{{Shape: "sphere", Radius: 0.5, Color: "#00ff00", Bone: "body"}}, members...),
		}
		f, err := CompileSculpt(doc, 0)
		if err != nil {
			t.Fatal(err)
		}
		w := make([]float64, f.Primitives())
		for _, weights := range []bool{false, true} {
			// On the plain member's cut the body owns the surface; on the red one's the red member does.
			for _, c := range []struct {
				p    [3]float64
				want int
			}{{[3]float64{0.4, -0.2, 0}, 0}, {[3]float64{0.4, 0.2, 0}, redAt}} {
				if d := f.SDF(c.p[0], c.p[1], c.p[2]); math.Abs(d) > 1e-9 {
					t.Fatalf("swap %v: %v is %v off the surface", swap, c.p, d)
				}
				f.Blend(c.p[0], c.p[1], c.p[2], 0, w, nil, weights)
				if w[c.want] != 1 {
					t.Errorf("swap %v, weights %v: at %v the weights are %v, want all on primitive %d (the plain member is %d)", swap, weights, c.p, w, c.want, plainAt)
				}
			}
		}
	}
}
