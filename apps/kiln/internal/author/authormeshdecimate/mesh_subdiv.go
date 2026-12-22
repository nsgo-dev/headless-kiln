package authormeshdecimate

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/edgemarks"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultSubdivLevels is the default subdivision level count.
	DefaultSubdivLevels = 1
	// MaxSubdivLevels is the maximum subdivision level count.
	MaxSubdivLevels = 4
	// DefaultSubdivCreaseAngleDeg is the default crease dihedral threshold in degrees (180 smooths all edges).
	DefaultSubdivCreaseAngleDeg = 180.0

	SubdivTaubinLambda = 0.5
	subdivTaubinMu     = -0.53
	subdivQuadCoplanar = 0.996 // ~5.1 degrees max dihedral for coplanar quad reconstruction
)

// SubdivScheme selects the subdivision surface algorithm.
type SubdivScheme string

const (
	SubdivLoop    SubdivScheme = "loop"
	SubdivCatmull SubdivScheme = "catmull"
	SubdivSimple  SubdivScheme = "simple"
	// SubdivPoke splits every triangle into three around its centroid, moved along the face normal by SubdivOptions.PokeOffset, as Blender's Poke Faces does.
	SubdivPoke SubdivScheme = "poke"
)

// ParseSubdivScheme validates a subdivision scheme string.
func ParseSubdivScheme(s string) (SubdivScheme, error) {
	switch SubdivScheme(strings.ToLower(strings.TrimSpace(s))) {
	case "", SubdivLoop:
		return SubdivLoop, nil
	case SubdivCatmull, "catmull-clark", "cc":
		return SubdivCatmull, nil
	case SubdivSimple:
		return SubdivSimple, nil
	case SubdivPoke:
		return SubdivPoke, nil
	default:
		return "", fmt.Errorf("unknown scheme %q (want loop, catmull, simple or poke)", s)
	}
}

// SubdivOptions configures SubdivMesh and SubdivBuilt.
type SubdivOptions struct {
	Scheme           SubdivScheme
	Levels           int
	CreaseAngleDeg   float64
	SmoothIterations int
	// Marks are edge marks in world space (mesh space for SubdivMesh): their creases keep edges sharp or semi-sharp beside the -crease-angle ones, and SubdivBuiltMarks hands every mark on to its edge's children.
	Marks []edgemarks.Edge
	// PinBoundaries keeps the vertices on open boundaries where they are in Loop and Catmull-Clark subdivision, so open shells and terrain patches stay flush along their borders.
	PinBoundaries bool
	// KeepNormals interpolates the input normals onto the new vertices instead of recomputing smooth and creased normals; parts without normals still get computed ones.
	KeepNormals bool
	// PokeOffset moves each centre the poke scheme adds along its face normal, in metres; other schemes take 0.
	PokeOffset float64
}

// DefaultSubdivOptions returns the default subdivision options (Loop, 1 level, 180° smooth all, 0 Taubin iterations).
func DefaultSubdivOptions() SubdivOptions {
	return SubdivOptions{
		Scheme:           SubdivLoop,
		Levels:           DefaultSubdivLevels,
		CreaseAngleDeg:   DefaultSubdivCreaseAngleDeg,
		SmoothIterations: 0,
	}
}

func (o *SubdivOptions) Normalize() error {
	scheme, err := ParseSubdivScheme(string(o.Scheme))
	if err != nil {
		return fmt.Errorf("subdiv: %w", err)
	}
	o.Scheme = scheme

	if o.Levels == 0 {
		o.Levels = DefaultSubdivLevels
	}
	if o.Levels < 1 || o.Levels > MaxSubdivLevels {
		return fmt.Errorf("subdiv: levels must be in [1, %d], got %d", MaxSubdivLevels, o.Levels)
	}

	if o.CreaseAngleDeg < 0 {
		o.CreaseAngleDeg = DefaultSubdivCreaseAngleDeg
	}
	if math.IsNaN(o.CreaseAngleDeg) || math.IsInf(o.CreaseAngleDeg, 0) || o.CreaseAngleDeg > 180 {
		return fmt.Errorf("subdiv: crease-angle must be in [0, 180], got %v", o.CreaseAngleDeg)
	}

	if o.SmoothIterations < 0 {
		return fmt.Errorf("subdiv: smooth iterations must be >= 0, got %d", o.SmoothIterations)
	}
	if math.IsNaN(o.PokeOffset) || math.IsInf(o.PokeOffset, 0) {
		return fmt.Errorf("subdiv: poke offset must be finite, got %v", o.PokeOffset)
	}
	if o.PokeOffset != 0 && o.Scheme != SubdivPoke {
		return fmt.Errorf("subdiv: poke offset needs the poke scheme, got %s", o.Scheme)
	}
	return nil
}

// SubdivMetrics holds vertex and triangle counts before or after subdivision.
type SubdivMetrics struct {
	Vertices  int `json:"vertices"`
	Triangles int `json:"triangles"`
}

// SubdivBounds holds the axis-aligned bounding box of the resulting geometry.
type SubdivBounds struct {
	Min  [3]float64 `json:"min"`
	Max  [3]float64 `json:"max"`
	Size [3]float64 `json:"size"`
}

// SubdivReport summarizes a subdivision and smoothing pass.
type SubdivReport struct {
	Scheme           SubdivScheme `json:"scheme"`
	Levels           int          `json:"levels"`
	CreaseAngleDeg   float64      `json:"creaseAngleDeg"`
	SmoothIterations int          `json:"smoothIterations"`
	PinBoundaries    bool         `json:"pinBoundaries,omitempty"`
	KeepNormals      bool         `json:"keepNormals,omitempty"`
	PokeOffset       float64      `json:"pokeOffset,omitempty"`
	Parts            int          `json:"parts"`
	CreaseEdgeCount  int          `json:"creaseEdgeCount"`
	// MarkedEdges counts the input edges Options.Marks matched.
	MarkedEdges int           `json:"markedEdges,omitempty"`
	Before      SubdivMetrics `json:"before"`
	After       SubdivMetrics `json:"after"`
	Bounds      SubdivBounds  `json:"bounds"`
}

// SubdivMesh subdivides a single render3d.Mesh with the configured scheme, crease angle and optional Taubin smoothing.
func SubdivMesh(m render3d.Mesh, opts SubdivOptions) (render3d.Mesh, SubdivReport, error) {
	if err := opts.Normalize(); err != nil {
		return render3d.Mesh{}, SubdivReport{}, err
	}
	sm := authorseamrepair.NewSeamMesh(m, nil, nil)
	rep, _ := subdivSeamMesh(&sm, opts, edgeMarkCoord(math3d.Mat4Identity()), nil)
	rep.Parts = 1
	rep.Bounds = computeMeshBounds(sm.Positions, nil)
	out, _, _ := sm.ToMesh()
	return out, rep, nil
}

// SubdivBuilt subdivides every visible drawable part of b in place.
func SubdivBuilt(b *scenemodel.Built, opts SubdivOptions) (SubdivReport, error) {
	rep, _, err := SubdivBuiltMarks(b, opts)
	return rep, err
}

// SubdivBuiltMarks is SubdivBuilt that also returns opts.Marks carried onto the subdivided parts, in world space, each child edge with its parent's mark, plus the marks no visible part has, unchanged.
func SubdivBuiltMarks(b *scenemodel.Built, opts SubdivOptions) (SubdivReport, []edgemarks.Edge, error) {
	if b == nil {
		return SubdivReport{}, nil, errors.New("subdiv: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return SubdivReport{}, nil, err
	}
	hit := make([]bool, len(opts.Marks))
	var marks []edgemarks.Edge
	total := SubdivReport{
		Scheme:           opts.Scheme,
		Levels:           opts.Levels,
		CreaseAngleDeg:   opts.CreaseAngleDeg,
		SmoothIterations: opts.SmoothIterations,
		PinBoundaries:    opts.PinBoundaries,
		KeepNormals:      opts.KeepNormals,
		PokeOffset:       opts.PokeOffset,
	}

	var bMin, bMax [3]float64
	hasBounds := false

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			sm := authorseamrepair.NewSeamMesh(p.Mesh, p.VertexColors, p.Skin)
			rep, partMarks := subdivSeamMesh(&sm, opts, edgeMarkCoord(wm), hit)
			p.Mesh, p.VertexColors, p.Skin = sm.ToMesh()

			total.Parts++
			total.CreaseEdgeCount += rep.CreaseEdgeCount
			total.MarkedEdges += rep.MarkedEdges
			marks = append(marks, partMarks...)
			total.Before.Vertices += rep.Before.Vertices
			total.Before.Triangles += rep.Before.Triangles
			total.After.Vertices += rep.After.Vertices
			total.After.Triangles += rep.After.Triangles

			for _, pos := range p.Mesh.Positions {
				w := wm.TransformPoint(pos)
				wx, wy, wz := float64(w.X), float64(w.Y), float64(w.Z)
				if !hasBounds {
					bMin = [3]float64{wx, wy, wz}
					bMax = [3]float64{wx, wy, wz}
					hasBounds = true
				} else {
					bMin[0] = min(bMin[0], wx)
					bMin[1] = min(bMin[1], wy)
					bMin[2] = min(bMin[2], wz)
					bMax[0] = max(bMax[0], wx)
					bMax[1] = max(bMax[1], wy)
					bMax[2] = max(bMax[2], wz)
				}
			}
		}
	}

	if hasBounds {
		total.Bounds = SubdivBounds{
			Min:  bMin,
			Max:  bMax,
			Size: [3]float64{bMax[0] - bMin[0], bMax[1] - bMin[1], bMax[2] - bMin[2]},
		}
	}
	// Marks no visible part has, such as a hidden part's, are kept as they are.
	marks = append(marks, edgemarks.Unhit(opts.Marks, hit)...)
	return total, edgemarks.Canonical(marks), nil
}

func computeMeshBounds(positions []math3d.Vec3, wm *math3d.Mat4) SubdivBounds {
	if len(positions) == 0 {
		return SubdivBounds{}
	}
	var bMin, bMax [3]float64
	for i, pos := range positions {
		p := pos
		if wm != nil {
			p = wm.TransformPoint(pos)
		}
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		if i == 0 {
			bMin = [3]float64{x, y, z}
			bMax = [3]float64{x, y, z}
		} else {
			bMin[0] = min(bMin[0], x)
			bMin[1] = min(bMin[1], y)
			bMin[2] = min(bMin[2], z)
			bMax[0] = max(bMax[0], x)
			bMax[1] = max(bMax[1], y)
			bMax[2] = max(bMax[2], z)
		}
	}
	return SubdivBounds{
		Min:  bMin,
		Max:  bMax,
		Size: [3]float64{bMax[0] - bMin[0], bMax[1] - bMin[1], bMax[2] - bMin[2]},
	}
}

// edgeMarkCoord maps a mesh-space position to world space through wm, as every command reading or writing edge marks computes it, so positions written by one command match the next bit for bit.
func edgeMarkCoord(wm math3d.Mat4) func(math3d.Vec3) [3]float64 {
	return func(p math3d.Vec3) [3]float64 {
		w := wm.TransformPoint(p)
		return [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
	}
}

// posIDWorldCoords is each position ID's world position, taken from its first vertex.
func posIDWorldCoords(positions []math3d.Vec3, posID []uint32, world func(math3d.Vec3) [3]float64) [][3]float64 {
	var maxID uint32
	for _, id := range posID {
		maxID = max(maxID, id)
	}
	coords := make([][3]float64, int(maxID)+1)
	seen := make([]bool, len(coords))
	for i, id := range posID {
		if !seen[id] {
			coords[id] = world(positions[i])
			seen[id] = true
		}
	}
	return coords
}

// posIDEdges lists the positional edges of tris.
func posIDEdges(tris [][3]uint32, posID []uint32) [][2]uint32 {
	var edges [][2]uint32
	for _, t := range tris {
		for k := range 3 {
			if pa, pb := posID[t[k]], posID[t[(k+1)%3]]; pa != pb {
				edges = append(edges, authormeshchair.U32EdgeKey(pa, pb))
			}
		}
	}
	return edges
}

// subdivEdge is what one positional edge carries through subdivision: its crease weight in [0, 1], the larger of the -crease-angle crease (1) and the marked one, and the edge mark it was given, which its children inherit.
type subdivEdge struct {
	crease float64
	mark   edgemarks.Mark
}

// subdivEdgeMarks is the crease and mark set of one subdivision level, keyed by positional edge.
type subdivEdgeMarks map[[2]uint32]subdivEdge

// crease is the edge's crease weight in [0, 1].
func (m subdivEdgeMarks) crease(e [2]uint32) float64 {
	return m[e].crease
}

// creased is the set of edges with any crease, which smoothing keeps as features.
func (m subdivEdgeMarks) creased() map[[2]uint32]bool {
	out := make(map[[2]uint32]bool, len(m))
	for e, se := range m {
		if se.crease > 0 {
			out[e] = true
		}
	}
	return out
}

// marked is the set of creased or marked edges, which quad reconstruction must not turn into diagonals, so their creases and marks survive.
func (m subdivEdgeMarks) marked() map[[2]uint32]bool {
	out := make(map[[2]uint32]bool, len(m))
	for e, se := range m {
		if se.crease > 0 || !se.mark.IsZero() {
			out[e] = true
		}
	}
	return out
}

// split gives both children of edge pe, split at the new position pm, its crease and mark.
func (m subdivEdgeMarks) split(next subdivEdgeMarks, pe [2]uint32, pm uint32) {
	if se, ok := m[pe]; ok && (se.crease > 0 || !se.mark.IsZero()) {
		next[authormeshchair.U32EdgeKey(pe[0], pm)] = se
		next[authormeshchair.U32EdgeKey(pe[1], pm)] = se
	}
}

func lerp3(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

// subdivEvenRule moves an original vertex p by its sharp edges: smooth (no sharp edge) uses smoothPos, two sharp edges the crease rule along them, any other count pins it.
func subdivEvenRule(p [3]float64, sharp []uint32, posCoords [][3]float64, smoothPos func() [3]float64) [3]float64 {
	switch len(sharp) {
	case 0:
		return smoothPos()
	case 2:
		qa, qb := posCoords[sharp[0]], posCoords[sharp[1]]
		return [3]float64{
			0.75*p[0] + 0.125*(qa[0]+qb[0]),
			0.75*p[1] + 0.125*(qa[1]+qb[1]),
			0.75*p[2] + 0.125*(qa[2]+qb[2]),
		}
	default:
		return p
	}
}

// subdivVertexSharpness splits a vertex's sharp edges into hard ones (boundaries and creases of 1) and semi-sharp ones (creases below 1), returning the hard neighbours, all sharp neighbours and the semi-sharp edges' mean crease, 0 when it has none.
func subdivVertexSharpness(pid uint32, sharp []uint32, isBoundary func([2]uint32) bool, marks subdivEdgeMarks) (hard, all []uint32, semi float64) {
	n := 0
	for _, q := range sharp {
		e := authormeshchair.U32EdgeKey(pid, q)
		if c := marks.crease(e); !isBoundary(e) && c < 1 {
			semi += c
			n++
			continue
		}
		hard = append(hard, q)
	}
	if n == 0 {
		return sharp, sharp, 0
	}
	return hard, sharp, semi / float64(n)
}

// subdivOnBoundary reports whether vertex pid has an open boundary edge, one of the sharp edges to its neighbours sharp.
func subdivOnBoundary(pid uint32, sharp []uint32, isBoundary func([2]uint32) bool) bool {
	for _, q := range sharp {
		if isBoundary(authormeshchair.U32EdgeKey(pid, q)) {
			return true
		}
	}
	return false
}

// subdivEvenPos applies the vertex rule of semi-sharp creases: with only hard sharp edges it is subdivEvenRule's, otherwise the rule counting every sharp edge blended, by the semi-sharp edges' mean crease, with the rule counting only the hard ones.
func subdivEvenPos(pid uint32, p [3]float64, sharp []uint32, posCoords [][3]float64, isBoundary func([2]uint32) bool, marks subdivEdgeMarks, smoothPos func() [3]float64) [3]float64 {
	hard, all, semi := subdivVertexSharpness(pid, sharp, isBoundary, marks)
	if semi == 0 {
		return subdivEvenRule(p, all, posCoords, smoothPos)
	}
	return lerp3(subdivEvenRule(p, hard, posCoords, smoothPos), subdivEvenRule(p, all, posCoords, smoothPos), semi)
}

// subdivSeamMesh subdivides sm, returning opts.Marks carried onto the result when there are any and setting hit, when not nil, for each mark sm has.
func subdivSeamMesh(sm *authormeshchair.SeamMesh, opts SubdivOptions, world func(math3d.Vec3) [3]float64, hit []bool) (SubdivReport, []edgemarks.Edge) {
	rep := SubdivReport{
		Scheme:           opts.Scheme,
		Levels:           opts.Levels,
		CreaseAngleDeg:   opts.CreaseAngleDeg,
		SmoothIterations: opts.SmoothIterations,
		PinBoundaries:    opts.PinBoundaries,
		KeepNormals:      opts.KeepNormals,
		PokeOffset:       opts.PokeOffset,
		Before: SubdivMetrics{
			Vertices:  len(sm.Positions),
			Triangles: len(sm.Tris),
		},
	}
	if len(sm.Positions) == 0 || len(sm.Tris) == 0 {
		rep.After = rep.Before
		return rep, nil
	}

	// Detect initial sharp crease edges in positional topology so crease edges stay crisp across UV seams.
	posID := authormeshchair.BuildPositionIDs(sm.Positions)
	creases := make(subdivEdgeMarks)
	for e := range detectCreaseEdges(sm.Positions, sm.Tris, posID, opts.CreaseAngleDeg) {
		creases[e] = subdivEdge{crease: 1}
	}
	if len(opts.Marks) > 0 {
		marked := edgemarks.MatchHits(opts.Marks, posIDWorldCoords(sm.Positions, posID, world), posIDEdges(sm.Tris, posID), hit)
		rep.MarkedEdges = len(marked)
		for e, mk := range marked {
			creases[e] = subdivEdge{crease: max(creases[e].crease, mk.Crease), mark: mk}
		}
	}
	for _, se := range creases {
		if se.crease > 0 {
			rep.CreaseEdgeCount++
		}
	}

	switch opts.Scheme {
	case SubdivSimple:
		for range opts.Levels {
			posID, creases = subdivSimpleStep(sm, posID, creases)
		}
	case SubdivLoop:
		for range opts.Levels {
			posID, creases = subdivLoopStep(sm, posID, creases, opts.PinBoundaries)
		}
	case SubdivCatmull:
		posID, creases = subdivCatmullAllLevels(sm, posID, creases, opts.Levels, opts.PinBoundaries)
	case SubdivPoke:
		// Poking keeps every edge, so creases and marks stay on the edges they were on.
		for range opts.Levels {
			posID = subdivPokeStep(sm, posID, opts.PokeOffset)
		}
	}

	if opts.SmoothIterations > 0 {
		TaubinSmoothMesh(sm, posID, creases.creased(), opts.SmoothIterations, SubdivTaubinLambda, subdivTaubinMu)
	}
	var marks []edgemarks.Edge
	if len(opts.Marks) > 0 {
		// Only the marks carry on: -crease-angle creases are found again by whichever command runs next.
		out := make(map[[2]uint32]edgemarks.Mark)
		for e, se := range creases {
			if !se.mark.IsZero() {
				out[e] = se.mark
			}
		}
		marks = edgemarks.Edges(posIDWorldCoords(sm.Positions, posID, world), out)
	}

	// Recompute smooth/creased normals across UV seams and refresh tangents.
	weightMode := authormeshchair.SeamWeightArea
	if opts.CreaseAngleDeg < 180 {
		weightMode = authormeshchair.SeamWeightCombined
	}
	if !opts.KeepNormals || len(sm.Normals) != len(sm.Positions) {
		authorseamrepair.ComputeWeightedNormals(sm, opts.CreaseAngleDeg, weightMode, 1.0)
	}
	if len(sm.Uvs) == len(sm.Positions) && len(sm.Normals) == len(sm.Positions) {
		tmp, _, _ := sm.ToMesh()
		if err := authorcore.GenerateGLTFAwareTangents(&tmp); err == nil && len(tmp.Tangents) == len(sm.Positions) {
			sm.Tangents = tmp.Tangents
		} else {
			sm.Tangents = nil
		}
	} else {
		sm.Tangents = nil
	}

	rep.After = SubdivMetrics{
		Vertices:  len(sm.Positions),
		Triangles: len(sm.Tris),
	}
	return rep, marks
}

// buildPosCoords computes canonical double-precision coordinates for each position ID.
func BuildPosCoords(positions []math3d.Vec3, posID []uint32) ([][3]float64, int) {
	var maxID uint32
	for _, id := range posID {
		if id > maxID {
			maxID = id
		}
	}
	pCount := int(maxID) + 1
	coords := make([][3]float64, pCount)
	counts := make([]int, pCount)
	for i, p := range positions {
		id := posID[i]
		coords[id][0] += float64(p.X)
		coords[id][1] += float64(p.Y)
		coords[id][2] += float64(p.Z)
		counts[id]++
	}
	for i := range pCount {
		if counts[i] > 1 {
			inv := 1.0 / float64(counts[i])
			coords[i][0] *= inv
			coords[i][1] *= inv
			coords[i][2] *= inv
		}
	}
	return coords, pCount
}

// detectCreaseEdges returns the set of manifold positional edges whose dihedral angle exceeds creaseAngleDeg.
func detectCreaseEdges(positions []math3d.Vec3, tris [][3]uint32, posID []uint32, creaseAngleDeg float64) map[[2]uint32]bool {
	creases := make(map[[2]uint32]bool)
	if creaseAngleDeg >= 180 {
		return creases
	}
	nt := len(tris)
	faceNorm := make([][3]float64, nt)
	edgeTris := make(map[[2]uint32][]int, nt*3/2)
	for ti, t := range tris {
		faceNorm[ti], _ = authormeshchair.TriNormal64(positions[t[0]], positions[t[1]], positions[t[2]])
		for k := range 3 {
			pa, pb := posID[t[k]], posID[t[(k+1)%3]]
			if pa == pb {
				continue
			}
			e := authormeshchair.U32EdgeKey(pa, pb)
			edgeTris[e] = append(edgeTris[e], ti)
		}
	}
	cosThresh := math.Cos(creaseAngleDeg * math.Pi / 180.0)
	for e, ts := range edgeTris {
		if len(ts) != 2 {
			continue
		}
		d := authormeshchair.Dot64(faceNorm[ts[0]], faceNorm[ts[1]])
		if d < cosThresh-1e-6 {
			creases[e] = true
		}
	}
	return creases
}

// subdivSimpleStep performs one 1-to-4 midpoint triangle subdivision preserving exact original planar geometry.
func subdivSimpleStep(sm *authormeshchair.SeamMesh, posID []uint32, creases subdivEdgeMarks) ([]uint32, subdivEdgeMarks) {
	posCoords, pCount := BuildPosCoords(sm.Positions, posID)

	edgeMidPosID := make(map[[2]uint32]uint32, len(sm.Tris)*3/2)
	nextCreases := make(subdivEdgeMarks, len(creases)*2)
	nextPosID := uint32(pCount)

	attrMid := make(map[[2]uint32]uint32, len(sm.Tris)*3/2)
	getMid := func(va, vb uint32) uint32 {
		ae := authormeshchair.U32EdgeKey(va, vb)
		if mv, ok := attrMid[ae]; ok {
			return mv
		}
		pa, pb := posID[va], posID[vb]
		pe := authormeshchair.U32EdgeKey(pa, pb)
		pm, ok := edgeMidPosID[pe]
		if !ok {
			pm = nextPosID
			nextPosID++
			edgeMidPosID[pe] = pm
			creases.split(nextCreases, pe, pm)
		}
		a, b := posCoords[pa], posCoords[pb]
		mid := [3]float64{0.5 * (a[0] + b[0]), 0.5 * (a[1] + b[1]), 0.5 * (a[2] + b[2])}
		mv := sm.SubdivAppendInterpolatedVertex(mid, []uint32{va, vb})
		posID = append(posID, pm)
		attrMid[ae] = mv
		return mv
	}

	newTris := make([][3]uint32, 0, len(sm.Tris)*4)
	for _, t := range sm.Tris {
		v0, v1, v2 := t[0], t[1], t[2]
		m01 := getMid(v0, v1)
		m12 := getMid(v1, v2)
		m20 := getMid(v2, v0)
		newTris = append(newTris,
			[3]uint32{v0, m01, m20},
			[3]uint32{m01, v1, m12},
			[3]uint32{m20, m12, v2},
			[3]uint32{m01, m12, m20},
		)
	}
	sm.Tris = newTris
	return posID, nextCreases
}

// subdivPokeStep splits every triangle into three around a new vertex at its centroid, moved offset metres along the face normal, with its attributes averaged from the three corners.
func subdivPokeStep(sm *authormeshchair.SeamMesh, posID []uint32, offset float64) []uint32 {
	posCoords, pCount := BuildPosCoords(sm.Positions, posID)
	nextPosID := uint32(pCount)
	newTris := make([][3]uint32, 0, len(sm.Tris)*3)
	for _, t := range sm.Tris {
		v0, v1, v2 := t[0], t[1], t[2]
		a, b, c := posCoords[posID[v0]], posCoords[posID[v1]], posCoords[posID[v2]]
		centre := [3]float64{(a[0] + b[0] + c[0]) / 3, (a[1] + b[1] + c[1]) / 3, (a[2] + b[2] + c[2]) / 3}
		if offset != 0 {
			e1 := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
			e2 := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
			n := [3]float64{e1[1]*e2[2] - e1[2]*e2[1], e1[2]*e2[0] - e1[0]*e2[2], e1[0]*e2[1] - e1[1]*e2[0]}
			if l := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2]); l > 1e-12 {
				for i := range 3 {
					centre[i] += n[i] / l * offset
				}
			}
		}
		vc := sm.SubdivAppendInterpolatedVertex(centre, []uint32{v0, v1, v2})
		posID = append(posID, nextPosID)
		nextPosID++
		newTris = append(newTris,
			[3]uint32{v0, v1, vc},
			[3]uint32{v1, v2, vc},
			[3]uint32{v2, v0, vc},
		)
	}
	sm.Tris = newTris
	return posID
}

// subdivLoopStep performs one classic Loop subdivision pass with boundary and crease rules.
func subdivLoopStep(sm *authormeshchair.SeamMesh, posID []uint32, creases subdivEdgeMarks, pin bool) ([]uint32, subdivEdgeMarks) {
	posCoords, pCount := BuildPosCoords(sm.Positions, posID)

	type posEdgeInfo struct {
		opp []uint32
	}
	edgeInfo := make(map[[2]uint32]*posEdgeInfo, len(sm.Tris)*3/2)
	neighbors := make([][]uint32, pCount)
	sharpNeighbors := make([][]uint32, pCount)

	for _, t := range sm.Tris {
		p := [3]uint32{posID[t[0]], posID[t[1]], posID[t[2]]}
		for k := range 3 {
			pa, pb, pc := p[k], p[(k+1)%3], p[(k+2)%3]
			if pa == pb {
				continue
			}
			pe := authormeshchair.U32EdgeKey(pa, pb)
			info, ok := edgeInfo[pe]
			if !ok {
				info = &posEdgeInfo{}
				edgeInfo[pe] = info
			}
			info.opp = append(info.opp, pc)
		}
	}

	// Build sorted unique 1-ring and sharp 1-ring neighbor lists in deterministic order.
	edgeKeys := make([][2]uint32, 0, len(edgeInfo))
	for pe := range edgeInfo {
		edgeKeys = append(edgeKeys, pe)
	}
	slices.SortFunc(edgeKeys, compareEdgeKey)

	for _, pe := range edgeKeys {
		info := edgeInfo[pe]
		pa, pb := pe[0], pe[1]
		neighbors[pa] = append(neighbors[pa], pb)
		neighbors[pb] = append(neighbors[pb], pa)
		sharp := len(info.opp) != 2 || creases.crease(pe) > 0
		if sharp {
			sharpNeighbors[pa] = append(sharpNeighbors[pa], pb)
			sharpNeighbors[pb] = append(sharpNeighbors[pb], pa)
		}
	}
	for pid := range pCount {
		slices.Sort(neighbors[pid])
		neighbors[pid] = slices.Compact(neighbors[pid])
		slices.Sort(sharpNeighbors[pid])
		sharpNeighbors[pid] = slices.Compact(sharpNeighbors[pid])
	}

	// Compute updated even (original) vertex positions: smooth with no sharp edge, the crease rule along two, pinned as a corner with one or three or more, and semi-sharp creases blending these rules.
	loopBoundary := func(e [2]uint32) bool { return len(edgeInfo[e].opp) != 2 }
	evenPos := make([][3]float64, pCount)
	for pid := range pCount {
		p := posCoords[pid]
		smooth := func() [3]float64 {
			ns := neighbors[pid]
			n := len(ns)
			if n < 3 {
				return p
			}
			var beta float64
			if n == 3 {
				beta = 3.0 / 16.0
			} else {
				c := 0.375 + 0.25*math.Cos(2.0*math.Pi/float64(n))
				beta = (0.625 - c*c) / float64(n)
			}
			wSelf := 1.0 - float64(n)*beta
			var sx, sy, sz float64
			for _, qid := range ns {
				q := posCoords[qid]
				sx += q[0]
				sy += q[1]
				sz += q[2]
			}
			return [3]float64{
				wSelf*p[0] + beta*sx,
				wSelf*p[1] + beta*sy,
				wSelf*p[2] + beta*sz,
			}
		}
		if pin && subdivOnBoundary(uint32(pid), sharpNeighbors[pid], loopBoundary) {
			evenPos[pid] = p
			continue
		}
		evenPos[pid] = subdivEvenPos(uint32(pid), p, sharpNeighbors[pid], posCoords, loopBoundary, creases, smooth)
	}

	// Compute odd (edge) vertex positions.
	oddPos := make(map[[2]uint32][3]float64, len(edgeKeys))
	for _, pe := range edgeKeys {
		info := edgeInfo[pe]
		pa, pb := posCoords[pe[0]], posCoords[pe[1]]
		mid := [3]float64{
			0.5 * (pa[0] + pb[0]),
			0.5 * (pa[1] + pb[1]),
			0.5 * (pa[2] + pb[2]),
		}
		if len(info.opp) != 2 || creases.crease(pe) >= 1 {
			oddPos[pe] = mid
			continue
		}
		pc, pd := posCoords[info.opp[0]], posCoords[info.opp[1]]
		oddPos[pe] = [3]float64{
			0.375*(pa[0]+pb[0]) + 0.125*(pc[0]+pd[0]),
			0.375*(pa[1]+pb[1]) + 0.125*(pc[1]+pd[1]),
			0.375*(pa[2]+pb[2]) + 0.125*(pc[2]+pd[2]),
		}
		if c := creases.crease(pe); c > 0 {
			oddPos[pe] = lerp3(oddPos[pe], mid, c)
		}
	}

	// Update existing attribute vertices with their new even positions.
	for i := range sm.Positions {
		ep := evenPos[posID[i]]
		sm.Positions[i] = math3d.Vec3{X: float32(ep[0]), Y: float32(ep[1]), Z: float32(ep[2])}
	}

	edgeMidPosID := make(map[[2]uint32]uint32, len(edgeKeys))
	nextCreases := make(subdivEdgeMarks, len(creases)*2)
	nextPosID := uint32(pCount)

	attrMid := make(map[[2]uint32]uint32, len(sm.Tris)*3/2)
	getOdd := func(va, vb uint32) uint32 {
		ae := authormeshchair.U32EdgeKey(va, vb)
		if mv, ok := attrMid[ae]; ok {
			return mv
		}
		pa, pb := posID[va], posID[vb]
		pe := authormeshchair.U32EdgeKey(pa, pb)
		pm, ok := edgeMidPosID[pe]
		if !ok {
			pm = nextPosID
			nextPosID++
			edgeMidPosID[pe] = pm
			creases.split(nextCreases, pe, pm)
		}
		mv := sm.SubdivAppendInterpolatedVertex(oddPos[pe], []uint32{va, vb})
		posID = append(posID, pm)
		attrMid[ae] = mv
		return mv
	}

	newTris := make([][3]uint32, 0, len(sm.Tris)*4)
	for _, t := range sm.Tris {
		v0, v1, v2 := t[0], t[1], t[2]
		m01 := getOdd(v0, v1)
		m12 := getOdd(v1, v2)
		m20 := getOdd(v2, v0)
		newTris = append(newTris,
			[3]uint32{v0, m01, m20},
			[3]uint32{m01, v1, m12},
			[3]uint32{m20, m12, v2},
			[3]uint32{m01, m12, m20},
		)
	}
	sm.Tris = newTris
	return posID, nextCreases
}

type subdivPolyFace struct {
	verts []uint32
	pids  []uint32
}

// subdivCatmullAllLevels reconstructs coplanar quads from sm.tris, runs levels of Catmull-Clark
// subdivision on the polygon mesh, and triangulates the final quads cleanly back into sm.tris.
func subdivCatmullAllLevels(sm *authormeshchair.SeamMesh, posID []uint32, creases subdivEdgeMarks, levels int, pin bool) ([]uint32, subdivEdgeMarks) {
	posCoords, pCount := BuildPosCoords(sm.Positions, posID)

	faces := reconstructCoplanarQuads(sm.Positions, sm.Tris, posID, creases.marked())

	for range levels {
		faces, posCoords, pCount, posID, creases = catmullClarkStep(sm, faces, posCoords, pCount, posID, creases, pin)
	}

	// Triangulate resulting polygon faces cleanly into sm.tris.
	newTris := make([][3]uint32, 0, len(faces)*2)
	for _, f := range faces {
		switch len(f.verts) {
		case 3:
			newTris = append(newTris, [3]uint32{f.verts[0], f.verts[1], f.verts[2]})
		case 4:
			a, b, c, d := f.verts[0], f.verts[1], f.verts[2], f.verts[3]
			if authormeshchair.Vec3DistSq64(sm.Positions[a], sm.Positions[c]) <= authormeshchair.Vec3DistSq64(sm.Positions[b], sm.Positions[d]) {
				newTris = append(newTris, [3]uint32{a, b, c}, [3]uint32{a, c, d})
			} else {
				newTris = append(newTris, [3]uint32{a, b, d}, [3]uint32{b, c, d})
			}
		default:
			for i := 1; i+1 < len(f.verts); i++ {
				newTris = append(newTris, [3]uint32{f.verts[0], f.verts[i], f.verts[i+1]})
			}
		}
	}
	sm.Tris = newTris
	return posID, creases
}

// reconstructCoplanarQuads pairs adjacent coplanar triangles that share an interior non-crease edge
// (and matching attribute endpoints so UV seams are never bridged) into convex quads.
func reconstructCoplanarQuads(positions []math3d.Vec3, tris [][3]uint32, posID []uint32, creases map[[2]uint32]bool) []subdivPolyFace {
	pairs, paired := PairTrianglesIntoQuads(positions, tris, posID, creases, subdivQuadCoplanar)
	faces := make([]subdivPolyFace, 0, len(pairs)+len(tris)-2*len(pairs))
	for _, c := range pairs {
		faces = append(faces, subdivPolyFace{
			verts: []uint32{c.Verts[0], c.Verts[1], c.Verts[2], c.Verts[3]},
			pids:  []uint32{c.Pids[0], c.Pids[1], c.Pids[2], c.Pids[3]},
		})
	}
	for ti, t := range tris {
		if paired[ti] {
			continue
		}
		faces = append(faces, subdivPolyFace{
			verts: []uint32{t[0], t[1], t[2]},
			pids:  []uint32{posID[t[0]], posID[t[1]], posID[t[2]]},
		})
	}
	return faces
}

// triQuadPair is two triangles (t0 < t1) sharing a diagonal, with the quad loop in the triangles' winding.
type TriQuadPair struct {
	T0, T1 int `json:"-" yaml:"-" xml:"-"`
	Verts  [4]uint32
	Pids   [4]uint32
	score  float64
}

// pairTrianglesIntoQuads greedily pairs adjacent triangles whose normals agree within minCos into convex quads, best-shaped first; paired marks the triangles used.
func PairTrianglesIntoQuads(positions []math3d.Vec3, tris [][3]uint32, posID []uint32, creases map[[2]uint32]bool, minCos float64) ([]TriQuadPair, []bool) {
	nt := len(tris)
	faceNorm := make([][3]float64, nt)
	for ti, t := range tris {
		faceNorm[ti], _ = authormeshchair.TriNormal64(positions[t[0]], positions[t[1]], positions[t[2]])
	}

	type edgeTriRef struct {
		tri int
		k   int // directed edge is t[k] -> t[(k+1)%3]
	}
	edgeRefs := make(map[[2]uint32][]edgeTriRef, nt*3/2)
	for ti, t := range tris {
		for k := range 3 {
			pa, pb := posID[t[k]], posID[t[(k+1)%3]]
			if pa == pb {
				continue
			}
			pe := authormeshchair.U32EdgeKey(pa, pb)
			edgeRefs[pe] = append(edgeRefs[pe], edgeTriRef{tri: ti, k: k})
		}
	}

	var cands []TriQuadPair

	for pe, refs := range edgeRefs {
		if len(refs) != 2 || creases[pe] {
			continue
		}
		r0, r1 := refs[0], refs[1]
		if r0.tri == r1.tri {
			continue
		}
		if authormeshchair.Dot64(faceNorm[r0.tri], faceNorm[r1.tri]) < minCos {
			continue
		}
		t0, t1 := tris[r0.tri], tris[r1.tri]
		a0, b0, c0 := t0[r0.k], t0[(r0.k+1)%3], t0[(r0.k+2)%3]
		a1, b1, c1 := t1[r1.k], t1[(r1.k+1)%3], t1[(r1.k+2)%3]

		// Require opposite winding along the shared edge and matching attribute vertices (preserves UV seams).
		if a0 != b1 || b0 != a1 {
			continue
		}
		pc0, pc1 := posID[c0], posID[c1]
		if pc0 == pc1 {
			continue
		}

		// Quad loop in CCW order: a0 -> c1 -> b0 -> c0.
		// Check winding: t0 is (a0, b0, c0) and t1 is (b0, a0, c1), so perimeter is a0 -> c1 -> b0 -> c0.
		qVerts := [4]uint32{a0, c1, b0, c0}
		qPids := [4]uint32{posID[a0], pc1, posID[b0], pc0}

		avgN := [3]float64{
			faceNorm[r0.tri][0] + faceNorm[r1.tri][0],
			faceNorm[r0.tri][1] + faceNorm[r1.tri][1],
			faceNorm[r0.tri][2] + faceNorm[r1.tri][2],
		}
		if !IsConvexQuad(positions, qVerts, avgN) {
			continue
		}

		// Score by coplanarity and corner orthogonality (prefer clean rectangles/squares).
		score := authormeshchair.Dot64(faceNorm[r0.tri], faceNorm[r1.tri]) + QuadRegularityScore(positions, qVerts)
		tMin, tMax := r0.tri, r1.tri
		if tMin > tMax {
			tMin, tMax = tMax, tMin
		}
		cands = append(cands, TriQuadPair{
			T0:    tMin,
			T1:    tMax,
			Verts: qVerts,
			Pids:  qPids,
			score: score,
		})
	}

	// Map iteration hands cands over in random order and the score tolerance below is not transitive, so fix the order first and sort stably.
	slices.SortFunc(cands, func(a, b TriQuadPair) int {
		if a.T0 != b.T0 {
			return a.T0 - b.T0
		}
		if a.T1 != b.T1 {
			return a.T1 - b.T1
		}
		return slices.Compare(a.Verts[:], b.Verts[:])
	})
	slices.SortStableFunc(cands, func(a, b TriQuadPair) int {
		if math.Abs(a.score-b.score) > 1e-9 {
			if a.score > b.score {
				return -1
			}
			return 1
		}
		if a.T0 != b.T0 {
			return a.T0 - b.T0
		}
		return a.T1 - b.T1
	})

	paired := make([]bool, nt)
	var pairs []TriQuadPair
	for _, c := range cands {
		if paired[c.T0] || paired[c.T1] {
			continue
		}
		paired[c.T0] = true
		paired[c.T1] = true
		pairs = append(pairs, c)
	}
	return pairs, paired
}

func IsConvexQuad(positions []math3d.Vec3, q [4]uint32, normal [3]float64) bool {
	for i := range 4 {
		pPrev := positions[q[(i+3)%4]]
		pCurr := positions[q[i]]
		pNext := positions[q[(i+1)%4]]
		u := [3]float64{float64(pCurr.X) - float64(pPrev.X), float64(pCurr.Y) - float64(pPrev.Y), float64(pCurr.Z) - float64(pPrev.Z)}
		v := [3]float64{float64(pNext.X) - float64(pCurr.X), float64(pNext.Y) - float64(pCurr.Y), float64(pNext.Z) - float64(pCurr.Z)}
		if authormeshchair.Dot64(authormeshchair.Cross64(u, v), normal) <= 1e-10 {
			return false
		}
	}
	return true
}

func QuadRegularityScore(positions []math3d.Vec3, q [4]uint32) float64 {
	var minSin float64 = 1.0
	for i := range 4 {
		pPrev := positions[q[(i+3)%4]]
		pCurr := positions[q[i]]
		pNext := positions[q[(i+1)%4]]
		u := [3]float64{float64(pPrev.X) - float64(pCurr.X), float64(pPrev.Y) - float64(pCurr.Y), float64(pPrev.Z) - float64(pCurr.Z)}
		v := [3]float64{float64(pNext.X) - float64(pCurr.X), float64(pNext.Y) - float64(pCurr.Y), float64(pNext.Z) - float64(pCurr.Z)}
		ul := math.Sqrt(authormeshchair.Dot64(u, u))
		vl := math.Sqrt(authormeshchair.Dot64(v, v))
		if ul <= 1e-12 || vl <= 1e-12 {
			return 0
		}
		c := authormeshchair.Cross64(u, v)
		s := math.Sqrt(authormeshchair.Dot64(c, c)) / (ul * vl)
		if s < minSin {
			minSin = s
		}
	}
	return minSin
}

func catmullClarkStep(
	sm *authormeshchair.SeamMesh,
	faces []subdivPolyFace,
	posCoords [][3]float64,
	pCount int,
	posID []uint32,
	creases subdivEdgeMarks,
	pin bool,
) ([]subdivPolyFace, [][3]float64, int, []uint32, subdivEdgeMarks) {
	nf := len(faces)
	facePts := make([][3]float64, nf)
	vertFaces := make([][]int, pCount)
	edgeFaces := make(map[[2]uint32][]int, nf*2)

	for fi, f := range faces {
		k := len(f.pids)
		var fx, fy, fz float64
		for j := range k {
			pa := f.pids[j]
			pb := f.pids[(j+1)%k]
			p := posCoords[pa]
			fx += p[0]
			fy += p[1]
			fz += p[2]
			vertFaces[pa] = append(vertFaces[pa], fi)
			if pa != pb {
				pe := authormeshchair.U32EdgeKey(pa, pb)
				edgeFaces[pe] = append(edgeFaces[pe], fi)
			}
		}
		inv := 1.0 / float64(k)
		facePts[fi] = [3]float64{fx * inv, fy * inv, fz * inv}
	}

	edgeKeys := make([][2]uint32, 0, len(edgeFaces))
	for pe := range edgeFaces {
		edgeKeys = append(edgeKeys, pe)
	}
	slices.SortFunc(edgeKeys, compareEdgeKey)

	vertEdges := make([][][2]uint32, pCount)
	sharpNeighbors := make([][]uint32, pCount)
	for _, pe := range edgeKeys {
		pa, pb := pe[0], pe[1]
		vertEdges[pa] = append(vertEdges[pa], pe)
		vertEdges[pb] = append(vertEdges[pb], pe)
		if len(edgeFaces[pe]) != 2 || creases.crease(pe) > 0 {
			sharpNeighbors[pa] = append(sharpNeighbors[pa], pb)
			sharpNeighbors[pb] = append(sharpNeighbors[pb], pa)
		}
	}
	for pid := range pCount {
		slices.Sort(sharpNeighbors[pid])
		sharpNeighbors[pid] = slices.Compact(sharpNeighbors[pid])
	}

	// Edge points.
	edgePts := make(map[[2]uint32][3]float64, len(edgeKeys))
	for _, pe := range edgeKeys {
		pa, pb := posCoords[pe[0]], posCoords[pe[1]]
		fs := edgeFaces[pe]
		mid := [3]float64{
			0.5 * (pa[0] + pb[0]),
			0.5 * (pa[1] + pb[1]),
			0.5 * (pa[2] + pb[2]),
		}
		if len(fs) != 2 || creases.crease(pe) >= 1 {
			edgePts[pe] = mid
			continue
		}
		f0, f1 := facePts[fs[0]], facePts[fs[1]]
		edgePts[pe] = [3]float64{
			0.25 * (pa[0] + pb[0] + f0[0] + f1[0]),
			0.25 * (pa[1] + pb[1] + f0[1] + f1[1]),
			0.25 * (pa[2] + pb[2] + f0[2] + f1[2]),
		}
		if c := creases.crease(pe); c > 0 {
			edgePts[pe] = lerp3(edgePts[pe], mid, c)
		}
	}

	// Updated original vertex positions, by the same sharp-edge rules as Loop's.
	ccBoundary := func(e [2]uint32) bool { return len(edgeFaces[e]) != 2 }
	newPosCoords := make([][3]float64, pCount, pCount+nf+len(edgeKeys))
	for pid := range pCount {
		p := posCoords[pid]
		smooth := func() [3]float64 {
			fs := vertFaces[pid]
			es := vertEdges[pid]
			n := len(es)
			if n < 3 || len(fs) == 0 {
				return p
			}
			var fx, fy, fz float64
			for _, fi := range fs {
				fp := facePts[fi]
				fx += fp[0]
				fy += fp[1]
				fz += fp[2]
			}
			invF := 1.0 / float64(len(fs))
			fx *= invF
			fy *= invF
			fz *= invF

			var rx, ry, rz float64
			for _, pe := range es {
				pa, pb := posCoords[pe[0]], posCoords[pe[1]]
				rx += 0.5 * (pa[0] + pb[0])
				ry += 0.5 * (pa[1] + pb[1])
				rz += 0.5 * (pa[2] + pb[2])
			}
			invE := 1.0 / float64(n)
			rx *= invE
			ry *= invE
			rz *= invE

			nf64 := float64(n)
			return [3]float64{
				(fx + 2.0*rx + (nf64-3.0)*p[0]) / nf64,
				(fy + 2.0*ry + (nf64-3.0)*p[1]) / nf64,
				(fz + 2.0*rz + (nf64-3.0)*p[2]) / nf64,
			}
		}
		if pin && subdivOnBoundary(uint32(pid), sharpNeighbors[pid], ccBoundary) {
			newPosCoords[pid] = p
			continue
		}
		newPosCoords[pid] = subdivEvenPos(uint32(pid), p, sharpNeighbors[pid], posCoords, ccBoundary, creases, smooth)
	}

	// Update existing attribute vertices with their new positions.
	for i := range sm.Positions {
		np := newPosCoords[posID[i]]
		sm.Positions[i] = math3d.Vec3{X: float32(np[0]), Y: float32(np[1]), Z: float32(np[2])}
	}

	edgePosIDMap := make(map[[2]uint32]uint32, len(edgeKeys))
	nextCreases := make(subdivEdgeMarks, len(creases)*2)
	attrEdgeVert := make(map[[2]uint32]uint32, len(edgeKeys))

	getEdgeVert := func(va, vb uint32) (uint32, uint32) {
		pa, pb := posID[va], posID[vb]
		pe := authormeshchair.U32EdgeKey(pa, pb)
		pm, ok := edgePosIDMap[pe]
		if !ok {
			pm = uint32(len(newPosCoords))
			newPosCoords = append(newPosCoords, edgePts[pe])
			edgePosIDMap[pe] = pm
			creases.split(nextCreases, pe, pm)
		}
		ae := authormeshchair.U32EdgeKey(va, vb)
		if mv, exists := attrEdgeVert[ae]; exists {
			return mv, pm
		}
		mv := sm.SubdivAppendInterpolatedVertex(edgePts[pe], []uint32{va, vb})
		posID = append(posID, pm)
		attrEdgeVert[ae] = mv
		return mv, pm
	}

	nextFaces := make([]subdivPolyFace, 0, nf*4)
	for fi, f := range faces {
		k := len(f.verts)
		fpID := uint32(len(newPosCoords))
		newPosCoords = append(newPosCoords, facePts[fi])
		fv := sm.SubdivAppendInterpolatedVertex(facePts[fi], f.verts)
		posID = append(posID, fpID)

		eVerts := make([]uint32, k)
		ePids := make([]uint32, k)
		for j := range k {
			eVerts[j], ePids[j] = getEdgeVert(f.verts[j], f.verts[(j+1)%k])
		}
		for j := range k {
			prev := (j + k - 1) % k
			nextFaces = append(nextFaces, subdivPolyFace{
				verts: []uint32{f.verts[j], eVerts[j], fv, eVerts[prev]},
				pids:  []uint32{f.pids[j], ePids[j], fpID, ePids[prev]},
			})
		}
	}

	return nextFaces, newPosCoords, len(newPosCoords), posID, nextCreases
}

// taubinSmoothMesh applies volume-preserving Taubin lambda/mu smoothing on positional topology
// while respecting boundary edges, crease edges, and pinned corners.
func TaubinSmoothMesh(sm *authormeshchair.SeamMesh, posID []uint32, creases map[[2]uint32]bool, iterations int, lambda, mu float64) {
	if iterations <= 0 || len(sm.Positions) == 0 || len(sm.Tris) == 0 {
		return
	}
	posCoords, pCount := BuildPosCoords(sm.Positions, posID)

	edgeCounts := make(map[[2]uint32]int, len(sm.Tris)*3/2)
	for _, t := range sm.Tris {
		p := [3]uint32{posID[t[0]], posID[t[1]], posID[t[2]]}
		for k := range 3 {
			pa, pb := p[k], p[(k+1)%3]
			if pa != pb {
				edgeCounts[authormeshchair.U32EdgeKey(pa, pb)]++
			}
		}
	}

	edgeKeys := make([][2]uint32, 0, len(edgeCounts))
	for pe := range edgeCounts {
		edgeKeys = append(edgeKeys, pe)
	}
	slices.SortFunc(edgeKeys, compareEdgeKey)

	neighbors := make([][]uint32, pCount)
	sharpNeighbors := make([][]uint32, pCount)
	for _, pe := range edgeKeys {
		pa, pb := pe[0], pe[1]
		neighbors[pa] = append(neighbors[pa], pb)
		neighbors[pb] = append(neighbors[pb], pa)
		if edgeCounts[pe] != 2 || creases[pe] {
			sharpNeighbors[pa] = append(sharpNeighbors[pa], pb)
			sharpNeighbors[pb] = append(sharpNeighbors[pb], pa)
		}
	}
	for pid := range pCount {
		slices.Sort(neighbors[pid])
		neighbors[pid] = slices.Compact(neighbors[pid])
		slices.Sort(sharpNeighbors[pid])
		sharpNeighbors[pid] = slices.Compact(sharpNeighbors[pid])
	}

	buf := make([][3]float64, pCount)
	laplacianStep := func(src, dst [][3]float64, factor float64) {
		for pid := range pCount {
			p := src[pid]
			sdeg := len(sharpNeighbors[pid])
			var ns []uint32
			switch {
			case sdeg == 0:
				ns = neighbors[pid]
			case sdeg == 2:
				ns = sharpNeighbors[pid]
			default:
				// Corner vertex stays pinned.
				dst[pid] = p
				continue
			}
			if len(ns) == 0 {
				dst[pid] = p
				continue
			}
			var ax, ay, az float64
			for _, qid := range ns {
				q := src[qid]
				ax += q[0]
				ay += q[1]
				az += q[2]
			}
			inv := 1.0 / float64(len(ns))
			lx := ax*inv - p[0]
			ly := ay*inv - p[1]
			lz := az*inv - p[2]
			dst[pid] = [3]float64{
				p[0] + factor*lx,
				p[1] + factor*ly,
				p[2] + factor*lz,
			}
		}
	}

	for range iterations {
		laplacianStep(posCoords, buf, lambda)
		laplacianStep(buf, posCoords, mu)
	}

	for i := range sm.Positions {
		p := posCoords[posID[i]]
		sm.Positions[i] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
	}
}

func compareEdgeKey(a, b [2]uint32) int {
	if a[0] != b[0] {
		if a[0] < b[0] {
			return -1
		}
		return 1
	}
	if a[1] != b[1] {
		if a[1] < b[1] {
			return -1
		}
		return 1
	}
	return 0
}
