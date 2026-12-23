package gncurve

import (
	"math"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendcurve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// interpSkipped are the guide attributes Interpolate Curves leaves off the curves it makes, which are all Catmull-Rom curves without handles.
var interpSkipped = map[string]bool{"position": true, "curve_type": true, "handle_left": true, "handle_right": true, "handle_type_left": true, "handle_type_right": true}

// interpNeighbor is a guide curve a new curve follows, with its share.
type interpNeighbor struct {
	guide  int
	dist   float64
	weight float64
}

// interpolateCurves grows a curve from each point of Points, of a point cloud or else a mesh, following the guide curves of its group whose roots, their first points, lie nearest it: of Max Neighbors guides, each weighs the inverse of its root's distance less that of the next nearest root's, or the inverse alone when no guide is left beyond them, and a guide with its root on the point all but all of it. The new curve's points are as many as the guides' points by their shares, rounded, spread evenly along each guide's control points, and lie at the point offset as the guides run from their roots, each guide's offsets turned from its Guide Up to the point's Point Up; they mix the guides' point and curve attributes by the shares, and take the points' attributes on their curves. Closest Index and Closest Weight give each curve the guide with the greatest share and that share.
func interpolateCurves(x *gn.Exec) error {
	gg, err := x.Geometry("Guide Curves")
	if err != nil {
		return err
	}
	pg, err := x.Geometry("Points")
	if err != nil {
		return err
	}
	fields := map[string]*gn.Field{}
	for key, t := range map[string]gn.Type{"Guide Up": gn.TVector, "Guide Group ID": gn.TInt, "Point Up": gn.TVector, "Point Group ID": gn.TInt} {
		if fields[key], err = x.Field(key, t); err != nil {
			return err
		}
	}
	maxN, err := x.Single("Max Neighbors", gn.TInt)
	if err != nil {
		return err
	}
	closest, share := gn.NewAnonymous("Closest Index"), gn.NewAnonymous("Closest Weight")
	x.SetField("Closest Index", gn.FromInput(gn.TInt, gn.NamedInput{Name: closest, Type: gn.TInt}))
	x.SetField("Closest Weight", gn.FromInput(gn.TFloat, gn.NamedInput{Name: share, Type: gn.TFloat}))
	var src gn.Component
	switch {
	case pg.Points != nil && pg.Points.Size(gn.Point) > 0:
		src = pg.Points
	case pg.Mesh != nil && pg.Mesh.Size(gn.Point) > 0:
		src = pg.Mesh
	}
	guides := gg.Curves
	if src == nil || guides == nil || guides.Size(gn.Curve) == 0 {
		x.Set("Curves", gn.GeometryValue(&gn.Geometry{}))
		return nil
	}
	gctx, pctx := gn.NewContext(guides, gn.Curve), gn.NewContext(src, gn.Point)
	gup, err := gctx.EvalFull(fields["Guide Up"])
	if err != nil {
		return err
	}
	gid, err := gctx.EvalFull(fields["Guide Group ID"])
	if err != nil {
		return err
	}
	pup, err := pctx.EvalFull(fields["Point Up"])
	if err != nil {
		return err
	}
	pid, err := pctx.EvalFull(fields["Point Group ID"])
	if err != nil {
		return err
	}
	ppos, _, _ := gn.Read(src, "position", gn.Point)
	ppos = gn.ConvertArray(ppos, gn.TVector)
	v := newView(guides)
	ng := v.curves()
	// Each guide's lengths along its control points, the closing segment of a cyclic one left out.
	along := make([][]float64, ng)
	for k := range ng {
		lo, hi := v.span(k)
		pos := make([]v3, hi-lo)
		for i := range pos {
			pos[i] = v.point(lo + i)
		}
		along[k] = make([]float64, len(pos))
		runLengths(pos, false, along[k])
	}
	n := src.Size(gn.Point)
	k := max(int(maxN.I[0]), 1)
	out := &gn.Curves{CurveOffsets: []int32{0}}
	var pos []v3
	var pointTerms, curveTerms [][]blendcurve.Term
	closestIdx, closestW := gn.NewArray(gn.TInt, n), gn.NewArray(gn.TFloat, n)
	for p := range n {
		at := of(ppos.Vec(p))
		var cand []interpNeighbor
		for g := range ng {
			if gid.Int(g) == pid.Int(p) {
				lo, _ := v.span(g)
				cand = append(cand, interpNeighbor{guide: g, dist: v.point(lo).sub(at).length()})
			}
		}
		sort.SliceStable(cand, func(i, j int) bool { return cand[i].dist < cand[j].dist })
		near := interpWeights(cand, k)
		best := -1
		count := 0.0
		for i, nb := range near {
			if best < 0 || nb.weight >= near[best].weight {
				best = i
			}
			lo, hi := v.span(nb.guide)
			count += nb.weight * float64(hi-lo)
		}
		if best >= 0 {
			closestIdx.I[p], closestW.F[p] = int32(near[best].guide), float32(near[best].weight)
		}
		m := max(int(math.Round(count)), 1)
		var ct []blendcurve.Term
		turns := make([]rot3, len(near))
		for i, nb := range near {
			ct = append(ct, blendcurve.Term{Point: nb.guide, Weight: nb.weight})
			turns[i] = rotationBetween(of(gup.Vec(nb.guide)), of(pup.Vec(p)))
		}
		curveTerms = append(curveTerms, ct)
		for j := range m {
			f := 0.0
			if m > 1 {
				f = float64(j) / float64(m-1)
			}
			off := v3{}
			var pt []blendcurve.Term
			for i, nb := range near {
				lo, _ := v.span(nb.guide)
				a, b, t := alongAt(along[nb.guide], f)
				shape := v.point(lo + a).scale(1 - t).add(v.point(lo + b).scale(t)).sub(v.point(lo))
				off = off.add(turns[i].apply(shape).scale(nb.weight))
				pt = append(pt, blendcurve.Term{Point: lo + a, Weight: nb.weight * (1 - t)}, blendcurve.Term{Point: lo + b, Weight: nb.weight * t})
			}
			pos = append(pos, at.add(off))
			pointTerms = append(pointTerms, pt)
		}
		out.CurveOffsets = append(out.CurveOffsets, int32(len(pos)))
	}
	np, nc := guides.Size(gn.Point), guides.Size(gn.Curve)
	for _, a := range guides.List {
		if interpSkipped[a.Name] || gn.IsAnonymous(a.Name) {
			continue
		}
		switch a.Domain {
		case gn.Point:
			out.Set(&gn.Attribute{Name: a.Name, Domain: gn.Point, DataType: a.DataType, Data: interpMix(a.Data.Expand(np), pointTerms)})
		case gn.Curve:
			out.Set(&gn.Attribute{Name: a.Name, Domain: gn.Curve, DataType: a.DataType, Data: interpMix(a.Data.Expand(nc), curveTerms)})
		}
	}
	for _, a := range src.Attrs().List {
		if a.Domain != gn.Point || a.Name == "position" || a.Name == "radius" || gn.IsAnonymous(a.Name) || out.Get(a.Name) != nil {
			continue
		}
		out.Set(&gn.Attribute{Name: a.Name, Domain: gn.Curve, DataType: a.DataType, Data: a.Data.Expand(n)})
	}
	out.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: vecs(pos)})
	out.Set(&gn.Attribute{Name: closest, Domain: gn.Curve, DataType: gn.DInt, Data: closestIdx})
	out.Set(&gn.Attribute{Name: share, Domain: gn.Curve, DataType: gn.DFloat, Data: closestW})
	x.Set("Curves", gn.GeometryValue(&gn.Geometry{Curves: out, Name: gg.Name}))
	return nil
}

// interpWeights returns the shares of the guides nearest first, cand, of a point: the first k, each weighing the inverse of its distance less that of the guide after them, or all with the inverse alone when there are no more than k; a guide at no distance all but all of it. The shares sum to one unless all are zero.
func interpWeights(cand []interpNeighbor, k int) []interpNeighbor {
	if len(cand) == 0 {
		return nil
	}
	// A root closer than a millionth weighs as if that far.
	inv := func(d float64) float64 { return 1 / max(d, 1e-6) }
	var beyond float64
	if len(cand) > k {
		beyond = inv(cand[k].dist)
		cand = cand[:k]
	}
	near := make([]interpNeighbor, len(cand))
	sum := 0.0
	for i, c := range cand {
		near[i] = interpNeighbor{guide: c.guide, dist: c.dist, weight: inv(c.dist) - beyond}
		sum += near[i].weight
	}
	if sum > 0 {
		for i := range near {
			near[i].weight /= sum
		}
	}
	return near
}

// alongAt returns the control points and the share between them f of the way along lengths along, a run's lengths from its first point.
func alongAt(along []float64, f float64) (a, b int, t float64) {
	n := len(along)
	if n < 2 {
		return 0, 0, 0
	}
	s := f * along[n-1]
	seg := 0
	for seg < n-2 && along[seg+1] < s {
		seg++
	}
	if d := along[seg+1] - along[seg]; d > 0 {
		t = min(max((s-along[seg])/d, 0), 1)
	}
	return seg, seg + 1, t
}

// interpMix mixes the values of a by each element's terms: numbers summed by weight, integers rounded, a boolean true where any term with a share is, and other values the term's with the greatest share; an element without a share is zero.
func interpMix(a *gn.Array, terms [][]blendcurve.Term) *gn.Array {
	if (a.F != nil || a.I != nil) && a.Type != gn.TRotation && a.Type != gn.TMatrix {
		return mixTerms(a, terms)
	}
	out := gn.NewArray(a.Type, len(terms))
	for i, ts := range terms {
		best := -1
		for j, t := range ts {
			if a.Type == gn.TBool && t.Weight > 0 && a.Bool(t.Point) {
				out.SetBool(i, true)
			}
			if t.Weight > 0 && (best < 0 || t.Weight > ts[best].Weight) {
				best = j
			}
		}
		if a.Type != gn.TBool && best >= 0 {
			out.Copy(i, a, ts[best].Point)
		}
	}
	return out
}

// rot3 is a rotation matrix, by rows.
type rot3 [3]v3

func (r rot3) apply(p v3) v3 { return v3{r[0].dot(p), r[1].dot(p), r[2].dot(p)} }

// rotationBetween returns the rotation Interpolate Curves turns a guide by, from up vector a to b: the shortest turn between them, and half a turn about a vector square to a where they point opposite ways or b is zero; the offsets reversed where a alone is zero, and none where both are.
func rotationBetween(a, b v3) rot3 {
	la, lb := a.length(), b.length()
	switch {
	case la == 0 && lb == 0:
		return rotAbout(v3{0, 0, 1}, 0)
	case la == 0:
		return rot3{{-1, 0, 0}, {0, -1, 0}, {0, 0, -1}}
	case lb == 0:
		return rotAbout(orthogonal(a).normalized(), math.Pi)
	}
	a, b = a.scale(1/la), b.scale(1/lb)
	c := a.cross(b)
	lc, d := c.length(), a.dot(b)
	if lc < 1e-7 {
		if d > 0 {
			return rotAbout(v3{0, 0, 1}, 0)
		}
		return rotAbout(orthogonal(a).normalized(), math.Pi)
	}
	return rotAbout(c.scale(1/lc), math.Atan2(lc, d))
}

// orthogonal returns a vector square to v, built on v's largest component.
func orthogonal(v v3) v3 {
	x, y, z := math.Abs(v[0]), math.Abs(v[1]), math.Abs(v[2])
	axis := 2
	if x > y {
		if x > z {
			axis = 0
		}
	} else if y > z {
		axis = 1
	}
	switch axis {
	case 0:
		return v3{-v[1] - v[2], v[0], v[0]}
	case 1:
		return v3{v[1], -v[0] - v[2], v[1]}
	}
	return v3{v[2], v[2], -v[0] - v[1]}
}

// rotAbout returns the rotation by angle about unit axis n.
func rotAbout(n v3, angle float64) rot3 {
	c, s := math.Cos(angle), math.Sin(angle)
	t := 1 - c
	x, y, z := n[0], n[1], n[2]
	return rot3{
		{t*x*x + c, t*x*y - s*z, t*x*z + s*y},
		{t*x*y + s*z, t*y*y + c, t*y*z - s*x},
		{t*x*z - s*y, t*y*z + s*x, t*z*z + c},
	}
}

// deformCurvesOnSurface passes its curves on as they are: the node moves curves only in a Curves object's own modifier, with a surface, and kiln evaluates Geometry Nodes only in a mesh object's modifiers, where Blender warns and leaves the curves alone too.
func deformCurvesOnSurface(x *gn.Exec) error {
	g, err := x.Geometry("Curves")
	if err != nil {
		return err
	}
	x.Set("Curves", gn.GeometryValue(g))
	return nil
}
