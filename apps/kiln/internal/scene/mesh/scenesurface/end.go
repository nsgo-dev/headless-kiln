package scenesurface

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// What a saw leaves of wood: rings in a rim of bark on a trunk, rings alone on a beam, split as it dried, or on a sound piece, and a row of boards that each have their own on a top made of planks.
const (
	logEnd    Surface = "log-end"
	sawnEnd   Surface = "sawn-end"
	soundEnd  Surface = "sound-end"
	boardsEnd Surface = "boards-end"
)

// cutEnds are the surfaces of cut wood, which only their sides' surface leads to.
var cutEnds = []Surface{logEnd, sawnEnd, soundEnd, boardsEnd}

const (
	// squared is how far a face turns towards the grain before it cuts across it, as a cosine.
	squared = 0.92
	// rim is how far from the middle of a log's tile its edge lies, in repeats.
	rim = 0.49
	// hearted is how thick a beam in metres has the heart of its tree in it.
	hearted = 0.15
	// cracking is how thick a piece in metres splits as it dries, unless it is a board, which is over three times as wide.
	cracking = 0.06
	// bearings is the number of directions in which a log's outline is measured.
	bearings = 36
)

// cut is a face across the grain: the surface it shows and the metres one repeat of that covers. It is zero for the others.
type cut struct {
	surface Surface
	repeat  float64
}

// ends lays the faces that cut across the grain of each shell on the tiles of cut wood, over the place l has given them on the tile of s.
func (l *laid) ends(pos []vec, tri []int, shells []shell, s Surface, turn Grain, repeat float64) {
	if s != Wood && s != planks && s != Bark || turn == Level || turn == Across {
		return
	}
	of := make([][]int, len(shells))
	for t, i := range tri {
		of[i] = append(of[i], t)
	}
	for i, ts := range of {
		w := wrap{pos: pos, tris: ts, o: &shells[i], axis: shells[i].axes[2]}
		if turn == Upright {
			w.axis = vec{0, 1, 0}
		} else if turn == "" && s == Bark {
			w.axis = w.trunk()
		} else if turn == through {
			w.axis = w.slice()
		}
		l.saw(&w, s, repeat)
	}
}

// saw lays the cut faces of the shell of w, if it is a solid piece that ends in some.
func (l *laid) saw(w *wrap, s Surface, repeat float64) {
	a := w.axis
	e1 := vec{}
	for _, x := range w.o.axes {
		if math.Abs(dot(x, a)) < 0.7 {
			e1 = flat(x, a)
			break
		}
	}
	e2 := cross(a, e1)
	frame := [3]vec{e1, e2, a}
	inf := math.Inf(1)
	lo, hi := vec{inf, inf, inf}, vec{-inf, -inf, -inf}
	volume, from := 0.0, w.pos[3*w.tris[0]]
	// A frame, a hoop or a bent branch is no solid length of wood, and what faces its axis is no cut.
	fill, share, even := 0.5, 0.35, 0.995
	if s == Bark {
		fill, share, even = 0.12, 0.1, 0.9
	}
	type face struct {
		t          int
		area, at   float64
		n          vec
		down, flat bool // flat is set where the face looks right along the grain
	}
	var faces []face
	for _, t := range w.tris {
		c := w.pos[3*t : 3*t+3]
		for _, q := range c {
			for k, x := range frame {
				d := dot(q, x)
				lo[k], hi[k] = min(lo[k], d), max(hi[k], d)
			}
		}
		n := cross(sub(c[1], c[0]), sub(c[2], c[0]))
		volume += dot(sub(c[0], from), cross(sub(c[1], from), sub(c[2], from))) / 6
		area := length(n)
		if area == 0 {
			continue
		}
		if d := dot(n, a) / area; math.Abs(d) > squared {
			faces = append(faces, face{t, area / 2, dot(w.middle(t), a), n, d < 0, math.Abs(d) > even})
		}
	}
	size := sub(hi, lo)
	section := size[0] * size[1]
	if section <= 0 || size[2] <= 0 {
		return
	}
	if f := math.Abs(volume) / (section * size[2]); f < fill || f > 1.05 {
		return
	}
	deep := 0.05 * size[2]
	if s == Bark {
		deep = max(deep, 0.1*min(size[0], size[1]))
	}
	var cuts [2][]face
	for k, down := range []bool{false, true} {
		most := -inf
		for _, f := range faces {
			if h := f.at; f.down == down && f.flat {
				if down {
					h = -h
				}
				most = max(most, h)
			}
		}
		area := 0.0
		for _, f := range faces {
			h := f.at
			if down {
				h = -h
			}
			if f.down != down || s == Bark && h < most-deep {
				continue
			}
			cuts[k] = append(cuts[k], f)
			if h >= most-deep && f.flat {
				area += f.area
			}
		}
		if area < share*section {
			cuts[k] = nil
		}
	}
	if len(cuts[0])+len(cuts[1]) == 0 {
		return
	}
	if l.cuts == nil {
		l.cuts = make([]cut, len(w.pos)/3)
	}
	for _, fs := range cuts {
		if len(fs) == 0 {
			continue
		}
		ts := make([]int, len(fs))
		var middle vec
		area := 0.0
		for i, f := range fs {
			ts[i] = f.t
			area += f.area
			m := w.middle(f.t)
			for k := range middle {
				middle[k] += f.area * m[k]
			}
		}
		for k := range middle {
			middle[k] /= area
		}
		_, reach, round := w.outline(ts, e1, e2, middle)
		switch {
		case s == Bark:
			l.log(w, ts, fs[0].n, e1, e2, middle)
		case round:
			l.cutTo(w, ts, fs[0].n, e1, e2, [2]float64{dot(middle, e1), dot(middle, e2)}, cut{sawnOf(2*reach, 2*reach), max(repeat, 2.05*reach)})
		case s == planks:
			l.boards(w, ts, fs[0].n, frame, lo, hi, repeat)
		default:
			// The pith lies off the wider side of the piece, or within a thick beam but beside its middle, at the same place on both of its ends.
			c := [2]float64{(lo[0] + hi[0]) / 2, (lo[1] + hi[1]) / 2}
			wide, thin := 0, 1
			if size[1] > size[0] {
				wide, thin = 1, 0
			}
			off := w.o.offset
			away := size[thin]/2 + 0.04*repeat + (0.08+0.2*off[0])*size[wide]
			if size[thin] > hearted {
				away = (0.12 + 0.2*off[0]) * size[thin]
			}
			if off[1] < 0.5 {
				away = -away
			}
			aside := (off[1]*2 - math.Floor(off[1]*2) - 0.5) * 0.5 * size[wide]
			c[thin] += away
			c[wide] += aside
			reach := math.Hypot(math.Abs(aside)+size[wide]/2, math.Abs(away)+size[thin]/2)
			l.cutTo(w, ts, fs[0].n, e1, e2, c, cut{sawnOf(size[thin], size[wide]), max(repeat, 2.05*reach)})
		}
	}
}

// sawnOf is the end of a piece of wood as thick and wide as given in metres: a crack across a thin board would look like a broken one.
func sawnOf(thick, wide float64) Surface {
	if thick < cracking || wide > 3*thick {
		return soundEnd
	}
	return sawnEnd
}

// cutTo lays the faces ts of the normal n on the tile of c, whose middle is the place at on the axes u and v.
func (l *laid) cutTo(w *wrap, ts []int, n, u, v vec, at [2]float64, c cut) {
	if dot(cross(u, v), n) > 0 {
		u, at[0] = vec{-u[0], -u[1], -u[2]}, -at[0]
	}
	for _, t := range ts {
		l.u[t], l.v[t], l.cuts[t] = u, v, c
		for k := range 3 {
			p := w.pos[3*t+k]
			l.uv[3*t+k] = [2]float64{0.5 + (dot(p, u)-at[0])/c.repeat, 0.5 + (dot(p, v)-at[1])/c.repeat}
		}
	}
}

// outline is how far the faces ts reach from the middle in each direction on the axes u and v, the farthest of them, and whether that is nearly a circle.
func (w *wrap) outline(ts []int, u, v, middle vec) (reach [bearings]float64, most float64, round bool) {
	place := func(p vec) (x, y float64) { d := sub(p, middle); return dot(d, u), dot(d, v) }
	for _, t := range ts {
		for k := range 3 {
			ax, ay := place(w.pos[3*t+k])
			bx, by := place(w.pos[3*t+(k+1)%3])
			for i := range 17 {
				f := float64(i) / 16
				x, y := ax+(bx-ax)*f, ay+(by-ay)*f
				r := math.Hypot(x, y)
				b := int(math.Round(math.Atan2(y, x)/(2*math.Pi)*bearings)+bearings) % bearings
				reach[b], most = max(reach[b], r), max(most, r)
			}
		}
	}
	return reach, most, slices.Min(reach[:]) > 0.78*most
}

// log lays the end ts of a trunk so that its rings lie round the middle and its bark along the outline, as long as that is nearly a circle.
func (l *laid) log(w *wrap, ts []int, n, u, v, middle vec) {
	if dot(cross(u, v), n) > 0 {
		u = vec{-u[0], -u[1], -u[2]}
	}
	reach, most, round := w.outline(ts, u, v, middle)
	if most <= 0 {
		return
	}
	outline := func(x, y float64) float64 {
		if !round {
			return most
		}
		b := math.Atan2(y, x)/(2*math.Pi)*bearings + bearings
		i := math.Floor(b)
		a, c := reach[int(i)%bearings], reach[(int(i)+1)%bearings]
		return a + (c-a)*(b-i)
	}
	for _, t := range ts {
		l.u[t], l.v[t], l.cuts[t] = u, v, cut{logEnd, most / rim}
		for k := range 3 {
			d := sub(w.pos[3*t+k], middle)
			x, y := dot(d, u), dot(d, v)
			r := outline(x, y)
			l.uv[3*t+k] = [2]float64{0.5 + rim*x/r, 0.5 + rim*y/r}
		}
	}
}

// boards lays the end ts of a top of several boards: each of them ends where its seam with the next lies on the side above.
func (l *laid) boards(w *wrap, ts []int, n vec, frame [3]vec, lo, hi vec, repeat float64) {
	wide, thin := frame[0], frame[1]
	middle := (lo[1] + hi[1]) / 2
	if hi[1]-lo[1] > hi[0]-lo[0] {
		wide, thin, middle = thin, wide, (lo[0]+hi[0])/2
	}
	u, shift, most := wide, 0.0, 0.0
	for _, t := range w.tris {
		m := cross(sub(w.pos[3*t+1], w.pos[3*t]), sub(w.pos[3*t+2], w.pos[3*t]))
		area := length(m)
		if area == 0 || math.Abs(dot(m, thin)) < 0.9*area || math.Abs(dot(l.u[t], wide)) < 0.9 {
			continue
		}
		// The side that is seen is the one that looks up.
		if area *= 1.5 + 0.5*m[1]/area; area > most*1.0001 {
			most, u, shift = area, l.u[t], l.uv[3*t][0]-dot(w.pos[3*t], l.u[t])/repeat
		}
	}
	v := thin
	if dot(cross(u, v), n) > 0 {
		v, middle = vec{-v[0], -v[1], -v[2]}, -middle
	}
	for _, t := range ts {
		l.u[t], l.v[t], l.cuts[t] = u, v, cut{boardsEnd, repeat}
		for k := range 3 {
			p := w.pos[3*t+k]
			l.uv[3*t+k] = [2]float64{dot(p, u)/repeat + shift, 0.5 + (dot(p, v)-middle)/repeat}
		}
	}
}

// sawn is a part some of whose faces are cut ends, which partEnds gives a part of their own, by their corners.
type sawn struct {
	cuts map[[3]vec]Surface
	// side is the tile on the rest of the part and base the colour its material came with.
	side *tile
	base math3d.Vec4
}

// sawable reports whether the part i of d can be taken apart.
func sawable(d *scenemodel.Drawable, i int) bool {
	p := &d.Parts[i]
	return !scenecore2.PartSkinned(d, p) && len(d.MorphTargets(i)) == 0 && len(p.LODs) == 0
}

// partEnds makes the cut faces of each part a part of their own and gives those the tiles that tileOf draws. They keep the colours and the shade they have, but for what the tile holds itself.
func partEnds(b *scenemodel.Built, ends map[*scenemodel.Part]*sawn, straight straightener, name func(*scenemodel.Part) string, tileOf func(s Surface, base *math3d.Vec4) (*tile, error)) error {
	var mesh, material uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			mesh, material = max(mesh, d.Parts[i].MeshID+1), max(material, d.Parts[i].MaterialID+1)
		}
	}
	type slot struct {
		material uint32
		surface  Surface
	}
	own := map[slot]uint32{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		world := d.Node.WorldMatrix()
		var more []scenemodel.Part
		for i := range d.Parts {
			p := &d.Parts[i]
			e := ends[p]
			if e == nil || e.side == nil || len(e.cuts) == 0 {
				continue
			}
			pos, tri, _ := straight.corners(d.Node, p.Mesh, world)
			of := map[Surface][]int{}
			var rest []int
			for t := range tri {
				if s := e.cuts[[3]vec(pos[3*t:3*t+3])]; s != "" {
					of[s] = append(of[s], t)
				} else {
					rest = append(rest, t)
				}
			}
			whole := *p
			for _, s := range cutEnds {
				if len(of[s]) == 0 {
					continue
				}
				t, err := tileOf(s, &e.base)
				if err != nil {
					return err
				}
				q, _ := scenescatter.ExtractSubMeshRemap(whole, of[s])
				id, ok := own[slot{whole.MaterialID, s}]
				if !ok {
					id = material
					own[slot{whole.MaterialID, s}] = id
					material++
				}
				q.Material.Name = name(&whole) + "_ends"
				q.MeshID, q.MaterialID = mesh, id
				mesh++
				t.takeOver(&q.Material, e.side)
				more = append(more, q)
			}
			if len(rest) == len(tri) {
				continue
			}
			if len(rest) == 0 {
				*p = more[len(more)-1]
				more = more[:len(more)-1]
				continue
			}
			*p, _ = scenescatter.ExtractSubMeshRemap(whole, rest)
			p.MeshID = mesh
			mesh++
		}
		d.Parts = append(d.Parts, more...)
	}
	return nil
}

// takeOver puts t on m, which the tile was on before, so that it is on average as light beside it as t asks for.
func (t *tile) takeOver(m *scenemodel.Material, was *tile) {
	mean := func(t *tile) float64 { return max(1e-3, (t.mean[0]+t.mean[1]+t.mean[2])/3) }
	c := &m.BaseColor
	if t.own {
		c.X, c.Y, c.Z = 1, 1, 1
	} else {
		gain := float32(mean(was) / mean(t) * (1 - t.dim))
		if top := max(c.X, c.Y, c.Z); top > 0 {
			gain = min(gain, max(1, 1/top))
		}
		c.X, c.Y, c.Z = c.X*gain, c.Y*gain, c.Z*gain
	}
	m.Roughness = min(1, m.Roughness*float32(was.roughness/max(1e-3, t.roughness)))
	m.BaseColorTexture, m.NormalTexture, m.NormalScale = t.color, t.normal, t.strength
	m.MetallicRoughnessTexture, m.OcclusionTexture, m.OcclusionStrength = t.orm, t.orm, 1
}

// uvOf lays the corners pos of a part for its mesh and, where it can be taken apart, notes its cut ends in s.
func uvOf(pos []vec, l *laid, s *sawn) []math3d.Vec2 {
	uv := make([]math3d.Vec2, len(pos))
	for i, at := range l.uv {
		uv[i] = math3d.Vec2{X: float32(at[0]), Y: float32(at[1])}
	}
	for t, c := range l.cuts {
		if c.surface != "" && s != nil {
			s.cuts[[3]vec(pos[3*t:3*t+3])] = c.surface
		}
	}
	return uv
}
