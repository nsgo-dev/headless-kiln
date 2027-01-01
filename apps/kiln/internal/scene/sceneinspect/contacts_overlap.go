package sceneinspect

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

const (
	// overlapCells is how many columns the longer side of the ground two things share is looked up in.
	overlapCells = 48
	// overlapDepth is how deep, in metres, two things must be in one another before it counts.
	overlapDepth = 0.02
	// overlapTris is the most triangles of a thing looked into.
	overlapTris = 400000
)

// softWords name what gives way, or is laid over and around other things.
var softWords = wordSet("bag bean bedding blanket carpet cloth clothe cushion drape duvet foam garland hay lace linen mat mattress napkin net pillow pile plush quilt rag ribbon rope rubbish rug sack sheet straw strap tablecloth tapestry throw towel trash web wreath yarn")

// standsApart reports whether p is a thing that nothing else may reach into: rigid, and neither planted, built in, soft nor airborne.
func (in *Inspector) standsApart(p *placed) bool {
	if p.onPurpose || !p.model && len(p.draws) < 3 || p.height() < .05 || p.box.Size().Len() > landscapeSize || len(p.tris) > overlapTris || p.room() {
		return false
	}
	if p.oi.Doc.GridMap != "" || p.oi.Doc.Terrain != "" || p.is(plantedWords) || p.is(builtInWords) || p.is(liquidWords) || p.is(airborneWords) || p.is(softWords) {
		return false
	}
	// A figure may sit in a chair.
	return !slices.ContainsFunc(p.draws, func(d int) bool { return in.draws[d].D.Skin != nil })
}

// overlaps finds the things that stand side by side and cut into one another, and the shortest move over the floor that parts them.
func (in *Inspector) overlaps(things []*placed) {
	apart := make([]bool, len(things))
	stands := make([]bool, len(things))
	for i, p := range things {
		apart[i] = in.standsApart(p)
	}
	for i, p := range things {
		if !apart[i] {
			continue
		}
		// What only the other of a pair holds is part of it, as a handle is, or stands on it.
		stands[i] = p.box.Min.Y <= scenescatter.GroundY && p.box.Min.Y >= -p.tolerance()
		for j, o := range things {
			if stands[i] || i == j || apart[j] && boxGap(p.box, o.box) == 0 && o.box.Min.Y < p.box.Min.Y+p.tolerance() && o.box.Max.Y > p.box.Min.Y+overlapDepth {
				continue
			}
			_, stands[i] = p.drop(o.solid, math3d.Vec3{}, p.tolerance())
		}
	}
	for i, p := range things {
		for j := range i {
			o := things[j]
			if !stands[i] || !stands[j] || boxGap(p.box, o.box) > 0 {
				continue
			}
			depth := p.overlap(o.solid, math3d.Vec3{})
			if depth < overlapDepth || assembled(things, i, o) || assembled(things, j, p) {
				continue
			}
			small, large := i, j
			if s, l := p.box.Size(), o.box.Size(); s.X*s.Y*s.Z > l.X*l.Y*l.Z {
				small, large = j, i
			}
			at := func(i, j int) string {
				return fmt.Sprintf("%q cuts %s m into %q", things[i].oi.Id, metres(depth), things[j].oi.Id)
			}
			if move, ok := in.part(things, small, large); ok {
				in.addMove(things[small], move, diag.CodeOverlap, at(small, large), "move")
			} else if move, ok := in.part(things, large, small); ok {
				in.addMove(things[large], move, diag.CodeOverlap, at(large, small), "move")
			} else {
				in.Add(things[small].oi.Id, "", diag.Warning, diag.CodeOverlap, at(small, large),
					fmt.Sprintf("move %q or %q apart, or add groups: [%s] if it is meant; no short way over the floor is free", things[small].oi.Id, things[large].oi.Id, PlacedOnPurpose))
			}
		}
	}
}

// part returns the shortest move along x or z that takes things[i] out of things[j] and into nothing else, with a floor still under it.
func (in *Inspector) part(things []*placed, i, j int) (move math3d.Vec3, ok bool) {
	p, o := things[i], things[j]
	floored := standsOver(things, i, math3d.Vec3{}, 0)
	least := float32(math.Inf(1))
	for _, way := range []struct {
		dir math3d.Vec3
		far float32
	}{
		{math3d.Vec3{X: 1}, o.box.Max.X - p.box.Min.X}, {math3d.Vec3{X: -1}, p.box.Max.X - o.box.Min.X},
		{math3d.Vec3{Z: 1}, o.box.Max.Z - p.box.Min.Z}, {math3d.Vec3{Z: -1}, p.box.Max.Z - o.box.Min.Z},
	} {
		// The least move that leaves no overlap, to the millimetre; the boxes apart are always enough.
		lo, hi := float32(0), way.far
		for hi-lo > .001 {
			if mid := (lo + hi) / 2; p.overlap(o.solid, way.dir.Scale(mid)) > 0 {
				lo = mid
			} else {
				hi = mid
			}
		}
		hi += .005
		shift := way.dir.Scale(hi)
		if hi >= least || floored && !standsOver(things, i, shift, 0) {
			continue
		}
		if slices.ContainsFunc(things, func(q *placed) bool {
			return q != p && p.overlap(q.solid, shift) > max(p.overlap(q.solid, math3d.Vec3{}), .005)
		}) {
			continue
		}
		move, least, ok = shift, hi, true
	}
	return move, ok
}

// overlap returns how deep s, moved by shift, and o are in one another: the least side of the box around the room both fill. Columns in which either surface is not closed do not count.
func (s *solid) overlap(o *solid, shift math3d.Vec3) float32 {
	lo, hi := s.box.Min.Add(shift).Max(o.box.Min), s.box.Max.Add(shift).Min(o.box.Max)
	size := hi.Sub(lo)
	if min(size.X, size.Y, size.Z) <= 0 {
		return 0
	}
	cell := max(size.X, size.Z) / overlapCells
	nx, nz := min(int(size.X/cell)+1, overlapCells), min(int(size.Z/cell)+1, overlapCells)
	cx, cz := size.X/float32(nx), size.Z/float32(nz)
	// Off the middle of a cell, so that a column seldom runs along an edge between triangles.
	const offX, offZ = .5137, .4871
	type hit struct {
		y  float32
		up bool
	}
	cast := func(a *solid, shift math3d.Vec3) [][]hit {
		cols := make([][]hit, nx*nz)
		x, z := lo.X-shift.X, lo.Z-shift.Z
		for i := range a.tris {
			t := &a.tris[i]
			if t.max.X < x || t.min.X > x+size.X || t.max.Z < z || t.min.Z > z+size.Z {
				continue
			}
			x0, x1 := max(int((t.min.X-x)/cx), 0), min(int((t.max.X-x)/cx), nx-1)
			z0, z1 := max(int((t.min.Z-z)/cz), 0), min(int((t.max.Z-z)/cz), nz-1)
			for k := z0; k <= z1; k++ {
				for c := x0; c <= x1; c++ {
					if y, ok := t.heightAt(x+(float32(c)+offX)*cx, z+(float32(k)+offZ)*cz); ok {
						cols[k*nx+c] = append(cols[k*nx+c], hit{y + shift.Y, t.n.Y > 0})
					}
				}
			}
		}
		return cols
	}
	// inside gives the spans of a column that lie in the body, or none when its surface does not close.
	inside := func(hs []hit) (spans [][2]float32) {
		slices.SortFunc(hs, func(a, b hit) int {
			switch {
			case a.y < b.y:
				return -1
			case a.y > b.y:
				return 1
			}
			return 0
		})
		depth, from := 0, float32(0)
		for _, h := range hs {
			if h.up {
				if depth--; depth == 0 {
					spans = append(spans, [2]float32{from, h.y})
				}
				continue
			}
			if depth++; depth == 1 {
				from = h.y
			}
		}
		if depth != 0 {
			return nil
		}
		return spans
	}
	mine, theirs := cast(s, shift), cast(o, math3d.Vec3{})
	both := math3d.AABBEmpty()
	for i := range mine {
		if len(mine[i]) == 0 || len(theirs[i]) == 0 {
			continue
		}
		other := inside(theirs[i])
		if len(other) == 0 {
			continue
		}
		x, z := lo.X+float32(i%nx)*cx, lo.Z+float32(i/nx)*cz
		for _, a := range inside(mine[i]) {
			for _, b := range other {
				if y0, y1 := max(a[0], b[0]), min(a[1], b[1]); y1-y0 > 1e-4 {
					both = both.ExpandPoint(math3d.Vec3{X: x, Y: y0, Z: z}).ExpandPoint(math3d.Vec3{X: x + cx, Y: y1, Z: z + cz})
				}
			}
		}
	}
	if both.Min.X > both.Max.X {
		return 0
	}
	d := both.Size()
	return min(d.X, d.Y, d.Z)
}
