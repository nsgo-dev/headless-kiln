package authornormal

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// NormalEditMode selects how Blender's Normal Edit modifier generates the new normals.
type NormalEditMode string

const (
	// NormalEditRadial points normals away from a center, along the gradient of an ellipsoid sized like the object's bounds.
	NormalEditRadial NormalEditMode = "radial"
	// NormalEditDirectional points normals toward a target point, or all parallel to the offset-to-target direction.
	NormalEditDirectional NormalEditMode = "directional"
	// NormalEditHemisphere points normals away from a center with their downward part dropped and an upward bias added in world space, for stylized foliage lit like a dome.
	NormalEditHemisphere NormalEditMode = "hemisphere"
)

// DefaultNormalEditUpBias is the world +Y bias hemisphere mode adds before normalizing.
const DefaultNormalEditUpBias = 0.35

// NormalEditMix selects how the new normals combine with the existing ones before the factor blend.
type NormalEditMix string

const (
	NormalEditCopy     NormalEditMix = "copy"
	NormalEditAdd      NormalEditMix = "add"
	NormalEditSubtract NormalEditMix = "subtract"
	NormalEditMultiply NormalEditMix = "multiply"
)

// ParseNormalEditMode validates a Normal Edit mode name; "" is radial.
func ParseNormalEditMode(s string) (NormalEditMode, error) {
	switch m := NormalEditMode(strings.ToLower(strings.TrimSpace(s))); m {
	case "":
		return NormalEditRadial, nil
	case NormalEditRadial, NormalEditDirectional, NormalEditHemisphere:
		return m, nil
	}
	return "", fmt.Errorf("unknown mode %q (want radial, directional or hemisphere)", s)
}

// ParseNormalEditMix validates a Normal Edit mix mode name; "" is copy.
func ParseNormalEditMix(s string) (NormalEditMix, error) {
	switch m := NormalEditMix(strings.ToLower(strings.TrimSpace(s))); m {
	case "":
		return NormalEditCopy, nil
	case NormalEditCopy, NormalEditAdd, NormalEditSubtract, NormalEditMultiply:
		return m, nil
	}
	return "", fmt.Errorf("unknown mix mode %q (want copy, add, subtract or multiply)", s)
}

// NormalEditOptions configures NormalEditBuilt. Points and offsets follow Blender: Center and the target's origin are world space and are carried into each object's own space, Offset and Size are in that space.
type NormalEditOptions struct {
	Mode NormalEditMode
	// TargetNode's origin is the radial center or the directional target; its own drawables are left alone.
	TargetNode *scene3d.Node
	// Center is a world-space point used as TargetNode's origin would be.
	Center *[3]float64
	// CenterBounds centres on the visible meshes' world bounding box instead of Center, on its bottom centre in hemisphere mode; hemisphere mode without TargetNode or Center always does.
	CenterBounds bool
	// UpBias is the world +Y bias hemisphere mode adds to each direction before normalizing it.
	UpBias float64
	// Offset moves the radial center from the object origin when there is no target, and is the point parallel directional normals start from.
	Offset [3]float64
	// Size is the radial ellipsoid's half extents; nil takes half of each object's bounding box without a target node or center and a sphere with one, as Blender does.
	Size *[3]float64
	// Parallel makes every directional normal the same: the direction from Offset to the target.
	Parallel bool
	Mix      NormalEditMix
	// MixFactor in [0, 1] blends from the existing normal (0) to the mixed one (1).
	MixFactor float64
	// MixLimitDeg in [0, 180] caps the angle between the existing and the final normal; 180 does not cap.
	MixLimitDeg float64
	// Weights scales MixFactor per vertex of each part; parts missing from a non-nil map get weight 0, a nil map weighs every vertex 1.
	Weights       map[*scenemodel.Part][]float64
	InvertWeights bool
	// LockPolygons keeps the triangles' winding and instead flips each normal that faces away from its vertex's faces; otherwise, as in Blender, a triangle whose new normals face away from it is flipped.
	LockPolygons bool
}

// NormalEditReport summarizes a NormalEditBuilt run.
type NormalEditReport struct {
	Mode              string  `json:"mode"`
	Mix               string  `json:"mix"`
	MixFactor         float64 `json:"mixFactor"`
	MixLimitDeg       float64 `json:"mixLimitDeg"`
	Objects           int     `json:"objects"`
	Parts             int     `json:"parts"`
	VerticesTotal     int     `json:"verticesTotal"`
	VerticesEdited    int     `json:"verticesEdited"`
	FacesFlipped      int     `json:"facesFlipped,omitempty"`
	NormalsFlipped    int     `json:"normalsFlipped,omitempty"`
	MeanAngleDeltaDeg float64 `json:"meanAngleDeltaDeg"`
	MaxAngleDeltaDeg  float64 `json:"maxAngleDeltaDeg"`
}

func (o *NormalEditOptions) Validate() error {
	mode, err := ParseNormalEditMode(string(o.Mode))
	if err != nil {
		return err
	}
	o.Mode = mode
	mix, err := ParseNormalEditMix(string(o.Mix))
	if err != nil {
		return err
	}
	o.Mix = mix
	if !finite(o.MixFactor) || o.MixFactor < 0 || o.MixFactor > 1 {
		return fmt.Errorf("mix factor must be in [0, 1], got %v", o.MixFactor)
	}
	if !finite(o.MixLimitDeg) || o.MixLimitDeg < 0 || o.MixLimitDeg > 180 {
		return fmt.Errorf("mix limit must be in [0, 180] degrees, got %v", o.MixLimitDeg)
	}
	if (o.TargetNode != nil && o.Center != nil) || (o.CenterBounds && (o.TargetNode != nil || o.Center != nil)) {
		return errors.New("a target node, a center and the bounds center are exclusive")
	}
	if !finite(o.UpBias) {
		return fmt.Errorf("up bias must be finite, got %v", o.UpBias)
	}
	if o.UpBias != 0 && o.Mode != NormalEditHemisphere {
		return errors.New("an up bias needs hemisphere mode")
	}
	if o.Mode == NormalEditDirectional && o.TargetNode == nil && o.Center == nil && !o.CenterBounds {
		return errors.New("directional mode needs a target node or a center")
	}
	vecs := [][3]float64{o.Offset}
	if o.Center != nil {
		vecs = append(vecs, *o.Center)
	}
	for _, v := range vecs {
		if !finite(v[0]) || !finite(v[1]) || !finite(v[2]) {
			return fmt.Errorf("point %v must be finite", v)
		}
	}
	if o.Size != nil {
		for _, s := range o.Size {
			if !finite(s) || s <= 0 {
				return fmt.Errorf("size %v must be positive on every axis", *o.Size)
			}
		}
	}
	return nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// NormalEditBuilt runs Blender's Normal Edit modifier on every visible drawable of b in place, each drawable as one Blender object in its node's own space, and writes the result as custom vertex normals. Tangents are regenerated for edited parts so normal maps follow.
func NormalEditBuilt(b *scenemodel.Built, o NormalEditOptions) (NormalEditReport, error) {
	if b == nil {
		return NormalEditReport{}, errors.New("normaledit: nil scene")
	}
	if err := o.Validate(); err != nil {
		return NormalEditReport{}, fmt.Errorf("normaledit: %w", err)
	}
	rep := NormalEditReport{Mode: string(o.Mode), Mix: string(o.Mix), MixFactor: o.MixFactor, MixLimitDeg: o.MixLimitDeg}

	var world [3]float64
	hasPoint := false
	switch {
	case o.TargetNode != nil:
		w := o.TargetNode.WorldMatrix().TransformPoint(math3d.Vec3{})
		world, hasPoint = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}, true
	case o.Center != nil:
		world, hasPoint = *o.Center, true
	case o.CenterBounds || o.Mode == NormalEditHemisphere:
		bMin, bMax, ok := nxferBuiltWorldBounds(b)
		if !ok {
			return rep, errors.New("normaledit: no visible part has vertices")
		}
		world, hasPoint = [3]float64{0.5 * (bMin[0] + bMax[0]), 0.5 * (bMin[1] + bMax[1]), 0.5 * (bMin[2] + bMax[2])}, true
		if o.Mode == NormalEditHemisphere {
			world[1] = bMin[1]
		}
	}

	limit := o.MixLimitDeg * math.Pi / 180
	// Edited parts get fresh mesh ids so instances sharing the original geometry keep it, and drop LODs whose normals would disagree.
	nextID := uint32(1)
	for _, d := range b.Drawables {
		if d != nil {
			for pi := range d.Parts {
				nextID = max(nextID, d.Parts[pi].MeshID+1)
			}
		}
	}
	var sumAngle float64
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nxferNodeVisible(d.Node) || nedUnder(d.Node, o.TargetNode) {
			continue
		}
		var parts []*scenemodel.Part
		for pi := range d.Parts {
			if len(d.Parts[pi].Mesh.Positions) > 0 {
				parts = append(parts, &d.Parts[pi])
			}
		}
		if len(parts) == 0 {
			continue
		}
		rep.Objects++

		// The target point in the object's own space.
		point := o.Offset
		if hasPoint {
			inv, ok := d.Node.WorldMatrix().Inverse()
			if !ok {
				return rep, fmt.Errorf("normaledit: object %q has a singular transform", d.Node.Name)
			}
			p := inv.TransformPoint(math3d.Vec3{X: float32(world[0]), Y: float32(world[1]), Z: float32(world[2])})
			point = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		}
		var size [3]float64
		if o.Mode == NormalEditRadial {
			size = nedSize(parts, o.Size, hasPoint)
		}
		var parallel [3]float64
		if o.Mode == NormalEditDirectional && o.Parallel {
			parallel = nxferSub3(point, o.Offset)
		}

		for _, p := range parts {
			rep.Parts++
			st := nedApplyPart(p, o, point, size, parallel, limit, d.Node.WorldMatrix().Mat3())
			if st.edited > 0 {
				p.MeshID, p.LODs = nextID, nil
				nextID++
			}
			rep.VerticesTotal += st.total
			rep.VerticesEdited += st.edited
			rep.FacesFlipped += st.facesFlipped
			rep.NormalsFlipped += st.normalsFlipped
			sumAngle += st.sumAngle
			rep.MaxAngleDeltaDeg = max(rep.MaxAngleDeltaDeg, st.maxAngle)
		}
	}
	if rep.Parts == 0 {
		return rep, errors.New("normaledit: no visible part has vertices")
	}
	if rep.VerticesEdited > 0 {
		rep.MeanAngleDeltaDeg = sumAngle / float64(rep.VerticesEdited)
	}
	return rep, nil
}

// nedUnder reports whether n is anc or one of its descendants.
func nedUnder(n, anc *scene3d.Node) bool {
	if anc == nil {
		return false
	}
	for ; n != nil; n = n.Parent() {
		if n == anc {
			return true
		}
	}
	return false
}

// nedSize returns the radial ellipsoid's half extents: explicit; a unit sphere when the center is a target point, since Blender's radial normals then point straight away from the target; or half the object's bounding box, a flat axis taking the largest other half extent (1 for a point).
func nedSize(parts []*scenemodel.Part, explicit *[3]float64, target bool) [3]float64 {
	if explicit != nil {
		return *explicit
	}
	if target {
		return [3]float64{1, 1, 1}
	}
	bMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	bMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range parts {
		for _, v := range p.Mesh.Positions {
			c := [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			for a := range 3 {
				bMin[a] = min(bMin[a], c[a])
				bMax[a] = max(bMax[a], c[a])
			}
		}
	}
	var size [3]float64
	largest := 0.0
	for a := range 3 {
		size[a] = 0.5 * (bMax[a] - bMin[a])
		largest = max(largest, size[a])
	}
	if largest <= 1e-12 {
		largest = 1
	}
	for a := range 3 {
		if size[a] <= 1e-12 {
			size[a] = largest
		}
	}
	return size
}

// NormalEditRadialNormal is the radial mode's normal at local position p: the gradient of the ellipsoid with half extents size centred on center, (d.x/sx², d.y/sy², d.z/sz²) normalized for d = p - center. A vertex on the center keeps fallback.
func NormalEditRadialNormal(p, center, size, fallback [3]float64) [3]float64 {
	d := nxferSub3(p, center)
	return nxferNorm3([3]float64{d[0] / (size[0] * size[0]), d[1] / (size[1] * size[1]), d[2] / (size[2] * size[2])}, fallback)
}

// nedHemisphereNormal is the hemisphere mode's normal at local position p: the world direction from center to p with its downward part dropped and upBias added to its Y, carried back into local space as a normal is and normalized. A zero direction keeps fallback.
func nedHemisphereNormal(p, center [3]float64, upBias float64, toWorld math3d.Mat3, fallback [3]float64) [3]float64 {
	d := nxferSub3(p, center)
	w := toWorld.MulVec3(math3d.Vec3{X: float32(d[0]), Y: float32(d[1]), Z: float32(d[2])})
	dir := [3]float64{float64(w.X), math.Max(float64(w.Y), 0) + upBias, float64(w.Z)}
	// A normal's world direction is the inverse transpose of the local one, so the local normal is the transpose times the world direction.
	l := toWorld.Transpose().MulVec3(math3d.Vec3{X: float32(dir[0]), Y: float32(dir[1]), Z: float32(dir[2])})
	return nxferNorm3([3]float64{float64(l.X), float64(l.Y), float64(l.Z)}, fallback)
}

// NormalEditMixNormal combines the existing unit normal old with the generated unit normal neu and turns old toward the result, as the Normal Edit modifier's Mix Mode, Mix Factor and Max Angle settings describe. Copy takes neu, add old+neu, subtract neu-old and multiply their per-axis product; the combination is normalized, a zero one leaving old as it is. The final normal lies on the great circle from old to the combination, fac of the way along it (spherical interpolation, which matches Blender's observed output), and never more than limit radians from old.
func NormalEditMixNormal(mix NormalEditMix, old, neu [3]float64, fac, limit float64) [3]float64 {
	if fac <= 0 {
		return old
	}
	var m [3]float64
	switch mix {
	case NormalEditAdd:
		m = [3]float64{old[0] + neu[0], old[1] + neu[1], old[2] + neu[2]}
	case NormalEditSubtract:
		m = nxferSub3(neu, old)
	case NormalEditMultiply:
		m = [3]float64{old[0] * neu[0], old[1] * neu[1], old[2] * neu[2]}
	default:
		m = neu
	}
	m = nxferNorm3(m, old)

	// The turn happens in the plane of old and m: split m into its part along old and the unit direction across it.
	cosA := nxferDot3(old, m)
	across := [3]float64{m[0] - cosA*old[0], m[1] - cosA*old[1], m[2] - cosA*old[2]}
	sinA := math.Sqrt(nxferDot3(across, across))
	angle := math.Atan2(sinA, cosA)
	turn := min(angle*fac, limit)
	if turn >= angle {
		return m
	}
	var dir [3]float64
	if sinA > 1e-12 {
		dir = [3]float64{across[0] / sinA, across[1] / sinA, across[2] / sinA}
	} else {
		// m is opposite old, so every direction across old is as short a way round; take a fixed one.
		dir = nedPerpendicular(old)
	}
	s, c := math.Sincos(turn)
	return nxferNorm3([3]float64{old[0]*c + dir[0]*s, old[1]*c + dir[1]*s, old[2]*c + dir[2]*s}, old)
}

// nedPerpendicular returns a unit vector at right angles to the unit vector v, crossing it with the world axis it is least aligned with.
func nedPerpendicular(v [3]float64) [3]float64 {
	k := 0
	for a := 1; a < 3; a++ {
		if math.Abs(v[a]) < math.Abs(v[k]) {
			k = a
		}
	}
	var axis [3]float64
	axis[k] = 1
	return nxferNorm3(nxferCross3(v, axis), [3]float64{0, 0, 1})
}

type nedStats struct {
	total, edited                int
	facesFlipped, normalsFlipped int
	sumAngle, maxAngle           float64
}

// nedApplyPart edits part p's normals in its object's space; toWorld turns directions of that space into world space, for hemisphere mode's world up.
func nedApplyPart(p *scenemodel.Part, o NormalEditOptions, point, size, parallel [3]float64, limit float64, toWorld math3d.Mat3) nedStats {
	m := &p.Mesh
	n := len(m.Positions)
	st := nedStats{total: n}
	pos := make([][3]float64, n)
	for i, v := range m.Positions {
		pos[i] = [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
	}
	old := nxferComputeWorldNormals(m, pos, math3d.Mat4Identity().Mat3(), false)

	var weights []float64
	if o.Weights != nil {
		weights = o.Weights[p]
	}
	facs := make([]float64, n)
	for i := range n {
		w := 1.0
		if o.Weights != nil {
			w = 0
			if i < len(weights) {
				w = nxferClamp(weights[i], 0, 1)
			}
		}
		if o.InvertWeights {
			w = 1 - w
		}
		facs[i] = w * o.MixFactor
	}

	final := make([][3]float64, n)
	for i := range n {
		if facs[i] <= 0 {
			final[i] = old[i]
			continue
		}
		var neu [3]float64
		switch {
		case o.Mode == NormalEditRadial:
			neu = NormalEditRadialNormal(pos[i], point, size, old[i])
		case o.Mode == NormalEditHemisphere:
			neu = nedHemisphereNormal(pos[i], point, o.UpBias, toWorld, old[i])
		case o.Parallel:
			neu = nxferNorm3(parallel, old[i])
		default:
			neu = nxferNorm3(nxferSub3(point, pos[i]), old[i])
		}
		final[i] = NormalEditMixNormal(o.Mix, old[i], neu, facs[i], limit)
		st.edited++
	}
	if st.edited == 0 {
		return st
	}

	if o.LockPolygons {
		// Flip normals that face away from their vertex's faces, keeping the winding.
		faceSum := make([][3]float64, n)
		nxferForEachTri(m, func(i0, i1, i2 int) {
			fn := nxferCross3(nxferSub3(pos[i1], pos[i0]), nxferSub3(pos[i2], pos[i0]))
			for _, v := range [3]int{i0, i1, i2} {
				faceSum[v] = [3]float64{faceSum[v][0] + fn[0], faceSum[v][1] + fn[1], faceSum[v][2] + fn[2]}
			}
		})
		for i := range n {
			if facs[i] > 0 && nxferDot3(final[i], faceSum[i]) < 0 {
				final[i] = [3]float64{-final[i][0], -final[i][1], -final[i][2]}
				st.normalsFlipped++
			}
		}
	} else {
		st.facesFlipped = nedFlipFaces(m, pos, final)
	}

	normals := make([]math3d.Vec3, n)
	for i := range n {
		if facs[i] <= 0 && len(m.Normals) == n {
			normals[i] = m.Normals[i]
			continue
		}
		normals[i] = math3d.Vec3{X: float32(final[i][0]), Y: float32(final[i][1]), Z: float32(final[i][2])}
		if facs[i] > 0 {
			a := nxferAngleDeg(old[i], final[i])
			st.sumAngle += a
			st.maxAngle = max(st.maxAngle, a)
		}
	}
	m.Normals = normals
	nxferRefreshTangents(m)
	return st
}

// nedFlipFaces reverses the winding of every triangle whose new vertex normals sum to a direction facing away from it, as Blender's Normal Edit does without Lock Polygon Normals, and returns how many it flipped.
func nedFlipFaces(m *render3d.Mesh, pos, normals [][3]float64) int {
	flip := func(i0, i1, i2 int) bool {
		fn := nxferCross3(nxferSub3(pos[i1], pos[i0]), nxferSub3(pos[i2], pos[i0]))
		sum := [3]float64{
			normals[i0][0] + normals[i1][0] + normals[i2][0],
			normals[i0][1] + normals[i1][1] + normals[i2][1],
			normals[i0][2] + normals[i1][2] + normals[i2][2],
		}
		return nxferDot3(fn, sum) < 0
	}
	n := len(m.Positions)
	flipped := 0
	if len(m.Indices) < 3 {
		for i := 0; i+2 < n; i += 3 {
			if flip(i, i+1, i+2) {
				flipped++
			}
		}
		if flipped == 0 {
			return 0
		}
		// A non-indexed mesh gets indices so a triangle can be flipped without moving its vertices.
		idx := make([]uint32, 0, n-n%3)
		for i := 0; i+2 < n; i += 3 {
			if flip(i, i+1, i+2) {
				idx = append(idx, uint32(i), uint32(i+2), uint32(i+1))
			} else {
				idx = append(idx, uint32(i), uint32(i+1), uint32(i+2))
			}
		}
		m.Indices = idx
		return flipped
	}
	// The index buffer may be shared with another instance of the mesh, so flips go to a copy.
	var idx []uint32
	for t := 0; t+2 < len(m.Indices); t += 3 {
		i0, i1, i2 := int(m.Indices[t]), int(m.Indices[t+1]), int(m.Indices[t+2])
		if i0 >= n || i1 >= n || i2 >= n {
			continue
		}
		if flip(i0, i1, i2) {
			if idx == nil {
				idx = append([]uint32(nil), m.Indices...)
			}
			idx[t+1], idx[t+2] = idx[t+2], idx[t+1]
			flipped++
		}
	}
	if idx != nil {
		m.Indices = idx
	}
	return flipped
}
