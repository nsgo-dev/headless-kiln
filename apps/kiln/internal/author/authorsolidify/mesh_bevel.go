package authorsolidify

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshselect"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorpartjoin"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/edgemarks"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultBevelWidth is the default bevel offset distance in metres.
	DefaultBevelWidth = 0.02
	// DefaultBevelSegments is the default number of bevel profile segments (1 = flat chamfer).
	DefaultBevelSegments = 1
	// MaxBevelSegments is the maximum supported bevel profile segment count.
	MaxBevelSegments = 16
	// DefaultBevelAngleDeg is the default dihedral angle threshold in degrees above which edges are beveled.
	DefaultBevelAngleDeg = 30.0
	// DefaultSolidifyOffset is the default solidify offset bias (-1 = inward, 0 = centered, +1 = outward).
	DefaultSolidifyOffset = -1.0

	bevelCoplanarCos      = 0.9998476951563913 // cos(1 deg)
	bevelCoplanarPlaneEps = 1e-4
	bevelMinArea          = 1e-12
	// bevelGapEps is how far apart, in metres, two face corners on an unbevelled edge must be for closeGaps to stitch between them.
	bevelGapEps = 1e-7
	// bevelInLineSin is the sine below which an unweighted edge continues a weighted one in line: an inset corner there would move more than 4 widths, past the miter clamp, so it would not land on any edge for closeGaps to stitch to.
	bevelInLineSin = 0.25
)

// BevelOptions configures BevelMesh and BevelBuilt.
type BevelOptions struct {
	// Width is the bevel inset width in metres (0 disables beveling).
	Width float64
	// Segments is the number of bevel profile segments (1 = flat chamfer, 2..MaxBevelSegments = Profile).
	Segments int
	// Profile is the cross-section edge bevels sweep with Segments > 1; the zero value is a circular arc.
	Profile BevelProfile
	// Select picks the edges to bevel; the zero value selects by AngleDeg.
	Select BevelSelect
	// AngleDeg is the dihedral angle threshold in degrees (0..180) above which manifold edges are beveled.
	AngleDeg float64
	// ClampOverlap clamps the bevel width of each run of edges that hang together, to prevent self-intersection on short edges and between bevels that would cross in a flat face.
	ClampOverlap bool
	// WeightedNormals computes Blender-style face-weighted normals so flat faces stay exact while bevels shade smoothly.
	WeightedNormals bool
	// FlatNormals shades every face flat, splitting the normals at every edge that is not flat, so bevels read as crisp facets; it overrides WeightedNormals.
	FlatNormals bool

	// Solidify is the shell solidify thickness in metres (0 disables solidify).
	Solidify float64
	// Offset is the solidify offset bias in [-1, 1] (-1 = inward, 0 = centered, +1 = outward).
	Offset float64
	// FillRim stitches open boundary loops with UV-mapped rim quads when Solidify > 0.
	FillRim bool

	// Materials are Part.MaterialIDs: a new face between two materials takes the one that is listed here, and the one that covers more of the surface when neither or both are.
	Materials []uint32

	// Affect picks edges (the default when empty) or vertices; with vertices, Width is the cut distance along each edge from a corner.
	Affect BevelAffect

	// Weights bevels only edges with a bevel weight in Marks, each Width times its weight wide, whatever their angle, as Blender's Weight limit method does.
	Weights bool
	// Marks are edge marks in world space (mesh space for BevelMesh), read for their bevel weights by Weights and carried onto the result by BevelBuiltMarks.
	Marks []edgemarks.Edge
}

// BevelMetrics holds mesh counts and axis-aligned bounds measured before and after bevel/solidify.
type BevelMetrics struct {
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

// BevelReport summarizes before/after geometry and modifier counts.
type BevelReport struct {
	Parts          int          `json:"parts"`
	Before         BevelMetrics `json:"before"`
	After          BevelMetrics `json:"after"`
	BeveledEdges   int          `json:"beveledEdges"`
	BeveledCorners int          `json:"beveledCorners"`
	RimQuads       int          `json:"rimQuads"`
	// BeveledVertices counts corners cut by a vertex bevel.
	BeveledVertices int     `json:"beveledVertices,omitempty"`
	ClampedWidth    float64 `json:"clampedWidth,omitempty"`
	// MarkedEdges counts the input edges Options.Marks matched.
	MarkedEdges int `json:"markedEdges,omitempty"`
	// UnbeveledWeightedEdges counts the edges with a bevel weight that Weights left as they were: those whose faces lie within 1 degree of flat, and those not between exactly two faces.
	UnbeveledWeightedEdges int `json:"unbeveledWeightedEdges,omitempty"`
}

func (o *BevelOptions) Normalize() error {
	if math.IsNaN(o.Width) || math.IsInf(o.Width, 0) || o.Width < 0 {
		return fmt.Errorf("bevel: width must be >= 0, got %v", o.Width)
	}
	if o.Segments == 0 {
		o.Segments = DefaultBevelSegments
	}
	if o.Segments < 1 || o.Segments > MaxBevelSegments {
		return fmt.Errorf("bevel: segments must be between 1 and %d, got %d", MaxBevelSegments, o.Segments)
	}
	if math.IsNaN(o.AngleDeg) || math.IsInf(o.AngleDeg, 0) || o.AngleDeg < 0 || o.AngleDeg > 180 {
		return fmt.Errorf("bevel: angle must be in [0, 180], got %v", o.AngleDeg)
	}
	if math.IsNaN(o.Solidify) || math.IsInf(o.Solidify, 0) || o.Solidify < 0 {
		return fmt.Errorf("bevel: solidify must be >= 0, got %v", o.Solidify)
	}
	if math.IsNaN(o.Offset) || math.IsInf(o.Offset, 0) || o.Offset < -1 || o.Offset > 1 {
		return fmt.Errorf("bevel: offset must be in [-1, 1], got %v", o.Offset)
	}
	affect, err := ParseBevelAffect(string(o.Affect))
	if err != nil {
		return fmt.Errorf("bevel: %w", err)
	}
	o.Affect = affect
	if err := o.Profile.validate(); err != nil {
		return fmt.Errorf("bevel: %w", err)
	}
	if !o.Select.Angle && !o.Select.Explicit() {
		o.Select.Angle = true
	}
	if o.Affect == BevelAffectVertices && !o.Profile.isCircle() {
		return errors.New("bevel: profiles other than circle apply to edge bevels, not -affect vertices")
	}
	if o.Affect == BevelAffectVertices && o.Select.Explicit() {
		return errors.New("bevel: material, vgroup and edges sources select edges, not vertices")
	}
	if o.Weights && o.Affect == BevelAffectVertices {
		return errors.New("bevel: weights select edges, so they need affect edges")
	}
	if o.Weights && o.Select.Explicit() {
		return errors.New("bevel: weights pick the edges by their bevel weights, so they do not combine with material, vgroup and edges sources")
	}
	return nil
}

type bevelFaceStrength uint8

const (
	faceStrengthWeak   bevelFaceStrength = 0 // bevel corner caps
	faceStrengthMedium bevelFaceStrength = 1 // bevel strips and solidify rim quads
	faceStrengthStrong bevelFaceStrength = 2 // original / inset / shell faces
)

// BevelMesh runs optional shell solidify, edge bevel and face-weighted normals on a single mesh.
func BevelMesh(m render3d.Mesh, opts BevelOptions) (render3d.Mesh, BevelReport, error) {
	if err := opts.Normalize(); err != nil {
		return render3d.Mesh{}, BevelReport{}, err
	}
	if opts.Select.Material || len(opts.Select.VGroups) > 0 {
		return render3d.Mesh{}, BevelReport{}, errors.New("bevel: material and vgroup sources need a scene's parts; use BevelBuilt")
	}
	sm := authorseamrepair.NewSeamMesh(m, nil, nil)
	tally := authormeshselect.NewTally(nil, opts.Select.Edges, nil)
	rep, _ := bevelSeamMesh(&sm, opts, resolveBevelSelect(&sm, opts.Select, nil, nil, tally), nil, bevelMarkCoord(math3d.Mat4Identity()), nil)
	if err := tally.Err(); err != nil {
		return render3d.Mesh{}, BevelReport{}, fmt.Errorf("bevel: %w", err)
	}
	rep.Parts = 1
	out, _, _ := sm.ToMesh()
	return out, rep, nil
}

// BevelBuilt runs optional shell solidify, edge bevel and face-weighted normals on every visible drawable part of b in place.
func BevelBuilt(b *scenemodel.Built, opts BevelOptions) (BevelReport, error) {
	rep, _, err := BevelBuiltMarks(b, opts)
	return rep, err
}

// BevelBuiltMarks is BevelBuilt that also returns the opts.Marks still on the result in world space: the marks of edges whose two ends the bevel left in place, plus the marks no visible part has, unchanged.
func BevelBuiltMarks(b *scenemodel.Built, opts BevelOptions) (BevelReport, []edgemarks.Edge, error) {
	if b == nil {
		return BevelReport{}, nil, errors.New("bevel: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return BevelReport{}, nil, err
	}
	var total BevelReport
	var marks []edgemarks.Edge
	hit := make([]bool, len(opts.Marks))
	firstBefore := true
	firstAfter := true
	tally := authormeshselect.NewTally(opts.Select.VGroups, opts.Select.Edges, nil)

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		world := bevelMarkCoord(d.Node.WorldMatrix())
		var pis []int
		for pi := range d.Parts {
			if len(d.Parts[pi].Mesh.Positions) > 0 {
				pis = append(pis, pi)
			}
		}
		for _, group := range authorpartjoin.Groups(d, pis) {
			// The parts of an object are its materials, and the edges where they meet are edges like any other.
			j := authorpartjoin.Join(d, group)
			sel := resolveBevelSelect(&j.Mesh, opts.Select, j.Starts, groupWeights(d, j, opts.Select.VGroups, tally), tally)
			first := make([]bool, len(group))
			for i, pi := range group {
				first[i] = slices.Contains(opts.Materials, d.Parts[pi].MaterialID)
			}
			rep, partMarks := bevelSeamMesh(&j.Mesh, opts, sel, first, world, hit)
			j.Write(d)
			marks = append(marks, partMarks...)
			total.Parts += len(group)
			total.MarkedEdges += rep.MarkedEdges
			total.UnbeveledWeightedEdges += rep.UnbeveledWeightedEdges
			total.Before.Vertices += rep.Before.Vertices
			total.Before.Triangles += rep.Before.Triangles
			if rep.Before.Vertices > 0 {
				if firstBefore {
					total.Before.BoundsMin = rep.Before.BoundsMin
					total.Before.BoundsMax = rep.Before.BoundsMax
					firstBefore = false
				} else {
					total.Before.BoundsMin, total.Before.BoundsMax = unionBounds(total.Before.BoundsMin, total.Before.BoundsMax, rep.Before.BoundsMin, rep.Before.BoundsMax)
				}
			}
			total.After.Vertices += rep.After.Vertices
			total.After.Triangles += rep.After.Triangles
			if rep.After.Vertices > 0 {
				if firstAfter {
					total.After.BoundsMin = rep.After.BoundsMin
					total.After.BoundsMax = rep.After.BoundsMax
					firstAfter = false
				} else {
					total.After.BoundsMin, total.After.BoundsMax = unionBounds(total.After.BoundsMin, total.After.BoundsMax, rep.After.BoundsMin, rep.After.BoundsMax)
				}
			}
			total.BeveledEdges += rep.BeveledEdges
			total.BeveledCorners += rep.BeveledCorners
			total.RimQuads += rep.RimQuads
			total.BeveledVertices += rep.BeveledVertices
			if rep.ClampedWidth > 0 && (total.ClampedWidth == 0 || rep.ClampedWidth < total.ClampedWidth) {
				total.ClampedWidth = rep.ClampedWidth
			}
		}
	}
	if err := tally.Err(); err != nil {
		return BevelReport{}, nil, fmt.Errorf("bevel: %w", err)
	}
	// Marks no visible part has, such as a hidden part's, are kept as they are.
	marks = append(marks, edgemarks.Unhit(opts.Marks, hit)...)
	return total, edgemarks.Canonical(marks), nil
}

// bevelMarkCoord maps a mesh-space position to world space through wm, as every command reading or writing edge marks computes it.
func bevelMarkCoord(wm math3d.Mat4) func(math3d.Vec3) [3]float64 {
	return func(p math3d.Vec3) [3]float64 {
		w := wm.TransformPoint(p)
		return [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
	}
}

// bevelMatchMarks matches marks against sm's positional edges, returning the position IDs, each ID's world position and the matched marks, and setting hit, when not nil, for each mark sm has.
func bevelMatchMarks(sm *authormeshchair.SeamMesh, marks []edgemarks.Edge, world func(math3d.Vec3) [3]float64, hit []bool) ([]uint32, [][3]float64, map[[2]uint32]edgemarks.Mark) {
	posID := authormeshchair.BuildPositionIDs(sm.Positions)
	var maxID uint32
	for _, id := range posID {
		maxID = max(maxID, id)
	}
	coords := make([][3]float64, int(maxID)+1)
	seen := make([]bool, len(coords))
	for i, id := range posID {
		if !seen[id] {
			coords[id] = world(sm.Positions[i])
			seen[id] = true
		}
	}
	var edges [][2]uint32
	for _, t := range sm.Tris {
		for k := range 3 {
			if pa, pb := posID[t[k]], posID[t[(k+1)%3]]; pa != pb {
				edges = append(edges, authormeshchair.U32EdgeKey(pa, pb))
			}
		}
	}
	return posID, coords, edgemarks.MatchHits(marks, coords, edges, hit)
}

func unionBounds(aMin, aMax, bMin, bMax [3]float64) ([3]float64, [3]float64) {
	return [3]float64{
		min(aMin[0], bMin[0]),
		min(aMin[1], bMin[1]),
		min(aMin[2], bMin[2]),
	}, [3]float64{
		max(aMax[0], bMax[0]),
		max(aMax[1], bMax[1]),
		max(aMax[2], bMax[2]),
	}
}

func measureBevelMetrics(sm *authormeshchair.SeamMesh) BevelMetrics {
	m := BevelMetrics{
		Vertices:  len(sm.Positions),
		Triangles: len(sm.Tris),
	}
	if len(sm.Positions) == 0 {
		return m
	}
	p0 := sm.Positions[0]
	mn := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
	mx := mn
	for _, p := range sm.Positions[1:] {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		mn[0], mn[1], mn[2] = min(mn[0], x), min(mn[1], y), min(mn[2], z)
		mx[0], mx[1], mx[2] = max(mx[0], x), max(mx[1], y), max(mx[2], z)
	}
	m.BoundsMin = mn
	m.BoundsMax = mx
	return m
}

// bevelSeamMesh solidifies, bevels and reshades sm, returning the opts.Marks still on the result when there are any and setting hit, when not nil, for each mark sm has; sel is the explicit edge selection, nil to select by angle alone. Where sm joins several parts, a new face between two goes to the one of them first names, or else to the larger.
func bevelSeamMesh(sm *authormeshchair.SeamMesh, opts BevelOptions, sel *bevelEdgeSel, first []bool, world func(math3d.Vec3) [3]float64, hit []bool) (BevelReport, []edgemarks.Edge) {
	var rep BevelReport
	rep.Before = measureBevelMetrics(sm)
	if len(sm.Positions) == 0 || len(sm.Tris) == 0 {
		rep.After = rep.Before
		return rep, nil
	}
	if len(opts.Marks) > 0 {
		_, _, matched := bevelMatchMarks(sm, opts.Marks, world, hit)
		rep.MarkedEdges = len(matched)
	}
	owner := newPartOwner(sm, first)

	var strengths []bevelFaceStrength

	// 1. Solidify first (matches Blender modifier stack: Solidify -> Bevel -> Weighted Normal).
	if opts.Solidify > 0 {
		rimQuads, s := solidifySeamMesh(sm, opts.Solidify, opts.Offset, opts.FillRim, sel)
		rep.RimQuads = rimQuads
		strengths = s
	}

	hadTangents := len(sm.Tangents) > 0
	// 2. Edge or vertex bevel.
	if opts.Width > 0 && opts.Affect == BevelAffectVertices {
		beveledVertices, clampedWidth, s := vertexBevelSeamMesh(sm, opts, owner)
		rep.BeveledVertices = beveledVertices
		rep.ClampedWidth = clampedWidth
		if s != nil {
			strengths = s
		}
	} else if opts.Width > 0 {
		done := edgeBevelSeamMesh(sm, opts, sel, owner, world)
		rep.BeveledEdges = done.edges
		rep.UnbeveledWeightedEdges = done.unbeveledWeighted
		rep.BeveledCorners = done.corners
		rep.ClampedWidth = done.clampedWidth
		if done.strengths != nil {
			strengths = done.strengths
		}
	}

	if rep.BeveledEdges > 0 || rep.BeveledVertices > 0 {
		// These are the tangents of the vertices the bevel replaced.
		sm.Tangents = nil
	}

	// 3. Normals: flat facets, face-weighted normals or smooth/preserve.
	if opts.FlatNormals {
		authorseamrepair.ComputeWeightedNormals(sm, 0, authormeshchair.SeamWeightArea, 1)
	} else if opts.WeightedNormals {
		if len(strengths) != len(sm.Tris) {
			strengths = make([]bevelFaceStrength, len(sm.Tris))
			for i := range strengths {
				strengths[i] = faceStrengthStrong
			}
		}
		hardAngle := max(opts.AngleDeg, 60.0)
		if rep.BeveledEdges == 0 {
			hardAngle = opts.AngleDeg
		}
		applyBevelWeightedNormals(sm, strengths, hardAngle)
	} else if rep.BeveledEdges > 0 || rep.BeveledVertices > 0 || rep.RimQuads > 0 {
		// Recompute clean normals for newly generated bevel/solidify faces.
		authorseamrepair.RecomputeSmoothNormals(sm)
	}

	// Refresh tangents if present.
	if hadTangents {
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
	}

	rep.After = measureBevelMetrics(sm)
	var marks []edgemarks.Edge
	if len(opts.Marks) > 0 {
		_, coords, kept := bevelMatchMarks(sm, opts.Marks, world, nil)
		marks = edgemarks.Edges(coords, kept)
	}
	return rep, marks
}

// solidifySeamMesh thickens a surface mesh along averaged vertex normals and optionally stitches open boundary loops.
func solidifySeamMesh(sm *authormeshchair.SeamMesh, thickness, offset float64, fillRim bool, sel *bevelEdgeSel) (int, []bevelFaceStrength) {
	origN := len(sm.Positions)
	origTris := slices.Clone(sm.Tris)
	if origN == 0 || len(origTris) == 0 {
		return 0, nil
	}

	posID := authormeshchair.BuildPositionIDs(sm.Positions)
	maxPID := uint32(0)
	for _, pid := range posID {
		if pid > maxPID {
			maxPID = pid
		}
	}
	numPos := int(maxPID) + 1

	// Accumulate corner-angle-weighted normals per canonical 3D position so UV/hard-edge splits displace identically.
	accN := make([][3]float64, numPos)
	triN := make([][3]float64, len(origTris))
	for ti, t := range origTris {
		fn, area := authormeshchair.TriNormal64(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		if area <= bevelMinArea {
			continue
		}
		triN[ti] = fn
		angles := authormeshchair.TriCornerAngles64(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		for k := range 3 {
			pid := posID[t[k]]
			w := angles[k]
			if w <= 0 {
				w = 1e-6
			}
			accN[pid][0] += fn[0] * w
			accN[pid][1] += fn[1] * w
			accN[pid][2] += fn[2] * w
		}
	}

	avgN := make([][3]float64, numPos)
	for pid, a := range accN {
		l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
		if l > 1e-12 {
			avgN[pid] = [3]float64{a[0] / l, a[1] / l, a[2] / l}
		} else {
			avgN[pid] = [3]float64{0, 1, 0}
		}
	}

	// Compute clamped even-thickness miter factor per canonical position.
	minDot := make([]float64, numPos)
	for i := range minDot {
		minDot[i] = 1.0
	}
	for ti, t := range origTris {
		fn := triN[ti]
		if fn == ([3]float64{}) {
			continue
		}
		for k := range 3 {
			pid := posID[t[k]]
			d := authormeshchair.Dot64(avgN[pid], fn)
			if d > 0 && d < minDot[pid] {
				minDot[pid] = d
			}
		}
	}

	dispVec := make([][3]float64, numPos)
	for pid := range numPos {
		miter := 1.0 / max(minDot[pid], 0.5)
		dispVec[pid] = [3]float64{
			avgN[pid][0] * miter,
			avgN[pid][1] * miter,
			avgN[pid][2] * miter,
		}
	}

	outerDisp := 0.5 * (offset + 1.0) * thickness
	innerDisp := 0.5 * (offset - 1.0) * thickness

	origPos := slices.Clone(sm.Positions)
	// Clone all original vertices to form the inner shell at indices [origN .. 2*origN-1].
	for i := range origN {
		nv := sm.CloneVertex(uint32(i))
		dv := dispVec[posID[i]]
		p := origPos[i]
		sm.Positions[i] = math3d.Vec3{
			X: float32(float64(p.X) + dv[0]*outerDisp),
			Y: float32(float64(p.Y) + dv[1]*outerDisp),
			Z: float32(float64(p.Z) + dv[2]*outerDisp),
		}
		sm.Positions[nv] = math3d.Vec3{
			X: float32(float64(p.X) + dv[0]*innerDisp),
			Y: float32(float64(p.Y) + dv[1]*innerDisp),
			Z: float32(float64(p.Z) + dv[2]*innerDisp),
		}
		if len(sm.Normals) > int(nv) {
			n := sm.Normals[nv]
			sm.Normals[nv] = math3d.Vec3{X: -n.X, Y: -n.Y, Z: -n.Z}
		}
	}

	// Emit outer triangles and reversed-winding inner triangles.
	strengths := make([]bevelFaceStrength, 0, len(origTris)*2)
	sm.Tris = make([][3]uint32, 0, len(origTris)*2)
	for _, t := range origTris {
		sm.Tris = append(sm.Tris, t)
		strengths = append(strengths, faceStrengthStrong)
	}
	sm.Faces = meshfaces.Repeat(sm.Faces, 2)
	off := uint32(origN)
	for _, t := range origTris {
		sm.Tris = append(sm.Tris, [3]uint32{off + t[0], off + t[2], off + t[1]})
		strengths = append(strengths, faceStrengthStrong)
	}

	rimQuads := 0
	if fillRim {
		// Count undirected position-edges on the original surface to find open boundary edges.
		edgeCount := make(map[[2]uint32]int, len(origTris)*3/2)
		for _, t := range origTris {
			for k := range 3 {
				pa, pb := posID[t[k]], posID[t[(k+1)%3]]
				if pa != pb {
					edgeCount[authormeshchair.U32EdgeKey(pa, pb)]++
				}
			}
		}

		// Collect boundary half-edges in deterministic order.
		type boundaryEdge struct {
			A, B uint32 `json:"-" yaml:"-" xml:"-"`
		}
		var bEdges []boundaryEdge
		for _, t := range origTris {
			for k := range 3 {
				a, b := t[k], t[(k+1)%3]
				pa, pb := posID[a], posID[b]
				if pa != pb && edgeCount[authormeshchair.U32EdgeKey(pa, pb)] == 1 {
					bEdges = append(bEdges, boundaryEdge{A: a, B: b})
				}
			}
		}

		for _, be := range bEdges {
			a, b := be.A, be.B
			ia, ib := off+a, off+b

			// Outward rim quad winding: (b, a, ia, ib).
			rb := sm.CloneVertex(b)
			ra := sm.CloneVertex(a)
			ria := sm.CloneVertex(ia)
			rib := sm.CloneVertex(ib)

			fn, _ := authormeshchair.TriNormal64(sm.Positions[rb], sm.Positions[ra], sm.Positions[ria])
			if fn == ([3]float64{}) {
				fn, _ = authormeshchair.TriNormal64(sm.Positions[rb], sm.Positions[ria], sm.Positions[rib])
			}
			rimN := math3d.Vec3{X: float32(fn[0]), Y: float32(fn[1]), Z: float32(fn[2])}
			if len(sm.Normals) > int(rib) {
				sm.Normals[rb] = rimN
				sm.Normals[ra] = rimN
				sm.Normals[ria] = rimN
				sm.Normals[rib] = rimN
			}

			// Map rim UVs cleanly so outer rim matches outer UV edge and inner rim offsets perpendicularly.
			if len(sm.Uvs) > int(rib) {
				uvA := sm.Uvs[a]
				uvB := sm.Uvs[b]
				du := float64(uvB.X) - float64(uvA.X)
				dv := float64(uvB.Y) - float64(uvA.Y)
				l := math.Hypot(du, dv)
				vStep := min(thickness, 0.25)
				var px, py float64
				if l > 1e-6 {
					px, py = -dv/l*vStep, du/l*vStep
				} else {
					px, py = 0, vStep
				}
				sm.Uvs[rb] = uvB
				sm.Uvs[ra] = uvA
				sm.Uvs[ria] = math3d.Vec2{X: float32(float64(uvA.X) + px), Y: float32(float64(uvA.Y) + py)}
				sm.Uvs[rib] = math3d.Vec2{X: float32(float64(uvB.X) + px), Y: float32(float64(uvB.Y) + py)}
			}

			sm.Tris = append(sm.Tris, [3]uint32{rb, ra, ria})
			sm.Tris = append(sm.Tris, [3]uint32{rb, ria, rib})
			if len(sm.Faces) > 0 {
				sm.Faces = append(sm.Faces, 4)
			}
			strengths = append(strengths, faceStrengthMedium, faceStrengthMedium)
			rimQuads++
		}
	}
	if sel != nil {
		sel.growVertices(len(sm.Positions))
	}

	return rimQuads, strengths
}

// bevelVertexAttribs holds interpolated per-vertex attributes for newly generated bevel geometry.
type bevelVertexAttribs struct {
	pos         [3]float64
	hasUV       bool
	uv          [2]float64
	hasUV2      bool
	uv2         [2]float64
	hasColor    bool
	color       [4]float64
	hasLinColor bool
	linColor    [4]float64
	hasVColor   bool
	vColor      [4]float64
	hasSkin     bool
	joints      [4]uint16
	weights     math3d.Vec4
}

func extractVertexAttribs(sm *authormeshchair.SeamMesh, vi uint32) bevelVertexAttribs {
	p := sm.Positions[vi]
	a := bevelVertexAttribs{
		pos: [3]float64{float64(p.X), float64(p.Y), float64(p.Z)},
	}
	if len(sm.Uvs) == len(sm.Positions) {
		a.hasUV = true
		a.uv = [2]float64{float64(sm.Uvs[vi].X), float64(sm.Uvs[vi].Y)}
	}
	if len(sm.Uv2s) == len(sm.Positions) {
		a.hasUV2 = true
		a.uv2 = [2]float64{float64(sm.Uv2s[vi].X), float64(sm.Uv2s[vi].Y)}
	}
	if len(sm.Colors) == len(sm.Positions) {
		a.hasColor = true
		c := uint32(sm.Colors[vi])
		a.color = [4]float64{
			float64((c >> 24) & 0xff),
			float64((c >> 16) & 0xff),
			float64((c >> 8) & 0xff),
			float64(c & 0xff),
		}
	}
	if len(sm.LinearColors) == len(sm.Positions) {
		a.hasLinColor = true
		c := sm.LinearColors[vi]
		a.linColor = [4]float64{float64(c.X), float64(c.Y), float64(c.Z), float64(c.W)}
	}
	if len(sm.VertexColors) == len(sm.Positions) {
		a.hasVColor = true
		c := sm.VertexColors[vi]
		a.vColor = [4]float64{float64(c.X), float64(c.Y), float64(c.Z), float64(c.W)}
	}
	if sm.Skin != nil && len(sm.Skin.Joints) == len(sm.Positions) {
		a.hasSkin = true
		a.joints = sm.Skin.Joints[vi]
		a.weights = sm.Skin.Weights[vi]
	}
	return a
}

func lerpAttribs(a, b bevelVertexAttribs, t float64, pos [3]float64) bevelVertexAttribs {
	out := a
	out.pos = pos
	s := 1.0 - t
	if a.hasUV && b.hasUV {
		out.uv = [2]float64{s*a.uv[0] + t*b.uv[0], s*a.uv[1] + t*b.uv[1]}
	}
	if a.hasUV2 && b.hasUV2 {
		out.uv2 = [2]float64{s*a.uv2[0] + t*b.uv2[0], s*a.uv2[1] + t*b.uv2[1]}
	}
	if a.hasColor && b.hasColor {
		for i := range 4 {
			out.color[i] = s*a.color[i] + t*b.color[i]
		}
	}
	if a.hasLinColor && b.hasLinColor {
		for i := range 4 {
			out.linColor[i] = s*a.linColor[i] + t*b.linColor[i]
		}
	}
	if a.hasVColor && b.hasVColor {
		for i := range 4 {
			out.vColor[i] = s*a.vColor[i] + t*b.vColor[i]
		}
	}
	if t > 0.5 && b.hasSkin {
		out.joints = b.joints
		out.weights = b.weights
	}
	return out
}

func baryAttribs(a, b, c bevelVertexAttribs, wa, wb, wc float64, pos [3]float64) bevelVertexAttribs {
	out := a
	out.pos = pos
	if a.hasUV && b.hasUV && c.hasUV {
		out.uv = [2]float64{
			wa*a.uv[0] + wb*b.uv[0] + wc*c.uv[0],
			wa*a.uv[1] + wb*b.uv[1] + wc*c.uv[1],
		}
	}
	if a.hasUV2 && b.hasUV2 && c.hasUV2 {
		out.uv2 = [2]float64{
			wa*a.uv2[0] + wb*b.uv2[0] + wc*c.uv2[0],
			wa*a.uv2[1] + wb*b.uv2[1] + wc*c.uv2[1],
		}
	}
	if a.hasColor && b.hasColor && c.hasColor {
		for i := range 4 {
			out.color[i] = wa*a.color[i] + wb*b.color[i] + wc*c.color[i]
		}
	}
	if a.hasLinColor && b.hasLinColor && c.hasLinColor {
		for i := range 4 {
			out.linColor[i] = wa*a.linColor[i] + wb*b.linColor[i] + wc*c.linColor[i]
		}
	}
	if a.hasVColor && b.hasVColor && c.hasVColor {
		for i := range 4 {
			out.vColor[i] = wa*a.vColor[i] + wb*b.vColor[i] + wc*c.vColor[i]
		}
	}
	return out
}

func avgAttribs(list []bevelVertexAttribs, pos [3]float64) bevelVertexAttribs {
	out := list[0]
	out.pos = pos
	k := float64(len(list))
	if out.hasUV {
		var u, v float64
		for _, a := range list {
			u += a.uv[0]
			v += a.uv[1]
		}
		out.uv = [2]float64{u / k, v / k}
	}
	if out.hasUV2 {
		var u, v float64
		for _, a := range list {
			u += a.uv2[0]
			v += a.uv2[1]
		}
		out.uv2 = [2]float64{u / k, v / k}
	}
	if out.hasColor {
		var c [4]float64
		for _, a := range list {
			for i := range 4 {
				c[i] += a.color[i]
			}
		}
		for i := range 4 {
			out.color[i] = c[i] / k
		}
	}
	if out.hasLinColor {
		var c [4]float64
		for _, a := range list {
			for i := range 4 {
				c[i] += a.linColor[i]
			}
		}
		for i := range 4 {
			out.linColor[i] = c[i] / k
		}
	}
	if out.hasVColor {
		var c [4]float64
		for _, a := range list {
			for i := range 4 {
				c[i] += a.vColor[i]
			}
		}
		for i := range 4 {
			out.vColor[i] = c[i] / k
		}
	}
	return out
}

type bevelBuilder struct {
	sm        authormeshchair.SeamMesh
	hasUV     bool
	hasUV2    bool
	hasColor  bool
	hasLinCol bool
	hasVColor bool
	hasSkin   bool
	strengths []bevelFaceStrength
	// tags holds each emitted triangle's tag, the value of tag when it was added.
	tags []int32
	tag  int32
	// joined is whether the mesh joins several parts, whose number is the tag, so that each vertex says which it is of.
	joined bool
	// open is the number of triangles there were when the polygon being emitted began, -1 between polygons.
	open int
}

func newBevelBuilder(src *authormeshchair.SeamMesh) *bevelBuilder {
	n := len(src.Positions)
	b := &bevelBuilder{
		open:      -1,
		hasUV:     len(src.Uvs) == n && n > 0,
		hasUV2:    len(src.Uv2s) == n && n > 0,
		hasColor:  len(src.Colors) == n && n > 0,
		hasLinCol: len(src.LinearColors) == n && n > 0,
		hasVColor: len(src.VertexColors) == n && n > 0,
		hasSkin:   src.Skin != nil && len(src.Skin.Joints) == n && n > 0,
		joined:    len(src.Parts) == n && n > 0,
	}
	if b.hasSkin {
		b.sm.Skin = &scenemodel.PartSkin{}
	}
	return b
}

func (b *bevelBuilder) AddVertex(a bevelVertexAttribs) uint32 {
	idx := uint32(len(b.sm.Positions))
	b.sm.Positions = append(b.sm.Positions, math3d.Vec3{
		X: float32(a.pos[0]),
		Y: float32(a.pos[1]),
		Z: float32(a.pos[2]),
	})
	if b.hasUV {
		b.sm.Uvs = append(b.sm.Uvs, math3d.Vec2{X: float32(a.uv[0]), Y: float32(a.uv[1])})
	}
	if b.hasUV2 {
		b.sm.Uv2s = append(b.sm.Uv2s, math3d.Vec2{X: float32(a.uv2[0]), Y: float32(a.uv2[1])})
	}
	if b.hasColor {
		packed := (uint32(math.Round(clamp01Range(a.color[0], 255))) << 24) |
			(uint32(math.Round(clamp01Range(a.color[1], 255))) << 16) |
			(uint32(math.Round(clamp01Range(a.color[2], 255))) << 8) |
			uint32(math.Round(clamp01Range(a.color[3], 255)))
		b.sm.Colors = append(b.sm.Colors, core.Color(packed))
	}
	if b.hasLinCol {
		b.sm.LinearColors = append(b.sm.LinearColors, math3d.Vec4{
			X: float32(a.linColor[0]), Y: float32(a.linColor[1]), Z: float32(a.linColor[2]), W: float32(a.linColor[3]),
		})
	}
	if b.hasVColor {
		b.sm.VertexColors = append(b.sm.VertexColors, math3d.Vec4{
			X: float32(a.vColor[0]), Y: float32(a.vColor[1]), Z: float32(a.vColor[2]), W: float32(a.vColor[3]),
		})
	}
	if b.joined {
		b.sm.Parts = append(b.sm.Parts, b.tag)
	}
	if b.hasSkin {
		b.sm.Skin.Joints = append(b.sm.Skin.Joints, a.joints)
		b.sm.Skin.Weights = append(b.sm.Skin.Weights, a.weights)
	}
	return idx
}

func clamp01Range(v, hi float64) float64 {
	if v < 0 {
		return 0
	}
	if v > hi {
		return hi
	}
	return v
}

func (b *bevelBuilder) AddTri(i0, i1, i2 uint32, strength bevelFaceStrength) {
	if i0 == i1 || i1 == i2 || i2 == i0 {
		return
	}
	if authormeshchair.TriArea64(b.sm.Positions[i0], b.sm.Positions[i1], b.sm.Positions[i2]) <= bevelMinArea {
		return
	}
	b.sm.Tris = append(b.sm.Tris, [3]uint32{i0, i1, i2})
	b.strengths = append(b.strengths, strength)
	b.tags = append(b.tags, b.tag)
	if b.open < 0 {
		b.sm.Faces = append(b.sm.Faces, 3)
	}
}

// polygon records the triangles emit adds as one face.
func (b *bevelBuilder) polygon(emit func()) {
	b.open = len(b.sm.Tris)
	emit()
	if n := len(b.sm.Tris) - b.open; n > 0 {
		b.sm.Faces = append(b.sm.Faces, uint32(n+2))
	}
	b.open = -1
}

type polyFace struct {
	pids   []uint32             // CCW canonical position IDs
	verts  []uint32             // original vertex index corresponding to each pid in this face
	normal [3]float64           // unit outward normal
	planeD float64              // dot(normal, P)
	insets [][3]float64         // inset 3D positions per corner
	attrs  []bevelVertexAttribs // inset vertex attributes per corner
	tag    int32                // tag shared by the face's triangles
	ring   int                  // non-zero and shared by the outlines, or the parts it is cut into, of one flat face with a hole
}

type faceEdgeRef struct {
	face   int
	corner int // edge from face.pids[corner] -> face.pids[(corner+1)%m]
}

// reconstructPolygons merges coplanar adjacent triangles sharing manifold edges, and the same tag (their part when tags is nil), into simple planar polygons, except across edges that touch a position in keep. A flat face with holes, which is no simple polygon, is cut across a hole, or with outlines comes as its outlines, a hole's running the other way round, under one ring number.
func reconstructPolygons(sm *authormeshchair.SeamMesh, posID []uint32, posP [][3]float64, tags []int32, keep map[uint32]bool, outlines bool) []polyFace {
	tagOf := func(ti int) int32 {
		switch {
		case tags != nil:
			return tags[ti]
		case len(sm.Parts) > 0:
			return sm.Parts[sm.Tris[ti][0]]
		}
		return 0
	}
	if kept := sm.Polygons(posID); kept != nil {
		return keptPolygons(sm, kept, posID, posP, tagOf)
	}
	nt := len(sm.Tris)
	triN := make([][3]float64, nt)
	triD := make([]float64, nt)
	triValid := make([]bool, nt)

	// Map directed position half-edge -> list of triangles, and undirected -> list of triangles.
	edgeToTris := make(map[[2]uint32][]int, nt*3/2)
	dirEdgeToTri := make(map[[2]uint32][]int, nt*3)

	for ti, t := range sm.Tris {
		fn, area := authormeshchair.TriNormal64(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		if area <= bevelMinArea {
			continue
		}
		p0 := posP[posID[t[0]]]
		triN[ti] = fn
		triD[ti] = authormeshchair.Dot64(fn, p0)
		triValid[ti] = true
		for k := range 3 {
			pa, pb := posID[t[k]], posID[t[(k+1)%3]]
			if pa == pb {
				continue
			}
			e := authormeshchair.U32EdgeKey(pa, pb)
			edgeToTris[e] = append(edgeToTris[e], ti)
			dirEdgeToTri[[2]uint32{pa, pb}] = append(dirEdgeToTri[[2]uint32{pa, pb}], ti)
		}
	}

	rounding := flattenNeedles(sm, posID, posP, triN, triD, triValid, edgeToTris, dirEdgeToTri)
	// level says triangle b lies in the plane of a but for rounding.
	level := func(a, b int) bool {
		p := posP[posID[sm.Tris[a][0]]]
		for _, v := range sm.Tris[b] {
			if math.Abs(authormeshchair.Dot64(triN[a], vec3Sub64(posP[posID[v]], p))) > rounding {
				return false
			}
		}
		return true
	}

	visited := make([]bool, nt)
	var faces []polyFace

	addSingleTri := func(ti int) {
		t := sm.Tris[ti]
		faces = append(faces, polyFace{
			pids:   []uint32{posID[t[0]], posID[t[1]], posID[t[2]]},
			verts:  []uint32{t[0], t[1], t[2]},
			normal: triN[ti],
			planeD: triD[ti],
			tag:    tagOf(ti),
		})
	}

	// meanNormal is the average unit normal of a component.
	meanNormal := func(comp []int) [3]float64 {
		normal := triN[comp[0]]
		var nx, ny, nz float64
		for _, ti := range comp {
			t := sm.Tris[ti]
			fn, area := authormeshchair.TriNormal64(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
			nx += fn[0] * area
			ny += fn[1] * area
			nz += fn[2] * area
		}
		nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if nl > 1e-12 {
			normal = [3]float64{nx / nl, ny / nl, nz / nl}
		}
		return normal
	}

	rings := 0
	var addComp func(comp []int, ring int)
	addComp = func(comp []int, ring int) {
		if len(comp) == 1 {
			addSingleTri(comp[0])
			return
		}

		// Extract boundary loop of the coplanar component.
		inComp := make(map[int]bool, len(comp))
		for _, ti := range comp {
			inComp[ti] = true
		}

		type bHalfEdge struct {
			to   uint32
			vert uint32 // original vertex index of 'from'
		}
		nextMap := make(map[uint32]bHalfEdge, len(comp)+2)
		simple := true
		bCount := 0
		for _, ti := range comp {
			t := sm.Tris[ti]
			for k := range 3 {
				va, vb := t[k], t[(k+1)%3]
				pa, pb := posID[va], posID[vb]
				if pa == pb {
					continue
				}
				// Internal edge if reverse half-edge belongs to another triangle in comp.
				internal := false
				for _, oi := range dirEdgeToTri[[2]uint32{pb, pa}] {
					if inComp[oi] {
						internal = true
						break
					}
				}
				if internal {
					continue
				}
				if _, exists := nextMap[pa]; exists {
					// Pinch vertex (multiple boundary loops touching).
					simple = false
					break
				}
				nextMap[pa] = bHalfEdge{to: pb, vert: va}
				bCount++
			}
			if !simple {
				break
			}
		}

		addOutlines := func() bool {
			loops := componentOutlines(sm, posID, comp)
			if !outlines || len(loops) == 0 {
				return false
			}
			rings++
			normal := meanNormal(comp)
			for _, l := range loops {
				f := polyFace{normal: normal, planeD: authormeshchair.Dot64(normal, posP[posID[l[0]]]), tag: tagOf(comp[0]), ring: rings, verts: l}
				for _, v := range l {
					f.pids = append(f.pids, posID[v])
				}
				faces = append(faces, f)
			}
			return true
		}

		if (!simple || bCount < 3) && addOutlines() {
			return
		}
		if !simple || bCount < 3 {
			for _, ti := range comp {
				addSingleTri(ti)
			}
			return
		}

		// Start from lowest pid for determinism.
		startPID := ^uint32(0)
		for pid := range nextMap {
			if pid < startPID {
				startPID = pid
			}
		}
		pids := make([]uint32, 0, bCount)
		verts := make([]uint32, 0, bCount)
		curr := startPID
		for i := range bCount {
			he, ok := nextMap[curr]
			// Back at the start with edges left over, the face has a hole, such as a tube's end, which a polygon of one loop would fill.
			if !ok || i > 0 && curr == startPID {
				simple = false
				break
			}
			pids = append(pids, curr)
			verts = append(verts, he.vert)
			curr = he.to
		}
		if (!simple || curr != startPID || len(pids) != bCount) && addOutlines() {
			return
		}
		if !simple || curr != startPID || len(pids) != bCount {
			next := make(map[uint32]uint32, len(nextMap))
			for pid, he := range nextMap {
				next[pid] = he.to
			}
			if parts := cutRing(sm, posID, posP, comp, next); parts != nil {
				if ring == 0 {
					rings++
					ring = rings
				}
				for _, part := range parts {
					addComp(part, ring)
				}
				return
			}
			for _, ti := range comp {
				addSingleTri(ti)
			}
			return
		}

		normal := meanNormal(comp)
		faces = append(faces, polyFace{
			pids:   pids,
			verts:  verts,
			normal: normal,
			planeD: authormeshchair.Dot64(normal, posP[pids[0]]),
			tag:    tagOf(comp[0]),
			ring:   ring,
		})
	}

	queue := make([]int, 0, 32)
	for seed := range nt {
		if !triValid[seed] || visited[seed] {
			continue
		}
		visited[seed] = true
		comp := []int{seed}
		queue = append(queue[:0], seed)
		seedN := triN[seed]
		seedD := triD[seed]

		for len(queue) > 0 {
			ti := queue[0]
			queue = queue[1:]
			t := sm.Tris[ti]
			for k := range 3 {
				pa, pb := posID[t[k]], posID[t[(k+1)%3]]
				if pa == pb {
					continue
				}
				e := authormeshchair.U32EdgeKey(pa, pb)
				if len(edgeToTris[e]) != 2 || keep[pa] || keep[pb] {
					continue
				}
				// Must have opposite half-edge in neighbor.
				rev := dirEdgeToTri[[2]uint32{pb, pa}]
				if len(rev) != 1 {
					continue
				}
				oi := rev[0]
				if oi == ti || !triValid[oi] || visited[oi] || tagOf(oi) != tagOf(seed) {
					continue
				}
				// Rounding turns the normal of a thin triangle, and far from the origin a small turn moves its plane a lot there.
				if authormeshchair.Dot64(seedN, triN[oi]) >= bevelCoplanarCos && (math.Abs(seedD-triD[oi]) <= bevelCoplanarPlaneEps || level(ti, oi) || level(oi, ti)) {
					visited[oi] = true
					comp = append(comp, oi)
					queue = append(queue, oi)
				}
			}
		}
		addComp(comp, 0)
	}
	return faces
}

// cutRing cuts a flat face with a hole in two across the hole, along two edges of its triangles that join the same two of its outlines (next gives each outline position's successor), so that neither part goes round the hole. It returns nil when no two such edges lie apart.
func cutRing(sm *authormeshchair.SeamMesh, posID []uint32, posP [][3]float64, comp []int, next map[uint32]uint32) [][]int {
	outline := make(map[uint32]uint32, len(next))
	for _, start := range slices.Sorted(maps.Keys(next)) {
		for p, ok := start, true; ok; p, ok = next[p] {
			if _, seen := outline[p]; seen {
				break
			}
			outline[p] = start
		}
	}
	type bridge struct {
		edge, joins [2]uint32
	}
	tris := map[[2]uint32][]int{}
	var bridges []bridge
	for _, ti := range comp {
		t := sm.Tris[ti]
		for k := range 3 {
			a, b := posID[t[k]], posID[t[(k+1)%3]]
			if a == b {
				continue
			}
			e := authormeshchair.U32EdgeKey(a, b)
			tris[e] = append(tris[e], ti)
			la, okA := outline[a]
			lb, okB := outline[b]
			if okA && okB && la != lb && len(tris[e]) == 1 {
				bridges = append(bridges, bridge{edge: e, joins: authormeshchair.U32EdgeKey(la, lb)})
			}
		}
	}
	if len(bridges) == 0 {
		return nil
	}
	slices.SortFunc(bridges, func(a, b bridge) int { return slices.Compare(a.edge[:], b.edge[:]) })
	first, second, far := bridges[0], bridge{}, 0.0
	mid := func(b bridge) [3]float64 { return vec3Scale64(vec3Add64(posP[b.edge[0]], posP[b.edge[1]]), 0.5) }
	for _, b := range bridges[1:] {
		if b.joins != first.joins || slices.Contains(first.edge[:], b.edge[0]) || slices.Contains(first.edge[:], b.edge[1]) {
			continue
		}
		if d := vec3Len64(vec3Sub64(mid(b), mid(first))); d > far {
			second, far = b, d
		}
	}
	if far == 0 {
		return nil
	}
	var parts [][]int
	seen := make(map[int]bool, len(comp))
	for _, seed := range comp {
		if seen[seed] {
			continue
		}
		seen[seed] = true
		part := []int{seed}
		for i := 0; i < len(part); i++ {
			t := sm.Tris[part[i]]
			for k := range 3 {
				e := authormeshchair.U32EdgeKey(posID[t[k]], posID[t[(k+1)%3]])
				if e == first.edge || e == second.edge {
					continue
				}
				for _, oi := range tris[e] {
					if !seen[oi] {
						seen[oi] = true
						part = append(part, oi)
					}
				}
			}
		}
		parts = append(parts, part)
	}
	if len(parts) < 2 {
		return nil
	}
	return parts
}

func vec3Sub64(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func vec3Add64(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func vec3Scale64(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func vec3Len64(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func vec3Norm64(a [3]float64) ([3]float64, float64) {
	l := vec3Len64(a)
	if l <= 1e-18 {
		return [3]float64{}, 0
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}, l
}

func evalRationalQuadBezier(p0, apex, p1 [3]float64, wMid, t float64) [3]float64 {
	if t <= 0 {
		return p0
	}
	if t >= 1 {
		return p1
	}
	u := 1.0 - t
	w0 := u * u
	w1 := 2.0 * u * t * wMid
	w2 := t * t
	den := w0 + w1 + w2
	if den <= 1e-18 {
		return vec3Add64(vec3Scale64(p0, u), vec3Scale64(p1, t))
	}
	inv := 1.0 / den
	return [3]float64{
		(w0*p0[0] + w1*apex[0] + w2*p1[0]) * inv,
		(w0*p0[1] + w1*apex[1] + w2*p1[1]) * inv,
		(w0*p0[2] + w1*apex[2] + w2*p1[2]) * inv,
	}
}

// bevelledEdges says what an edge bevel did, and how strongly each triangle it left holds its normal.
type bevelledEdges struct {
	edges, corners    int
	clampedWidth      float64
	unbeveledWeighted int
	strengths         []bevelFaceStrength
}

// edgeBevelSeamMesh performs polygonal edge beveling on the manifold edges sel picks (those sharper than opts.AngleDeg when sel is nil), or with opts.Weights on the edges with a bevel weight, each as wide as its weight says, sweeping opts.Profile along them. owner says which part each new face is of where sm joins several.
func edgeBevelSeamMesh(sm *authormeshchair.SeamMesh, opts BevelOptions, sel *bevelEdgeSel, owner *partOwner, world func(math3d.Vec3) [3]float64) bevelledEdges {
	done, ok := edgeBevelFaces(sm, opts, sel, owner, world, true)
	if !ok {
		// Without ClampOverlap the bevels in a flat face with holes may cross, which leaves no face between its outlines; cut across its holes it folds over instead.
		done, _ = edgeBevelFaces(sm, opts, sel, owner, world, false)
	}
	return done
}

// edgeBevelFaces is edgeBevelSeamMesh with the flat faces that have holes whole, as their outlines, or cut across the holes. It reports false, leaving sm as it was, when it could not fill the outlines of one again.
func edgeBevelFaces(sm *authormeshchair.SeamMesh, opts BevelOptions, sel *bevelEdgeSel, owner *partOwner, world func(math3d.Vec3) [3]float64, whole bool) (bevelledEdges, bool) {
	var beveledCorners, unbeveledWeighted int
	var clampedWidth float64
	posID := authormeshchair.BuildPositionIDs(sm.Positions)
	var weights map[[2]uint32]edgemarks.Mark
	if opts.Weights {
		// bevelMatchMarks numbers positions with the same BuildPositionIDs call, so its keys are this function's edge keys.
		_, _, weights = bevelMatchMarks(sm, opts.Marks, world, nil)
		for _, mk := range weights {
			if mk.BevelWeight > 0 {
				unbeveledWeighted++
			}
		}
	}
	maxPID := uint32(0)
	for _, pid := range posID {
		if pid > maxPID {
			maxPID = pid
		}
	}
	numPos := int(maxPID) + 1
	posP := make([][3]float64, numPos)
	posSeen := make([]bool, numPos)
	for i, pid := range posID {
		if !posSeen[pid] {
			p := sm.Positions[i]
			posP[pid] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
			posSeen[pid] = true
		}
	}

	var tags []int32
	pidNode := make([]int32, numPos)
	for i := range pidNode {
		pidNode[i] = -1
	}
	if sel != nil {
		tags = sel.tags
		for v, pid := range posID {
			if v < len(sel.node) && sel.node[v] >= 0 && pidNode[pid] < 0 {
				pidNode[pid] = sel.node[v]
			}
		}
	}
	faces := reconstructPolygons(sm, posID, posP, tags, weightedRunEnds(sm, posID, posP, weights), whole)
	if len(faces) == 0 {
		return bevelledEdges{unbeveledWeighted: unbeveledWeighted}, true
	}

	// Build face-edge adjacency on reconstructed polygons.
	edgeFaces := make(map[[2]uint32][]faceEdgeRef, len(faces)*2)
	dirEdgeFace := make(map[[2]uint32]faceEdgeRef, len(faces)*4)
	for fi, f := range faces {
		m := len(f.pids)
		for k := range m {
			pa, pb := f.pids[k], f.pids[(k+1)%m]
			e := authormeshchair.U32EdgeKey(pa, pb)
			ref := faceEdgeRef{face: fi, corner: k}
			edgeFaces[e] = append(edgeFaces[e], ref)
			dirEdgeFace[[2]uint32{pa, pb}] = ref
		}
	}

	// Detect sharp manifold edges whose dihedral angle exceeds opts.AngleDeg.
	type bevelEdgeInfo struct {
		key      [2]uint32
		left     faceEdgeRef // has pa -> pb where key = [pa, pb]
		right    faceEdgeRef // has pb -> pa
		dihedral float64     // radians
		wMid     float64     // cos(dihedral / 2) for circular arc
		weight   float64     // width scale: 1, or the bevel weight with opts.Weights
	}

	edgeKeys := make([][2]uint32, 0, len(edgeFaces))
	for k := range edgeFaces {
		edgeKeys = append(edgeKeys, k)
	}
	slices.SortFunc(edgeKeys, func(a, b [2]uint32) int {
		if a[0] != b[0] {
			if a[0] < b[0] {
				return -1
			}
			return 1
		}
		if a[1] < b[1] {
			return -1
		}
		if a[1] > b[1] {
			return 1
		}
		return 0
	})

	cosThresh := math.Cos(opts.AngleDeg * math.Pi / 180.0)
	sharpSet := make(map[[2]uint32]int) // edge key -> index into sharpEdges
	var sharpEdges []bevelEdgeInfo

	for _, e := range edgeKeys {
		refs := edgeFaces[e]
		if len(refs) != 2 {
			continue
		}
		r0, r1 := refs[0], refs[1]
		f0, f1 := &faces[r0.face], &faces[r1.face]
		// Ensure opposite half-edge directions.
		p0a, p0b := f0.pids[r0.corner], f0.pids[(r0.corner+1)%len(f0.pids)]
		p1a, p1b := f1.pids[r1.corner], f1.pids[(r1.corner+1)%len(f1.pids)]
		if !(p0a == p1b && p0b == p1a) {
			continue
		}
		d := max(-1.0, min(1.0, authormeshchair.Dot64(f0.normal, f1.normal)))
		weight := 1.0
		if opts.Weights {
			if weight = weights[e].BevelWeight; weight <= 0 {
				continue
			}
		} else if !sel.pick(d < cosThresh-1e-6, f0.tag, f1.tag, pidNode[e[0]], pidNode[e[1]]) {
			continue
		}
		// Avoid beveling nearly-coplanar edges even if AngleDeg == 0.
		if d > bevelCoplanarCos {
			continue
		}
		dihedral := math.Acos(d)
		left, right := r0, r1
		if p0a != e[0] {
			left, right = r1, r0
		}
		sharpSet[e] = len(sharpEdges)
		sharpEdges = append(sharpEdges, bevelEdgeInfo{
			key:      e,
			left:     left,
			right:    right,
			dihedral: dihedral,
			wMid:     math.Cos(dihedral * 0.5),
			weight:   weight,
		})
	}

	if len(sharpEdges) == 0 {
		return bevelledEdges{unbeveledWeighted: unbeveledWeighted}, true
	}

	// Compute unit-width inset displacement for every corner of every face.
	unitDisp := make([][][3]float64, len(faces))

	// overCuts steps from edge k of face fi, which ends (or, with out, starts) at a corner, over the cuts between the parts of a flat face with a hole to the edge of the whole face there, so that the parts keep one corner between them.
	overCuts := func(fi, k int, out bool) (inward [3]float64, weight float64) {
		for range len(faces) {
			f := &faces[fi]
			m := len(f.pids)
			pa, pb := f.pids[k], f.pids[(k+1)%m]
			twin, ok := dirEdgeFace[[2]uint32{pb, pa}]
			if f.ring == 0 || !ok || faces[twin.face].ring != f.ring {
				if ei, ok := sharpSet[authormeshchair.U32EdgeKey(pa, pb)]; ok {
					weight = sharpEdges[ei].weight
				}
				dir, _ := vec3Norm64(vec3Sub64(posP[pb], posP[pa]))
				return authormeshchair.Cross64(f.normal, dir), weight
			}
			mt := len(faces[twin.face].pids)
			fi, k = twin.face, (twin.corner+mt-1)%mt
			if out {
				k = (twin.corner + 1) % mt
			}
		}
		return inward, weight
	}

	// Edges that hang together bevel as wide as the narrowest of them has room for, and the others as wide as they can.
	chain := bevelChains(numPos, len(sharpEdges), func(i int) [2]uint32 { return sharpEdges[i].key })
	allowed := make([]float64, chain.n)
	for c := range allowed {
		allowed[c] = opts.Width
	}

	for fi, f := range faces {
		m := len(f.pids)
		unitDisp[fi] = make([][3]float64, m)
		dirs := make([][3]float64, m)
		lens := make([]float64, m)
		inwards := make([][3]float64, m)
		edgeW := make([]float64, m)

		for k := range m {
			pa, pb := f.pids[k], f.pids[(k+1)%m]
			dirs[k], lens[k] = vec3Norm64(vec3Sub64(posP[pb], posP[pa]))
			inwards[k] = authormeshchair.Cross64(f.normal, dirs[k])
			if ei, ok := sharpSet[authormeshchair.U32EdgeKey(pa, pb)]; ok {
				edgeW[k] = sharpEdges[ei].weight
			}
		}

		for k := range m {
			prev := (k + m - 1) % m
			wPrev := edgeW[prev]
			wNext := edgeW[k]
			inPrev, inNext := inwards[prev], inwards[k]
			if f.ring != 0 && !whole {
				inPrev, wPrev = overCuts(fi, prev, false)
				inNext, wNext = overCuts(fi, k, true)
			}
			if wPrev == 0 && wNext == 0 {
				continue
			}

			eX := inPrev
			eY := authormeshchair.Cross64(f.normal, eX)
			a := authormeshchair.Dot64(inNext, eX)
			b := authormeshchair.Dot64(inNext, eY)

			var disp [3]float64
			if math.Abs(b) > 1e-4 {
				x := wPrev
				y := (wNext - a*wPrev) / b
				disp = vec3Add64(vec3Scale64(eX, x), vec3Scale64(eY, y))
			} else {
				disp = vec3Scale64(eX, max(wPrev, wNext))
			}

			// Clamp extreme miter spikes at razor-acute corners.
			if dl := vec3Len64(disp); dl > 4.0 {
				disp = vec3Scale64(disp, 4.0/dl)
			}
			unitDisp[fi][k] = disp
		}

		if opts.ClampOverlap {
			for k := range m {
				nxt := (k + 1) % m
				l := lens[k]
				if l <= 1e-9 {
					continue
				}
				pStart := authormeshchair.Dot64(unitDisp[fi][k], dirs[k])
				pEnd := authormeshchair.Dot64(unitDisp[fi][nxt], vec3Scale64(dirs[k], -1))
				sum := pStart + pEnd
				if sum > 1e-9 {
					for _, pid := range [2]uint32{f.pids[k], f.pids[nxt]} {
						if c := chain.of[pid]; c >= 0 {
							allowed[c] = min(allowed[c], 0.96*l/sum)
						}
					}
				}
			}
		}
	}

	if opts.ClampOverlap {
		partBevels(faces, whole, posP, unitDisp, chain, allowed)
		for c, w := range allowed {
			if w < opts.Width {
				allowed[c] = max(w, 1e-6)
				if clampedWidth == 0 || allowed[c] < clampedWidth {
					clampedWidth = allowed[c]
				}
			}
		}
	}

	// Apply effective width to compute inset corner positions and attributes on every face.
	for fi := range faces {
		f := &faces[fi]
		m := len(f.pids)
		f.insets = make([][3]float64, m)
		f.attrs = make([]bevelVertexAttribs, m)
		for k := range m {
			p := posP[f.pids[k]]
			if c := chain.of[f.pids[k]]; c >= 0 {
				p = vec3Add64(p, vec3Scale64(unitDisp[fi][k], allowed[c]))
			}
			f.insets[k] = p
			a := extractVertexAttribs(sm, f.verts[k])
			a.pos = p
			f.attrs[k] = a
		}
	}

	// Count how many sharp edges meet at each canonical vertex pid.
	pidSharpCount := make([]int, numPos)
	for _, se := range sharpEdges {
		pidSharpCount[se.key[0]]++
		pidSharpCount[se.key[1]]++
	}

	pidFaces := make([][]faceEdgeRef, numPos)
	for fi, f := range faces {
		for k, pid := range f.pids {
			pidFaces[pid] = append(pidFaces[pid], faceEdgeRef{face: fi, corner: k})
		}
	}

	// Where a bevel runs on from one edge to the next, rounding can end the two strips a hair apart, with the hair's width of slivers between them. rounding is as far apart as they are joined.
	rounding := min(needleHeight*spanOf(posP), opts.Width/100)
	near := func(a, b [3]float64) bool { return vec3Len64(vec3Sub64(a, b)) <= rounding }
	// Where one unbevelled edge parts the faces beside two bevelled ones that come in at different angles, the two strips would end at different points of it and pass through each other on the way there. shareEnd ends both at the nearer one, and met holds the positions where it moved an end.
	met := make(map[uint32]bool)
	shareEnd := func(pid uint32, first faceEdgeRef) bool {
		f := &faces[first.face]
		other := f.pids[(first.corner+len(f.pids)-1)%len(f.pids)]
		second, ok := dirEdgeFace[[2]uint32{pid, other}]
		if _, sharp := sharpSet[authormeshchair.U32EdgeKey(pid, other)]; sharp || !ok || second.face == first.face {
			return false
		}
		g := &faces[second.face]
		if _, sharp := sharpSet[authormeshchair.U32EdgeKey(pid, g.pids[(second.corner+len(g.pids)-1)%len(g.pids)])]; !sharp {
			return false
		}
		dir, _ := vec3Norm64(vec3Sub64(posP[other], posP[pid]))
		p, q := f.attrs[first.corner].pos, g.attrs[second.corner].pos
		s, t := authormeshchair.Dot64(vec3Sub64(p, posP[pid]), dir), authormeshchair.Dot64(vec3Sub64(q, posP[pid]), dir)
		on := func(at [3]float64, along float64) bool {
			return along > 0 && near(at, vec3Add64(posP[pid], vec3Scale64(dir, along)))
		}
		if near(p, q) || !on(p, s) || !on(q, t) {
			return false
		}
		if s > t {
			f.attrs[first.corner], f.insets[first.corner] = faceAttribsAt(f, q), q
		} else {
			g.attrs[second.corner], g.insets[second.corner] = faceAttribsAt(g, p), p
		}
		return true
	}
	for pid, n := range pidSharpCount {
		if n != 2 {
			continue
		}
		for _, first := range pidFaces[pid] {
			// The faces between two bevelled edges are first, which starts at one, and those reached from it over unbevelled edges.
			f := &faces[first.face]
			if _, sharp := sharpSet[authormeshchair.U32EdgeKey(uint32(pid), f.pids[(first.corner+1)%len(f.pids)])]; !sharp {
				continue
			}
			if !opts.Weights && shareEnd(uint32(pid), first) {
				met[uint32(pid)] = true
			}
			for at, step := first, 0; step < len(pidFaces[pid]); step++ {
				g := &faces[at.face]
				if q := g.attrs[at.corner].pos; !sameVertex(f.attrs[first.corner].pos, q) && near(f.attrs[first.corner].pos, q) {
					g.attrs[at.corner].pos, g.insets[at.corner] = f.attrs[first.corner].pos, f.attrs[first.corner].pos
				}
				before := g.pids[(at.corner+len(g.pids)-1)%len(g.pids)]
				next, ok := dirEdgeFace[[2]uint32{uint32(pid), before}]
				if _, sharp := sharpSet[authormeshchair.U32EdgeKey(uint32(pid), before)]; sharp || !ok {
					break
				}
				at = next
			}
		}
	}

	// Build output mesh.
	builder := newBevelBuilder(sm)

	// Weights bevel a subset of the edges at a vertex, possibly with different widths, so the two faces of an unbevelled edge can end it at different points; closeGaps splits each face's edge at the other face's ends and fills the hole at the vertex below, keeping the mesh closed. Other selections bevel every picked edge the same width, which mostly ends the two faces at one point, so the corner plans below splice their gaps into the faces and gapPoints adds what is left where a bevel comes in at different angles from either side.
	closeGaps := opts.Weights

	// gapPoints returns the corners of the face across face fi's unbevelled edge k that lie strictly inside fi's inset edge k, ordered from corner k, with fi's attributes interpolated onto them.
	gapPoints := func(fi, k int) []bevelVertexAttribs {
		f := &faces[fi]
		m := len(f.pids)
		pa, pb := f.pids[k], f.pids[(k+1)%m]
		if _, sharp := sharpSet[authormeshchair.U32EdgeKey(pa, pb)]; sharp {
			return nil
		}
		twin, ok := dirEdgeFace[[2]uint32{pb, pa}]
		if !ok {
			return nil
		}
		dir, l := vec3Norm64(vec3Sub64(posP[pb], posP[pa]))
		if l <= 1e-12 {
			return nil
		}
		along := func(p [3]float64) float64 { return authormeshchair.Dot64(vec3Sub64(p, posP[pa]), dir) }
		t0, t1 := along(f.insets[k]), along(f.insets[(k+1)%m])
		g := &faces[twin.face]
		mg := len(g.pids)
		type gapPoint struct {
			t float64
			a bevelVertexAttribs
		}
		var pts []gapPoint
		for _, p := range [2][3]float64{g.insets[(twin.corner+1)%mg], g.insets[twin.corner]} {
			t := along(p)
			if t <= t0+bevelGapEps || t >= t1-bevelGapEps {
				continue
			}
			if vec3Len64(vec3Sub64(p, vec3Add64(posP[pa], vec3Scale64(dir, t)))) > bevelGapEps {
				continue
			}
			pts = append(pts, gapPoint{t: t, a: lerpAttribs(f.attrs[k], f.attrs[(k+1)%m], (t-t0)/(t1-t0), p)})
		}
		if len(pts) == 2 && pts[1].t < pts[0].t {
			pts[0], pts[1] = pts[1], pts[0]
		}
		out := make([]bevelVertexAttribs, len(pts))
		for i, p := range pts {
			out[i] = p.a
		}
		return out
	}

	// Helper to compute the profile polyline between (left face corner) and (right face corner) at endpoint pid of sharp edge se.
	segs := opts.Segments
	var profile [][2]float64
	if !opts.Profile.isCircle() {
		profile = opts.Profile.samples(segs)
	}
	computeEdgeEndpointArc := func(se bevelEdgeInfo, atEndB bool) (pts [][3]float64, attrs []bevelVertexAttribs, apex [3]float64) {
		fL := &faces[se.left.face]
		fR := &faces[se.right.face]
		mL, mR := len(fL.pids), len(fR.pids)

		var cL, cR int
		var pid uint32
		if !atEndB {
			// Endpoint key[0]: in left (key[0]->key[1]), it is corner; in right (key[1]->key[0]), it is corner+1.
			pid = se.key[0]
			cL = se.left.corner
			cR = (se.right.corner + 1) % mR
		} else {
			// Endpoint key[1]: in left (key[0]->key[1]), it is corner+1; in right (key[1]->key[0]), it is corner.
			pid = se.key[1]
			cL = (se.left.corner + 1) % mL
			cR = se.right.corner
		}

		aL := fL.attrs[cL]
		aR := fR.attrs[cR]
		pL, pR := aL.pos, aR.pos

		// Project midpoint of (pL, pR) onto the original edge line to get the exact perpendicular arc apex.
		edgeDir, edgeLen := vec3Norm64(vec3Sub64(posP[se.key[1]], posP[se.key[0]]))
		if pidSharpCount[pid] <= 2 || edgeLen <= 1e-12 {
			apex = posP[pid]
		} else {
			mid := vec3Scale64(vec3Add64(pL, pR), 0.5)
			tProj := authormeshchair.Dot64(vec3Sub64(mid, posP[pid]), edgeDir)
			apex = vec3Add64(posP[pid], vec3Scale64(edgeDir, tProj))
		}

		pts = make([][3]float64, segs+1)
		attrs = make([]bevelVertexAttribs, segs+1)
		for s := 0; s <= segs; s++ {
			t := float64(s) / float64(segs)
			var pos [3]float64
			if profile != nil {
				pos = profilePoint(pL, pR, apex, profile[s])
			} else {
				pos = evalRationalQuadBezier(pL, apex, pR, se.wMid, t)
			}
			pts[s] = pos
			attrs[s] = lerpAttribs(aL, aR, t, pos)
		}
		if owner.of(fL.tag, fR.tag) == fL.tag {
			owner.take(attrs, aL, fR.tag != fL.tag)
		} else {
			owner.take(attrs, aR, true)
		}
		return pts, attrs, apex
	}

	// Compute every edge's end profiles first, so faces, strips and corner caps reuse the exact same boundary points.
	type edgeArcPair struct {
		ptsA   [][3]float64
		attrsA []bevelVertexAttribs
		apexA  [3]float64
		ptsB   [][3]float64
		attrsB []bevelVertexAttribs
		apexB  [3]float64
	}
	edgeArcs := make([]edgeArcPair, len(sharpEdges))
	for ei, se := range sharpEdges {
		ptsA, attrsA, apexA := computeEdgeEndpointArc(se, false)
		ptsB, attrsB, apexB := computeEdgeEndpointArc(se, true)
		edgeArcs[ei] = edgeArcPair{
			ptsA: ptsA, attrsA: attrsA, apexA: apexA,
			ptsB: ptsB, attrsB: attrsB, apexB: apexB,
		}
	}
	// joined holds the positions where two strips ended a hair apart, or share an end, and now end alike, so nothing is left to fill between them.
	joined := make(map[uint32]bool)
	ends := make(map[uint32][]bevelVertexAttribs, 2*len(sharpEdges))
	for ei, se := range sharpEdges {
		for end, pid := range se.key {
			if pidSharpCount[pid] != 2 {
				continue
			}
			arc := edgeArcs[ei].attrsA
			if end == 1 {
				arc = edgeArcs[ei].attrsB
			}
			other, ok := ends[pid]
			if !ok {
				ends[pid] = arc
				continue
			}
			// across returns the point of the other arc that point s of this one meets.
			back := !sameVertex(arc[0].pos, other[0].pos)
			across := func(s int) *bevelVertexAttribs {
				if back {
					s = segs - s
				}
				return &other[s]
			}
			apart := false
			fits := sameVertex(arc[0].pos, across(0).pos) && sameVertex(arc[segs].pos, across(segs).pos)
			for s := range arc {
				apart = apart || !sameVertex(arc[s].pos, across(s).pos)
				fits = fits && (met[pid] || near(arc[s].pos, across(s).pos))
			}
			if !apart || !fits {
				continue
			}
			for s := range arc {
				// Strips that come in at different angles curve a little differently, so they share the curve halfway between.
				if met[pid] && s > 0 && s < segs {
					across(s).pos = vec3Scale64(vec3Add64(arc[s].pos, across(s).pos), 0.5)
				}
				arc[s].pos = across(s).pos
			}
			joined[pid] = true
		}
	}

	// Plan the corner at every vertex where beveled edges meet or end: the faces around it in CCW order and the arc between each pair.
	type cornerEdgeArc struct {
		attrs []bevelVertexAttribs // length segs+1 from ordered[j] -> ordered[(j+1)%kCount]
		apex  [3]float64
		wMid  float64
		sharp bool
	}
	type cornerPlan struct {
		pid      uint32
		ordered  []faceEdgeRef
		cArcs    []cornerEdgeArc
		allSharp bool
		// untouched is whether some face kept its corner on the original vertex, which then belongs to the cap loop.
		untouched bool
		// merged is whether the gap was folded into the one face that kept its corner, leaving no cap.
		merged bool
	}
	var plans []cornerPlan
	// splice holds the points replacing a face corner in that face's loop, where a corner gap meets the face.
	splice := make(map[faceEdgeRef][]bevelVertexAttribs)
	moved := func(ref faceEdgeRef) bool { return unitDisp[ref.face][ref.corner] != [3]float64{} }

	for pid := uint32(0); pid < uint32(numPos); pid++ {
		if pidSharpCount[pid] == 0 || joined[pid] {
			continue
		}
		inc := pidFaces[pid]
		if len(inc) < 3 {
			continue
		}

		// Walk faces around pid in CCW order (looking from outside toward pid):
		// From face F at corner k, step across incoming edge (prevPID -> pid) to the neighbor face that has (pid -> prevPID).
		ordered := make([]faceEdgeRef, 0, len(inc))
		visitedFace := make(map[faceEdgeRef]bool, len(inc))
		curr := inc[0]
		closed := false
		for range len(inc) + 1 {
			if visitedFace[curr] {
				if curr == inc[0] {
					closed = true
				}
				break
			}
			visitedFace[curr] = true
			ordered = append(ordered, curr)
			f := &faces[curr.face]
			m := len(f.pids)
			prevPID := f.pids[(curr.corner+m-1)%m]
			nxt, ok := dirEdgeFace[[2]uint32{pid, prevPID}]
			if !ok {
				break
			}
			curr = nxt
		}
		if !closed || len(ordered) < 3 {
			continue
		}

		// Extract the k boundary arcs around pid in CCW order.
		kCount := len(ordered)
		// Each segment j goes from ordered[j] to ordered[(j+1)%kCount] across the shared edge (prevPID, pid).
		cArcs := make([]cornerEdgeArc, kCount)
		allSharp := true
		// gap is set when the two faces of an unbevelled edge end it at different points, leaving a hole for the cap to fill even where fewer than 3 bevelled edges meet.
		gap := false
		for j := range kCount {
			ref := ordered[j]
			f := &faces[ref.face]
			m := len(f.pids)
			prevPID := f.pids[(ref.corner+m-1)%m]
			eKey := authormeshchair.U32EdgeKey(prevPID, pid)
			ei, ok := sharpSet[eKey]
			if !ok {
				allSharp = false
				// Non-beveled edge between ordered[j] and ordered[(j+1)%kCount]: straight line.
				nxtRef := ordered[(j+1)%kCount]
				a0 := faces[ref.face].attrs[ref.corner]
				a1 := faces[nxtRef.face].attrs[nxtRef.corner]
				gap = gap || vec3Len64(vec3Sub64(a0.pos, a1.pos)) > bevelGapEps
				// With closeGaps the faces split this edge only at their own ends, so the cap must not add points between them.
				lineSegs := segs
				if closeGaps {
					lineSegs = 1
				}
				attrs := make([]bevelVertexAttribs, lineSegs+1)
				for s := 0; s <= lineSegs; s++ {
					t := float64(s) / float64(lineSegs)
					pos := vec3Add64(vec3Scale64(a0.pos, 1-t), vec3Scale64(a1.pos, t))
					attrs[s] = lerpAttribs(a0, a1, t, pos)
				}
				cArcs[j] = cornerEdgeArc{attrs: attrs, apex: vec3Scale64(vec3Add64(a0.pos, a1.pos), 0.5), wMid: 1.0}
				continue
			}

			se := sharpEdges[ei]
			ep := edgeArcs[ei]
			// Determine whether pid is key[0] (A) or key[1] (B) and whether ref.face is left or right.
			var srcAttrs []bevelVertexAttribs
			var apex [3]float64
			if pid == se.key[0] {
				srcAttrs = ep.attrsA
				apex = ep.apexA
			} else {
				srcAttrs = ep.attrsB
				apex = ep.apexB
			}
			// srcAttrs goes from se.left -> se.right.
			attrs := make([]bevelVertexAttribs, segs+1)
			if ref.face == se.left.face {
				copy(attrs, srcAttrs)
			} else {
				for s := 0; s <= segs; s++ {
					attrs[s] = srcAttrs[segs-s]
				}
			}
			cArcs[j] = cornerEdgeArc{attrs: attrs, apex: apex, wMid: se.wMid, sharp: true}
		}
		plan := cornerPlan{pid: pid, ordered: ordered, cArcs: cArcs, allSharp: allSharp}

		if closeGaps {
			// The faces split their unbevelled edges at gapPoints, meeting the cap edge to edge, so no face takes a splice here.
			if pidSharpCount[pid] < 3 && !gap {
				continue
			}
			plans = append(plans, plan)
			continue
		}

		// A face whose two edges at pid are both unbeveled keeps its corner on the original vertex, while its neighbours slid theirs along the shared edges: the gap between them must meet that face edge to edge.
		var untouched []int
		for j, ref := range ordered {
			if !moved(ref) {
				untouched = append(untouched, j)
			}
		}
		plan.untouched = len(untouched) > 0
		if len(untouched) == 1 {
			// With one such face, the gap usually lies in its plane (a box corner where one or two beveled edges end): the face takes the profiles in place of its corner, as Blender's bevel does.
			jc := untouched[0]
			f := &faces[ordered[jc].face]
			var path []bevelVertexAttribs
			for step := 1; step <= kCount-2; step++ {
				ca := cArcs[(jc+step)%kCount]
				for s := 0; s <= segs; s++ {
					if !ca.sharp && s > 0 && s < segs {
						continue
					}
					a := ca.attrs[s]
					if len(path) > 0 && vec3Len64(vec3Sub64(a.pos, path[len(path)-1].pos)) <= 1e-7 {
						continue
					}
					path = append(path, a)
				}
			}
			planar := len(path) >= 2
			for _, a := range path {
				if math.Abs(authormeshchair.Dot64(f.normal, a.pos)-f.planeD) > bevelCoplanarPlaneEps*0.1 {
					planar = false
					break
				}
			}
			if planar {
				seq := make([]bevelVertexAttribs, len(path))
				for i, a := range path {
					seq[i] = faceAttribsAt(f, a.pos)
				}
				splice[ordered[jc]] = seq
				plan.merged = true
			}
		}
		if !plan.merged {
			// Otherwise the cap keeps the original vertex, and each untouched face gains the points its neighbours slid to on their shared edges.
			for _, jc := range untouched {
				ref := ordered[jc]
				f := &faces[ref.face]
				var seq []bevelVertexAttribs
				if in := ordered[(jc+1)%kCount]; moved(in) {
					seq = append(seq, faceAttribsAt(f, faces[in.face].attrs[in.corner].pos))
				}
				seq = append(seq, f.attrs[ref.corner])
				if out := ordered[(jc+kCount-1)%kCount]; moved(out) {
					seq = append(seq, faceAttribsAt(f, faces[out.face].attrs[out.corner].pos))
				}
				if len(seq) > 1 {
					splice[ref] = seq
				}
			}
		}
		plans = append(plans, plan)
	}

	// 1. Emit triangulated inset faces, those with holes once the last of their outlines comes.
	var outlines [][]uint32
	for fi := range faces {
		f := &faces[fi]
		builder.tag = f.tag
		m := len(f.pids)
		outlined := whole && f.ring != 0
		var vIdx []uint32
		if closeGaps {
			var loopAttrs []bevelVertexAttribs
			for k := range m {
				vIdx = append(vIdx, builder.AddVertex(f.attrs[k]))
				loopAttrs = append(loopAttrs, f.attrs[k])
				for _, a := range gapPoints(fi, k) {
					vIdx = append(vIdx, builder.AddVertex(a))
					loopAttrs = append(loopAttrs, a)
				}
			}
			if len(vIdx) > m && !outlined {
				// The face gained points on its edges: ear-clip it, or fan it from its centre when that fails, since a fan from a corner would drop the triangles along a split edge.
				tris, ok := authormeshchair.EarClipLoop(builder.sm.Positions, vIdx, map[[3]uint32]struct{}{})
				if ok {
					builder.polygon(func() {
						for _, t := range tris {
							builder.AddTri(t[0], t[1], t[2], faceStrengthStrong)
						}
					})
					continue
				}
				var c [3]float64
				for _, a := range loopAttrs {
					c = vec3Add64(c, a.pos)
				}
				centerIdx := builder.AddVertex(avgAttribs(loopAttrs, vec3Scale64(c, 1/float64(len(loopAttrs)))))
				for i := range vIdx {
					builder.AddTri(vIdx[i], vIdx[(i+1)%len(vIdx)], centerIdx, faceStrengthStrong)
				}
				continue
			}
		} else {
			// corner returns the points standing for face corner k.
			grown := false
			corner := func(k int) []bevelVertexAttribs {
				if seq, ok := splice[faceEdgeRef{face: fi, corner: k}]; ok {
					grown = true
					return seq
				}
				return f.attrs[k : k+1]
			}
			for k := range m {
				here, next := corner(k), corner((k+1)%m)
				for _, a := range here {
					vIdx = append(vIdx, builder.AddVertex(a))
				}
				// Where the face across an unbevelled edge ends it short of this one, the corner's cap meets this face from there on.
				for _, a := range gapPoints(fi, k) {
					has := func(b bevelVertexAttribs) bool { return vec3Len64(vec3Sub64(a.pos, b.pos)) <= bevelGapEps }
					if !slices.ContainsFunc(here, has) && !slices.ContainsFunc(next, has) {
						vIdx = append(vIdx, builder.AddVertex(a))
						grown = true
					}
				}
			}
			if grown && !outlined {
				emitFaceLoop(builder, vIdx, f.normal)
				continue
			}
		}
		if outlined {
			outlines = append(outlines, vIdx)
			if fi+1 == len(faces) || faces[fi+1].ring != f.ring {
				if !builder.emitOutlines(outlines, f.normal) {
					return bevelledEdges{}, false
				}
				outlines = nil
			}
			continue
		}
		if m == 3 {
			builder.AddTri(vIdx[0], vIdx[1], vIdx[2], faceStrengthStrong)
			continue
		}
		if m == 4 {
			pts := make([][3]float64, m)
			for i, v := range vIdx {
				pts[i] = meshfaces.Positions(builder.sm.Positions)(v)
			}
			builder.polygon(func() { builder.emitFaceTris(vIdx, meshfaces.Split(pts), f.normal) })
			continue
		}
		emitFaceLoop(builder, vIdx, f.normal)
	}

	// 2. Emit beveled edge strips.
	for ei, se := range sharpEdges {
		builder.tag = owner.of(faces[se.left.face].tag, faces[se.right.face].tag)
		ep := edgeArcs[ei]
		rowA := make([]uint32, segs+1)
		rowB := make([]uint32, segs+1)
		for s := 0; s <= segs; s++ {
			rowA[s] = builder.AddVertex(ep.attrsA[s])
			rowB[s] = builder.AddVertex(ep.attrsB[s])
		}
		// Left face has edge A->B, so bevel strip edge along left face must be B->A.
		// Quad (rowB[s], rowA[s], rowA[s+1], rowB[s+1]) has outward winding!
		for s := 0; s < segs; s++ {
			builder.polygon(func() {
				builder.AddTri(rowB[s], rowA[s], rowA[s+1], faceStrengthMedium)
				builder.AddTri(rowB[s], rowA[s+1], rowB[s+1], faceStrengthMedium)
			})
		}
	}

	// 3. Emit corner caps at every vertex where >= 3 sharp edges meet (or closed fan with >= 3 distinct corners), and fill the gaps where fewer end.
	for _, plan := range plans {
		if plan.merged {
			continue
		}
		pid := plan.pid
		builder.tag = faces[pidFaces[pid][0].face].tag
		kCount := len(plan.ordered)
		cArcs := plan.cArcs
		if owner != nil {
			builder.tag = faces[plan.ordered[0].face].tag
			for _, ref := range plan.ordered {
				builder.tag = owner.of(builder.tag, faces[ref.face].tag)
			}
			at := slices.IndexFunc(plan.ordered, func(ref faceEdgeRef) bool { return faces[ref.face].tag == builder.tag })
			for j := range cArcs {
				from, to := plan.ordered[j], plan.ordered[(j+1)%kCount]
				src := plan.ordered[at]
				if faces[from.face].tag == builder.tag {
					src = from
				} else if faces[to.face].tag == builder.tag {
					src = to
				}
				owner.take(cArcs[j].attrs, faces[src.face].attrs[src.corner], faces[from.face].tag != builder.tag || faces[to.face].tag != builder.tag)
			}
		}

		if kCount == 3 && plan.allSharp && profile != nil {
			emitProfileCornerPatch(builder, [3][]bevelVertexAttribs{cArcs[0].attrs, cArcs[1].attrs, cArcs[2].attrs}, posP[pid], segs, opts.Profile.cornerExponent())
			beveledCorners++
			continue
		}
		if kCount == 3 && plan.allSharp {
			// Emit exact triangular grid of order segs (segs^2 triangles).
			a0 := cArcs[0].attrs[0]
			a1 := cArcs[1].attrs[0]
			a2 := cArcs[2].attrs[0]
			w01, w12, w20 := cArcs[0].wMid, cArcs[1].wMid, cArcs[2].wMid
			ap01, ap12, ap20 := cArcs[0].apex, cArcs[1].apex, cArcs[2].apex

			grid := make([][]uint32, segs+1)
			for r := 0; r <= segs; r++ {
				cols := segs - r + 1
				grid[r] = make([]uint32, cols)
				for c := 0; c < cols; c++ {
					var attr bevelVertexAttribs
					switch {
					case r == 0:
						attr = cArcs[0].attrs[c]
					case c == segs-r:
						attr = cArcs[1].attrs[r]
					case c == 0:
						attr = cArcs[2].attrs[segs-r]
					default:
						// Interior point of the rational quadratic Bézier triangle.
						b0 := float64(segs-r-c) / float64(segs)
						b1 := float64(c) / float64(segs)
						b2 := float64(r) / float64(segs)
						wA := b0 * b0
						wB := b1 * b1
						wC := b2 * b2
						wAB := 2.0 * w01 * b0 * b1
						wBC := 2.0 * w12 * b1 * b2
						wCA := 2.0 * w20 * b2 * b0
						den := wA + wB + wC + wAB + wBC + wCA
						inv := 1.0 / den
						pos := [3]float64{
							(wA*a0.pos[0] + wB*a1.pos[0] + wC*a2.pos[0] + wAB*ap01[0] + wBC*ap12[0] + wCA*ap20[0]) * inv,
							(wA*a0.pos[1] + wB*a1.pos[1] + wC*a2.pos[1] + wAB*ap01[1] + wBC*ap12[1] + wCA*ap20[1]) * inv,
							(wA*a0.pos[2] + wB*a1.pos[2] + wC*a2.pos[2] + wAB*ap01[2] + wBC*ap12[2] + wCA*ap20[2]) * inv,
						}
						attr = baryAttribs(a0, a1, a2, b0, b1, b2, pos)
					}
					grid[r][c] = builder.AddVertex(attr)
				}
			}
			for r := 0; r < segs; r++ {
				cols := segs - r
				for c := 0; c < cols; c++ {
					// Upward triangle: (r, c), (r, c+1), (r+1, c).
					builder.AddTri(grid[r][c], grid[r][c+1], grid[r+1][c], faceStrengthWeak)
					if c+1 < cols {
						// Downward triangle: (r, c+1), (r+1, c+1), (r+1, c).
						builder.AddTri(grid[r][c+1], grid[r+1][c+1], grid[r+1][c], faceStrengthWeak)
					}
				}
			}
			beveledCorners++
			continue
		}

		// General k-gon corner cap (k >= 4, or mixed sharp/smooth). Its straight segments take only their ends, as the faces along them do.
		gap := !closeGaps && (pidSharpCount[pid] < 3 || plan.untouched)
		loopAttrs := make([]bevelVertexAttribs, 0, kCount*segs)
		for j := range kCount {
			for s := 0; s < len(cArcs[j].attrs)-1; s++ {
				if s > 0 && !cArcs[j].sharp {
					continue
				}
				a := cArcs[j].attrs[s]
				if len(loopAttrs) > 0 && vec3Len64(vec3Sub64(a.pos, loopAttrs[len(loopAttrs)-1].pos)) <= 1e-7 {
					continue
				}
				loopAttrs = append(loopAttrs, a)
			}
		}
		if len(loopAttrs) > 1 && vec3Len64(vec3Sub64(loopAttrs[0].pos, loopAttrs[len(loopAttrs)-1].pos)) <= 1e-7 {
			loopAttrs = loopAttrs[:len(loopAttrs)-1]
		}
		if len(loopAttrs) < 3 {
			continue
		}

		if gap {
			// Fill the gap flat. A chain of two edges continuing straight on leaves no gap, and its zero-area loop is skipped.
			flat := make([]math3d.Vec3, len(loopAttrs))
			order := make([]uint32, len(loopAttrs))
			for i, a := range loopAttrs {
				flat[i] = math3d.Vec3{X: float32(a.pos[0]), Y: float32(a.pos[1]), Z: float32(a.pos[2])}
				order[i] = uint32(i)
			}
			tris, ok := authormeshchair.EarClipLoop(flat, order, map[[3]uint32]struct{}{})
			if !ok {
				continue
			}
			idx := make([]uint32, len(loopAttrs))
			for i, a := range loopAttrs {
				idx[i] = builder.AddVertex(a)
			}
			builder.polygon(func() {
				for _, t := range tris {
					builder.AddTri(idx[t[0]], idx[t[1]], idx[t[2]], faceStrengthWeak)
				}
			})
			if pidSharpCount[pid] >= 3 {
				beveledCorners++
			}
			continue
		}

		loopIdx := make([]uint32, len(loopAttrs))
		for i, a := range loopAttrs {
			loopIdx[i] = builder.AddVertex(a)
		}
		if segs == 1 {
			builder.polygon(func() {
				for i := 1; i < len(loopIdx)-1; i++ {
					builder.AddTri(loopIdx[0], loopIdx[i], loopIdx[i+1], faceStrengthWeak)
				}
			})
		} else {
			// Centroid fan lifted smoothly toward the average arc midpoint.
			var cx, cy, cz float64
			for _, a := range loopAttrs {
				cx += a.pos[0]
				cy += a.pos[1]
				cz += a.pos[2]
			}
			inv := 1.0 / float64(len(loopAttrs))
			center := [3]float64{cx * inv, cy * inv, cz * inv}
			// Lift slightly toward original corner vertex for rounded profile; other profiles lift by how far their middle bulges past a chamfer.
			lift := 0.25
			if profile != nil {
				lift = 2*opts.Profile.diagonal() - 1
			}
			center = vec3Add64(vec3Scale64(center, 1-lift), vec3Scale64(posP[pid], lift))
			centerIdx := builder.AddVertex(avgAttribs(loopAttrs, center))
			for i := range loopIdx {
				builder.AddTri(loopIdx[i], loopIdx[(i+1)%len(loopIdx)], centerIdx, faceStrengthWeak)
			}
		}
		if pidSharpCount[pid] >= 3 {
			beveledCorners++
		}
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
	if sel != nil && sel.tags != nil {
		sel.tags = builder.tags
	}

	if opts.Weights {
		unbeveledWeighted -= len(sharpEdges)
	}
	return bevelledEdges{len(sharpEdges), beveledCorners, clampedWidth, unbeveledWeighted, builder.strengths}, true
}

// weightedRunEnds returns the positions where a weighted edge ends and an unweighted edge continues it in line, as where only part of an edge loop on a gridded mesh is weighted. Merged into one polygon, the flat faces on either side would have no edge there for the inset corner to slide along, leaving a hole beside the bevel; keeping their triangles' edges at those positions gives it one, so closeGaps can stitch the faces as it does at a corner.
func weightedRunEnds(sm *authormeshchair.SeamMesh, posID []uint32, posP [][3]float64, weights map[[2]uint32]edgemarks.Mark) map[uint32]bool {
	if len(weights) == 0 {
		return nil
	}
	nbrs := make(map[uint32][]uint32)
	for _, t := range sm.Tris {
		for k := range 3 {
			if pa, pb := posID[t[k]], posID[t[(k+1)%3]]; pa != pb {
				nbrs[pa] = append(nbrs[pa], pb)
			}
		}
	}
	var ends map[uint32]bool
	for e, mk := range weights {
		if mk.BevelWeight <= 0 {
			continue
		}
		for i, p := range e {
			dq, lq := vec3Norm64(vec3Sub64(posP[e[1-i]], posP[p]))
			if lq <= 1e-12 {
				continue
			}
			for _, r := range nbrs[p] {
				if weights[authormeshchair.U32EdgeKey(p, r)].BevelWeight > 0 {
					continue
				}
				dr, lr := vec3Norm64(vec3Sub64(posP[r], posP[p]))
				if lr > 1e-12 && authormeshchair.Dot64(dq, dr) < 0 && vec3Len64(authormeshchair.Cross64(dq, dr)) < bevelInLineSin {
					if ends == nil {
						ends = make(map[uint32]bool)
					}
					ends[p] = true
				}
			}
		}
	}
	return ends
}

// emitFaceLoop triangulates the polygon loop of builder vertices, a face of that normal, by ear clipping, falling back to a fan.
func emitFaceLoop(b *bevelBuilder, loop []uint32, normal [3]float64) {
	tris, ok := authormeshchair.EarClipLoop(b.sm.Positions, loop, map[[3]uint32]struct{}{})
	if ok {
		at := make(map[uint32]int, len(loop))
		for i, v := range loop {
			at[v] = i
		}
		local := make([][3]int, len(tris))
		for i, t := range tris {
			local[i] = [3]int{at[t[0]], at[t[1]], at[t[2]]}
		}
		b.polygon(func() { b.emitFaceTris(loop, local, normal) })
		return
	}
	b.polygon(func() {
		for k := 1; k < len(loop)-1; k++ {
			b.AddTri(loop[0], loop[k], loop[k+1], faceStrengthStrong)
		}
	})
}

// faceAttribsAt interpolates face f's corner attributes at pos, a point in its plane, across the triangle of its corners spanning the most area.
func faceAttribsAt(f *polyFace, pos [3]float64) bevelVertexAttribs {
	m := len(f.attrs)
	ia, ib, ic := 0, 0, 0
	far := -1.0
	for k := 1; k < m; k++ {
		if d := vec3Len64(vec3Sub64(f.attrs[k].pos, f.attrs[0].pos)); d > far {
			ib, far = k, d
		}
	}
	best := -1.0
	for k := 1; k < m; k++ {
		if k == ib {
			continue
		}
		if a := vec3Len64(authormeshchair.Cross64(vec3Sub64(f.attrs[ib].pos, f.attrs[ia].pos), vec3Sub64(f.attrs[k].pos, f.attrs[ia].pos))); a > best {
			ic, best = k, a
		}
	}
	a, b, c := f.attrs[ia], f.attrs[ib], f.attrs[ic]
	v0, v1, v2 := vec3Sub64(b.pos, a.pos), vec3Sub64(c.pos, a.pos), vec3Sub64(pos, a.pos)
	d00, d01, d11 := authormeshchair.Dot64(v0, v0), authormeshchair.Dot64(v0, v1), authormeshchair.Dot64(v1, v1)
	d20, d21 := authormeshchair.Dot64(v2, v0), authormeshchair.Dot64(v2, v1)
	den := d00*d11 - d01*d01
	if den <= 1e-24 {
		out := a
		out.pos = pos
		return out
	}
	wb := (d11*d20 - d01*d21) / den
	wc := (d00*d21 - d01*d20) / den
	return baryAttribs(a, b, c, 1-wb-wc, wb, wc, pos)
}

// emitProfileCornerPatch fills a corner where three beveled edges meet with a triangular grid of segs rows: its edges are the three edge profiles arcs (each from its face corner to the next face's), and its inside lies on the superellipsoid of exponent r spanned by the three face corners around the corner opposite apex, the original vertex.
func emitProfileCornerPatch(b *bevelBuilder, arcs [3][]bevelVertexAttribs, apex [3]float64, segs int, r float64) {
	a0, a1, a2 := arcs[0][0], arcs[1][0], arcs[2][0]
	o := vec3Scale64(vec3Sub64(vec3Add64(vec3Add64(a0.pos, a1.pos), a2.pos), apex), 0.5)
	axes := [3][3]float64{vec3Sub64(a0.pos, o), vec3Sub64(a1.pos, o), vec3Sub64(a2.pos, o)}
	grid := make([][]uint32, segs+1)
	for row := 0; row <= segs; row++ {
		cols := segs - row + 1
		grid[row] = make([]uint32, cols)
		for c := range cols {
			var attr bevelVertexAttribs
			switch {
			case row == 0:
				attr = arcs[0][c]
			case c == segs-row:
				attr = arcs[1][row]
			case c == 0:
				attr = arcs[2][segs-row]
			default:
				b0 := float64(segs-row-c) / float64(segs)
				b1 := float64(c) / float64(segs)
				b2 := float64(row) / float64(segs)
				// Even angles along each edge, as the edge profiles are sampled, extended over the octant.
				q := superNormalize([3]float64{math.Sin(b0 * math.Pi / 2), math.Sin(b1 * math.Pi / 2), math.Sin(b2 * math.Pi / 2)}, r)
				pos := o
				for k := range 3 {
					pos = vec3Add64(pos, vec3Scale64(axes[k], q[k]))
				}
				attr = baryAttribs(a0, a1, a2, b0, b1, b2, pos)
			}
			grid[row][c] = b.AddVertex(attr)
		}
	}
	for row := range segs {
		cols := segs - row
		for c := range cols {
			b.AddTri(grid[row][c], grid[row][c+1], grid[row+1][c], faceStrengthWeak)
			if c+1 < cols {
				b.AddTri(grid[row][c+1], grid[row+1][c+1], grid[row+1][c], faceStrengthWeak)
			}
		}
	}
}

// applyBevelWeightedNormals computes Blender-style face-strength + area-weighted vertex normals.
// Within each smoothing group (bounded by hardAngleDeg), only faces of the highest faceStrength tier
// contribute, keeping large flat faces razor-flat while beveled strips interpolate smoothly between them.
func applyBevelWeightedNormals(sm *authormeshchair.SeamMesh, strengths []bevelFaceStrength, hardAngleDeg float64) {
	cosThresh := math.Cos(hardAngleDeg * math.Pi / 180.0)
	weightNormals(sm, strengths, func(_, _ int, n0, n1 [3]float64) bool {
		return authormeshchair.Dot64(n0, n1) < cosThresh-1e-6
	}, nil)
}

// weightNormals gives each vertex the mean normal of the strongest faces around it that no sharp edge divides, splitting the vertices on sharp edges. The faces weigh as much as their areas or, with sizes, the area of the flat face each triangle is part of, as their corners' angles, and those much smaller than the largest face around the vertex not at all: a wide face stays flat, and the narrow one beside it bends. sharp tells of the edge between two triangles, given with their normals.
func weightNormals(sm *authormeshchair.SeamMesh, strengths []bevelFaceStrength, sharp func(t0, t1 int, n0, n1 [3]float64) bool, sizes []float64) {
	nt := len(sm.Tris)
	if nt == 0 {
		return
	}

	faceNorm := make([][3]float64, nt)
	faceArea := make([]float64, nt)
	for ti, t := range sm.Tris {
		faceNorm[ti], faceArea[ti] = authormeshchair.TriNormal64(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
	}

	posID := authormeshchair.BuildPositionIDs(sm.Positions)
	edgeToTris := make(map[[2]uint32][]int, nt*3/2)
	type cornerRef struct {
		tri    int
		corner int
	}
	posToCorners := make(map[uint32][]cornerRef, len(sm.Positions))

	for ti, t := range sm.Tris {
		for k := range 3 {
			pa, pb := posID[t[k]], posID[t[(k+1)%3]]
			posToCorners[pa] = append(posToCorners[pa], cornerRef{tri: ti, corner: k})
			if pa != pb {
				e := authormeshchair.U32EdgeKey(pa, pb)
				edgeToTris[e] = append(edgeToTris[e], ti)
			}
		}
	}

	sharpEdges := make(map[[2]uint32]bool)
	for e, ts := range edgeToTris {
		if len(ts) != 2 {
			sharpEdges[e] = true
			continue
		}
		if sharp(ts[0], ts[1], faceNorm[ts[0]], faceNorm[ts[1]]) {
			sharpEdges[e] = true
		}
	}

	cornerGroup := make([][3]int, nt)
	cornerNormal := make([][3]math3d.Vec3, nt)
	nextGroupID := 1

	posKeys := make([]uint32, 0, len(posToCorners))
	for pid := range posToCorners {
		posKeys = append(posKeys, pid)
	}
	slices.Sort(posKeys)

	for _, pid := range posKeys {
		refs := posToCorners[pid]
		triSet := make(map[int]int, len(refs))
		triList := make([]int, 0, len(refs))
		for _, r := range refs {
			if _, exists := triSet[r.tri]; !exists {
				triSet[r.tri] = r.corner
				triList = append(triList, r.tri)
			}
		}
		slices.Sort(triList)

		// flood is the triangles around the vertex joined to seed over edges that are not sharp, by way of the ones allowed.
		flood := func(seed int, visited map[int]bool, allowed func(ti int) bool) []int {
			visited[seed] = true
			found := []int{seed}
			for i := 0; i < len(found); i++ {
				ti := found[i]
				t := sm.Tris[ti]
				for k := range 3 {
					pa, pb := posID[t[k]], posID[t[(k+1)%3]]
					if pa != pid && pb != pid {
						continue
					}
					if pa == pb {
						continue
					}
					e := authormeshchair.U32EdgeKey(pa, pb)
					if sharpEdges[e] {
						continue
					}
					for _, oi := range edgeToTris[e] {
						if oi == ti || visited[oi] || !allowed(oi) {
							continue
						}
						if _, ok := triSet[oi]; ok {
							visited[oi] = true
							found = append(found, oi)
						}
					}
				}
			}
			return found
		}
		visited := make(map[int]bool, len(triList))
		for _, seed := range triList {
			if visited[seed] {
				continue
			}
			gid := nextGroupID
			nextGroupID++
			groupTris := flood(seed, visited, func(int) bool { return true })

			maxStr := faceStrengthWeak
			for _, ti := range groupTris {
				if strengths[ti] > maxStr {
					maxStr = strengths[ti]
				}
			}

			mean := func(counts func(ti int) bool) math3d.Vec3 {
				maxSize := 0.0
				if sizes != nil {
					for _, ti := range groupTris {
						if strengths[ti] == maxStr && counts(ti) {
							maxSize = max(maxSize, sizes[ti])
						}
					}
				}
				var acc [3]float64
				for _, ti := range groupTris {
					if strengths[ti] != maxStr || !counts(ti) {
						continue
					}
					w := faceArea[ti]
					if sizes != nil {
						if sizes[ti] < refineNarrow*maxSize {
							continue
						}
						if w > 0 {
							w = cornerAngle(sm, ti, triSet[ti])
						}
					}
					if w <= 0 {
						w = 1e-12
					}
					fn := faceNorm[ti]
					acc[0] += w * fn[0]
					acc[1] += w * fn[1]
					acc[2] += w * fn[2]
				}
				var nvec math3d.Vec3
				if l := math.Sqrt(acc[0]*acc[0] + acc[1]*acc[1] + acc[2]*acc[2]); l > 1e-12 {
					nvec = math3d.Vec3{X: float32(acc[0] / l), Y: float32(acc[1] / l), Z: float32(acc[2] / l)}
				} else {
					fn := faceNorm[groupTris[0]]
					nvec = math3d.Vec3{X: float32(fn[0]), Y: float32(fn[1]), Z: float32(fn[2])}
					if nvec.X*nvec.X+nvec.Y*nvec.Y+nvec.Z*nvec.Z < 1e-12 {
						nvec = math3d.Vec3{Y: 1}
					}
				}
				return nvec
			}
			if sizes == nil {
				nvec := mean(func(int) bool { return true })
				for _, ti := range groupTris {
					cornerGroup[ti][triSet[ti]], cornerNormal[ti][triSet[ti]] = gid, nvec
				}
				continue
			}
			// A bevel joins the faces it runs between, and each still keeps its own normal, which the bevel's faces blend.
			own := make(map[int]map[int]bool, len(groupTris))
			for _, ti := range groupTris {
				if strengths[ti] != maxStr || own[ti] != nil {
					continue
				}
				face := make(map[int]bool)
				for _, o := range flood(ti, face, func(oi int) bool { return strengths[oi] == maxStr }) {
					own[o] = face
				}
			}
			for _, ti := range groupTris {
				if strengths[ti] == maxStr {
					continue
				}
				// The nearest of those faces: the one a strip runs along rather than the next one round the corner.
				reached, near := map[int]bool{}, map[int]bool{}
				for _, o := range flood(ti, reached, func(oi int) bool { return strengths[oi] != maxStr || len(near) == 0 }) {
					if strengths[o] == maxStr {
						near[o] = true
					}
				}
				own[ti] = near
			}
			ids := make(map[math3d.Vec3]int)
			for _, seen := range groupTris {
				nvec := mean(func(ti int) bool {
					return (own[seen] == nil || own[seen][ti]) && authormeshchair.Dot64(faceNorm[ti], faceNorm[seen]) > cosDeg(refineSpreadDeg)
				})
				id, ok := ids[nvec]
				if !ok {
					id = gid
					if len(ids) > 0 {
						id = nextGroupID
						nextGroupID++
					}
					ids[nvec] = id
				}
				cornerGroup[seen][triSet[seen]], cornerNormal[seen][triSet[seen]] = id, nvec
			}
		}
	}

	sm.Normals = make([]math3d.Vec3, len(sm.Positions))
	for i := range sm.Normals {
		sm.Normals[i] = math3d.Vec3{Y: 1}
	}

	origN := len(sm.Positions)
	vertFirstGroup := make([]int, origN)
	vertSplits := make([]map[int]uint32, origN)

	for ti := range sm.Tris {
		for k := range 3 {
			v := sm.Tris[ti][k]
			gid := cornerGroup[ti][k]
			nvec := cornerNormal[ti][k]
			if gid == 0 {
				continue
			}
			if vertFirstGroup[v] == 0 {
				vertFirstGroup[v] = gid
				sm.Normals[v] = nvec
				continue
			}
			if vertFirstGroup[v] == gid {
				continue
			}
			if vertSplits[v] == nil {
				vertSplits[v] = make(map[int]uint32)
			}
			nv, exists := vertSplits[v][gid]
			if !exists {
				nv = sm.CloneVertex(v)
				sm.Normals[nv] = nvec
				vertSplits[v][gid] = nv
			}
			sm.Tris[ti][k] = nv
		}
	}
}

// cornerAngle is the angle of triangle ti at its corner k in radians.
func cornerAngle(sm *authormeshchair.SeamMesh, ti, k int) float64 {
	t := sm.Tris[ti]
	at := func(i int) [3]float64 {
		p := sm.Positions[t[i%3]]
		return [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	u, _ := vec3Norm64(vec3Sub64(at(k+1), at(k)))
	v, _ := vec3Norm64(vec3Sub64(at(k+2), at(k)))
	return math.Acos(min(max(authormeshchair.Dot64(u, v), -1), 1))
}
