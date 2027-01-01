package cadcore

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
)

// BevelOptions configures multi-segment chamfer/fillet edge beveling.
type BevelOptions struct {
	Edges    EdgeSelector
	Width    float64 // offset distance along adjacent faces (> 0)
	Segments int     // number of profile segments (>= 1; 1 = flat chamfer, >= 2 = circular fillet)
	Clamp    bool    // clamp the width of edges that hang together so faces never invert and bevels never cross

	// only, when not nil, lists the edges to bevel in place of Edges, and room is the share of an edge a clamped bevel may take at each of its ends, 0 for the most, bevelRoom.
	only []EdgeKey
	room float64
	// taper lets every corner of a chain of edges have a width of its own, so a tight spot narrows the bevel around it and not along the whole chain.
	taper bool
	// still leaves the lines between the facets of curved walls where they are, for a tapered bevel that would otherwise move those in its way.
	still bool
	// stray is how far moving such a line may cut the wall it is on, and moved, when not nil, is set when one moves.
	stray float64
	moved *bool
	// ctx, when not nil, stops the search for the widths of a bevel of outlines once it is done.
	ctx context.Context
}

// bevelRoom is the share of an edge that a bevel's clamp leaves it at each end, a little less than half so the two never meet.
const bevelRoom = 0.45

// straightRoom is that share for an edge whose other end the bevel hardly moves.
const straightRoom = 0.8

// edges returns the edges of m to bevel, whether or not they part coplanar faces.
func (o BevelOptions) edges(m *PolyMesh) []EdgeKey {
	if o.only != nil {
		return o.only
	}
	return m.SelectEdges(o.Edges)
}

type bevelCornerKey struct {
	face int
	vert int
}

type bevelProfileKey struct {
	edge EdgeKey
	vert int
}

// bevelFanItem is one face, or one run of coplanar faces, around a bevelled vertex v.
type bevelFanItem struct {
	face     int
	prevVert int // vertex before v in face (edgePrev = (v, prevVert) lies between fan[j] and fan[j+1])
	nextVert int // vertex after v in face  (edgeNext = (v, nextVert) lies between fan[j-1] and fan[j])
	edgePrev EdgeKey
	edgeNext EdgeKey
	// faces lists the coplanar faces this item stands for in CCW order: faces[0] owns edgeNext and the last owns edgePrev.
	faces []int
}

type bevelPatchFace struct {
	verts    []int
	material string
	smooth   bool
}

// BevelResult says what a bevel did: how many edges it bevelled, the narrowest width it applied, which clamping can make narrower than the one asked for, to how many edges it applied less than was asked, and how many it left alone because they border a chamfer the primitive was built with.
type BevelResult struct {
	Edges    int
	Width    float64
	Narrowed int

	Chamfered int

	// tight lists the ends of the edges a tapered bevel left hardly any width, narrow the vertices where it is less than half as wide as asked, and crowded those where it met the bevel of edges that do not hang together with its own.
	tight           [][2]Vec3
	narrow, crowded []Vec3
}

// bevelFlatCos is the cosine above which two faces sharing an edge count as
// one plane: the edge between them has nothing to bevel.
const bevelFlatCos = 1 - 1e-9

// Bevel bevels the selected edges of m with a multi-segment chamfer or
// circular-arc fillet, preserving watertightness, outward CCW winding,
// per-face tags/materials, and shading continuity. Edges between coplanar
// faces are never bevelled, and coplanar faces meeting at a bevelled corner
// move together as one face. With Clamp, edges that do not hang together are
// narrowed each as far as they need. A selection with no edge to bevel returns
// a copy of m and a BevelResult of no edges. Edges of a primitive's own chamfer,
// such as a gear's, are left out unless the selection names a tag.
func Bevel(m *PolyMesh, opts BevelOptions) (*PolyMesh, BevelResult, error) {
	chamfered := 0
	if m != nil && opts.only == nil && !opts.Edges.namesTag() {
		opts.only, chamfered = m.withoutChamfered(m.SelectEdges(opts.Edges))
	}
	out, res, err := bevelOr(m, opts, func() (*PolyMesh, BevelResult, error) { return bevelFlat(m, opts) })
	res.Chamfered = chamfered
	return out, res, err
}

// withoutChamfered returns the edges that border no chamfer a primitive was built with, and how many do: a second bevel on them would eat into the chamfer. It returns nil when none does.
func (m *PolyMesh) withoutChamfered(edges []EdgeKey) ([]EdgeKey, int) {
	if !slices.ContainsFunc(m.Faces, func(f Face) bool { return f.Tag == chamferTag }) {
		return nil, 0
	}
	adj := buildAdjacency(m)
	kept := make([]EdgeKey, 0, len(edges))
	for _, e := range edges {
		if !slices.ContainsFunc(adj.edgeFaces[e], func(f int) bool { return m.Faces[f].Tag == chamferTag }) {
			kept = append(kept, e)
		}
	}
	if len(kept) == len(edges) {
		return nil, 0
	}
	return kept, len(edges) - len(kept)
}

// bevelOr is Bevel with flat, which returns what bevelFlat makes of m, for a caller that already has it.
func bevelOr(m *PolyMesh, opts BevelOptions, flat func() (*PolyMesh, BevelResult, error)) (*PolyMesh, BevelResult, error) {
	out, res, err := bevelEdges(m, opts, nil)
	if m == nil || len(m.Faces) == 0 || opts.Width <= 0 || err == nil && res.Edges == 0 {
		return out, res, err
	}
	crosses := func(p *PolyMesh) bool {
		n, _ := p.SelfIntersections()
		return n > 0
	}
	crossed := err == nil && crosses(out)
	if err == nil && res.Narrowed == 0 && !crossed {
		return out, res, nil
	}
	// A curved seam, such as one a boolean left between two cylinders, borders face fragments of all sizes: the setbacks clamp to the smallest and the corners degenerate. Rolling a ball along the seam rounds it instead.
	if err != nil && opts.Segments > 1 && strings.Contains(err.Error(), "non-manifold") {
		if f, n, ferr := filletSweep(m, opts.edges(m), opts.Width, opts.Segments); ferr == nil {
			return f, BevelResult{Edges: n, Width: opts.Width}, nil
		}
	}
	// The pieces booleans cut flat faces into, or edges elsewhere on the part, can hold the whole bevel to a sliver's width, fold its corners or hide that two bevels cross. Whole flat faces and a width for each chain of edges narrow only what has no room.
	if f, fres, ferr := flat(); ferr == nil {
		wider := fres.Narrowed < res.Narrowed || fres.Width > res.Width*(1+1e-9)
		if err != nil || (crossed || wider) && !crosses(f) {
			return f, fres, nil
		}
	}
	return out, res, err
}

// bevelEdges is Bevel without its fallbacks. With outlines, m is their mesh and each chain of edges is clamped on its own.
func bevelEdges(m *PolyMesh, opts BevelOptions, outlines *flatOutlines) (*PolyMesh, BevelResult, error) {
	if m == nil || len(m.Faces) == 0 {
		return nil, BevelResult{}, fmt.Errorf("bevel: empty mesh")
	}
	if opts.Width <= 0 {
		return nil, BevelResult{}, fmt.Errorf("bevel: width must be positive, got %g", opts.Width)
	}
	segs := opts.Segments
	if segs <= 0 {
		segs = 1
	}

	// Build half-edge adjacency and verify closed manifold input.
	type halfEdge struct{ a, b int }
	heFace := make(map[halfEdge]int, len(m.Faces)*4)
	faceVertPos := make([]map[int]int, len(m.Faces))
	vertAnyFace := make([]int, len(m.Verts))
	for i := range vertAnyFace {
		vertAnyFace[i] = -1
	}
	for fi, f := range m.Faces {
		nv := len(f.Verts)
		faceVertPos[fi] = make(map[int]int, nv)
		for i := range nv {
			a, b := f.Verts[i], f.Verts[(i+1)%nv]
			heFace[halfEdge{a, b}] = fi
			faceVertPos[fi][a] = i
			if vertAnyFace[a] < 0 {
				vertAnyFace[a] = fi
			}
		}
	}

	// An edge between two coplanar faces is flat: it is not bevelled, and the
	// corner code treats the faces on either side as one.
	faceNorm := make([]Vec3, len(m.Faces))
	for fi, f := range m.Faces {
		faceNorm[fi] = m.FaceNormalArea(f.Verts).Norm()
	}
	if outlines != nil {
		faceNorm = outlines.norm
	}
	flat := make(map[EdgeKey]bool)
	for he, fi := range heFace {
		if he.a > he.b {
			continue
		}
		if fj, ok := heFace[halfEdge{he.b, he.a}]; ok && faceNorm[fi].Dot(faceNorm[fj]) > bevelFlatCos {
			flat[MakeEdgeKey(he.a, he.b)] = true
		}
	}

	var selEdges []EdgeKey
	if outlines != nil {
		selEdges = outlines.sel
	} else {
		for _, ek := range opts.edges(m) {
			if !flat[ek] {
				selEdges = append(selEdges, ek)
			}
		}
	}
	if len(selEdges) == 0 {
		return m.Clone(), BevelResult{}, nil
	}
	isSel := make(map[EdgeKey]bool, len(selEdges))
	for _, ek := range selEdges {
		isSel[ek] = true
	}

	// Walk outward CCW cyclic fan of incident faces around each vertex.
	vertFans := make([][]bevelFanItem, len(m.Verts))
	vertSelCount := make([]int, len(m.Verts))

	for v := range m.Verts {
		startF := vertAnyFace[v]
		if startF < 0 {
			continue
		}
		var fan []bevelFanItem
		curF := startF
		visited := make(map[int]bool)
		for !visited[curF] {
			visited[curF] = true
			f := m.Faces[curF]
			nv := len(f.Verts)
			pos := faceVertPos[curF][v]
			prevV := f.Verts[(pos+nv-1)%nv]
			nextV := f.Verts[(pos+1)%nv]
			item := bevelFanItem{
				face:     curF,
				prevVert: prevV,
				nextVert: nextV,
				edgePrev: MakeEdgeKey(v, prevV),
				edgeNext: MakeEdgeKey(v, nextV),
				faces:    []int{curF},
			}
			fan = append(fan, item)
			if isSel[item.edgeNext] {
				vertSelCount[v]++
			}
			// Next face CCW around v shares edge (prevV -> v) in reverse as (v -> prevV).
			nextF, ok := heFace[halfEdge{v, prevV}]
			if !ok {
				return nil, BevelResult{}, fmt.Errorf("bevel: input mesh is not a closed manifold at vertex %d", v)
			}
			curF = nextF
		}
		vertFans[v] = fan
	}

	// straight marks the vertices that just two bevelled edges meet at, nearly in line, for a bevel with room.
	straight := make([]bool, len(m.Verts))
	through := make([]*[2]bevelSide, len(m.Verts))
	if opts.room > 0 {
		straight = m.straightOn(selEdges)
	}

	// Clamp bevel width so no affected edge collapses or inverts: a corner may
	// travel at most 0.45 of any edge it moves along, so the two ends of an edge
	// never meet. A corner between two bevelled edges travels along each by
	// width*cot(angle/2), and not at all at a reflex corner; a corner sliding
	// down an unbevelled edge travels along it by about the width, and along the
	// bevelled edge by width*cot(angle). An edge bevelled on both sides of both
	// its ends may be crossed by one end as far as the other leaves room, so a
	// short edge between a convex and a concave arc, whose ends move the same way,
	// holds nothing back. The chains of outlines are clamped each on their own, and the edges of a mesh of faces all together.
	chain, widths := make([]int, len(m.Verts)), []float64{opts.Width}
	if outlines != nil {
		chain, widths = outlines.chain, slices.Repeat(widths, len(outlines.limit))
	}
	if opts.Clamp {
		room := opts.room
		if room == 0 {
			room = bevelRoom
		}
		// The bevel hardly moves a vertex its edges run nearly straight on through, so the corner at the other end of an edge to one may take most of it.
		roomTo := func(u int) float64 {
			if straight[u] {
				return straightRoom
			}
			return room
		}
		maxW := slices.Repeat([]float64{math.Inf(1)}, len(widths))
		if outlines != nil {
			copy(maxW, outlines.limit)
		}
		// travel holds how far, for a width of 1, the corner between two bevelled edges moves along the directed edge that starts there and the one that ends there; it is below 0 at a reflex corner.
		type ends struct {
			start, end       float64
			hasStart, hasEnd bool
		}
		travel := map[halfEdge]ends{}
		shares := opts.room == 0
		for v := range m.Verts {
			if !shares || vertSelCount[v] == 0 {
				continue
			}
			fan, _ := bevelSectors(vertFans[v], flat)
			for _, it := range fan {
				if !isSel[it.edgeNext] || !isSel[it.edgePrev] {
					continue
				}
				dIn, dOut := m.Verts[it.prevVert].Sub(m.Verts[v]).Norm(), m.Verts[it.nextVert].Sub(m.Verts[v]).Norm()
				cr := dOut.Cross(dIn)
				sinT := cr.Len()
				if sinT < 1e-9 {
					continue
				}
				t := (1 + dIn.Dot(dOut)) / sinT
				if cr.Dot(faceNorm[it.face]) < 0 {
					t = -t
				}
				out, in := halfEdge{v, it.nextVert}, halfEdge{it.prevVert, v}
				o, i := travel[out], travel[in]
				o.start, o.hasStart = t, true
				i.end, i.hasEnd = t, true
				travel[out], travel[in] = o, i
			}
		}
		// share is how far an end that moves by t of the directed edge e counts against half of it.
		share := func(e halfEdge, t float64) float64 {
			if at := travel[e]; at.hasStart && at.hasEnd {
				return max(0, (at.start+at.end)/2)
			}
			return t
		}
		for v := range m.Verts {
			if vertSelCount[v] == 0 {
				continue
			}
			limit := func(u int, edgeLen, travel float64) {
				if travel > 1e-12 {
					maxW[chain[v]] = math.Min(maxW[chain[v]], roomTo(u)*edgeLen/travel)
				}
			}
			fan, _ := bevelSectors(vertFans[v], flat)
			pV := m.Verts[v]
			if straight[v] {
				if sides, ok := runsOn(fan, isSel, faceNorm); ok {
					through[v] = &sides
					for _, u := range [2]int{sides[0].prev, sides[0].next} {
						limit(u, m.Verts[u].Sub(pV).Len(), sides[0].turn(m, v))
					}
					continue
				}
			}
			for _, it := range fan {
				sNext, sPrev := isSel[it.edgeNext], isSel[it.edgePrev]
				if !sNext && !sPrev {
					continue
				}
				uIn, uOut := m.Verts[it.prevVert].Sub(pV), m.Verts[it.nextVert].Sub(pV)
				lIn, lOut := uIn.Len(), uOut.Len()
				if !sPrev {
					limit(it.prevVert, lIn, 1)
				}
				if !sNext {
					limit(it.nextVert, lOut, 1)
				}
				if lIn < 1e-12 || lOut < 1e-12 {
					continue
				}
				dIn, dOut := uIn.Scale(1/lIn), uOut.Scale(1/lOut)
				cr := dOut.Cross(dIn)
				sinT, cosT := cr.Len(), dIn.Dot(dOut)
				if sinT < 1e-9 {
					continue
				}
				switch {
				case sNext && sPrev:
					if cr.Dot(faceNorm[it.face]) >= 0 {
						limit(it.prevVert, lIn, share(halfEdge{it.prevVert, v}, (1+cosT)/sinT))
						limit(it.nextVert, lOut, share(halfEdge{v, it.nextVert}, (1+cosT)/sinT))
					}
				case sNext:
					limit(it.nextVert, lOut, cosT/sinT)
				default:
					limit(it.prevVert, lIn, cosT/sinT)
				}
			}
		}
		for c := range widths {
			if widths[c] > maxW[c] {
				widths[c] = maxW[c]
			}
		}
	}
	res := BevelResult{Edges: len(selEdges), Width: slices.Min(widths)}
	if res.Width < 1e-9 || math.IsInf(res.Width, 0) {
		return nil, BevelResult{}, fmt.Errorf("bevel: effective width %g is too small after clamping", res.Width)
	}
	for _, ek := range selEdges {
		if widths[chain[ek.A]] < opts.Width*(1-1e-9) {
			res.Narrowed++
		}
	}
	if outlines != nil {
		outlines.width = widths
	}

	out := NewPolyMesh()
	// Untouched vertices keep a direct mapping.
	origVertIdx := make([]int, len(m.Verts))
	for v := range m.Verts {
		origVertIdx[v] = -1
		if vertSelCount[v] == 0 {
			origVertIdx[v] = out.AddVert(m.Verts[v])
		}
	}

	// For each (face, vert) corner, store the list of output vertex indices that
	// replace vert in face (usually 1 vertex, or s+1 vertices for a k==1, deg==3 cap,
	// or 2 vertices when an adjacent unselected edge has a slid neighbor).
	cornerRepl := make(map[bevelCornerKey][]int, len(m.Faces)*4)

	// For each selected edge endpoint (edge, v), store the s+1 profile vertex indices
	// ordered in outward CCW direction around v (from fan[j-1] to fan[j], where
	// edge == fan[j].edgeNext == fan[j-1].edgePrev).
	edgeProfile := make(map[bevelProfileKey][]int, len(selEdges)*2)
	// chordExtra holds, for a profile ending inside a flat region split into
	// several faces, the vertices where the flat edges cross each chord
	// profile[i] -> profile[i+1], in that order.
	chordExtra := make(map[bevelProfileKey][][]int)

	// Store extra corner patch faces to emit after building all vertices.
	var cornerPatches []bevelPatchFace

	// Helper: compute offset distance along edge e=(v, u) inside face f when adjacent edge is beveled.
	slideDistAlong := func(v, u, other int) float64 {
		uEdge := m.Verts[u].Sub(m.Verts[v])
		eLen := uEdge.Len()
		if eLen < 1e-12 {
			return 0
		}
		d1 := uEdge.Scale(1.0 / eLen)
		d2 := m.Verts[other].Sub(m.Verts[v]).Norm()
		sinT := d1.Cross(d2).Len()
		dist := widths[chain[v]]
		if sinT > 1e-4 {
			dist /= sinT
		}
		if most := bevelReach(straight[u]) * eLen; dist > most {
			dist = most
		}
		return dist
	}

	// Helper: compute offset corner inside face fi when BOTH e_in and e_out are selected.
	bothInsetPos := func(fi, v, prevV, nextV int) Vec3 {
		effWidth := widths[chain[v]]
		uIn := m.Verts[prevV].Sub(m.Verts[v])
		uOut := m.Verts[nextV].Sub(m.Verts[v])
		lIn, lOut := uIn.Len(), uOut.Len()
		if lIn < 1e-12 || lOut < 1e-12 {
			return m.Verts[v]
		}
		dIn := uIn.Scale(1.0 / lIn)
		dOut := uOut.Scale(1.0 / lOut)
		fn := faceNorm[fi]
		cr := dOut.Cross(dIn)
		sinT := cr.Len()
		if sinT > 1e-4 {
			sign := 1.0
			if cr.Dot(fn) < 0 {
				sign = -1.0
			}
			// The corner where the two offset edges meet, pulled straight back toward v when it would travel more than 0.45 of either edge and no clamp has seen to it that its ends do not meet.
			d := dIn.Add(dOut).Scale(sign * effWidth / sinT)
			if opts.Clamp && opts.room == 0 {
				return m.Verts[v].Add(d)
			}
			scale := 1.0
			if t, most := d.Dot(dIn), bevelReach(straight[prevV])*lIn; t > most {
				scale = math.Min(scale, most/t)
			}
			if t, most := d.Dot(dOut), bevelReach(straight[nextV])*lOut; t > most {
				scale = math.Min(scale, most/t)
			}
			return m.Verts[v].Add(d.Scale(scale))
		}
		inward := fn.Cross(dOut).Norm()
		return m.Verts[v].Add(inward.Scale(effWidth))
	}

	// Finishing gives a bevel between two materials that of which the part has less, a boss's or a bore's rather than the body's, all the way round, and a corner that of most of the bevels that meet at it.
	area := map[string]float64{}
	if opts.only != nil {
		for fi, f := range m.Faces {
			area[f.Material] += m.FaceNormalArea(f.Verts).Dot(faceNorm[fi])
		}
	}
	edgeMaterial := func(e EdgeKey) string {
		a, b := m.Faces[heFace[halfEdge{e.A, e.B}]].Material, m.Faces[heFace[halfEdge{e.B, e.A}]].Material
		if a == "" || b != "" && opts.only != nil && (area[b] < area[a] || area[b] == area[a] && b < a) {
			return b
		}
		return a
	}

	// Process every vertex v that has at least 1 selected incident edge.
	for v := range m.Verts {
		k := vertSelCount[v]
		if k == 0 {
			continue
		}
		fan, merged := bevelSectors(vertFans[v], flat)
		if len(fan) < 2 {
			return nil, BevelResult{}, fmt.Errorf("bevel: vertex %d at %v has no corner to bevel", v, m.Verts[v])
		}
		deg := len(fan)
		pV := m.Verts[v]

		// Determine primary material for corner patches at v.
		patchMat := m.Faces[fan[0].face].Material
		if opts.only != nil {
			most, count := 0, map[string]int{}
			for _, it := range fan {
				if !isSel[it.edgeNext] {
					continue
				}
				mat := edgeMaterial(it.edgeNext)
				count[mat]++
				if n := count[mat]; n > most || n == most && (area[mat] < area[patchMat] || area[mat] == area[patchMat] && mat < patchMat) {
					most, patchMat = n, mat
				}
			}
		}

		// Case A: k == 1 (dead-end of a single selected edge).
		if k == 1 && (!merged || deg == 3) {
			// Find j such that fan[j].edgeNext is the single selected edge.
			selJ := -1
			for j := range deg {
				if isSel[fan[j].edgeNext] {
					selJ = j
					break
				}
			}
			jPrev := (selJ + deg - 1) % deg
			fPrev := fan[jPrev] // edgePrev is selected, edgeNext is unselected
			fCurr := fan[selJ]  // edgeNext is selected, edgePrev is unselected
			ek := fCurr.edgeNext

			// Slide fPrev along its unselected edgeNext, and fCurr along its unselected edgePrev.
			dPrev := slideDistAlong(v, fPrev.nextVert, fPrev.prevVert)
			pPrev := pV.Add(m.Verts[fPrev.nextVert].Sub(pV).Norm().Scale(dPrev))
			vPrevIdx := out.AddVert(pPrev)

			dCurr := slideDistAlong(v, fCurr.prevVert, fCurr.nextVert)
			pCurr := pV.Add(m.Verts[fCurr.prevVert].Sub(pV).Norm().Scale(dCurr))
			vCurrIdx := out.AddVert(pCurr)

			for _, fi := range fPrev.faces {
				cornerRepl[bevelCornerKey{fi, v}] = []int{vPrevIdx}
			}
			for _, fi := range fCurr.faces {
				cornerRepl[bevelCornerKey{fi, v}] = []int{vCurrIdx}
			}

			// Build circular arc profile from pPrev to pCurr with control point pV.
			prof := buildArcProfile(out, vPrevIdx, vCurrIdx, pPrev, pV, pCurr, segs)
			edgeProfile[bevelProfileKey{ek, v}] = prof

			if deg == 3 {
				// The single remaining unselected face walks prevVert (fPrev.nextVert) -> v -> nextVert (fCurr.prevVert),
				// which matches prof (vPrevIdx -> ... -> vCurrIdx) directly.
				jOther := (selJ + 1) % deg
				fOther := fan[jOther]
				if len(fOther.faces) == 1 {
					cornerRepl[bevelCornerKey{fOther.face, v}] = slices.Clone(prof)
				} else {
					// The profile cuts across the flat edges between the coplanar faces: each face takes the stretch between the edges on its sides.
					extra, patch, err := splitDeadEndProfile(m, out, v, faceNorm[fOther.face], fOther.faces, prof, cornerRepl)
					if err != nil {
						return nil, BevelResult{}, err
					}
					chordExtra[bevelProfileKey{ek, v}] = extra
					if patch != nil {
						cornerPatches = append(cornerPatches, bevelPatchFace{verts: patch, material: patchMat, smooth: false})
					}
				}
			} else {
				// Keep original vertex v for unselected faces, insert vCurrIdx on fCurr's neighbor
				// and vPrevIdx on fPrev's neighbor, and close the bevel end with a triangle fan from v.
				vCenter := out.AddVert(pV)
				origVertIdx[v] = vCenter
				for step := 1; step < deg-1; step++ {
					j := (selJ + step) % deg
					fj := fan[j]
					switch {
					case step == 1 && step == deg-2:
						cornerRepl[bevelCornerKey{fj.face, v}] = []int{vPrevIdx, vCenter, vCurrIdx}
					case step == 1:
						cornerRepl[bevelCornerKey{fj.face, v}] = []int{vCenter, vCurrIdx}
					case step == deg-2:
						cornerRepl[bevelCornerKey{fj.face, v}] = []int{vPrevIdx, vCenter}
					default:
						cornerRepl[bevelCornerKey{fj.face, v}] = []int{vCenter}
					}
				}
				// Fan cap triangles: prof[i] -> prof[i+1] -> vCenter (CCW around v).
				for i := range segs {
					cornerPatches = append(cornerPatches, bevelPatchFace{
						verts:    []int{prof[i], prof[i+1], vCenter},
						material: patchMat,
						smooth:   segs >= 2,
					})
				}
			}
			continue
		}

		// Where the edges run on through v past lines between the facets of curved walls, the bevel's sides run on beside them and take the lines' ends along, however steeply the lines come in.
		if through[v] != nil {
			var ends [2]int
			var pts [2]Vec3
			for j, side := range through[v] {
				pts[j] = side.at(m, v, widths[chain[v]])
				ends[j] = out.AddVert(pts[j])
				for _, fi := range side.faces {
					cornerRepl[bevelCornerKey{fi, v}] = []int{ends[j]}
				}
			}
			prof := buildArcProfile(out, ends[1], ends[0], pts[1], pV, pts[0], segs)
			edgeProfile[bevelProfileKey{MakeEdgeKey(v, through[v][0].next), v}] = prof
			back := slices.Clone(prof)
			slices.Reverse(back)
			edgeProfile[bevelProfileKey{MakeEdgeKey(v, through[v][0].prev), v}] = back
			continue
		}

		// A vertex partway along an edge has only the two faces beside it, or two runs of coplanar ones, whose bevel runs straight on.
		if k == 2 && deg == 2 {
			var ends [2]int
			var pts [2]Vec3
			for j, it := range fan {
				pts[j] = bothInsetPos(it.face, v, it.prevVert, it.nextVert)
				ends[j] = out.AddVert(pts[j])
				for _, fi := range it.faces {
					cornerRepl[bevelCornerKey{fi, v}] = []int{ends[j]}
				}
			}
			prof := buildArcProfile(out, ends[1], ends[0], pts[1], pV, pts[0], segs)
			edgeProfile[bevelProfileKey{fan[0].edgeNext, v}] = prof
			back := slices.Clone(prof)
			slices.Reverse(back)
			edgeProfile[bevelProfileKey{fan[0].edgePrev, v}] = back
			continue
		}

		// Case B: k == 2 and the two selected edges are adjacent in the fan (1 face between them)
		// AND only 1 unselected edge separates them on the other side (deg == 3, e.g. top_rim on box/cylinder!).
		if k == 2 && deg == 3 {
			// Find the face that has BOTH edges selected.
			bothJ := -1
			for j := range 3 {
				if isSel[fan[j].edgeNext] && isSel[fan[j].edgePrev] {
					bothJ = j
					break
				}
			}
			if bothJ >= 0 {
				fBoth := fan[bothJ]
				fLeft := fan[(bothJ+2)%3]  // shares fBoth.edgeNext (as its edgePrev)
				fRight := fan[(bothJ+1)%3] // shares fBoth.edgePrev (as its edgeNext)
				// Unselected edge is shared between fLeft.edgeNext and fRight.edgePrev.
				unVert := fLeft.nextVert

				pIn := bothInsetPos(fBoth.face, v, fBoth.prevVert, fBoth.nextVert)
				vIn := out.AddVert(pIn)

				dL := slideDistAlong(v, unVert, fLeft.prevVert)
				dR := slideDistAlong(v, unVert, fRight.nextVert)
				dUn := math.Min(dL, dR)
				pOut := pV.Add(m.Verts[unVert].Sub(pV).Norm().Scale(dUn))
				vOut := out.AddVert(pOut)

				for _, fi := range fBoth.faces {
					cornerRepl[bevelCornerKey{fi, v}] = []int{vIn}
				}
				for _, fi := range slices.Concat(fLeft.faces, fRight.faces) {
					cornerRepl[bevelCornerKey{fi, v}] = []int{vOut}
				}

				// Profile from vOut (fLeft) -> vIn (fBoth) for fBoth.edgeNext:
				profOutToIn := buildArcProfile(out, vOut, vIn, pOut, pV, pIn, segs)
				edgeProfile[bevelProfileKey{fBoth.edgeNext, v}] = profOutToIn

				// Profile from vIn (fBoth) -> vOut (fRight) for fBoth.edgePrev is exact reverse!
				profInToOut := slices.Clone(profOutToIn)
				slices.Reverse(profInToOut)
				edgeProfile[bevelProfileKey{fBoth.edgePrev, v}] = profInToOut
				continue
			}
		}

		// Case C: General corner (k >= 2, including k == 3 box corners, k == 4 quad corners,
		// k >= 5 pole corners, and k == 2 on valence >= 4 vertices like cylinder/grid rims),
		// and every corner whose faces include coplanar neighbours, such as the triangles a
		// boolean leaves: each run of coplanar faces acts as one face here.
		// Step C1: Compute corner vertex index for each face fan[j], sharing across any
		// unselected edge whose two incident faces both slide along it.
		faceCornerIdx := make([]int, deg)
		for j := range deg {
			faceCornerIdx[j] = -1
		}

		// First handle shared unselected edges between two faces that both have their OTHER edge selected.
		for j := range deg {
			fA := fan[j]
			fB := fan[(j+1)%deg]
			// Edge between fA and fB is fA.edgePrev == fB.edgeNext.
			if isSel[fA.edgePrev] {
				continue
			}
			aSel := isSel[fA.edgeNext]
			bSel := isSel[fB.edgePrev]
			if aSel && bSel {
				unVert := fA.prevVert
				dA := slideDistAlong(v, unVert, fA.nextVert)
				dB := slideDistAlong(v, unVert, fB.prevVert)
				d := math.Min(dA, dB)
				pos := pV.Add(m.Verts[unVert].Sub(pV).Norm().Scale(d))
				idx := out.AddVert(pos)
				faceCornerIdx[j] = idx
				faceCornerIdx[(j+1)%deg] = idx
			}
		}

		// Now fill remaining faces around v.
		needCenterV := false
		for j := range deg {
			if faceCornerIdx[j] >= 0 {
				continue
			}
			fj := fan[j]
			sNext := isSel[fj.edgeNext]
			sPrev := isSel[fj.edgePrev]
			switch {
			case sNext && sPrev:
				pos := bothInsetPos(fj.face, v, fj.prevVert, fj.nextVert)
				faceCornerIdx[j] = out.AddVert(pos)
			case sNext && !sPrev:
				d := slideDistAlong(v, fj.prevVert, fj.nextVert)
				pos := pV.Add(m.Verts[fj.prevVert].Sub(pV).Norm().Scale(d))
				faceCornerIdx[j] = out.AddVert(pos)
			case !sNext && sPrev:
				d := slideDistAlong(v, fj.nextVert, fj.prevVert)
				pos := pV.Add(m.Verts[fj.nextVert].Sub(pV).Norm().Scale(d))
				faceCornerIdx[j] = out.AddVert(pos)
			default:
				needCenterV = true
			}
		}
		vCenter := -1
		if needCenterV {
			vCenter = out.AddVert(pV)
			for j := range deg {
				if faceCornerIdx[j] < 0 {
					faceCornerIdx[j] = vCenter
				}
			}
		}

		// Assign cornerRepl for each face, inserting slid neighbor vertices along unselected edges
		// so there are zero T-junctions.
		for j := range deg {
			fj := fan[j]
			cCurr := faceCornerIdx[j]
			for _, fi := range fj.faces {
				cornerRepl[bevelCornerKey{fi, v}] = []int{cCurr}
			}
			if !isSel[fj.edgeNext] && !isSel[fj.edgePrev] {
				// Unselected face: may need to insert neighbor slid vertices on edgeNext/edgePrev.
				// The face owning edgePrev takes the next corner and the one owning edgeNext the previous.
				first, last := fj.faces[0], fj.faces[len(fj.faces)-1]
				if cNextFace := faceCornerIdx[(j+1)%deg]; cNextFace != cCurr {
					key := bevelCornerKey{last, v}
					cornerRepl[key] = append([]int{cNextFace}, cornerRepl[key]...)
				}
				if cPrevFace := faceCornerIdx[(j+deg-1)%deg]; cPrevFace != cCurr {
					key := bevelCornerKey{first, v}
					cornerRepl[key] = append(cornerRepl[key], cPrevFace)
				}
			}
		}

		// Step C2: Build profiles for each selected edge around v and collect the closed corner loop.
		type sideArc struct {
			verts []int // length segs+1 (or 2 for unselected bridge)
			ctrl  Vec3
		}
		var sides []sideArc
		var loopVerts []int
		oneBevel := false
		allSelected := (k == deg)

		for j := range deg {
			fj := fan[j]
			jPrev := (j + deg - 1) % deg
			c0 := faceCornerIdx[jPrev]
			c1 := faceCornerIdx[j]
			if isSel[fj.edgeNext] {
				// Compute edge control point along fj.edgeNext.
				otherV := fj.nextVert
				eDir := m.Verts[otherV].Sub(pV).Norm()
				p0, p1 := out.Verts[c0], out.Verts[c1]
				tProj := 0.5 * (p0.Sub(pV).Dot(eDir) + p1.Sub(pV).Dot(eDir))
				if tProj < 0 {
					tProj = 0
				}
				ctrl := pV.Add(eDir.Scale(tProj))
				var prof []int
				if opts.room > 0 && k == 2 && len(sides) == 1 && sides[0].verts[0] == c1 && sides[0].verts[segs] == c0 {
					// The faces either side of the two edges slide as one, so one bevel runs straight on into the other. Bevel leaves such a seam to filletSweep, which does not narrow it.
					prof = slices.Clone(sides[0].verts)
					slices.Reverse(prof)
					oneBevel = true
				} else {
					prof = buildArcProfile(out, c0, c1, p0, ctrl, p1, segs)
				}
				edgeProfile[bevelProfileKey{fj.edgeNext, v}] = prof
				sides = append(sides, sideArc{verts: prof, ctrl: ctrl})
				loopVerts = append(loopVerts, prof[:len(prof)-1]...)
			} else if c0 != c1 {
				// Unselected edge separating two different corner vertices (e.g. slid vs vCenter).
				loopVerts = append(loopVerts, c0)
			}
		}

		// Step C3: Emit the corner patch filling loopVerts (CCW around v).
		if oneBevel || len(loopVerts) < 3 {
			continue
		}
		if segs == 1 {
			cornerPatches = append(cornerPatches, bevelPatchFace{
				verts:    loopVerts,
				material: patchMat,
				smooth:   false,
			})
			continue
		}

		switch {
		case allSelected && k == 3:
			// Exact 3-way rational Bezier triangular fillet patch matching all 3 boundary arcs!
			emitTriCornerPatch(out, sides[0].verts, sides[1].verts, sides[2].verts,
				sides[0].ctrl, sides[1].ctrl, sides[2].ctrl, segs, patchMat, &cornerPatches)
		case allSelected && k == 4:
			// Exact 4-way bilinear/spherical quad grid matching all 4 boundary arcs!
			emitQuadCornerPatch(out, sides[0].verts, sides[1].verts, sides[2].verts, sides[3].verts,
				pV, segs, patchMat, &cornerPatches)
		default:
			// General N-gon corner patch: add smoothed center vertex and radiate triangles.
			var sum Vec3
			for _, vi := range loopVerts {
				sum = sum.Add(out.Verts[vi])
			}
			avg := sum.Scale(1.0 / float64(len(loopVerts)))
			// Lift center slightly toward pV for rounded fillet curvature.
			centerPos := avg.Lerp(pV, 0.35)
			cIdx := out.AddVert(centerPos)
			nL := len(loopVerts)
			for i := range nL {
				cornerPatches = append(cornerPatches, bevelPatchFace{
					verts:    []int{loopVerts[i], loopVerts[(i+1)%nL], cIdx},
					material: patchMat,
					smooth:   true,
				})
			}
		}
	}

	// Emit all modified original faces.
	var rings []flatRing
	for fi, f := range m.Faces {
		var newVerts, from []int
		for _, v := range f.Verts {
			if repl, ok := cornerRepl[bevelCornerKey{fi, v}]; ok {
				newVerts = append(newVerts, repl...)
			} else {
				newVerts = append(newVerts, origVertIdx[v])
			}
			for len(from) < len(newVerts) {
				from = append(from, v)
			}
		}
		if outlines != nil {
			rings = append(rings, flatRing{verts: newVerts, from: from, outline: fi})
			continue
		}
		// Deduplicate adjacent identical vertices if any.
		newVerts = dedupRing(newVerts)
		if len(newVerts) < 3 {
			continue
		}
		idx := out.AddFace(newVerts, f.Tag, f.Smooth)
		out.Faces[idx].Material = f.Material
		out.Faces[idx].Surface = f.Surface
		out.Faces[idx].Twisted = f.Twisted
	}

	if outlines != nil {
		if err := outlines.fillFlat(out, rings); err != nil || outlines.search || opts.Clamp && len(outlines.folded) > 0 {
			return nil, res, err
		}
		if len(outlines.folded) > 0 {
			return nil, BevelResult{}, fmt.Errorf("bevel: at width %g the bevels of neighbouring edges cross in a flat face", opts.Width)
		}
	}

	// Emit bevel ribbon quads along every selected edge.
	for _, ek := range selEdges {
		// Find the two incident faces: fL has half-edge (ek.A -> ek.B), fR has (ek.B -> ek.A).
		_, okL := heFace[halfEdge{ek.A, ek.B}]
		_, okR := heFace[halfEdge{ek.B, ek.A}]
		if !okL || !okR {
			continue
		}
		// At ek.B, CCW around ek.B goes from fL (edgePrev = ek) to fR (edgeNext = ek).
		// Wait: in fL, ek is (A -> B), so B's prevVert is A => fL.edgePrev == ek!
		// In fR, ek is (B -> A), so B's nextVert is A => fR.edgeNext == ek!
		// Therefore at ek.B, edgeProfile[{ek, ek.B}] goes from fL -> fR!
		profB := edgeProfile[bevelProfileKey{ek, ek.B}]
		// At ek.A, in fR, ek is (B -> A), so A's prevVert is B => fR.edgePrev == ek!
		// In fL, ek is (A -> B), so A's nextVert is B => fL.edgeNext == ek!
		// Therefore at ek.A, edgeProfile[{ek, ek.A}] goes from fR -> fL!
		// Reverse it so profA ALSO goes from fL -> fR!
		profARaw := edgeProfile[bevelProfileKey{ek, ek.A}]
		if len(profB) != segs+1 || len(profARaw) != segs+1 {
			return nil, BevelResult{}, fmt.Errorf("bevel: missing profile for edge (%d, %d)", ek.A, ek.B)
		}
		profA := slices.Clone(profARaw)
		slices.Reverse(profA)
		// Vertices inserted on a chord of a profile, ordered along the ribbon quad's edge at that end.
		extraA := func(i int) []int {
			ex := chordExtra[bevelProfileKey{ek, ek.A}]
			if ex == nil {
				return nil
			}
			out := slices.Clone(ex[segs-1-i])
			slices.Reverse(out)
			return out
		}
		extraB := func(i int) []int {
			ex := chordExtra[bevelProfileKey{ek, ek.B}]
			if ex == nil {
				return nil
			}
			out := slices.Clone(ex[i])
			slices.Reverse(out)
			return out
		}

		mat := edgeMaterial(ek)
		isSmooth := segs >= 2
		for i := range segs {
			// fL has profA[0] -> profB[0], so quad must have profB[0] -> profA[0]:
			// [profB[i], profA[i], profA[i+1], profB[i+1]]
			quad := slices.Concat([]int{profB[i], profA[i]}, extraA(i), []int{profA[i+1], profB[i+1]}, extraB(i))
			qIdx := out.AddFace(quad, "bevel", isSmooth)
			out.Faces[qIdx].Material = mat
		}
		if segs == 1 {
			// Chamfer boundaries remain crisp.
			out.SetEdgeSharp(profA[0], profB[0], 1.0)
			out.SetEdgeSharp(profA[segs], profB[segs], 1.0)
		}
	}

	// Emit corner patch faces.
	for _, pf := range cornerPatches {
		idx := out.AddFace(pf.verts, "bevel", pf.smooth)
		out.Faces[idx].Material = pf.material
	}

	// Propagate sharp weights on unselected edges whose endpoints stayed intact.
	for ek, w := range m.SharpEdges {
		if isSel[ek] {
			continue
		}
		if vertSelCount[ek.A] == 0 && vertSelCount[ek.B] == 0 {
			out.SetEdgeSharp(origVertIdx[ek.A], origVertIdx[ek.B], w)
		}
	}

	if outlines != nil {
		out = mergeCoplanar(out, func(a, b, c Vec3) bool {
			x, y, z := b.Sub(a), c.Sub(b), a.Sub(c)
			return x.Cross(y).Len() < 1e-3*(x.LenSq()+y.LenSq()+z.LenSq())
		})
	}
	rep := out.CheckTopology()
	if !rep.Watertight || rep.NonManifoldEdges > 0 || rep.BoundaryEdges > 0 || rep.OrientationErrors > 0 {
		return nil, BevelResult{}, fmt.Errorf("bevel: produced non-manifold mesh (boundary=%d, nonManifold=%d, orientErr=%d)",
			rep.BoundaryEdges, rep.NonManifoldEdges, rep.OrientationErrors)
	}
	return out, res, nil
}

// bevelReach is the share of an edge a corner of a bevel may travel along it: all but half, or most of it when straight says the edge ends at a vertex the bevel hardly moves.
func bevelReach(straight bool) float64 {
	if straight {
		return straightRoom
	}
	return bevelRoom
}

// bevelSide is all there is on one side of two bevelled edges that run nearly straight on through a vertex: its faces, which are one flat or facets of one curve, the vertices the edges come from and lead to with the side on their left, and the side's normal at the vertex.
type bevelSide struct {
	faces      []int
	prev, next int
	norm       Vec3
}

// runsOn returns the two sides of the two bevelled edges in a fan, or false where faces on one side meet in more than a curve.
func runsOn(fan []bevelFanItem, isSel map[EdgeKey]bool, faceNorm []Vec3) ([2]bevelSide, bool) {
	var sides [2]bevelSide
	n := 0
	for start, first := range fan {
		if !isSel[first.edgeNext] {
			continue
		}
		if n == 2 {
			return sides, false
		}
		s := &sides[n]
		n++
		s.next = first.nextVert
		for j := start; ; j++ {
			it := fan[j%len(fan)]
			if j > start && faceNorm[it.face].Dot(faceNorm[fan[(j-1)%len(fan)].face]) < math.Cos(facetDeg*math.Pi/180) {
				return sides, false
			}
			s.faces = append(s.faces, it.faces...)
			s.norm = s.norm.Add(faceNorm[it.face])
			if isSel[it.edgePrev] {
				s.prev = it.prevVert
				break
			}
		}
		s.norm = s.norm.Norm()
	}
	return sides, n == 2
}

// at returns where the side of a bevel w wide passes vertex v.
func (s bevelSide) at(m *PolyMesh, v int, w float64) Vec3 {
	in, out := m.Verts[s.prev].Sub(m.Verts[v]).Norm(), m.Verts[s.next].Sub(m.Verts[v]).Norm()
	along := out.Sub(in)
	return m.Verts[v].Add(s.norm.Cross(along).Norm().Scale(2 * w / along.Len()))
}

// turn returns the tangent of half the angle by which the edges turn at v.
func (s bevelSide) turn(m *PolyMesh, v int) float64 {
	in, out := m.Verts[s.prev].Sub(m.Verts[v]).Norm(), m.Verts[s.next].Sub(m.Verts[v]).Norm()
	return in.Add(out).Len() / out.Sub(in).Len()
}

// straightOn marks the vertices at which just two of the edges sel meet, less than facetDeg out of line.
func (m *PolyMesh) straightOn(sel []EdgeKey) []bool {
	n, dirs := make([]int, len(m.Verts)), make([][2]Vec3, len(m.Verts))
	for _, e := range sel {
		d := m.Verts[e.B].Sub(m.Verts[e.A]).Norm()
		for v, d := range map[int]Vec3{e.A: d, e.B: d.Neg()} {
			if n[v] < 2 {
				dirs[v][n[v]] = d
			}
			n[v]++
		}
	}
	out := make([]bool, len(m.Verts))
	for v := range out {
		out[v] = n[v] == 2 && dirs[v][0].Dot(dirs[v][1]) < -math.Cos(facetDeg*math.Pi/180)
	}
	return out
}

// bevelSectors joins each run of fan items separated by flat edges into one
// item spanning their faces, reporting whether any were joined.
func bevelSectors(fan []bevelFanItem, flat map[EdgeKey]bool) ([]bevelFanItem, bool) {
	deg := len(fan)
	start := -1
	for j := range deg {
		if !flat[fan[j].edgeNext] {
			start = j
			break
		}
	}
	if start < 0 {
		return fan, false
	}
	var out []bevelFanItem
	for step := 0; step < deg; {
		first := fan[(start+step)%deg]
		item := first
		item.faces = []int{first.face}
		step++
		for flat[item.edgePrev] && step < deg {
			next := fan[(start+step)%deg]
			item.faces = append(item.faces, next.face)
			item.prevVert, item.edgePrev = next.prevVert, next.edgePrev
			step++
		}
		out = append(out, item)
	}
	return out, len(out) < deg
}

// buildArcProfile creates segs-1 intermediate vertices along the rational
// quadratic Bezier circular arc from p0 to p1 with middle control point ctrl,
// returning the full slice of segs+1 vertex indices [v0, ..., v1].
func buildArcProfile(out *PolyMesh, v0, v1 int, p0, ctrl, p1 Vec3, segs int) []int {
	prof := make([]int, segs+1)
	prof[0] = v0
	prof[segs] = v1
	if segs == 1 {
		return prof
	}
	w := arcBezierWeight(p0, ctrl, p1)
	for i := 1; i < segs; i++ {
		t := float64(i) / float64(segs)
		pos := evalRationalQuadBezier(p0, ctrl, p1, w, t)
		prof[i] = out.AddVert(pos)
	}
	return prof
}

func arcBezierWeight(p0, ctrl, p1 Vec3) float64 {
	t0 := p0.Sub(ctrl).Norm()
	t1 := p1.Sub(ctrl).Norm()
	if t0.LenSq() == 0 || t1.LenSq() == 0 {
		return 1.0
	}
	cosAlpha := math.Max(-1.0, math.Min(1.0, t0.Dot(t1)))
	// sin(alpha/2) = sqrt((1 - cos(alpha)) / 2)
	w := math.Sqrt(math.Max(0.0, 0.5*(1.0-cosAlpha)))
	if w < 0.1 {
		return 0.1
	}
	return w
}

func evalRationalQuadBezier(p0, ctrl, p1 Vec3, w, t float64) Vec3 {
	u := 1.0 - t
	b0 := u * u
	b1 := 2.0 * u * t * w
	b2 := t * t
	den := b0 + b1 + b2
	if den < 1e-12 {
		return p0.Lerp(p1, t)
	}
	return p0.Scale(b0).Add(ctrl.Scale(b1)).Add(p1.Scale(b2)).Scale(1.0 / den)
}

func dedupRing(vs []int) []int {
	if len(vs) == 0 {
		return vs
	}
	out := make([]int, 0, len(vs))
	for _, v := range vs {
		if len(out) == 0 || out[len(out)-1] != v {
			out = append(out, v)
		}
	}
	if len(out) > 1 && out[0] == out[len(out)-1] {
		out = out[:len(out)-1]
	}
	return out
}

// emitTriCornerPatch fills a 3-sided fillet corner bounded by 3 arc profiles
// s0 (c0->c1), s1 (c1->c2), s2 (c2->c0) each of length segs+1 using a
// rational quadratic Bezier triangle grid.
func emitTriCornerPatch(out *PolyMesh, s0, s1, s2 []int, m01, m12, m20 Vec3, segs int, mat string, dst *[]bevelPatchFace) {
	c0, c1, c2 := out.Verts[s0[0]], out.Verts[s1[0]], out.Verts[s2[0]]
	w01 := arcBezierWeight(c0, m01, c1)
	w12 := arcBezierWeight(c1, m12, c2)
	w20 := arcBezierWeight(c2, m20, c0)

	// grid[i][j] for i in [0..segs], j in [0..segs-i]:
	// barycentric: a = segs - i - j (weight on c0), b = j (weight on c1), c = i (weight on c2).
	// Boundary i==0: s0[j] (c0 -> c1)
	// Boundary a==0 (i+j==segs): s1[i] (c1 -> c2)
	// Boundary j==0: s2[segs-i] (c2 -> c0)
	grid := make([][]int, segs+1)
	for i := range segs + 1 {
		rowLen := segs - i + 1
		grid[i] = make([]int, rowLen)
		for j := range rowLen {
			a := segs - i - j
			switch {
			case i == 0:
				grid[i][j] = s0[j]
			case a == 0:
				grid[i][j] = s1[i]
			case j == 0:
				grid[i][j] = s2[segs-i]
			default:
				u := float64(a) / float64(segs)
				v := float64(j) / float64(segs)
				w := float64(i) / float64(segs)
				num := c0.Scale(u * u).
					Add(c1.Scale(v * v)).
					Add(c2.Scale(w * w)).
					Add(m01.Scale(2.0 * u * v * w01)).
					Add(m12.Scale(2.0 * v * w * w12)).
					Add(m20.Scale(2.0 * w * u * w20))
				den := u*u + v*v + w*w + 2.0*(u*v*w01+v*w*w12+w*u*w20)
				grid[i][j] = out.AddVert(num.Scale(1.0 / den))
			}
		}
	}

	for i := range segs {
		for j := range segs - i {
			// Upward triangle: grid[i][j] -> grid[i][j+1] -> grid[i+1][j]
			*dst = append(*dst, bevelPatchFace{
				verts:    []int{grid[i][j], grid[i][j+1], grid[i+1][j]},
				material: mat,
				smooth:   true,
			})
			if j+1 < segs-i {
				// Inverted triangle: grid[i][j+1] -> grid[i+1][j+1] -> grid[i+1][j]
				*dst = append(*dst, bevelPatchFace{
					verts:    []int{grid[i][j+1], grid[i+1][j+1], grid[i+1][j]},
					material: mat,
					smooth:   true,
				})
			}
		}
	}
}

// emitQuadCornerPatch fills a 4-sided fillet corner bounded by s0 (c0->c1),
// s1 (c1->c2), s2 (c2->c3), s3 (c3->c0) using a Coons quad grid lifted toward pV.
func emitQuadCornerPatch(out *PolyMesh, s0, s1, s2, s3 []int, pV Vec3, segs int, mat string, dst *[]bevelPatchFace) {
	c0, c1, c2, c3 := out.Verts[s0[0]], out.Verts[s1[0]], out.Verts[s2[0]], out.Verts[s3[0]]
	grid := make([][]int, segs+1)
	for i := range segs + 1 {
		grid[i] = make([]int, segs+1)
		for j := range segs + 1 {
			switch {
			case i == 0:
				grid[i][j] = s0[j]
			case j == segs:
				grid[i][j] = s1[i]
			case i == segs:
				grid[i][j] = s2[segs-j]
			case j == 0:
				grid[i][j] = s3[segs-i]
			default:
				u := float64(j) / float64(segs)
				v := float64(i) / float64(segs)
				// Coons patch interpolation of the 4 boundary curves.
				pTop := out.Verts[s0[j]]
				pBot := out.Verts[s2[segs-j]]
				pLeft := out.Verts[s3[segs-i]]
				pRight := out.Verts[s1[i]]
				bilin := c0.Scale((1 - u) * (1 - v)).
					Add(c1.Scale(u * (1 - v))).
					Add(c2.Scale(u * v)).
					Add(c3.Scale((1 - u) * v))
				coons := pTop.Scale(1 - v).Add(pBot.Scale(v)).
					Add(pLeft.Scale(1 - u)).Add(pRight.Scale(u)).
					Sub(bilin)
				// Gentle interior bulge toward pV matching the corner arc.
				bulge := 4.0 * u * (1 - u) * 4.0 * v * (1 - v) * 0.15
				grid[i][j] = out.AddVert(coons.Lerp(pV, bulge))
			}
		}
	}
	for i := range segs {
		for j := range segs {
			*dst = append(*dst, bevelPatchFace{
				verts:    []int{grid[i][j], grid[i][j+1], grid[i+1][j+1], grid[i+1][j]},
				material: mat,
				smooth:   true,
			})
		}
	}
}

// splitDeadEndProfile hands the profile prof, which cuts off corner v of a flat
// region of normal n made of the coplanar faces (CCW around v, faces[0] holding the
// profile's last vertex and the last face its first), to those faces: each
// face's corner v becomes the stretch of the profile between the flat edges on
// its sides, and a vertex is added where a flat edge crosses a chord. It
// returns those vertices per chord of prof. At a reflex corner the profile runs
// outside the faces instead, so they keep v and the returned patch fills the
// gap between v and the profile.
func splitDeadEndProfile(m, out *PolyMesh, v int, n Vec3, faces, prof []int, cornerRepl map[bevelCornerKey][]int) ([][]int, []int, error) {
	pV := m.Verts[v]
	extra := make([][]int, len(prof)-1)
	// The flat edge between faces[i] and faces[i+1] runs from v to the vertex before v in faces[i].
	flatEnd := func(i int) int {
		f := m.Faces[faces[i]].Verts
		k := slices.Index(f, v)
		return f[(k+len(f)-1)%len(f)]
	}
	fi := len(faces) - 1
	seq := []int{prof[0]}
	for k := 0; k+1 < len(prof); k++ {
		a, b := out.Verts[prof[k]], out.Verts[prof[k+1]]
		e := b.Sub(a)
		for fi > 0 {
			u := flatEnd(fi - 1)
			d := m.Verts[u].Sub(pV)
			den := d.Cross(e).Dot(n)
			if math.Abs(den) < 1e-15 {
				break
			}
			w := a.Sub(pV)
			s := w.Cross(d).Dot(n) / den
			t := w.Cross(e).Dot(n) / den
			if s <= 1e-9 || s > 1+1e-9 || t <= 0 {
				break
			}
			if t >= 1-1e-9 {
				return nil, nil, fmt.Errorf("bevel: the end of a bevel at %v reaches past the flat edge to %v; use a narrower width", pV, m.Verts[u])
			}
			q := prof[k+1]
			if s < 1-1e-9 {
				q = out.AddVert(a.Add(e.Scale(s)))
				extra[k] = append(extra[k], q)
				seq = append(seq, q)
			} else {
				seq = append(seq, q)
			}
			cornerRepl[bevelCornerKey{faces[fi], v}] = seq
			seq = []int{q}
			fi--
			if q == prof[k+1] {
				break
			}
		}
		if seq[len(seq)-1] != prof[k+1] {
			seq = append(seq, prof[k+1])
		}
	}
	last := len(faces) - 1
	if fi == last {
		vc := out.AddVert(pV)
		for _, f := range faces {
			cornerRepl[bevelCornerKey{f, v}] = []int{vc}
		}
		cornerRepl[bevelCornerKey{faces[last], v}] = []int{prof[0], vc}
		cornerRepl[bevelCornerKey{faces[0], v}] = []int{vc, prof[len(prof)-1]}
		return extra, append(slices.Clone(prof), vc), nil
	}
	if fi != 0 {
		return nil, nil, fmt.Errorf("bevel: the end of a bevel at %v does not cross every flat edge around it", pV)
	}
	cornerRepl[bevelCornerKey{faces[0], v}] = seq
	return extra, nil, nil
}
