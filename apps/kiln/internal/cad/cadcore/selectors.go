package cadcore

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

// RegionFilter restricts a selector to elements whose centroid/midpoint lies
// within the optional coordinate bounds.
type RegionFilter struct {
	HasMin [3]bool
	Min    Vec3
	HasMax [3]bool
	Max    Vec3
}

// Contains reports whether p lies within the configured region bounds (with tolerance eps).
func (r RegionFilter) Contains(p Vec3, eps float64) bool {
	if r.HasMin[0] && p.X < r.Min.X-eps {
		return false
	}
	if r.HasMin[1] && p.Y < r.Min.Y-eps {
		return false
	}
	if r.HasMin[2] && p.Z < r.Min.Z-eps {
		return false
	}
	if r.HasMax[0] && p.X > r.Max.X+eps {
		return false
	}
	if r.HasMax[1] && p.Y > r.Max.Y+eps {
		return false
	}
	if r.HasMax[2] && p.Z > r.Max.Z+eps {
		return false
	}
	return true
}

// EdgeSelector specifies a semantic subset of edges on a PolyMesh without
// relying on fragile integer vertex or edge indices.
type EdgeSelector struct {
	// Kind is one of: "all", "sharp", "vertical", "horizontal",
	// "top_rim", "bottom_rim", "outer_rim". Empty defaults to "all".
	Kind string

	// Optional filters (ANDed with Kind).
	Axis        string  // "", "x", "y", "z"
	MinAngleDeg float64 // minimum dihedral angle in degrees (default 30 for "sharp" when <= 0)
	MaxAngleDeg float64 // optional maximum dihedral angle in degrees (0 = no upper bound)
	Material    string  // at least one incident face has this material
	Tag         string  // at least one incident face has this tag
	Region      RegionFilter
	Invert      bool

	// Union, when non-empty, returns the union of all child selectors.
	Union []EdgeSelector
}

// FaceSelector specifies a semantic subset of faces on a PolyMesh without
// relying on fragile integer face indices.
type FaceSelector struct {
	// Kind is one of: "all", "top", "bottom", "sides", "rim", "cap", "planar",
	// "front", "back", "left", "right", "inner", "outer". Empty defaults to "all".
	Kind string

	// Optional filters (ANDed with Kind).
	Axis      string // "", "x", "y", "z", "+x", "-x", "+y", "-y", "+z", "-z"
	HasNormal bool
	Normal    Vec3
	Material  string
	Tag       string
	Region    RegionFilter
	Invert    bool

	// Union, when non-empty, returns the union of all child selectors.
	Union []FaceSelector
}

// meshAdjacency caches per-face unit normals, centroids, and edge-to-face incidence.
type meshAdjacency struct {
	faceNorms     []Vec3
	faceCentroids []Vec3
	edgeFaces     map[EdgeKey][]int
	edges         []EdgeKey // deterministically sorted unique edges
	bounds        BBox
}

func buildAdjacency(m *PolyMesh) *meshAdjacency {
	adj := &meshAdjacency{
		faceNorms:     make([]Vec3, len(m.Faces)),
		faceCentroids: make([]Vec3, len(m.Faces)),
		edgeFaces:     make(map[EdgeKey][]int, len(m.Faces)*3),
		bounds:        m.Bounds(),
	}
	for fi, f := range m.Faces {
		n := len(f.Verts)
		if n < 3 {
			continue
		}
		adj.faceNorms[fi] = m.FaceNormalArea(f.Verts).Norm()
		var sum Vec3
		for i := range n {
			vi := f.Verts[i]
			sum = sum.Add(m.Verts[vi])
			ek := MakeEdgeKey(vi, f.Verts[(i+1)%n])
			adj.edgeFaces[ek] = append(adj.edgeFaces[ek], fi)
		}
		adj.faceCentroids[fi] = sum.Scale(1.0 / float64(n))
	}
	adj.edges = make([]EdgeKey, 0, len(adj.edgeFaces))
	for k := range adj.edgeFaces {
		adj.edges = append(adj.edges, k)
	}
	slices.SortFunc(adj.edges, compareEdgeKey)
	return adj
}

func compareEdgeKey(a, b EdgeKey) int {
	return cmp.Or(cmp.Compare(a.A, b.A), cmp.Compare(a.B, b.B))
}

func (adj *meshAdjacency) dihedralDeg(ek EdgeKey) float64 {
	fs := adj.edgeFaces[ek]
	if len(fs) != 2 {
		return 180.0
	}
	n0, n1 := adj.faceNorms[fs[0]], adj.faceNorms[fs[1]]
	if n0.LenSq() == 0 || n1.LenSq() == 0 {
		return 0
	}
	d := math.Max(-1.0, math.Min(1.0, n0.Dot(n1)))
	return math.Acos(d) * 180.0 / math.Pi
}

func isFaceTop(f Face, n Vec3) bool {
	if f.Tag == "top" {
		return true
	}
	if f.Tag == "inner" || f.Tag == "bottom" {
		return false
	}
	return n.Y > 0.7071
}

func isFaceBottom(f Face, n Vec3) bool {
	if f.Tag == "bottom" {
		return true
	}
	if f.Tag == "inner" || f.Tag == "top" {
		return false
	}
	return n.Y < -0.7071
}

func isFaceSide(f Face, n Vec3) bool {
	switch f.Tag {
	case "sides", "front", "back", "left", "right", "outer":
		return true
	case "top", "bottom", "inner", "rim", "cap":
		return false
	}
	return math.Abs(n.Y) <= 0.7071
}

// namesTag reports whether sel, or a selector it unites, picks edges by the tag of their faces.
func (sel EdgeSelector) namesTag() bool {
	return sel.Tag != "" || slices.ContainsFunc(sel.Union, EdgeSelector.namesTag)
}

// SelectEdges evaluates sel on m and returns a deterministically sorted slice of matching EdgeKeys.
func (m *PolyMesh) SelectEdges(sel EdgeSelector) []EdgeKey {
	if m == nil || len(m.Faces) == 0 {
		return nil
	}
	adj := buildAdjacency(m)
	return selectEdgesWithAdj(m, adj, sel)
}

func selectEdgesWithAdj(m *PolyMesh, adj *meshAdjacency, sel EdgeSelector) []EdgeKey {
	if len(sel.Union) > 0 {
		seen := make(map[EdgeKey]bool)
		var out []EdgeKey
		for _, sub := range sel.Union {
			for _, ek := range selectEdgesWithAdj(m, adj, sub) {
				if !seen[ek] {
					seen[ek] = true
					out = append(out, ek)
				}
			}
		}
		if sel.Invert {
			var inv []EdgeKey
			for _, ek := range adj.edges {
				if !seen[ek] {
					inv = append(inv, ek)
				}
			}
			return inv
		}
		slices.SortFunc(out, compareEdgeKey)
		return out
	}

	kind := strings.ToLower(strings.TrimSpace(sel.Kind))
	if kind == "" {
		kind = "all"
	}
	axis := strings.ToLower(strings.TrimSpace(sel.Axis))
	sharpThresh := sel.MinAngleDeg
	if sharpThresh <= 0 {
		sharpThresh = sharpDeg
	}

	hasInner := false
	for _, f := range m.Faces {
		if f.Tag == "inner" {
			hasInner = true
			break
		}
	}

	var out []EdgeKey
	for _, ek := range adj.edges {
		matched := matchEdge(m, adj, ek, kind, axis, sharpThresh, sel, hasInner)
		if sel.Invert {
			matched = !matched
		}
		if matched {
			out = append(out, ek)
		}
	}
	return out
}

func matchEdge(m *PolyMesh, adj *meshAdjacency, ek EdgeKey, kind, axis string, sharpThresh float64, sel EdgeSelector, hasInner bool) bool {
	pA, pB := m.Verts[ek.A], m.Verts[ek.B]
	dir := pB.Sub(pA).Norm()
	mid := pA.Add(pB).Scale(0.5)
	inc := adj.edgeFaces[ek]
	dihedral := adj.dihedralDeg(ek)

	switch kind {
	case "all":
		// always matches base kind
	case "sharp":
		if !m.IsEdgeSharp(ek.A, ek.B) && dihedral < sharpThresh-1e-6 {
			return false
		}
	case "vertical":
		if math.Abs(dir.Y) < 0.85 {
			return false
		}
	case "horizontal":
		if math.Abs(dir.Y) > 0.15 {
			return false
		}
	case "top_rim":
		hasTop, hasOther := false, false
		for _, fi := range inc {
			if isFaceTop(m.Faces[fi], adj.faceNorms[fi]) {
				hasTop = true
			} else {
				hasOther = true
			}
		}
		if !(hasTop && hasOther) {
			return false
		}
	case "bottom_rim":
		hasBot, hasOther := false, false
		for _, fi := range inc {
			if isFaceBottom(m.Faces[fi], adj.faceNorms[fi]) {
				hasBot = true
			} else {
				hasOther = true
			}
		}
		if !(hasBot && hasOther) {
			return false
		}
	case "outer_rim":
		// Outer rim: edges separating an outer/side face from a top/bottom/rim/cap face
		// (excluding inner cavity faces when an inner wall exists).
		hasOuterSide := false
		hasCapOrRim := false
		hasInnerFace := false
		for _, fi := range inc {
			f := m.Faces[fi]
			if f.Tag == "inner" {
				hasInnerFace = true
			}
			if isFaceSide(f, adj.faceNorms[fi]) {
				hasOuterSide = true
			}
			if f.Tag == "rim" || f.Tag == "cap" || isFaceTop(f, adj.faceNorms[fi]) || isFaceBottom(f, adj.faceNorms[fi]) {
				hasCapOrRim = true
			}
		}
		if hasInner && hasInnerFace {
			return false
		}
		if !(hasOuterSide && hasCapOrRim) {
			return false
		}
	default:
		return false
	}

	if axis != "" {
		switch axis {
		case "x":
			if math.Abs(dir.X) < 0.7071 {
				return false
			}
		case "y":
			if math.Abs(dir.Y) < 0.7071 {
				return false
			}
		case "z":
			if math.Abs(dir.Z) < 0.7071 {
				return false
			}
		}
	}

	if sel.MinAngleDeg > 0 && kind != "sharp" && dihedral < sel.MinAngleDeg-1e-6 {
		return false
	}
	if sel.MaxAngleDeg > 0 && dihedral > sel.MaxAngleDeg+1e-6 {
		return false
	}

	if sel.Material != "" {
		found := false
		for _, fi := range inc {
			if m.Faces[fi].Material == sel.Material {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	if sel.Tag != "" {
		found := false
		for _, fi := range inc {
			if m.Faces[fi].Tag == sel.Tag {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}

	if !sel.Region.Contains(mid, 1e-6) {
		return false
	}

	return true
}

// SelectFaces evaluates sel on m and returns a deterministically sorted slice of matching face indices.
func (m *PolyMesh) SelectFaces(sel FaceSelector) []int {
	if m == nil || len(m.Faces) == 0 {
		return nil
	}
	adj := buildAdjacency(m)
	return selectFacesWithAdj(m, adj, sel)
}

func selectFacesWithAdj(m *PolyMesh, adj *meshAdjacency, sel FaceSelector) []int {
	if len(sel.Union) > 0 {
		seen := make(map[int]bool)
		var out []int
		for _, sub := range sel.Union {
			for _, fi := range selectFacesWithAdj(m, adj, sub) {
				if !seen[fi] {
					seen[fi] = true
					out = append(out, fi)
				}
			}
		}
		if sel.Invert {
			var inv []int
			for fi := range m.Faces {
				if !seen[fi] {
					inv = append(inv, fi)
				}
			}
			return inv
		}
		slices.Sort(out)
		return out
	}

	kind := strings.ToLower(strings.TrimSpace(sel.Kind))
	if kind == "" {
		kind = "all"
	}
	axis := strings.ToLower(strings.TrimSpace(sel.Axis))
	var targetNorm Vec3
	if sel.HasNormal {
		targetNorm = sel.Normal.Norm()
	}

	var out []int
	for fi, f := range m.Faces {
		matched := matchFace(m, adj, fi, f, kind, axis, targetNorm, sel)
		if sel.Invert {
			matched = !matched
		}
		if matched {
			out = append(out, fi)
		}
	}
	return out
}

func matchFace(m *PolyMesh, adj *meshAdjacency, fi int, f Face, kind, axis string, targetNorm Vec3, sel FaceSelector) bool {
	n := adj.faceNorms[fi]
	c := adj.faceCentroids[fi]

	switch kind {
	case "all":
		// always matches base kind
	case "top":
		if !isFaceTop(f, n) {
			return false
		}
	case "bottom":
		if !isFaceBottom(f, n) {
			return false
		}
	case "sides":
		if !isFaceSide(f, n) {
			return false
		}
	case "rim":
		if f.Tag != "rim" {
			// Also detect annular rim faces adjacent to both inner and outer walls.
			if !isAnnularRim(m, adj, fi) {
				return false
			}
		}
	case "cap":
		if f.Tag != "cap" && f.Tag != "top" && f.Tag != "bottom" {
			return false
		}
	case "planar":
		if !isFacePlanar(m, f, n) {
			return false
		}
	case "front":
		if f.Tag != "front" && n.Z <= 0.7071 {
			return false
		}
	case "back":
		if f.Tag != "back" && n.Z >= -0.7071 {
			return false
		}
	case "right":
		if f.Tag != "right" && n.X <= 0.7071 {
			return false
		}
	case "left":
		if f.Tag != "left" && n.X >= -0.7071 {
			return false
		}
	case "inner":
		if f.Tag != "inner" {
			return false
		}
	case "outer":
		if f.Tag != "outer" && !isFaceSide(f, n) {
			return false
		}
	default:
		return false
	}

	if axis != "" {
		switch axis {
		case "+x":
			if n.X < 0.7071 {
				return false
			}
		case "-x":
			if n.X > -0.7071 {
				return false
			}
		case "x":
			if math.Abs(n.X) < 0.7071 {
				return false
			}
		case "+y":
			if n.Y < 0.7071 {
				return false
			}
		case "-y":
			if n.Y > -0.7071 {
				return false
			}
		case "y":
			if math.Abs(n.Y) < 0.7071 {
				return false
			}
		case "+z":
			if n.Z < 0.7071 {
				return false
			}
		case "-z":
			if n.Z > -0.7071 {
				return false
			}
		case "z":
			if math.Abs(n.Z) < 0.7071 {
				return false
			}
		}
	}

	if sel.HasNormal && targetNorm.LenSq() > 0 {
		if n.Dot(targetNorm) < 0.7071 {
			return false
		}
	}

	if sel.Material != "" && f.Material != sel.Material {
		return false
	}

	if sel.Tag != "" && f.Tag != sel.Tag {
		return false
	}

	if !sel.Region.Contains(c, 1e-6) {
		return false
	}

	return true
}

func isAnnularRim(m *PolyMesh, adj *meshAdjacency, fi int) bool {
	f := m.Faces[fi]
	hasInnerAdj, hasOuterAdj := false, false
	nv := len(f.Verts)
	for i := range nv {
		ek := MakeEdgeKey(f.Verts[i], f.Verts[(i+1)%nv])
		for _, nb := range adj.edgeFaces[ek] {
			if nb == fi {
				continue
			}
			tag := m.Faces[nb].Tag
			if tag == "inner" {
				hasInnerAdj = true
			} else if tag == "outer" || tag == "sides" || tag == "front" || tag == "back" || tag == "left" || tag == "right" {
				hasOuterAdj = true
			}
		}
	}
	return hasInnerAdj && hasOuterAdj
}

func isFacePlanar(m *PolyMesh, f Face, unitNorm Vec3) bool {
	if len(f.Verts) < 3 || unitNorm.LenSq() == 0 {
		return false
	}
	if f.Smooth {
		return false
	}
	p0 := m.Verts[f.Verts[0]]
	for _, vi := range f.Verts[1:] {
		dist := math.Abs(m.Verts[vi].Sub(p0).Dot(unitNorm))
		if dist > 1e-5 {
			return false
		}
	}
	return true
}

// ValidEdgeSelectorKind reports whether kind is a recognized semantic edge selector.
func ValidEdgeSelectorKind(kind string) bool {
	k := strings.ToLower(strings.TrimSpace(kind))
	return k == "" || slices.Contains(edgeSelectorKinds, k)
}

// ValidFaceSelectorKind reports whether kind is a recognized semantic face selector.
func ValidFaceSelectorKind(kind string) bool {
	k := strings.ToLower(strings.TrimSpace(kind))
	return k == "" || slices.Contains(faceSelectorKinds, k)
}
