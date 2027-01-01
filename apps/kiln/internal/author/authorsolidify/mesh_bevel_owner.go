package authorsolidify

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"

// partOwner decides which of the parts of a joined mesh a new face that lies between them is of. A nil *partOwner is for a mesh of one part.
type partOwner struct {
	// first is the parts that come before the others.
	first []bool
	area  []float64
}

// newPartOwner returns nil when sm is one part.
func newPartOwner(sm *authormeshchair.SeamMesh, first []bool) *partOwner {
	if len(sm.Parts) == 0 {
		return nil
	}
	o := &partOwner{first: first, area: make([]float64, len(first))}
	for _, t := range sm.Tris {
		_, area := authormeshchair.TriNormal64(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		o.area[sm.Parts[t[0]]] += area
	}
	return o
}

// of is the one of the parts a and b that a face between them is of: the one that comes first, else the larger, else the one joined earlier. Deciding by the whole part and not by the faces at hand keeps one material all along a border.
func (o *partOwner) of(a, b int32) int32 {
	if o == nil || a == b {
		return a
	}
	if b < a {
		a, b = b, a
	}
	if o.first[a] != o.first[b] {
		if o.first[b] {
			return b
		}
		return a
	}
	// Areas that differ by rounding alone are equal, so that every machine picks the same part.
	if o.area[b] > o.area[a]*(1+1e-6) {
		return b
	}
	return a
}

// take gives the points of a new face that reaches into another part (across) the attributes of a, a corner of the part it is of: the other part's texture coordinates mean nothing on this one's texture, and it may lack colours or joints.
func (o *partOwner) take(points []bevelVertexAttribs, a bevelVertexAttribs, across bool) {
	if o == nil || !across {
		return
	}
	for i := range points {
		a.pos = points[i].pos
		points[i] = a
	}
}
