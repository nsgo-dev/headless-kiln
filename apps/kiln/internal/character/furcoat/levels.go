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
	// Triangles and Vertices are the whole coats'.
	Triangles, Vertices int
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
			if Shells(p) > 0 {
				l.dressed[d] = slices.Clone(d.Parts)
				l.Triangles, l.Vertices = l.Triangles+len(p.Mesh.Indices)/3, l.Vertices+len(p.Mesh.Positions)
			}
		}
	}
	// The decimation counts the IDs of its meshes up from the parts' too.
	l.next += 1 << 20
	return l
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
