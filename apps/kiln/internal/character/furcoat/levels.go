package furcoat

import (
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Levels keeps the coats of a model out of the decimation of its levels of detail. A coarser level wears the same coat with fewer shells, as many of them as its share of the triangles, and none once too few are left to look like fur.
type Levels struct {
	// dressed are the parts of the drawables that wear a coat, as they came.
	dressed map[*scenemodel.Drawable][]scenemodel.Part
	next    uint32
	// Triangles and Vertices are the whole coats', and Shells how many shells they have together.
	Triangles, Vertices, Shells int
}

// LevelsOf records the coats b wears.
func LevelsOf(b *scenemodel.Built) *Levels {
	l := &Levels{dressed: map[*scenemodel.Drawable][]scenemodel.Part{}}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			l.next = max(l.next, p.MeshID+1)
			if n := Shells(p); n > 0 {
				l.dressed[d] = slices.Clone(d.Parts)
				l.Shells += n
				l.Triangles, l.Vertices = l.Triangles+len(p.Mesh.Indices)/3, l.Vertices+len(p.Mesh.Positions)
			}
		}
	}
	// The decimation counts the IDs of its meshes up from the parts' too.
	l.next += 1 << 20
	return l
}

// Left is how many triangles and shells On would put back with share.
func (l *Levels) Left(share float64) (tris, shells int) {
	for _, parts := range l.dressed {
		for i := range parts {
			if n := Shells(&parts[i]); n > 0 {
				k := kept(n, share, Cards(&parts[i]))
				tris, shells = tris+k*(len(parts[i].Mesh.Indices)/3/n), shells+k
			}
		}
	}
	return tris, shells
}

// Least is the smallest share of their shells that leaves every coat enough of them to look like fur.
func (l *Levels) Least() float64 {
	least := 0.0
	for _, parts := range l.dressed {
		for i := range parts {
			switch n := Shells(&parts[i]); {
			case n == 0:
			case Cards(&parts[i]):
				least = max(least, 1/float64(n))
			default:
				least = max(least, float64(min(MinShells, n))/float64(n))
			}
		}
	}
	return least
}

// Reset gives the model its own parts back, which a restore of its meshes needs to find them all.
func (l *Levels) Reset() {
	for d, parts := range l.dressed {
		d.Parts = slices.Clone(parts)
	}
}

// Off takes the coats off.
func (l *Levels) Off() {
	for d := range l.dressed {
		d.Parts = slices.DeleteFunc(slices.Clone(d.Parts), func(p scenemodel.Part) bool { return Shells(&p) > 0 || len(p.Mesh.Positions) == 0 && named(&p) })
	}
}

// On puts the coats back on, each with about share of its shells, and returns the triangles and vertices they add.
func (l *Levels) On(share float64) (tris, verts int, err error) {
	for _, d := range l.order() {
		was := l.dressed[d]
		bare, parts := d.Parts, make([]scenemodel.Part, 0, len(was))
		for _, p := range was {
			if Shells(&p) > 0 {
				parts = append(parts, p)
			} else if len(bare) > 0 {
				parts, bare = append(parts, bare[0]), bare[1:]
			}
		}
		d.Parts = parts
		for pi := range parts {
			if Shells(&parts[pi]) == 0 {
				continue
			}
			if err := Thin(d, pi, share, l.next); err != nil {
				return 0, 0, err
			}
			l.next++
			tris, verts = tris+len(d.Parts[pi].Mesh.Indices)/3, verts+len(d.Parts[pi].Mesh.Positions)
		}
	}
	return tris, verts, nil
}

// order is the drawables with coats by the ID of their first mesh, so the new meshes are numbered alike in every run.
func (l *Levels) order() []*scenemodel.Drawable {
	var out []*scenemodel.Drawable
	for d := range l.dressed {
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b *scenemodel.Drawable) int {
		return int(l.dressed[a][0].MeshID) - int(l.dressed[b][0].MeshID)
	})
	return out
}

// Shed takes off the coats Thin emptied, which a level written as a model of its own has no place for, and returns how to put them back.
func Shed(b *scenemodel.Built) (back func()) {
	was := map[*scenemodel.Drawable][]scenemodel.Part{}
	empty := func(p scenemodel.Part) bool {
		return len(p.Mesh.Positions) == 0 && named(&p)
	}
	for _, d := range b.Drawables {
		if d != nil && slices.ContainsFunc(d.Parts, empty) {
			was[d] = d.Parts
			d.Parts = slices.DeleteFunc(slices.Clone(d.Parts), empty)
		}
	}
	return func() {
		for d, parts := range was {
			d.Parts = parts
		}
	}
}
