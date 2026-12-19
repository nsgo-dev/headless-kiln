package cadcore

import (
	"fmt"
	"math"
	"slices"
)

// Extrude2D extrudes a closed 2D polygon (with optional inner holes) along Y,
// centered at Y=0 with total height h. The 2D (x, y) plane maps to 3D (x, ±h/2, -y)
// so 2D CCW maps to +Y outward top normal.
func Extrude2D(outer []Vec2, holes [][]Vec2, height float64) (*PolyMesh, error) {
	if height <= 0 {
		return nil, fmt.Errorf("extrude2d height must be positive, got %g", height)
	}
	outClean := cleanPoly2D(outer)
	if len(outClean) < 3 {
		return nil, fmt.Errorf("extrude2d outer profile needs at least 3 distinct points, got %d", len(outClean))
	}
	if math.Abs(signedArea2D(outClean)) < 1e-12 {
		return nil, fmt.Errorf("extrude2d outer profile has zero area")
	}
	if signedArea2D(outClean) < 0 {
		slices.Reverse(outClean)
	}

	cleanHoles := make([][]Vec2, 0, len(holes))
	for hi, h := range holes {
		hc := cleanPoly2D(h)
		if len(hc) < 3 {
			return nil, fmt.Errorf("extrude2d hole[%d] needs at least 3 distinct points, got %d", hi, len(hc))
		}
		if math.Abs(signedArea2D(hc)) < 1e-12 {
			return nil, fmt.Errorf("extrude2d hole[%d] has zero area", hi)
		}
		// Holes must be CW (negative signed area).
		if signedArea2D(hc) > 0 {
			slices.Reverse(hc)
		}
		cleanHoles = append(cleanHoles, hc)
	}

	m := NewPolyMesh()
	hy := 0.5 * height

	// Collect all 2D points into a single flat slice so top/bottom vertex indices
	// match the triangulated 2D polygon indices directly (zero T-junctions).
	allPts := make([]Vec2, 0, len(outClean))
	allPts = append(allPts, outClean...)
	holeStarts := make([]int, len(cleanHoles))
	for i, hc := range cleanHoles {
		holeStarts[i] = len(allPts)
		allPts = append(allPts, hc...)
	}

	botIdx := make([]int, len(allPts))
	topIdx := make([]int, len(allPts))
	for i, p := range allPts {
		botIdx[i] = m.AddVert(Vec3{p.X, -hy, -p.Y})
		topIdx[i] = m.AddVert(Vec3{p.X, +hy, -p.Y})
	}

	// Outer side walls (outward normal).
	nOut := len(outClean)
	for i := range nOut {
		ni := (i + 1) % nOut
		m.AddFace([]int{botIdx[i], botIdx[ni], topIdx[ni], topIdx[i]}, "sides", false)
		m.SetEdgeSharp(botIdx[i], botIdx[ni], 1.0)
		m.SetEdgeSharp(topIdx[i], topIdx[ni], 1.0)
		m.SetEdgeSharp(botIdx[i], topIdx[i], 1.0)
	}

	// Hole side walls (holes are CW, so stepping i -> ni has outward normal pointing into the hole).
	for hi, hc := range cleanHoles {
		base := holeStarts[hi]
		nh := len(hc)
		for i := range nh {
			ni := (i + 1) % nh
			a, b := base+i, base+ni
			m.AddFace([]int{botIdx[a], botIdx[b], topIdx[b], topIdx[a]}, "inner", false)
			m.SetEdgeSharp(botIdx[a], botIdx[b], 1.0)
			m.SetEdgeSharp(topIdx[a], topIdx[b], 1.0)
			m.SetEdgeSharp(botIdx[a], topIdx[a], 1.0)
		}
	}

	if len(cleanHoles) == 0 {
		// No holes: keep exact n-gon top and bottom faces in PolyMesh!
		topFace := make([]int, nOut)
		botFace := make([]int, nOut)
		for i := range nOut {
			topFace[i] = topIdx[i]
			botFace[i] = botIdx[nOut-1-i]
		}
		m.AddFace(topFace, "top", false)
		m.AddFace(botFace, "bottom", false)
		return m, nil
	}

	// With holes: bridge holes into outer contour and ear-clip into exact triangles
	// sharing the exact top/bottom rim vertices.
	tris, err := triangulate2DWithHoles(allPts, nOut, cleanHoles, holeStarts)
	if err != nil {
		return nil, fmt.Errorf("extrude2d: %w", err)
	}
	for _, t := range tris {
		m.AddFace([]int{topIdx[t[0]], topIdx[t[1]], topIdx[t[2]]}, "top", false)
		m.AddFace([]int{botIdx[t[0]], botIdx[t[2]], botIdx[t[1]]}, "bottom", false)
	}
	return m, nil
}

// cleanPoly2D removes consecutive duplicate points and closing duplicate if present.
func cleanPoly2D(pts []Vec2) []Vec2 {
	if len(pts) == 0 {
		return nil
	}
	out := make([]Vec2, 0, len(pts))
	for _, p := range pts {
		if len(out) > 0 && p.Sub(out[len(out)-1]).LenSq() < 1e-18 {
			continue
		}
		out = append(out, p)
	}
	for len(out) > 1 && out[0].Sub(out[len(out)-1]).LenSq() < 1e-18 {
		out = out[:len(out)-1]
	}
	return out
}

// triangulate2DWithHoles merges holes into the outer CCW loop via visible
// bridge edges (Eberly's algorithm) and ear-clips the resulting simple polygon.
func triangulate2DWithHoles(allPts []Vec2, nOut int, holes [][]Vec2, holeStarts []int) ([][3]int, error) {
	// Build outer index loop.
	poly := make([]int, nOut)
	for i := range nOut {
		poly[i] = i
	}

	// Sort holes by their rightmost vertex X descending (tie-break by Y) so
	// each hole bridges cleanly to the already-merged outer loop.
	type holeRef struct {
		start  int
		length int
		maxIdx int // offset inside hole of rightmost vertex
		maxPt  Vec2
	}
	refs := make([]holeRef, len(holes))
	for hi, hc := range holes {
		best := 0
		for i := 1; i < len(hc); i++ {
			if hc[i].X > hc[best].X || (hc[i].X == hc[best].X && hc[i].Y > hc[best].Y) {
				best = i
			}
		}
		refs[hi] = holeRef{
			start:  holeStarts[hi],
			length: len(hc),
			maxIdx: best,
			maxPt:  hc[best],
		}
	}
	slices.SortFunc(refs, func(a, b holeRef) int {
		if a.maxPt.X != b.maxPt.X {
			if a.maxPt.X > b.maxPt.X {
				return -1
			}
			return 1
		}
		if a.maxPt.Y > b.maxPt.Y {
			return -1
		}
		if a.maxPt.Y < b.maxPt.Y {
			return 1
		}
		return a.start - b.start
	})

	for _, hr := range refs {
		M := hr.maxPt
		// Cast horizontal ray +X from M to find the closest edge of poly.
		bestX := math.Inf(1)
		bestEdgePos := -1
		var bestIsect Vec2
		pLen := len(poly)
		for i := range pLen {
			a := allPts[poly[i]]
			b := allPts[poly[(i+1)%pLen]]
			// Edge must straddle M.Y and lie to the right of M.X.
			if (a.Y > M.Y) == (b.Y > M.Y) {
				// Also handle horizontal hit at vertex a or b.
				if a.Y == M.Y && a.X >= M.X && a.X < bestX {
					bestX = a.X
					bestEdgePos = i
					bestIsect = a
				}
				continue
			}
			t := (M.Y - a.Y) / (b.Y - a.Y)
			ix := a.X + t*(b.X-a.X)
			if ix >= M.X-1e-12 && ix < bestX {
				bestX = ix
				bestEdgePos = i
				bestIsect = Vec2{ix, M.Y}
			}
		}
		if bestEdgePos < 0 {
			return nil, fmt.Errorf("hole vertex (%g, %g) lies outside outer contour", M.X, M.Y)
		}

		// Candidate mutually-visible vertex P: start with the endpoint of bestEdge with larger X.
		e0 := bestEdgePos
		e1 := (bestEdgePos + 1) % pLen
		candPos := e0
		if allPts[poly[e1]].X > allPts[poly[e0]].X {
			candPos = e1
		}
		P := allPts[poly[candPos]]

		// Check if any reflex vertex of poly lies inside triangle (M, bestIsect, P).
		// If so, pick the one minimizing angle from +X ray (tie-break: closest to M).
		if bestIsect.Sub(P).LenSq() > 1e-18 {
			triA, triB, triC := M, bestIsect, P
			if triB.Sub(triA).Cross(triC.Sub(triA)) < 0 {
				triB, triC = triC, triB
			}
			bestAngle := math.Inf(1)
			bestDist := math.Inf(1)
			for i := range pLen {
				if i == candPos {
					continue
				}
				v := allPts[poly[i]]
				if v.Sub(M).LenSq() < 1e-18 || v.Sub(P).LenSq() < 1e-18 {
					continue
				}
				if !pointInTri2D(v, triA, triB, triC) {
					continue
				}
				// Check if reflex.
				prev := allPts[poly[(i+pLen-1)%pLen]]
				next := allPts[poly[(i+1)%pLen]]
				if v.Sub(prev).Cross(next.Sub(prev)) >= 0 {
					continue
				}
				d := v.Sub(M)
				ang := math.Abs(math.Atan2(d.Y, d.X))
				dist := d.LenSq()
				if ang < bestAngle-1e-12 || (math.Abs(ang-bestAngle) <= 1e-12 && dist < bestDist) {
					bestAngle = ang
					bestDist = dist
					candPos = i
				}
			}
		}

		// Splice hole into poly at candPos:
		// poly[0..candPos], hole[maxIdx..maxIdx+len-1], hole[maxIdx], poly[candPos], poly[candPos+1..]
		merged := make([]int, 0, len(poly)+hr.length+2)
		merged = append(merged, poly[:candPos+1]...)
		for k := range hr.length {
			merged = append(merged, hr.start+(hr.maxIdx+k)%hr.length)
		}
		merged = append(merged, hr.start+hr.maxIdx)
		merged = append(merged, poly[candPos:]...)
		poly = merged
	}

	// Ear-clip the merged index loop.
	polyPts := make([]Vec2, len(poly))
	for i, vi := range poly {
		polyPts[i] = allPts[vi]
	}
	localTris := earClip2D(polyPts)
	if len(localTris) == 0 {
		return nil, fmt.Errorf("failed to triangulate 2D polygon with holes")
	}
	out := make([][3]int, 0, len(localTris))
	for _, t := range localTris {
		a, b, c := poly[t[0]], poly[t[1]], poly[t[2]]
		if a == b || b == c || c == a {
			continue
		}
		out = append(out, [3]int{a, b, c})
	}
	return out, nil
}

// Revolve sweeps a 2D profile of (radius, y) points around the Y axis.
// When angle <= 0 or >= 2*pi - 1e-9, a full 360-degree revolution is produced,
// automatically closing poles at r=0 and capping open ends.
// When 0 < angle < 2*pi, a partial sector solid is produced with closed end caps.
func Revolve(profile []Vec2, segs int, angle float64) (*PolyMesh, error) {
	if len(profile) < 2 {
		return nil, fmt.Errorf("revolve profile needs at least 2 points, got %d", len(profile))
	}
	if segs < 3 {
		return nil, fmt.Errorf("revolve segments must be >= 3, got %d", segs)
	}
	for i, p := range profile {
		if p.X < -1e-9 {
			return nil, fmt.Errorf("revolve profile[%d] has negative radius %g", i, p.X)
		}
	}

	full := angle <= 0 || angle >= 2*math.Pi-1e-9
	if !full {
		return revolvePartial(profile, segs, angle)
	}

	// Clean consecutive duplicate points.
	pts := make([]Vec2, 0, len(profile))
	for _, p := range profile {
		if p.X < 0 {
			p.X = 0
		}
		if len(pts) > 0 && p.Sub(pts[len(pts)-1]).LenSq() < 1e-18 {
			continue
		}
		pts = append(pts, p)
	}
	if len(pts) < 2 {
		return nil, fmt.Errorf("revolve profile collapsed to fewer than 2 distinct points")
	}

	closedProfile := len(pts) >= 3 && pts[0].Sub(pts[len(pts)-1]).LenSq() < 1e-16
	if closedProfile {
		pts = pts[:len(pts)-1]
	}

	m := NewPolyMesh()
	const poleEps = 1e-9

	// Each profile point produces either a single pole vertex (if r <= poleEps) or a ring of segs vertices.
	type layer struct {
		isPole bool
		pole   int
		ring   []int
	}
	layers := make([]layer, len(pts))
	for k, p := range pts {
		if p.X <= poleEps {
			layers[k] = layer{isPole: true, pole: m.AddVert(Vec3{0, p.Y, 0})}
		} else {
			ring := make([]int, segs)
			for i := range segs {
				th := 2 * math.Pi * float64(i) / float64(segs)
				ring[i] = m.AddVert(Vec3{p.X * math.Cos(th), p.Y, -p.X * math.Sin(th)})
			}
			layers[k] = layer{ring: ring}
		}
	}

	numSteps := len(layers) - 1
	if closedProfile {
		numSteps = len(layers)
	}
	for k := range numSteps {
		a := layers[k]
		b := layers[(k+1)%len(layers)]
		first := len(m.Faces)
		switch {
		case a.isPole && b.isPole:
			continue
		case a.isPole && !b.isPole:
			for i := range segs {
				ni := (i + 1) % segs
				m.AddFace([]int{a.pole, b.ring[ni], b.ring[i]}, "sides", true)
			}
		case !a.isPole && b.isPole:
			for i := range segs {
				ni := (i + 1) % segs
				m.AddFace([]int{a.ring[i], a.ring[ni], b.pole}, "sides", true)
			}
		default:
			for i := range segs {
				ni := (i + 1) % segs
				m.AddFace([]int{a.ring[i], a.ring[ni], b.ring[ni], b.ring[i]}, "sides", true)
			}
		}
		// The segment from pa to pb sweeps a cylinder or cone, or a flat annulus when it is horizontal.
		pa, pb := pts[k], pts[(k+1)%len(pts)]
		if dy := pb.Y - pa.Y; math.Abs(dy) > 1e-12 {
			s := &Surface{Kind: SurfaceCone, Origin: Vec3{Y: pa.Y}, Axis: Vec3{Y: 1}, Ref: Vec3{X: 1}, Radius: pa.X, Slope: (pb.X - pa.X) / dy}
			if math.Abs(pb.X-pa.X) <= 1e-12 {
				s.Kind, s.Slope = SurfaceCylinder, 0
			}
			m.setSurface(first, s)
		}
	}

	// Mark sharp creases between profile segments with sharp corners (> 45 deg).
	for k := range len(layers) {
		if layers[k].isPole {
			continue
		}
		if !closedProfile && (k == 0 || k == len(layers)-1) {
			continue
		}
		prev := pts[(k+len(pts)-1)%len(pts)]
		curr := pts[k]
		next := pts[(k+1)%len(pts)]
		d1 := curr.Sub(prev)
		d2 := next.Sub(curr)
		if d1.Len() > 1e-12 && d2.Len() > 1e-12 {
			cosA := d1.Dot(d2) / (d1.Len() * d2.Len())
			if cosA < math.Cos(math.Pi/4) {
				m.MarkSharpLoop(layers[k].ring, 1.0)
			}
		}
	}

	// Cap open ends that do not meet the axis.
	if !closedProfile {
		first := layers[0]
		if !first.isPole {
			rev := make([]int, segs)
			for i := range segs {
				rev[i] = first.ring[segs-1-i]
			}
			m.AddFace(rev, "bottom", false)
			m.MarkSharpLoop(first.ring, 1.0)
		}
		last := layers[len(layers)-1]
		if !last.isPole {
			m.AddFace(last.ring, "top", false)
			m.MarkSharpLoop(last.ring, 1.0)
		}
	}

	m.EnsureOutwardWinding()
	return m, nil
}

// revolvePartial builds a watertight partial revolution sector of angle in (0, 2*pi).
func revolvePartial(profile []Vec2, segs int, angle float64) (*PolyMesh, error) {
	pts := cleanPoly2D(profile)
	// If profile is open (endpoints have r > 0), close it back to the axis to form a closed 2D cross section.
	if len(pts) >= 2 && pts[0].Sub(pts[len(pts)-1]).LenSq() > 1e-16 {
		if pts[len(pts)-1].X > 1e-9 {
			pts = append(pts, Vec2{0, pts[len(pts)-1].Y})
		}
		if pts[0].X > 1e-9 {
			pts = append(pts, Vec2{0, pts[0].Y})
		}
		pts = cleanPoly2D(pts)
	}
	if len(pts) < 3 || math.Abs(signedArea2D(pts)) < 1e-12 {
		return nil, fmt.Errorf("partial revolve needs a non-degenerate closed cross section")
	}
	if signedArea2D(pts) < 0 {
		slices.Reverse(pts)
	}

	const poleEps = 1e-9
	m := NewPolyMesh()
	// Create rings for steps s = 0..segs (inclusive).
	// Points on the axis (r <= poleEps) share a single vertex across all steps.
	verts := make([][]int, len(pts))
	for k, p := range pts {
		if p.X <= poleEps {
			v := m.AddVert(Vec3{0, p.Y, 0})
			row := make([]int, segs+1)
			for s := range segs + 1 {
				row[s] = v
			}
			verts[k] = row
		} else {
			row := make([]int, segs+1)
			for s := range segs + 1 {
				th := angle * float64(s) / float64(segs)
				row[s] = m.AddVert(Vec3{p.X * math.Cos(th), p.Y, -p.X * math.Sin(th)})
			}
			verts[k] = row
		}
	}

	n := len(pts)
	for s := range segs {
		for k := range n {
			nk := (k + 1) % n
			a0, a1 := verts[k][s], verts[k][s+1]
			b0, b1 := verts[nk][s], verts[nk][s+1]
			switch {
			case a0 == a1 && b0 == b1:
				continue
			case a0 == a1:
				m.AddFace([]int{a0, b1, b0}, "sides", true)
			case b0 == b1:
				m.AddFace([]int{a0, a1, b0}, "sides", true)
			default:
				m.AddFace([]int{a0, a1, b1, b0}, "sides", true)
			}
		}
	}

	// Start cap (s=0) and end cap (s=segs).
	startCap := make([]int, n)
	endCap := make([]int, n)
	for k := range n {
		startCap[k] = verts[k][0]
		endCap[k] = verts[n-1-k][segs]
	}
	m.AddFace(startCap, "cap", false)
	m.AddFace(endCap, "cap", false)
	m.MarkSharpLoop(startCap, 1.0)
	m.MarkSharpLoop(endCap, 1.0)
	m.EnsureOutwardWinding()
	return m, nil
}

// Loft builds a watertight solid connecting a sequence of 3D closed cross-section rings.
// If sections have different vertex counts, they are resampled uniformly by arc length
// to the largest section count. Adjacent rings are phase-aligned to avoid twist.
func Loft(sections [][]Vec3, closed bool) (*PolyMesh, error) {
	minSec := 2
	if closed {
		minSec = 3
	}
	if len(sections) < minSec {
		return nil, fmt.Errorf("loft needs at least %d sections, got %d", minSec, len(sections))
	}
	targetN := 0
	for i, s := range sections {
		if len(s) < 3 {
			return nil, fmt.Errorf("loft section[%d] needs at least 3 points, got %d", i, len(s))
		}
		if len(s) > targetN {
			targetN = len(s)
		}
	}

	normSec := make([][]Vec3, len(sections))
	for i, s := range sections {
		if len(s) == targetN {
			normSec[i] = slices.Clone(s)
		} else {
			normSec[i] = resampleLoop3D(s, targetN)
		}
	}

	// Align each section's start vertex index (and orientation) to the previous section
	// by minimizing sum of squared edge lengths between corresponding points.
	for i := 1; i < len(normSec); i++ {
		normSec[i] = alignRing3D(normSec[i-1], normSec[i])
	}

	m := NewPolyMesh()
	rings := make([][]int, len(normSec))
	for i, sec := range normSec {
		ring := make([]int, targetN)
		for j, p := range sec {
			ring[j] = m.AddVert(p)
		}
		rings[i] = ring
	}

	numBands := len(rings) - 1
	if closed {
		numBands = len(rings)
	}
	for i := range numBands {
		a := rings[i]
		b := rings[(i+1)%len(rings)]
		for j := range targetN {
			nj := (j + 1) % targetN
			m.AddFace([]int{a[j], a[nj], b[nj], b[j]}, "sides", true)
		}
	}

	if !closed {
		first := rings[0]
		rev := make([]int, targetN)
		for j := range targetN {
			rev[j] = first[targetN-1-j]
		}
		m.AddFace(rev, "bottom", false)
		m.MarkSharpLoop(first, 1.0)

		last := rings[len(rings)-1]
		m.AddFace(last, "top", false)
		m.MarkSharpLoop(last, 1.0)
	}

	m.EnsureOutwardWinding()
	return m, nil
}

func resampleLoop3D(pts []Vec3, n int) []Vec3 {
	m := len(pts)
	cum := make([]float64, m+1)
	for i := range m {
		cum[i+1] = cum[i] + pts[(i+1)%m].Sub(pts[i]).Len()
	}
	total := cum[m]
	if total < 1e-12 {
		out := make([]Vec3, n)
		for i := range n {
			out[i] = pts[0]
		}
		return out
	}
	out := make([]Vec3, n)
	seg := 0
	for i := range n {
		target := total * float64(i) / float64(n)
		for seg+1 < m && cum[seg+1] < target {
			seg++
		}
		segLen := cum[seg+1] - cum[seg]
		var t float64
		if segLen > 1e-12 {
			t = (target - cum[seg]) / segLen
		}
		out[i] = pts[seg].Lerp(pts[(seg+1)%m], t)
	}
	return out
}

func alignRing3D(prev, curr []Vec3) []Vec3 {
	n := len(prev)
	bestCost := math.Inf(1)
	bestShift := 0
	bestRev := false
	for rev := range 2 {
		for shift := range n {
			var cost float64
			for j := range n {
				var idx int
				if rev == 0 {
					idx = (j + shift) % n
				} else {
					idx = (shift - j + n*2) % n
				}
				cost += prev[j].Sub(curr[idx]).LenSq()
			}
			if cost < bestCost {
				bestCost = cost
				bestShift = shift
				bestRev = rev == 1
			}
		}
	}
	out := make([]Vec3, n)
	for j := range n {
		var idx int
		if !bestRev {
			idx = (j + bestShift) % n
		} else {
			idx = (bestShift - j + n*2) % n
		}
		out[j] = curr[idx]
	}
	return out
}

// SweepOptions configures Sweep along a 3D path.
type SweepOptions struct {
	ProfileAxis *Vec3   // Optional direction of the first profile's X axis, projected onto its plane.
	PathScales  []Vec2  // Positive local X/Y scale per cleaned path point, including on closed sweeps.
	EndScale    float64 // scale multiplier at the end of the path; <=0 defaults to 1.0
	Twist       float64 // total twist angle in radians along the path
	Closed      bool    // connect last path point back to first as a closed loop
}

// Sweep sweeps a closed 2D profile along a 3D polyline path using a
// double-reflection rotation-minimizing frame (RMF) to prevent Frenet flips.
func Sweep(profile []Vec2, path []Vec3, opts SweepOptions) (*PolyMesh, error) {
	prof := cleanPoly2D(profile)
	if len(prof) < 3 {
		return nil, fmt.Errorf("sweep profile needs at least 3 distinct points, got %d", len(prof))
	}
	if math.Abs(signedArea2D(prof)) < 1e-12 {
		return nil, fmt.Errorf("sweep profile has zero area")
	}
	if signedArea2D(prof) < 0 {
		slices.Reverse(prof)
	}

	// Remove consecutive duplicate path points.
	pts := make([]Vec3, 0, len(path))
	for _, p := range path {
		if len(pts) > 0 && p.Sub(pts[len(pts)-1]).LenSq() < 1e-18 {
			continue
		}
		pts = append(pts, p)
	}
	if opts.Closed && len(pts) > 1 && pts[0].Sub(pts[len(pts)-1]).LenSq() < 1e-18 {
		pts = pts[:len(pts)-1]
	}
	minPath := 2
	if opts.Closed {
		minPath = 3
	}
	if len(pts) < minPath {
		return nil, fmt.Errorf("sweep path needs at least %d distinct points, got %d", minPath, len(pts))
	}

	endScale := opts.EndScale
	if endScale <= 0 {
		endScale = 1.0
	}

	nPath := len(pts)
	if len(opts.PathScales) > 0 {
		if len(opts.PathScales) != nPath {
			return nil, fmt.Errorf("sweep pathScales has %d pairs for %d distinct path points", len(opts.PathScales), nPath)
		}
		for i, sc := range opts.PathScales {
			if !(sc.X > 0 && sc.Y > 0) || math.IsInf(sc.X, 0) || math.IsInf(sc.Y, 0) {
				return nil, fmt.Errorf("sweep pathScales[%d] needs two positive finite factors", i)
			}
		}
	}
	// Compute unit tangents along the path.
	tangents := make([]Vec3, nPath)
	for i := range nPath {
		var t Vec3
		switch {
		case opts.Closed:
			prev := pts[(i+nPath-1)%nPath]
			next := pts[(i+1)%nPath]
			t = next.Sub(prev).Norm()
		case i == 0:
			t = pts[1].Sub(pts[0]).Norm()
		case i == nPath-1:
			t = pts[nPath-1].Sub(pts[nPath-2]).Norm()
		default:
			t = pts[i+1].Sub(pts[i-1]).Norm()
		}
		if t.LenSq() < 1e-12 {
			t = Vec3{0, 1, 0}
		}
		tangents[i] = t
	}

	// Build initial orthogonal frame (t0, r0, s0).
	t0 := tangents[0]
	ref := Vec3{0, 1, 0}
	if math.Abs(t0.Dot(ref)) > 0.9 {
		ref = Vec3{1, 0, 0}
	}
	if opts.ProfileAxis != nil {
		ref = opts.ProfileAxis.Norm()
		if t0.Cross(ref).LenSq() < 1e-18 {
			return nil, fmt.Errorf("sweep profileAxis must be nonzero and not parallel to the first tangent")
		}
	}
	r0 := ref.Sub(t0.Scale(ref.Dot(t0))).Norm()

	// Propagate Rotation-Minimizing Frame via double reflection (Wang et al. 2008).
	rights := make([]Vec3, nPath)
	ups := make([]Vec3, nPath)
	rights[0] = r0
	ups[0] = t0.Cross(r0).Norm()

	for i := 0; i+1 < nPath; i++ {
		v1 := pts[i+1].Sub(pts[i])
		c1 := v1.Dot(v1)
		if c1 < 1e-20 {
			rights[i+1] = rights[i]
			ups[i+1] = ups[i]
			continue
		}
		rL := rights[i].Sub(v1.Scale(2.0 / c1 * v1.Dot(rights[i])))
		tL := tangents[i].Sub(v1.Scale(2.0 / c1 * v1.Dot(tangents[i])))
		v2 := tangents[i+1].Sub(tL)
		c2 := v2.Dot(v2)
		var rNext Vec3
		if c2 < 1e-20 {
			rNext = rL
		} else {
			rNext = rL.Sub(v2.Scale(2.0 / c2 * v2.Dot(rL)))
		}
		rNext = rNext.Sub(tangents[i+1].Scale(rNext.Dot(tangents[i+1]))).Norm()
		rights[i+1] = rNext
		ups[i+1] = tangents[i+1].Cross(rNext).Norm()
	}

	// Compute cumulative arc length for smooth scale & twist parameterization.
	arcLen := make([]float64, nPath)
	for i := 1; i < nPath; i++ {
		arcLen[i] = arcLen[i-1] + pts[i].Sub(pts[i-1]).Len()
	}
	totalLen := arcLen[nPath-1]
	if opts.Closed {
		totalLen += pts[0].Sub(pts[nPath-1]).Len()
	}
	if totalLen < 1e-12 {
		totalLen = 1.0
	}

	// If closed, distribute closure twist error so frame nPath matches frame 0 seamlessly.
	closureTwist := 0.0
	if opts.Closed {
		v1 := pts[0].Sub(pts[nPath-1])
		c1 := v1.Dot(v1)
		if c1 >= 1e-20 {
			rL := rights[nPath-1].Sub(v1.Scale(2.0 / c1 * v1.Dot(rights[nPath-1])))
			tL := tangents[nPath-1].Sub(v1.Scale(2.0 / c1 * v1.Dot(tangents[nPath-1])))
			v2 := tangents[0].Sub(tL)
			c2 := v2.Dot(v2)
			rEnd := rL
			if c2 >= 1e-20 {
				rEnd = rL.Sub(v2.Scale(2.0 / c2 * v2.Dot(rL)))
			}
			rEnd = rEnd.Sub(tangents[0].Scale(rEnd.Dot(tangents[0]))).Norm()
			closureTwist = -math.Atan2(rEnd.Dot(ups[0]), rEnd.Dot(rights[0]))
		}
	}

	// Place profile rings along the path.
	sections := make([][]Vec3, nPath)
	for i := range nPath {
		u := arcLen[i] / totalLen
		sc := 1.0 + (endScale-1.0)*u
		if opts.Closed {
			sc = 1.0
		}
		scale := Vec2{sc, sc}
		if len(opts.PathScales) > 0 {
			scale = opts.PathScales[i]
		}
		tw := opts.Twist*u + closureTwist*u
		ct, st := math.Cos(tw), math.Sin(tw)
		rVec := rights[i].Scale(ct).Add(ups[i].Scale(st))
		uVec := ups[i].Scale(ct).Sub(rights[i].Scale(st))

		ring := make([]Vec3, len(prof))
		for j, p := range prof {
			ring[j] = pts[i].Add(rVec.Scale(p.X * scale.X)).Add(uVec.Scale(p.Y * scale.Y))
		}
		sections[i] = ring
	}

	m := NewPolyMesh()
	rings := make([][]int, nPath)
	nProf := len(prof)
	for i, sec := range sections {
		ring := make([]int, nProf)
		for j, p := range sec {
			ring[j] = m.AddVert(p)
		}
		rings[i] = ring
	}

	numBands := nPath - 1
	if opts.Closed {
		numBands = nPath
	}
	for i := range numBands {
		a := rings[i]
		b := rings[(i+1)%nPath]
		for j := range nProf {
			nj := (j + 1) % nProf
			m.AddFace([]int{a[j], a[nj], b[nj], b[j]}, "sides", true)
		}
	}

	if !opts.Closed {
		first := rings[0]
		rev := make([]int, nProf)
		for j := range nProf {
			rev[j] = first[nProf-1-j]
		}
		m.AddFace(rev, "cap", false)
		m.MarkSharpLoop(first, 1.0)

		last := rings[nPath-1]
		m.AddFace(last, "cap", false)
		m.MarkSharpLoop(last, 1.0)
	}

	m.EnsureOutwardWinding()
	return m, nil
}

// GearOptions configures an involute spur gear.
type GearOptions struct {
	Teeth         int     // number of teeth (>= 4)
	Module        float64 // pitch diameter / teeth (> 0)
	Thickness     float64 // axial height (> 0)
	PressureAngle float64 // pressure angle in radians (default 20 deg)
	BoreRadius    float64 // optional central circular bore radius (>= 0)
	BoreSegs      int     // segments for the bore hole (default 24)
}

// Gear builds a watertight involute spur gear centered at the origin (Y-up).
func Gear(opts GearOptions) (*PolyMesh, error) {
	if opts.Teeth < 4 {
		return nil, fmt.Errorf("gear teeth must be >= 4, got %d", opts.Teeth)
	}
	if opts.Module <= 0 {
		return nil, fmt.Errorf("gear module must be positive, got %g", opts.Module)
	}
	if opts.Thickness <= 0 {
		return nil, fmt.Errorf("gear thickness must be positive, got %g", opts.Thickness)
	}
	pa := opts.PressureAngle
	if pa <= 0 {
		pa = 20.0 * math.Pi / 180.0
	}
	if pa >= math.Pi/3 {
		return nil, fmt.Errorf("gear pressure angle must be < 60 deg, got %g rad", pa)
	}

	z := float64(opts.Teeth)
	m := opts.Module
	rp := 0.5 * m * z       // pitch radius
	rb := rp * math.Cos(pa) // base circle radius
	ra := rp + m            // addendum (outer) radius
	rf := rp - 1.25*m       // dedendum (root) radius
	if rf <= 0.1*m {
		rf = 0.1 * m
	}
	if opts.BoreRadius < 0 {
		return nil, fmt.Errorf("gear boreRadius must be non-negative, got %g", opts.BoreRadius)
	}
	if opts.BoreRadius >= rf*0.92 {
		return nil, fmt.Errorf("gear boreRadius (%g) is too large for root radius (%g)", opts.BoreRadius, rf)
	}

	// Involute function: inv(alpha) = tan(alpha) - alpha.
	invAlpha := math.Tan(pa) - pa
	halfToothAngle := math.Pi/(2*z) + invAlpha

	// Parameter t at addendum circle: r(t) = rb * sqrt(1 + t^2) => t = sqrt((r/rb)^2 - 1).
	tMax := 0.0
	if ra > rb {
		tMax = math.Sqrt((ra/rb)*(ra/rb) - 1)
	}
	tMin := 0.0
	if rf > rb {
		tMin = math.Sqrt((rf/rb)*(rf/rb) - 1)
	}

	const flankSteps = 4
	outer := make([]Vec2, 0, opts.Teeth*(2*flankSteps+4))
	pitchAngle := 2 * math.Pi / z

	for k := range opts.Teeth {
		center := float64(k) * pitchAngle
		// Root point before right flank.
		rStartAng := center - halfToothAngle - 0.12*pitchAngle
		outer = append(outer, Vec2{rf * math.Cos(rStartAng), rf * math.Sin(rStartAng)})

		// Rising involute flank (from root/base up to tip).
		if rf < rb {
			ang := center - halfToothAngle
			outer = append(outer, Vec2{rf * math.Cos(ang), rf * math.Sin(ang)})
		}
		for s := range flankSteps + 1 {
			t := tMin + (tMax-tMin)*float64(s)/float64(flankSteps)
			r := rb * math.Sqrt(1+t*t)
			invT := t - math.Atan(t)
			ang := center - halfToothAngle + invT
			outer = append(outer, Vec2{r * math.Cos(ang), r * math.Sin(ang)})
		}

		// Descending involute flank (from tip down to root/base).
		for s := flankSteps; s >= 0; s-- {
			t := tMin + (tMax-tMin)*float64(s)/float64(flankSteps)
			r := rb * math.Sqrt(1+t*t)
			invT := t - math.Atan(t)
			ang := center + halfToothAngle - invT
			outer = append(outer, Vec2{r * math.Cos(ang), r * math.Sin(ang)})
		}
		if rf < rb {
			ang := center + halfToothAngle
			outer = append(outer, Vec2{rf * math.Cos(ang), rf * math.Sin(ang)})
		}
	}

	var holes [][]Vec2
	if opts.BoreRadius > 0 {
		bSegs := opts.BoreSegs
		if bSegs < 8 {
			bSegs = 24
		}
		hole := make([]Vec2, bSegs)
		for i := range bSegs {
			th := -2 * math.Pi * float64(i) / float64(bSegs) // CW
			hole[i] = Vec2{opts.BoreRadius * math.Cos(th), opts.BoreRadius * math.Sin(th)}
		}
		holes = append(holes, hole)
	}

	mesh, err := Extrude2D(outer, holes, opts.Thickness)
	if err != nil {
		return nil, fmt.Errorf("gear: %w", err)
	}
	return mesh, nil
}

// ThreadOptions configures a watertight helical external screw thread.
type ThreadOptions struct {
	Radius float64 // major (outer) radius (> 0)
	Pitch  float64 // axial distance between adjacent crests (> 0)
	Turns  int     // number of full helical turns (>= 1)
	Depth  float64 // thread depth (0 defaults to 0.54 * pitch, clamped < 0.7 * radius)
	Segs   int     // angular segments per turn (default 24, >= 6)
}

// Thread builds a strictly watertight, manifold helical external screw thread
// centered at the origin along Y, with crisp trapezoidal/ISO crests and roots.
func Thread(opts ThreadOptions) (*PolyMesh, error) {
	if opts.Radius <= 0 {
		return nil, fmt.Errorf("thread radius must be positive, got %g", opts.Radius)
	}
	if opts.Pitch <= 0 {
		return nil, fmt.Errorf("thread pitch must be positive, got %g", opts.Pitch)
	}
	if opts.Turns < 1 {
		return nil, fmt.Errorf("thread turns must be >= 1, got %d", opts.Turns)
	}
	segs := opts.Segs
	if segs == 0 {
		segs = 24
	}
	if segs < 6 {
		return nil, fmt.Errorf("thread segments must be >= 6, got %d", segs)
	}
	depth := opts.Depth
	if depth <= 0 {
		depth = 0.54 * opts.Pitch
		if depth > 0.65*opts.Radius {
			depth = 0.65 * opts.Radius
		}
	}
	if depth >= opts.Radius {
		return nil, fmt.Errorf("thread depth (%g) must be less than radius (%g)", depth, opts.Radius)
	}

	rOuter := opts.Radius
	rCore := opts.Radius - depth
	pitch := opts.Pitch
	S := opts.Turns * segs
	totalH := float64(opts.Turns+2) * pitch
	yOffset := -0.5 * totalH

	m := NewPolyMesh()

	// Bottom flat ring B[0..segs-1] at y = yOffset, and top flat ring T[0..segs-1] at y = yOffset + totalH.
	B := make([]int, segs)
	T := make([]int, segs)
	for i := range segs {
		th := 2 * math.Pi * float64(i) / float64(segs)
		c, s := math.Cos(th), math.Sin(th)
		B[i] = m.AddVert(Vec3{rCore * c, yOffset, -rCore * s})
		T[i] = m.AddVert(Vec3{rCore * c, yOffset + totalH, -rCore * s})
	}

	// Helical root vertices R[0..S+segs] (so R[u+segs] is directly one pitch above R[u] at the same angle),
	// and crest vertices C1[0..S], C2[0..S] forming a crisp trapezoidal/ISO thread profile.
	R := make([]int, S+segs+1)
	for u := range S + segs + 1 {
		th := 2 * math.Pi * float64(u) / float64(segs)
		y := yOffset + (0.5+float64(u)/float64(segs))*pitch
		R[u] = m.AddVert(Vec3{rCore * math.Cos(th), y, -rCore * math.Sin(th)})
	}
	C1 := make([]int, S+1)
	C2 := make([]int, S+1)
	for u := range S + 1 {
		th := 2 * math.Pi * float64(u) / float64(segs)
		yBase := yOffset + (0.5+float64(u)/float64(segs))*pitch
		c, s := math.Cos(th), math.Sin(th)
		C1[u] = m.AddVert(Vec3{rOuter * c, yBase + 0.35*pitch, -rOuter * s})
		C2[u] = m.AddVert(Vec3{rOuter * c, yBase + 0.65*pitch, -rOuter * s})
	}

	// Main helical thread strips for u = 0..S-1.
	for u := range S {
		// Lower flank: R[u] -> R[u+1] -> C1[u+1] -> C1[u]
		m.AddFace([]int{R[u], R[u+1], C1[u+1], C1[u]}, "thread", true)
		// Crest flat: C1[u] -> C1[u+1] -> C2[u+1] -> C2[u]
		m.AddFace([]int{C1[u], C1[u+1], C2[u+1], C2[u]}, "thread", true)
		// Upper flank: C2[u] -> C2[u+1] -> R[u+1+segs] -> R[u+segs]
		m.AddFace([]int{C2[u], C2[u+1], R[u+1+segs], R[u+segs]}, "thread", true)

		// Mark crisp helical ridge and root edges.
		m.SetEdgeSharp(R[u], R[u+1], 1.0)
		m.SetEdgeSharp(C1[u], C1[u+1], 1.0)
		m.SetEdgeSharp(C2[u], C2[u+1], 1.0)
		m.SetEdgeSharp(R[u+segs], R[u+1+segs], 1.0)
	}

	// Start end-cap of thread ridge at u=0 (quad R[0] -> C1[0] -> C2[0] -> R[segs]).
	m.AddFace([]int{R[0], C1[0], C2[0], R[segs]}, "cap", false)
	m.SetEdgeSharp(R[0], C1[0], 1.0)
	m.SetEdgeSharp(C1[0], C2[0], 1.0)
	m.SetEdgeSharp(C2[0], R[segs], 1.0)
	m.SetEdgeSharp(R[segs], R[0], 1.0)

	// End end-cap of thread ridge at u=S (quad R[S] -> R[S+segs] -> C2[S] -> C1[S]).
	m.AddFace([]int{R[S], R[S+segs], C2[S], C1[S]}, "cap", false)
	m.SetEdgeSharp(R[S], R[S+segs], 1.0)
	m.SetEdgeSharp(R[S+segs], C2[S], 1.0)
	m.SetEdgeSharp(C2[S], C1[S], 1.0)
	m.SetEdgeSharp(C1[S], R[S], 1.0)

	// Bottom transition sleeve from B[0..segs-1] to R[0..segs] + closure triangle at theta=0.
	for i := range segs {
		ni := (i + 1) % segs
		m.AddFace([]int{B[i], B[ni], R[i+1], R[i]}, "sides", true)
	}
	m.AddFace([]int{B[0], R[0], R[segs]}, "sides", false)

	// Top transition sleeve from R[S..S+segs] to T[0..segs-1] + closure triangle at theta=0.
	for i := range segs {
		ni := (i + 1) % segs
		m.AddFace([]int{R[S+i], R[S+i+1], T[ni], T[i]}, "sides", true)
	}
	m.AddFace([]int{T[0], R[S+segs], R[S]}, "sides", false)

	// Bottom and top circular caps.
	revB := make([]int, segs)
	for i := range segs {
		revB[i] = B[segs-1-i]
	}
	m.AddFace(revB, "bottom", false)
	m.AddFace(T, "top", false)
	m.MarkSharpLoop(B, 1.0)
	m.MarkSharpLoop(T, 1.0)

	m.EnsureOutwardWinding()
	return m, nil
}
