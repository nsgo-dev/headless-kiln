package spriteextrude

import (
	"errors"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritephysics"
)

// island is one traced island: its loops (outer first, then holes), solid on the left of every edge with y down read as y up, and its cap triangles as indices into the loops.
type island struct {
	loops [][][2]float64
	tris  [][3]loopIdx
}

type loopIdx struct{ loop, i int }

// smoothMesh builds the smooth style: the alpha outlines traced and simplified as kiln spritephysics does, each island's caps triangulated with its holes, and walls along the outlines through the optional bevel.
func smoothMesh(s *sprite, o Options, mb *meshBuilder, rep *Report) error {
	opts := spritephysics.Options{
		// spritephysics counts a pixel solid above the threshold; halfway below the cutoff keeps alpha == cutoff solid.
		Threshold:  (float64(s.cut) - 0.5) / 255,
		Tolerance:  o.Tolerance,
		PieceVerts: spritephysics.MaxPieceVerts,
	}
	sheet, err := spritephysics.Trace(s.img, o.Name, spritephysics.WholeImage("sprite", s.w, s.h, nil), opts)
	if err != nil {
		return err
	}
	fr := sheet.Frames[0]
	if fr.Empty {
		return errors.New("the sprite has no outline to extrude")
	}
	rep.Islands, rep.Holes, rep.OutlineVertices, rep.MaxError = fr.Stats.Islands, fr.Stats.Holes, fr.Stats.Vertices, fr.Stats.MaxError

	islands := make([]island, len(fr.Polygons))
	for k, poly := range fr.Polygons {
		islands[k] = newIsland(poly)
	}

	half := o.Depth / 2
	bevel := min(o.Bevel, maxBevelDepth*o.Depth)
	f := 1.0
	if bevel > 0 {
		// Halve the bevel until every island's inset caps keep their triangles' orientation.
		for f = 1.0; f > 1.0/256; f /= 2 {
			ok := true
			for _, is := range islands {
				ok = ok && is.insetValid(bevel*f/o.PixelSize)
			}
			if ok {
				break
			}
		}
		if f <= 1.0/256 {
			f = 0
		}
		bevel *= f
	}
	steps := 0
	if bevel > 0 {
		steps = o.BevelSteps
		rep.Bevel, rep.BevelSteps = round6(bevel), steps
	}
	for _, is := range islands {
		is.emit(mb, s, half, bevel/o.PixelSize, bevel, steps)
	}
	return nil
}

func newIsland(poly spritephysics.Polygon) island {
	is := island{loops: append([][][2]float64{poly.Outer}, poly.Holes...)}
	at := map[[2]float64]loopIdx{}
	for li, l := range is.loops {
		for i, p := range l {
			at[p] = loopIdx{li, i}
		}
	}
	tris := spritephysics.Triangulate(poly.Outer, poly.Holes)
	// Ear clipping drops vertices that lie on a straight line through their neighbours; split the triangle whose edge holds each one so the caps meet the walls vertex for vertex.
	onTri := map[[2]float64]bool{}
	for _, t := range tris {
		for _, p := range t {
			onTri[p] = true
		}
	}
	for _, l := range is.loops {
		for _, p := range l {
			if onTri[p] {
				continue
			}
			for ti, t := range tris {
				e := -1
				for k := range 3 {
					if onSegmentInside(t[k], t[(k+1)%3], p) {
						e = k
						break
					}
				}
				if e < 0 {
					continue
				}
				a, b, c := t[e], t[(e+1)%3], t[(e+2)%3]
				tris[ti] = [3][2]float64{a, p, c}
				tris = append(tris, [3][2]float64{p, b, c})
				onTri[p] = true
				break
			}
		}
	}
	is.tris = make([][3]loopIdx, len(tris))
	for i, t := range tris {
		is.tris[i] = [3]loopIdx{at[t[0]], at[t[1]], at[t[2]]}
	}
	return is
}

// onSegmentInside reports whether p lies on the segment a-b, short of its ends.
func onSegmentInside(a, b, p [2]float64) bool {
	if p == a || p == b {
		return false
	}
	if (b[0]-a[0])*(p[1]-a[1])-(b[1]-a[1])*(p[0]-a[0]) != 0 {
		return false
	}
	return min(a[0], b[0]) <= p[0] && p[0] <= max(a[0], b[0]) && min(a[1], b[1]) <= p[1] && p[1] <= max(a[1], b[1])
}

// edgeIn is the unit normal on the solid side of the edge a-b.
func edgeIn(a, b [2]float64) [2]float64 {
	dx, dy := b[0]-a[0], b[1]-a[1]
	l := math.Hypot(dx, dy)
	return [2]float64{-dy / l, dx / l}
}

// miter is the inward offset of vertex i of loop that moves both its edges inward by one, capped at maxMiter.
func miter(loop [][2]float64, i int) [2]float64 {
	n := len(loop)
	a, p, c := loop[(i+n-1)%n], loop[i], loop[(i+1)%n]
	n0, n1 := edgeIn(a, p), edgeIn(p, c)
	m := [2]float64{n0[0] + n1[0], n0[1] + n1[1]}
	l := math.Hypot(m[0], m[1])
	if l < 1e-12 {
		return n0
	}
	m = [2]float64{m[0] / l, m[1] / l}
	d := max(m[0]*n0[0]+m[1]*n0[1], 1/maxMiter)
	return [2]float64{m[0] / d, m[1] / d}
}

func (is island) inset(by float64) [][][2]float64 {
	out := make([][][2]float64, len(is.loops))
	for li, l := range is.loops {
		out[li] = make([][2]float64, len(l))
		for i, p := range l {
			m := miter(l, i)
			out[li][i] = [2]float64{p[0] + m[0]*by, p[1] + m[1]*by}
		}
	}
	return out
}

// insetValid reports whether moving every outline vertex inward by px pixels keeps each cap triangle and each outline edge pointing the way it did.
func (is island) insetValid(px float64) bool {
	in := is.inset(px)
	for _, t := range is.tris {
		a, b, c := is.loops[t[0].loop][t[0].i], is.loops[t[1].loop][t[1].i], is.loops[t[2].loop][t[2].i]
		a2, b2, c2 := in[t[0].loop][t[0].i], in[t[1].loop][t[1].i], in[t[2].loop][t[2].i]
		before := (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
		after := (b2[0]-a2[0])*(c2[1]-a2[1]) - (b2[1]-a2[1])*(c2[0]-a2[0])
		if after*before <= 0 || math.Abs(after) < 0.05*math.Abs(before) {
			return false
		}
	}
	for li, l := range is.loops {
		for i, p := range l {
			q := l[(i+1)%len(l)]
			p2, q2 := in[li][i], in[li][(i+1)%len(l)]
			if (q[0]-p[0])*(q2[0]-p2[0])+(q[1]-p[1])*(q2[1]-p2[1]) <= 0 {
				return false
			}
		}
	}
	return true
}

// emit adds the island's two caps, inset by insetPx pixels, and its walls: one quad per outline edge for each step of the quarter-circle bevel profile on either side and one across the straight middle. Walls whose outlines turn by less than 35 degrees share smoothed normals. Every wall samples the texture half a pixel inside the outline, the colour of the edge pixel.
func (is island) emit(mb *meshBuilder, s *sprite, half, insetPx, bevel float64, steps int) {
	type level struct {
		inset, z float64 // inset as a fraction of the bevel, z in metres
		a        float64 // profile angle: 0 on a cap, pi/2 on the straight wall
	}
	// Profile levels from the front cap round to the back cap.
	var levels []level
	if steps == 0 {
		levels = []level{{0, half, 0}, {0, -half, 0}}
	} else {
		for k := 0; k <= steps; k++ {
			a := float64(k) / float64(steps) * math.Pi / 2
			levels = append(levels, level{1 - math.Sin(a), half - bevel*(1-math.Cos(a)), a})
		}
		for k := steps; k >= 0; k-- {
			l := levels[k]
			levels = append(levels, level{l.inset, -l.z, math.Pi - l.a})
		}
	}
	fw, fh := float64(s.w), float64(s.h)
	pos := func(p, m [2]float64, l level) [3]float64 {
		return mb.toWorld(p[0]+m[0]*insetPx*l.inset, p[1]+m[1]*insetPx*l.inset, l.z)
	}

	// Caps.
	for _, side := range [2]float64{1, -1} {
		z := levels[0].z * side
		var verts []vertex
		idx := map[loopIdx]int{}
		tris := make([][3]int, len(is.tris))
		for ti, t := range is.tris {
			for k, li := range t {
				vi, ok := idx[li]
				if !ok {
					l := is.loops[li.loop]
					p, m := l[li.i], miter(l, li.i)
					q := [2]float64{p[0] + m[0]*insetPx, p[1] + m[1]*insetPx}
					if steps == 0 {
						q = p
					}
					vi = len(verts)
					idx[li] = vi
					verts = append(verts, vertex{pos: mb.toWorld(q[0], q[1], z), n: [3]float64{0, 0, side}, uv: [2]float64{q[0] / fw, q[1] / fh}})
				}
				tris[ti][k] = vi
			}
		}
		mb.face(verts, tris, [3]float64{0, 0, side})
	}

	// Walls.
	for _, l := range is.loops {
		n := len(l)
		// Outward edge normals in metres (image y down becomes world y up).
		out := make([][3]float64, n)
		for i := range n {
			e := edgeIn(l[i], l[(i+1)%n])
			out[i] = [3]float64{-e[0], e[1], 0}
		}
		// Each vertex's normal on the edge leaving it and on the edge reaching it.
		vertexNormal := func(i, edge int) [3]float64 {
			prev, nxt := out[(i+n-1)%n], out[i]
			if dot3(prev, nxt) >= smoothCos {
				return norm3([3]float64{prev[0] + nxt[0], prev[1] + nxt[1], 0})
			}
			return out[edge]
		}
		for i := range n {
			j := (i + 1) % n
			mi, mj := miter(l, i), miter(l, j)
			ni, nj := vertexNormal(i, i), vertexNormal(j, i)
			uvi := [2]float64{(l[i][0] + mi[0]*0.5) / fw, (l[i][1] + mi[1]*0.5) / fh}
			uvj := [2]float64{(l[j][0] + mj[0]*0.5) / fw, (l[j][1] + mj[1]*0.5) / fh}
			for k := 0; k+1 < len(levels); k++ {
				la, lb := levels[k], levels[k+1]
				bend := func(nrm [3]float64, l level) [3]float64 {
					if steps == 0 {
						return nrm
					}
					return norm3([3]float64{nrm[0] * math.Sin(l.a), nrm[1] * math.Sin(l.a), math.Cos(l.a)})
				}
				verts := []vertex{
					{pos(l[i], mi, la), bend(ni, la), uvi},
					{pos(l[j], mj, la), bend(nj, la), uvj},
					{pos(l[j], mj, lb), bend(nj, lb), uvj},
					{pos(l[i], mi, lb), bend(ni, lb), uvi},
				}
				ref := out[i]
				if steps > 0 {
					mid := (la.a + lb.a) / 2
					ref = [3]float64{out[i][0] * math.Sin(mid), out[i][1] * math.Sin(mid), math.Cos(mid)}
				}
				mb.face(verts, [][3]int{{0, 1, 2}, {0, 2, 3}}, ref)
			}
		}
	}
}
