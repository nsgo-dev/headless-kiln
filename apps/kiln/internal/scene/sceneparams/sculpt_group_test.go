package sceneparams

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenesubway"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// addRandomGroups declares up to four blend groups on doc, with mixed ops, ks and colorBlends, puts about half the primitives in them, interleaved in file order, gives some primitives colours and some no mirror, and then makes the result valid: a group's first member is a union, and a group holding the first primitive is a union.
func addRandomGroups(rng *rand.Rand, doc *scenesculpt.SculptDoc) {
	u := func(lo, hi float64) float64 { return lo + (hi-lo)*rng.Float64() }
	ops := []string{"union", "union", "subtract", "intersect"}
	n := 1 + rng.IntN(4)
	for g := range n {
		grp := scenesculpt.SculptGroup{Name: fmt.Sprintf("g%d", g), Op: ops[rng.IntN(len(ops))]}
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
func legacySDF(f *sceneclothedit2.SculptField, x, y, z float64) float64 {
	d := 1e9
	for i := range f.Prims {
		cp := &f.Prims[i]
		dp, _ := f.PrimDistance(i, x, y, z)
		if i == 0 {
			d = dp
			continue
		}
		switch cp.Op {
		case "subtract":
			d = scenesculpt.Smax(d, -dp, cp.K)
		case "intersect":
			d = scenesculpt.Smax(d, dp, cp.K)
		default:
			d = scenesculpt.Smin(d, dp, cp.K)
		}
	}
	return d
}

// legacyBlend is Blend's flat fold before blend groups.
func legacyBlend(f *sceneclothedit2.SculptField, x, y, z, minK float64, w []float64, weights bool) {
	clear(w)
	d := 1e9
	for i := range f.Prims {
		cp := &f.Prims[i]
		dp, _ := f.PrimDistance(i, x, y, z)
		if i == 0 {
			d = dp
			w[0] = 1
			continue
		}
		a, b := d, dp
		isMax := cp.Op != "union"
		if cp.Op == "subtract" {
			b = -dp
		}
		if (weights && cp.Weighs) || (!weights && cp.Paints) {
			band := cp.Cb
			if weights {
				band = cp.K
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
			d = scenesculpt.Smax(a, b, cp.K)
		} else {
			d = scenesculpt.Smin(a, b, cp.K)
		}
	}
}

// randomPoint is a point in and around the sculpt's sampled box.
func randomPoint(rng *rand.Rand, f *sceneclothedit2.SculptField) [3]float64 {
	var p [3]float64
	for a := range 3 {
		lo := f.MinB[a]
		if a == f.MirAx {
			lo = -float64(f.Half) * f.InternalVoxel
		}
		span := float64([3]int{f.Nx, f.Ny, f.Nz}[a]) * f.InternalVoxel
		p[a] = lo - 0.1*span + 1.2*span*rng.Float64()
	}
	return p
}

// TestSculptGroupsAbsentKeepsFold checks that a sculpt without groups gives bit for bit the field and the colour and bone weights the flat fold gave before groups existed.
func TestSculptGroupsAbsentKeepsFold(t *testing.T) {
	rng := rand.New(rand.NewPCG(21, 8))
	told := 0
	for n := range 60 {
		doc := randomSculptDoc(rng, 32)
		for i := range doc.Primitives {
			doc.Primitives[i].Color = []string{"", "#c03020"}[rng.IntN(2)]
		}
		f, err := sceneclothedit2.CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatalf("sculpt %d: %v", n, err)
		}
		if f.HoldsWalls() {
			// The flat fold knew nothing of walls.
			continue
		}
		told++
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
	if told < 20 {
		t.Errorf("only %d sculpts without thin walls", told)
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
		doc.Groups = []scenesculpt.SculptGroup{{Name: "solo", Op: p.Op, K: new(k)}}
		plain, err := sceneclothedit2.CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatalf("sculpt %d: %v", n, err)
		}
		p.Group, p.Op, p.K = "solo", "union", new(0.5*rng.Float64())
		grouped, err := sceneclothedit2.CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatalf("sculpt %d grouped: %v", n, err)
		}
		if plain.HoldsWalls() || grouped.HoldsWalls() {
			// A wall is held as thick as the grid needs, and the two differ in their grids: the member's own k widens the box.
			continue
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
func featherSculpt(groupK float64) *scenesculpt.SculptDoc {
	return &scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Resolution: 48, Smoothness: 0.05,
		Groups: []scenesculpt.SculptGroup{{Name: "feathers", K: new(groupK)}},
		Primitives: []scenesculpt.SculptPrimitive{
			{Shape: "sphere", Radius: 0.3},
			{Shape: "ellipsoid", Pos: [3]float64{-0.06, 0.32, 0}, Radii: [3]float64{0.12, 0.04, 0.08}, Group: "feathers"},
			{Shape: "ellipsoid", Pos: [3]float64{0.06, 0.32, 0}, Radii: [3]float64{0.12, 0.04, 0.08}, Group: "feathers", K: new(0.03)},
		}}
}

// TestSculptGroupCrispContact checks the nested fold: with group k 0, the field is exactly min(body, smin(feather1, feather2, 0.03)) everywhere, so the feathers flow into each other softly while the group meets the body with a crisp seam.
func TestSculptGroupCrispContact(t *testing.T) {
	f, err := sceneclothedit2.CompileSculpt(featherSculpt(0), 0)
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(2, 2))
	blended := 0
	for range 5000 {
		// Points about the contact between the body and the feathers.
		p := [3]float64{rng.Float64()*0.4 - 0.2, 0.2 + rng.Float64()*0.2, rng.Float64()*0.2 - 0.1}
		body := scenesculpt.EvalPrim(&f.Prims[0], p[0], p[1], p[2])
		f1, f2 := scenesculpt.EvalPrim(&f.Prims[1], p[0], p[1], p[2]), scenesculpt.EvalPrim(&f.Prims[2], p[0], p[1], p[2])
		g := scenesculpt.Smin(f1, f2, 0.03)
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
	ff, err := sceneclothedit2.CompileSculpt(flat, 0)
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
		f, err := sceneclothedit2.CompileSculpt(&doc, 0)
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
	doc.Bones = []scenesculpt.SculptBone{{Name: "body", Head: [3]float64{0, -0.3, 0}, Tail: [3]float64{0, 0.3, 0}}, {Name: "wing", Parent: "body", Head: [3]float64{0, 0.3, 0}, Tail: [3]float64{0, 0.4, 0}}}
	doc.SkinBlend = new(0.04)
	doc.Primitives[0].Bone = "body"
	doc.Primitives[1].Bone, doc.Primitives[2].Bone = "wing", "wing"
	f, err := sceneclothedit2.CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	s := scenesubway.NewSculptWeightScratch(f)
	for range 2000 {
		p := [3]float64{rng.Float64()*0.4 - 0.2, 0.2 + rng.Float64()*0.2, rng.Float64()*0.2 - 0.1}
		body := scenesculpt.EvalPrim(&f.Prims[0], p[0], p[1], p[2])
		g := scenesculpt.Smin(scenesculpt.EvalPrim(&f.Prims[1], p[0], p[1], p[2]), scenesculpt.EvalPrim(&f.Prims[2], p[0], p[1], p[2]), 0.03)
		own := scenesculpt.BlendShare(body, g, 0.04, false)
		f.BoneWeights(p[0], p[1], p[2], s)
		if math.Abs(s.Bone[1]-own) > 1e-12 || math.Abs(s.Bone[0]-(1-own)) > 1e-12 {
			t.Fatalf("at %v the bones weigh %v, want body %v and wing %v", p, s.Bone, 1-own, own)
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
		f, err := sceneclothedit2.CompileSculpt(&doc, 0)
		if err != nil {
			t.Fatalf("sculpt %d: %v", n, err)
		}
		w, full := make([]float64, f.Primitives()), make([]float64, f.Primitives())
		for range 20 {
			c := [3]float64{rng.Float64()*3 - 1.5, rng.Float64()*3 - 1.5, rng.Float64()*3 - 1.5}
			r := []float64{0.002, 0.02, 0.1, 0.5}[rng.IntN(4)]
			var keep, ckeep scenesculpt.SculptKeep
			lo, hi := f.Bound(c[0], c[1], c[2], r, &keep)
			f.ColorBound(c[0], c[1], c[2], r, &ckeep)
			pruned += len(f.Prims) - len(keep.Prims)
			for gi := range f.Groups {
				if len(f.Groups[gi].Members) > 0 && !slices.Contains(keep.Prims, f.Groups[gi].Members[0]) {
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
				if got := f.SdfOf(&keep, x, y, z); got != whole {
					t.Fatalf("sculpt %d: the %d kept of %d primitives give %v, the whole fold %v", n, len(keep.Prims), len(f.Prims), got, whole)
				}
				f.BlendOf(&ckeep, x, y, z, 0, w, nil, scenesculpt.BlendColour)
				f.Blend(x, y, z, 0, full, nil, false)
				if !slices.Equal(w, full) {
					t.Fatalf("sculpt %d at %v: the colour weights over the %d kept primitives %v differ from Blend's %v", n, [3]float64{x, y, z}, len(ckeep.Prims), w, full)
				}
			}
		}
	}
	t.Logf("balls dropped %d primitives and %d whole groups", pruned, groupsPruned)
	if pruned == 0 || groupsPruned == 0 {
		t.Errorf("balls dropped %d primitives and %d whole groups, so the pruning was not exercised", pruned, groupsPruned)
	}
}
