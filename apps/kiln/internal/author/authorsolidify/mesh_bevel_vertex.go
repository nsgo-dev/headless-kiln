package authorsolidify

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
)

// BevelAffect selects what BevelMesh and BevelBuilt bevel, like the Affect setting of Blender's Bevel.
type BevelAffect string

const (
	// BevelAffectEdges bevels sharp manifold edges (the default).
	BevelAffectEdges BevelAffect = "edges"
	// BevelAffectVertices chamfers or rounds corner vertices only, leaving the edges between them sharp.
	BevelAffectVertices BevelAffect = "vertices"
)

// ParseBevelAffect validates a bevel affect name; the empty string means edges.
func ParseBevelAffect(s string) (BevelAffect, error) {
	switch BevelAffect(strings.ToLower(strings.TrimSpace(s))) {
	case "", BevelAffectEdges:
		return BevelAffectEdges, nil
	case BevelAffectVertices:
		return BevelAffectVertices, nil
	}
	return "", fmt.Errorf("unknown bevel affect %q (want edges or vertices)", s)
}

// vertexBevelSeamMesh cuts every corner vertex back along its edges by opts.Width and caps the hole, like Blender's vertex-only bevel.
//
// A vertex is a corner when at least three feature edges (open boundary edges or edges sharper than opts.AngleDeg) meet there, or when it lies on an open boundary that turns by more than opts.AngleDeg, so flat panel outlines get their corners clipped while straight runs stay put. Each face corner is replaced by the cut points on its two edges joined by a circular arc of opts.Segments segments tangent to both edges, and the vertex itself becomes a cap face spanning the arcs of all its faces; on an open boundary the cap closes with a straight chord, and a corner owned by a single face gets no cap. The cap reuses the face arc points exactly, so closed inputs stay watertight. owner says which part each cap is of where sm joins several.
func vertexBevelSeamMesh(sm *authormeshchair.SeamMesh, opts BevelOptions, owner *partOwner) (beveledVertices int, clampedWidth float64, strengths []bevelFaceStrength) {
	posID := authormeshchair.BuildPositionIDs(sm.Positions)
	numPos := 0
	for _, pid := range posID {
		numPos = max(numPos, int(pid)+1)
	}
	posP := make([][3]float64, numPos)
	posSeen := make([]bool, numPos)
	for i, pid := range posID {
		if !posSeen[pid] {
			p := sm.Positions[i]
			posP[pid] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			posSeen[pid] = true
		}
	}

	faces := reconstructPolygons(sm, posID, posP, nil, nil, false)
	if len(faces) == 0 {
		return 0, 0, nil
	}

	edgeFaces := make(map[[2]uint32]int, len(faces)*2)
	dirEdgeFace := make(map[[2]uint32]faceEdgeRef, len(faces)*4)
	pidFaces := make([][]faceEdgeRef, numPos)
	for fi, f := range faces {
		m := len(f.pids)
		for k := range m {
			pa, pb := f.pids[k], f.pids[(k+1)%m]
			edgeFaces[authormeshchair.U32EdgeKey(pa, pb)]++
			dirEdgeFace[[2]uint32{pa, pb}] = faceEdgeRef{face: fi, corner: k}
			pidFaces[pa] = append(pidFaces[pa], faceEdgeRef{face: fi, corner: k})
		}
	}

	cosThresh := math.Cos(opts.AngleDeg * math.Pi / 180.0)
	isFeature := func(a, b uint32) bool {
		switch edgeFaces[authormeshchair.U32EdgeKey(a, b)] {
		case 1:
			return true
		case 2:
			l, ok1 := dirEdgeFace[[2]uint32{a, b}]
			r, ok2 := dirEdgeFace[[2]uint32{b, a}]
			if !ok1 || !ok2 {
				return false
			}
			d := max(-1.0, min(1.0, authormeshchair.Dot64(faces[l.face].normal, faces[r.face].normal)))
			return d < cosThresh-1e-6 && d <= bevelCoplanarCos
		}
		return false
	}

	// fan lists the faces around a corner vertex in walk order and the far endpoint of each edge: edge j is the outgoing edge of face j, and an open fan has one more edge, the incoming edge of its last face.
	type fan struct {
		faces  []faceEdgeRef
		others []uint32
		closed bool
	}
	fans := make(map[uint32]*fan)
	var corners []uint32

	for pid := uint32(0); pid < uint32(numPos); pid++ {
		inc := pidFaces[pid]
		if len(inc) == 0 {
			continue
		}
		manifold := true
		start := -1
		for i, ref := range inc {
			f := &faces[ref.face]
			m := len(f.pids)
			next, prev := f.pids[(ref.corner+1)%m], f.pids[(ref.corner+m-1)%m]
			if edgeFaces[authormeshchair.U32EdgeKey(pid, next)] > 2 || edgeFaces[authormeshchair.U32EdgeKey(prev, pid)] > 2 {
				manifold = false
				break
			}
			if _, ok := dirEdgeFace[[2]uint32{next, pid}]; !ok {
				if start >= 0 {
					manifold = false // two open sectors: a bowtie vertex
					break
				}
				start = i
			}
		}
		if !manifold {
			continue
		}
		fn := &fan{closed: start < 0}
		if start < 0 {
			start = 0
		}
		seen := make(map[int]bool, len(inc))
		curr := inc[start]
		for {
			if seen[curr.face] {
				break
			}
			seen[curr.face] = true
			fn.faces = append(fn.faces, curr)
			f := &faces[curr.face]
			m := len(f.pids)
			fn.others = append(fn.others, f.pids[(curr.corner+1)%m])
			prev := f.pids[(curr.corner+m-1)%m]
			nxt, ok := dirEdgeFace[[2]uint32{pid, prev}]
			if !ok {
				if fn.closed {
					manifold = false
				} else {
					fn.others = append(fn.others, prev)
				}
				break
			}
			curr = nxt
		}
		if !manifold || len(fn.faces) != len(inc) || (fn.closed && curr != inc[start]) || (!fn.closed && len(fn.others) != len(fn.faces)+1) {
			continue
		}

		features := 0
		for _, o := range fn.others {
			if isFeature(pid, o) {
				features++
			}
		}
		corner := features >= 3
		if !corner && !fn.closed {
			d0, l0 := vec3Norm64(vec3Sub64(posP[fn.others[0]], posP[pid]))
			d1, l1 := vec3Norm64(vec3Sub64(posP[fn.others[len(fn.others)-1]], posP[pid]))
			if l0 > 0 && l1 > 0 {
				alpha := math.Acos(max(-1.0, min(1.0, authormeshchair.Dot64(d0, d1)))) * 180 / math.Pi
				corner = 180-alpha > opts.AngleDeg+1e-6
			}
		}
		if !corner {
			continue
		}
		fans[pid] = fn
		corners = append(corners, pid)
	}
	if len(corners) == 0 {
		return 0, 0, nil
	}

	// Clamp so the cuts of two corners never pass each other on a shared edge, and a cut never passes the far end of its edge.
	width := opts.Width
	if opts.ClampOverlap {
		for _, pid := range corners {
			for _, o := range fans[pid].others {
				l := vec3Len64(vec3Sub64(posP[o], posP[pid]))
				if _, both := fans[o]; both {
					l *= 0.5
				}
				if l < width {
					width = l
					clampedWidth = l
				}
			}
		}
	}

	cut := func(v, o uint32) [3]float64 {
		d, _ := vec3Norm64(vec3Sub64(posP[o], posP[v]))
		return vec3Add64(posP[v], vec3Scale64(d, width))
	}
	cutAttribs := func(f *polyFace, k, ko int, v, o uint32) bevelVertexAttribs {
		p := cut(v, o)
		t := 0.0
		if l := vec3Len64(vec3Sub64(posP[o], posP[v])); l > 1e-18 {
			t = vec3Len64(vec3Sub64(p, posP[v])) / l
		}
		return lerpAttribs(extractVertexAttribs(sm, f.verts[k]), extractVertexAttribs(sm, f.verts[ko]), t, p)
	}

	segs := opts.Segments
	builder := newBevelBuilder(sm)

	// arcs[face][corner] runs from the cut on the incoming edge to the cut on the outgoing edge; weights hold each arc's rational weight.
	arcs := make([][][]bevelVertexAttribs, len(faces))
	weights := make([][]float64, len(faces))
	for fi := range faces {
		f := &faces[fi]
		builder.tag = f.tag
		m := len(f.pids)
		loop := make([]bevelVertexAttribs, 0, m+2)
		for k := range m {
			pid := f.pids[k]
			if _, ok := fans[pid]; !ok {
				loop = append(loop, extractVertexAttribs(sm, f.verts[k]))
				continue
			}
			kp, kn := (k+m-1)%m, (k+1)%m
			aIn := cutAttribs(f, k, kp, pid, f.pids[kp])
			aOut := cutAttribs(f, k, kn, pid, f.pids[kn])
			aV := extractVertexAttribs(sm, f.verts[k])
			dIn, _ := vec3Norm64(vec3Sub64(posP[f.pids[kp]], posP[pid]))
			dOut, _ := vec3Norm64(vec3Sub64(posP[f.pids[kn]], posP[pid]))
			phi := math.Acos(max(-1.0, min(1.0, authormeshchair.Dot64(dIn, dOut))))
			w := math.Sin(phi * 0.5) // a circular arc turning by pi - phi
			arc := make([]bevelVertexAttribs, segs+1)
			arc[0], arc[segs] = aIn, aOut
			for s := 1; s < segs; s++ {
				t := float64(s) / float64(segs)
				u := 1 - t
				b0, b1, b2 := u*u, 2*u*t*w, t*t
				den := b0 + b1 + b2
				b0, b1, b2 = b0/den, b1/den, b2/den
				pos := vec3Add64(vec3Add64(vec3Scale64(aIn.pos, b0), vec3Scale64(posP[pid], b1)), vec3Scale64(aOut.pos, b2))
				arc[s] = baryAttribs(aIn, aV, aOut, b0, b1, b2, pos)
			}
			if arcs[fi] == nil {
				arcs[fi] = make([][]bevelVertexAttribs, m)
				weights[fi] = make([]float64, m)
			}
			arcs[fi][k] = arc
			weights[fi][k] = w
			loop = append(loop, arc...)
		}
		vbEmitLoop(builder, loop, faceStrengthStrong)
	}

	for _, pid := range corners {
		fn := fans[pid]
		n := len(fn.faces)
		if !fn.closed && n < 2 {
			beveledVertices++ // a single-face corner is clipped without a cap
			continue
		}
		capFace := fn.faces[0]
		for _, ref := range fn.faces {
			if tag := faces[capFace.face].tag; faces[ref.face].tag != tag && owner.of(tag, faces[ref.face].tag) != tag {
				capFace = ref
			}
		}
		builder.tag = faces[capFace.face].tag
		rev := make([][]bevelVertexAttribs, n)
		ws := make([]float64, n)
		for j, ref := range fn.faces {
			arc := arcs[ref.face][ref.corner]
			r := make([]bevelVertexAttribs, len(arc))
			for s := range arc {
				r[s] = arc[len(arc)-1-s]
			}
			owner.take(r, extractVertexAttribs(sm, faces[capFace.face].verts[capFace.corner]), faces[ref.face].tag != builder.tag)
			rev[j] = r
			ws[j] = weights[ref.face][ref.corner]
		}

		if fn.closed && n == 3 && segs > 1 {
			vbEmitBezierTriangle(builder, rev, ws, posP[pid], segs)
			beveledVertices++
			continue
		}

		var loop []bevelVertexAttribs
		for j := range n {
			end := segs
			if !fn.closed && j == n-1 {
				end++
			}
			loop = append(loop, rev[j][:end]...)
		}
		if segs == 1 {
			vbEmitLoop(builder, loop, faceStrengthWeak)
		} else {
			wAvg := 0.0
			var mean [3]float64
			for _, w := range ws {
				wAvg += w
			}
			wAvg /= float64(n)
			for _, a := range loop {
				mean = vec3Add64(mean, a.pos)
			}
			mean = vec3Scale64(mean, 1/float64(len(loop)))
			center := vec3Scale64(vec3Add64(mean, vec3Scale64(posP[pid], wAvg)), 1/(1+wAvg))
			ci := builder.AddVertex(avgAttribs(loop, center))
			idx := make([]uint32, len(loop))
			for i, a := range loop {
				idx[i] = builder.AddVertex(a)
			}
			for i := range idx {
				builder.AddTri(idx[i], idx[(i+1)%len(idx)], ci, faceStrengthWeak)
			}
		}
		beveledVertices++
	}

	sm.Positions = builder.sm.Positions
	sm.Normals = nil
	sm.Uvs = builder.sm.Uvs
	sm.Uv2s = builder.sm.Uv2s
	sm.Colors = builder.sm.Colors
	sm.LinearColors = builder.sm.LinearColors
	sm.VertexColors = builder.sm.VertexColors
	sm.Skin = builder.sm.Skin
	sm.Parts = builder.sm.Parts
	sm.Tris, sm.Faces = builder.sm.Tris, builder.sm.Faces
	return beveledVertices, clampedWidth, builder.strengths
}

// vbEmitLoop triangulates one polygon, dropping consecutive points that coincide once cuts meet.
func vbEmitLoop(b *bevelBuilder, loop []bevelVertexAttribs, strength bevelFaceStrength) {
	pts := make([]bevelVertexAttribs, 0, len(loop))
	for _, a := range loop {
		if len(pts) > 0 && vec3Len64(vec3Sub64(a.pos, pts[len(pts)-1].pos)) <= 1e-9 {
			continue
		}
		pts = append(pts, a)
	}
	for len(pts) > 1 && vec3Len64(vec3Sub64(pts[0].pos, pts[len(pts)-1].pos)) <= 1e-9 {
		pts = pts[:len(pts)-1]
	}
	if len(pts) < 3 {
		return
	}
	idx := make([]uint32, len(pts))
	for i, a := range pts {
		idx[i] = b.AddVertex(a)
	}
	if len(idx) > 3 {
		if tris, ok := authormeshchair.EarClipLoop(b.sm.Positions, idx, map[[3]uint32]struct{}{}); ok {
			b.polygon(func() {
				for _, t := range tris {
					b.AddTri(t[0], t[1], t[2], strength)
				}
			})
			return
		}
	}
	b.polygon(func() {
		for k := 1; k < len(idx)-1; k++ {
			b.AddTri(idx[0], idx[k], idx[k+1], strength)
		}
	})
}

// vbEmitBezierTriangle fills a three-face corner cap with a rational quadratic Bezier triangle whose edges are the face arcs, all controlled by the original vertex.
func vbEmitBezierTriangle(b *bevelBuilder, arcs [][]bevelVertexAttribs, ws []float64, apex [3]float64, segs int) {
	a0, a1, a2 := arcs[0][0], arcs[1][0], arcs[2][0]
	grid := make([][]uint32, segs+1)
	for r := 0; r <= segs; r++ {
		cols := segs - r + 1
		grid[r] = make([]uint32, cols)
		for c := range cols {
			var attr bevelVertexAttribs
			switch {
			case r == 0:
				attr = arcs[0][c]
			case c == segs-r:
				attr = arcs[1][r]
			case c == 0:
				attr = arcs[2][segs-r]
			default:
				b0 := float64(segs-r-c) / float64(segs)
				b1 := float64(c) / float64(segs)
				b2 := float64(r) / float64(segs)
				wA, wB, wC := b0*b0, b1*b1, b2*b2
				wAB, wBC, wCA := 2*ws[0]*b0*b1, 2*ws[1]*b1*b2, 2*ws[2]*b2*b0
				inv := 1 / (wA + wB + wC + wAB + wBC + wCA)
				var pos [3]float64
				for i := range 3 {
					pos[i] = (wA*a0.pos[i] + wB*a1.pos[i] + wC*a2.pos[i] + (wAB+wBC+wCA)*apex[i]) * inv
				}
				attr = baryAttribs(a0, a1, a2, b0, b1, b2, pos)
			}
			grid[r][c] = b.AddVertex(attr)
		}
	}
	for r := range segs {
		cols := segs - r
		for c := range cols {
			b.AddTri(grid[r][c], grid[r][c+1], grid[r+1][c], faceStrengthWeak)
			if c+1 < cols {
				b.AddTri(grid[r][c+1], grid[r+1][c+1], grid[r+1][c], faceStrengthWeak)
			}
		}
	}
}
