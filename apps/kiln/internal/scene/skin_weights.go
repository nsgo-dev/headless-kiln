package scene

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// TransferWeightsOptions configures TransferSkinWeights.
type TransferWeightsOptions struct {
	// MaxDistance, when > 0, sets the surface distance in metres beyond which
	// transfer blends toward k-nearest source vertices with inverse-distance falloff.
	MaxDistance float64
	// KNearest is the number of nearest source vertices used for fallback
	// interpolation when a target vertex lies far from the source surface or the
	// source has no triangles; <= 0 defaults to 4.
	KNearest int
	// Mapping picks how a target vertex finds its source weights; empty means SkinMapNearestFace.
	Mapping SkinMapping
	// Cutoff, when > 0, leaves a target vertex whose match lies farther than this many metres unmatched, as Blender's Max Distance does. Every vertex of a skinned primitive needs a binding, so an unmatched vertex keeps the target's own weights on the joints the source skeleton shares by name, or else takes the k-nearest source vertices' weights.
	Cutoff float64
	// Keep is the share of the target's own weights, on the joints the source shares by name, that a matched vertex keeps: 1 minus Blender's mix factor under Mix Mode Replace. 0 replaces them, and a target without a skin takes the source's weights whatever Keep is.
	Keep float64
	// Smooth runs this many Laplacian passes of SmoothSkinWeights (at factor 0.5) over each target part's own topology before its vertices are bound, evening out the seams where the lookup jumps between source faces.
	Smooth int
}

// SkinMapping is how TransferSkinWeights finds a target vertex's source weights, after Blender Data Transfer's vertex mapping modes.
type SkinMapping string

const (
	// SkinMapNearestFace blends the weights of the nearest source face's corners by the barycentric coordinates of the closest point on it (Blender's Nearest Face Interpolated).
	SkinMapNearestFace SkinMapping = "nearest-face-interpolated"
	// SkinMapNearest copies the weights of the nearest source vertex (Blender's Nearest).
	SkinMapNearest SkinMapping = "nearest"
	// SkinMapProjected casts a ray both ways along the target vertex's normal and blends the corner weights of the source face it meets nearest (Blender's Projected Face Interpolated); a vertex without a normal or a hit is unmatched.
	SkinMapProjected SkinMapping = "projected"
)

// ParseSkinMapping parses a SkinMapping name; the empty string is SkinMapNearestFace.
func ParseSkinMapping(s string) (SkinMapping, error) {
	switch m := SkinMapping(strings.ToLower(strings.TrimSpace(s))); m {
	case "", SkinMapNearestFace:
		return SkinMapNearestFace, nil
	case SkinMapNearest, SkinMapProjected:
		return m, nil
	}
	return "", fmt.Errorf("unknown vertex mapping %q (want nearest, nearest-face-interpolated or projected)", s)
}

// SkinWeightReport summarizes what one or more skin weight operations changed.
type SkinWeightReport struct {
	Transferred      int `json:"transferred,omitempty"`
	FallbackVertices int `json:"fallbackVertices,omitempty"`
	Smoothed         int `json:"smoothed,omitempty"`
	SmoothIterations int `json:"smoothIterations,omitempty"`
	Mirrored         int `json:"mirrored,omitempty"`
	MirroredBones    int `json:"mirroredBones,omitempty"`
	Cleaned          int `json:"cleaned,omitempty"`
	Limited          int `json:"limited,omitempty"`
	Normalized       int `json:"normalized,omitempty"`
	// Levelled counts the influences Levels changed.
	Levelled int `json:"levelled,omitempty"`
	// LockConflicts counts the vertices whose locked bones could not keep their weights, since they summed past 1 or nothing unlocked was left to take up the rest; their weights all scaled together.
	LockConflicts int `json:"lockConflicts,omitempty"`
	Vertices      int `json:"vertices,omitempty"`
	MaxInfluences int `json:"maxInfluences,omitempty"`
	// Unmatched counts the transferred vertices TransferWeightsOptions.Cutoff or a missed projection left without a source match.
	Unmatched int `json:"unmatched,omitempty"`
	// MaxDistance is the farthest any matched vertex lay from its source match, in metres.
	MaxDistance float64 `json:"maxDistance,omitempty"`
	// MirrorExact, MirrorNearest and MirrorMissing count the target vertices mirroring copied from the source vertex at their mirrored position, interpolated from the nearest point of the source surface, or left as they were for want of any source; MirrorCentre counts the centre-line vertices it made symmetric.
	MirrorExact   int `json:"mirrorExact,omitempty"`
	MirrorNearest int `json:"mirrorNearest,omitempty"`
	MirrorMissing int `json:"mirrorMissing,omitempty"`
	MirrorCentre  int `json:"mirrorCentre,omitempty"`
	// NoMirror lists the first target vertices with no exact mirror.
	NoMirror []MirrorVertex `json:"noMirror,omitempty"`
}

// Merge combines another SkinWeightReport into r, keeping the latest vertex and max-influence counts.
func (r *SkinWeightReport) Merge(o SkinWeightReport) {
	r.Transferred += o.Transferred
	r.FallbackVertices += o.FallbackVertices
	r.Smoothed += o.Smoothed
	if o.SmoothIterations > 0 {
		r.SmoothIterations = o.SmoothIterations
	}
	r.Mirrored += o.Mirrored
	if o.MirroredBones > 0 {
		r.MirroredBones = o.MirroredBones
	}
	r.MirrorExact += o.MirrorExact
	r.MirrorNearest += o.MirrorNearest
	r.MirrorMissing += o.MirrorMissing
	r.MirrorCentre += o.MirrorCentre
	r.NoMirror = append(r.NoMirror, o.NoMirror[:min(len(o.NoMirror), max(0, mirrorNoMirrorCap-len(r.NoMirror)))]...)
	r.Cleaned += o.Cleaned
	r.Limited += o.Limited
	r.Normalized += o.Normalized
	r.Levelled += o.Levelled
	r.LockConflicts += o.LockConflicts
	r.Unmatched += o.Unmatched
	r.MaxDistance = max(r.MaxDistance, o.MaxDistance)
	if o.Vertices > 0 {
		r.Vertices = o.Vertices
	}
	if o.MaxInfluences > 0 {
		r.MaxInfluences = o.MaxInfluences
	}
}

// HasSkin reports whether b has at least one visible drawable with a skinned part.
func HasSkin(b *scenemodel.Built) bool {
	if b == nil {
		return false
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			if partSkinned(d, &d.Parts[pi]) && skinLengthsMatch(&d.Parts[pi]) {
				return true
			}
		}
	}
	return false
}

// SkinBonesSummary returns the bones of the primary skin in b (whether glTF or envelope),
// with each bone's rest head, tail, parent name, and weighted vertex count.
func SkinBonesSummary(b *scenemodel.Built) []AutoRigBone {
	if b == nil {
		return nil
	}
	var sk *scenemodel.Skin
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) || d.Skin == nil {
			continue
		}
		sk = d.Skin
		break
	}
	if sk == nil && len(b.Skins) > 0 {
		sk = b.Skins[0]
	}
	if sk == nil || len(sk.Joints) == 0 {
		return nil
	}
	in := make(map[*scene3d.Node]bool, len(sk.Joints))
	for _, j := range sk.Joints {
		if j != nil {
			in[j] = true
		}
	}
	vertCounts := make([]int, len(sk.Joints))
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) || d.Skin != sk {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !partSkinned(d, p) || !skinLengthsMatch(p) {
				continue
			}
			for v := range p.Mesh.Positions {
				for _, e := range unpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v]) {
					if int(e.joint) < len(vertCounts) {
						vertCounts[e.joint]++
					}
				}
			}
		}
	}
	out := make([]AutoRigBone, 0, len(sk.Joints))
	for i, j := range sk.Joints {
		if j == nil {
			continue
		}
		head := j.WorldMatrix().TransformPoint(math3d.Vec3{})
		tail := head
		found := false
		for _, c := range j.Children() {
			if in[c] {
				tail, found = c.WorldMatrix().TransformPoint(math3d.Vec3{}), true
				break
			}
		}
		if !found {
			tail = head.Add(math3d.Vec3{Y: 0.05})
		}
		bn := AutoRigBone{
			Name:     j.Name,
			Head:     vec(head),
			Tail:     vec(tail),
			Vertices: vertCounts[i],
		}
		if p := j.Parent(); p != nil && in[p] {
			bn.Parent = p.Name
		}
		out = append(out, bn)
	}
	return out
}

// jointWeight is one (joint, weight) influence in double precision.
type jointWeight struct {
	joint  uint16
	weight float64
}

// unpackInfluences extracts positive finite influences from a vertex's 4-slot skin entry, merging duplicates and sorting deterministically by weight descending then joint ascending.
func unpackInfluences(j4 [4]uint16, w4 math3d.Vec4) []jointWeight {
	ws := [4]float64{float64(w4.X), float64(w4.Y), float64(w4.Z), float64(w4.W)}
	out := make([]jointWeight, 0, 4)
	for k := range 4 {
		w := ws[k]
		if math.IsNaN(w) || math.IsInf(w, 0) || w <= 0 {
			continue
		}
		j := j4[k]
		merged := false
		for i := range out {
			if out[i].joint == j {
				out[i].weight += w
				merged = true
				break
			}
		}
		if !merged {
			out = append(out, jointWeight{joint: j, weight: w})
		}
	}
	sortJointWeights(out)
	return out
}

func sortJointWeights(entries []jointWeight) {
	slices.SortFunc(entries, func(a, b jointWeight) int {
		if a.weight > b.weight {
			return -1
		}
		if a.weight < b.weight {
			return 1
		}
		return cmp.Compare(a.joint, b.joint)
	})
}

// mergeJointWeights merges duplicate joint entries, drops non-positive/non-finite weights, and sorts deterministically.
func mergeJointWeights(entries []jointWeight) []jointWeight {
	out := make([]jointWeight, 0, len(entries))
	for _, e := range entries {
		if math.IsNaN(e.weight) || math.IsInf(e.weight, 0) || e.weight <= 0 {
			continue
		}
		merged := false
		for i := range out {
			if out[i].joint == e.joint {
				out[i].weight += e.weight
				merged = true
				break
			}
		}
		if !merged {
			out = append(out, e)
		}
	}
	sortJointWeights(out)
	return out
}

// packInfluences keeps the top min(limit, 4) influences, normalizes them so the float32 weights sum strictly to 1.0, and returns the packed 4-slot joint/weight arrays plus the number of nonzero influences.
// If entries has no positive weight, it binds wholly to fallbackJoint with weight 1.0.
func packInfluences(entries []jointWeight, limit int, fallbackJoint uint16) ([4]uint16, math3d.Vec4, int) {
	if limit <= 0 || limit > 4 {
		limit = 4
	}
	merged := mergeJointWeights(entries)
	if len(merged) == 0 {
		return [4]uint16{fallbackJoint, 0, 0, 0}, math3d.Vec4{X: 1}, 1
	}
	if len(merged) > limit {
		merged = merged[:limit]
	}
	sum := 0.0
	for _, e := range merged {
		sum += e.weight
	}
	if sum <= 0 || math.IsNaN(sum) || math.IsInf(sum, 0) {
		return [4]uint16{fallbackJoint, 0, 0, 0}, math3d.Vec4{X: 1}, 1
	}
	var j4 [4]uint16
	var w4 [4]float32
	n := 0
	var sum32 float32
	for _, e := range merged {
		wf := float32(e.weight / sum)
		if wf <= 0 {
			continue
		}
		j4[n] = e.joint
		w4[n] = wf
		sum32 += wf
		n++
	}
	if n == 0 {
		return [4]uint16{fallbackJoint, 0, 0, 0}, math3d.Vec4{X: 1}, 1
	}
	// Adjust the dominant slot so the float32 sum is strictly 1.0.
	if diff := float32(1) - sum32; diff != 0 {
		w4[0] += diff
	}
	return j4, math3d.Vec4{X: w4[0], Y: w4[1], Z: w4[2], W: w4[3]}, n
}

func fallbackJointFor(j4 [4]uint16, jointCount int) uint16 {
	if jointCount > 0 && int(j4[0]) < jointCount {
		return j4[0]
	}
	return 0
}

// collectSkinnedParts returns all visible skinned parts of b.
func collectSkinnedParts(b *scenemodel.Built) ([]*scenemodel.Drawable, []*scenemodel.Part, error) {
	if b == nil {
		return nil, nil, errors.New("skin weights: nil scene")
	}
	var ds []*scenemodel.Drawable
	var ps []*scenemodel.Part
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !partSkinned(d, p) || !skinLengthsMatch(p) {
				continue
			}
			ds = append(ds, d)
			ps = append(ps, p)
		}
	}
	if len(ps) == 0 {
		return nil, nil, errors.New("skin weights: model has no skinned parts")
	}
	return ds, ps, nil
}

// LimitSkinWeights keeps the top maxInfluences bone influences per vertex (1..4) and renormalizes the remaining weights to sum to 1.0.
func LimitSkinWeights(b *scenemodel.Built, maxInfluences int) (SkinWeightReport, error) {
	return LimitSkinWeightsLocked(b, maxInfluences, nil)
}

// LimitSkinWeightsLocked is LimitSkinWeights keeping the bones in locked as Blender's vertex group locks do: their influences take the kept slots first and keep their weights, the rest sharing what is left.
func LimitSkinWeightsLocked(b *scenemodel.Built, maxInfluences int, locked []string) (SkinWeightReport, error) {
	var rep SkinWeightReport
	if maxInfluences < 1 || maxInfluences > 4 {
		return rep, fmt.Errorf("limit weights: max influences must be 1 to 4, got %d", maxInfluences)
	}
	ds, ps, err := collectSkinnedParts(b)
	if err != nil {
		return rep, err
	}
	masks, err := jointMask(ds, locked, "lock weights")
	if err != nil {
		return rep, err
	}
	for i, p := range ps {
		jointCount := len(ds[i].Skin.Joints)
		isLocked := maskFunc(masks[i])
		for v := range p.Mesh.Positions {
			infl := unpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v])
			if len(infl) > maxInfluences {
				rep.Limited += len(infl) - maxInfluences
			}
			fb := fallbackJointFor(p.Skin.Joints[v], jointCount)
			j4, w4, n := packSettled(infl, maxInfluences, isLocked, nil, fb, &rep)
			p.Skin.Joints[v] = j4
			p.Skin.Weights[v] = w4
			rep.Vertices++
			rep.MaxInfluences = max(rep.MaxInfluences, n)
		}
	}
	return rep, nil
}

// CleanSkinWeights drops influences strictly below threshold while always preserving the single strongest influence per vertex, then renormalizes to sum to 1.0.
func CleanSkinWeights(b *scenemodel.Built, threshold float64) (SkinWeightReport, error) {
	return CleanSkinWeightsLocked(b, threshold, nil)
}

// CleanSkinWeightsLocked is CleanSkinWeights leaving the bones in locked alone, as Blender's Clean skips locked groups: their influences are never dropped and keep their weights when the vertex is renormalized.
func CleanSkinWeightsLocked(b *scenemodel.Built, threshold float64, locked []string) (SkinWeightReport, error) {
	var rep SkinWeightReport
	if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 || threshold > 1 {
		return rep, fmt.Errorf("clean weights: threshold must be in [0, 1], got %g", threshold)
	}
	ds, ps, err := collectSkinnedParts(b)
	if err != nil {
		return rep, err
	}
	masks, err := jointMask(ds, locked, "lock weights")
	if err != nil {
		return rep, err
	}
	for i, p := range ps {
		jointCount := len(ds[i].Skin.Joints)
		isLocked := maskFunc(masks[i])
		for v := range p.Mesh.Positions {
			infl := unpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v])
			kept := infl[:0]
			for k, e := range infl {
				if k == 0 || e.weight >= threshold || (isLocked != nil && isLocked(e.joint)) {
					kept = append(kept, e)
				} else {
					rep.Cleaned++
				}
			}
			fb := fallbackJointFor(p.Skin.Joints[v], jointCount)
			j4, w4, n := packSettled(kept, 4, isLocked, nil, fb, &rep)
			p.Skin.Joints[v] = j4
			p.Skin.Weights[v] = w4
			rep.Vertices++
			rep.MaxInfluences = max(rep.MaxInfluences, n)
		}
	}
	return rep, nil
}

// NormalizeSkinWeights ensures every skinned vertex's weights sum strictly to 1.0, assigning zero-weight vertices to joint 0 with weight 1.0.
func NormalizeSkinWeights(b *scenemodel.Built) (SkinWeightReport, error) {
	return NormalizeSkinWeightsLocked(b, nil)
}

// NormalizeSkinWeightsLocked is Blender's Normalize All with locked groups: the bones in locked keep their weights and the other influences of each vertex scale to share 1 minus the locked total. A vertex whose locks cannot be kept scales all its influences and counts in LockConflicts.
func NormalizeSkinWeightsLocked(b *scenemodel.Built, locked []string) (SkinWeightReport, error) {
	var rep SkinWeightReport
	ds, ps, err := collectSkinnedParts(b)
	if err != nil {
		return rep, err
	}
	masks, err := jointMask(ds, locked, "lock weights")
	if err != nil {
		return rep, err
	}
	for i, p := range ps {
		jointCount := len(ds[i].Skin.Joints)
		isLocked := maskFunc(masks[i])
		for v := range p.Mesh.Positions {
			infl := unpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v])
			fb := fallbackJointFor(p.Skin.Joints[v], jointCount)
			j4, w4, n := packSettled(infl, 4, isLocked, nil, fb, &rep)
			p.Skin.Joints[v] = j4
			p.Skin.Weights[v] = w4
			rep.Normalized++
			rep.Vertices++
			rep.MaxInfluences = max(rep.MaxInfluences, n)
		}
	}
	return rep, nil
}

// weldKey quantizes a 3D position to 1e-5 m so UV/normal seam split vertices share a welded smoothing group.
type weldKey [3]int64

func makeWeldKey(p math3d.Vec3) weldKey {
	const scale = 1e5
	return weldKey{
		int64(math.Round(float64(p.X) * scale)),
		int64(math.Round(float64(p.Y) * scale)),
		int64(math.Round(float64(p.Z) * scale)),
	}
}

// SmoothSkinWeights runs iterative Laplacian smoothing of skin weights across mesh vertex neighbors (welding coincident seam vertices), using a sparse weight map per vertex during iterations and then packing the top 4 influences normalized to 1.0.
func SmoothSkinWeights(b *scenemodel.Built, iterations int, factor float64) (SkinWeightReport, error) {
	return SmoothSkinWeightsLocked(b, iterations, factor, nil)
}

// SmoothSkinWeightsLocked is SmoothSkinWeights holding the bones in locked fixed, as Blender's Smooth respects vertex group locks: each vertex keeps its locked weights and smooths only how the rest is shared among the unlocked bones.
func SmoothSkinWeightsLocked(b *scenemodel.Built, iterations int, factor float64, locked []string) (SkinWeightReport, error) {
	var rep SkinWeightReport
	if iterations < 0 {
		return rep, fmt.Errorf("smooth weights: iterations must be >= 0, got %d", iterations)
	}
	if math.IsNaN(factor) || math.IsInf(factor, 0) || factor < 0 || factor > 1 {
		return rep, fmt.Errorf("smooth weights: factor must be in [0, 1], got %g", factor)
	}
	ds, ps, err := collectSkinnedParts(b)
	if err != nil {
		return rep, err
	}
	masks, err := jointMask(ds, locked, "lock weights")
	if err != nil {
		return rep, err
	}
	rep.SmoothIterations = iterations
	for pi, p := range ps {
		nVerts := len(p.Mesh.Positions)
		if nVerts == 0 {
			continue
		}
		jointCount := len(ds[pi].Skin.Joints)
		if iterations == 0 || factor == 0 {
			for v := range nVerts {
				infl := unpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v])
				rep.Vertices++
				rep.MaxInfluences = max(rep.MaxInfluences, len(infl))
			}
			continue
		}

		smoothPartSkin(p.Mesh, p.Skin, jointCount, iterations, factor, maskFunc(masks[pi]), &rep)
	}
	return rep, nil
}

// smoothPartSkin runs iterations synchronous Laplacian passes of skin weights over the triangle neighbours of mesh m, welding coincident seam vertices, and packs each vertex of ps back to its top four influences.
func smoothPartSkin(m render3d.Mesh, ps *scenemodel.PartSkin, jointCount, iterations int, factor float64, locked func(uint16) bool, rep *SkinWeightReport) {
	nVerts := len(m.Positions)
	// Group coincident vertices (UV/normal seams) so smoothing never tears seams.
	keyToGroup := make(map[weldKey]int, nVerts)
	vertGroup := make([]int, nVerts)
	groupVerts := make([][]int, 0, nVerts)
	for v, pos := range m.Positions {
		k := makeWeldKey(pos)
		g, ok := keyToGroup[k]
		if !ok {
			g = len(groupVerts)
			keyToGroup[k] = g
			groupVerts = append(groupVerts, nil)
		}
		vertGroup[v] = g
		groupVerts[g] = append(groupVerts[g], v)
	}
	nGroups := len(groupVerts)

	// Build deterministic adjacency across triangle edges.
	adjSets := make([]map[int]struct{}, nGroups)
	addEdge := func(v0, v1 int) {
		g0, g1 := vertGroup[v0], vertGroup[v1]
		if g0 == g1 {
			return
		}
		if adjSets[g0] == nil {
			adjSets[g0] = map[int]struct{}{}
		}
		if adjSets[g1] == nil {
			adjSets[g1] = map[int]struct{}{}
		}
		adjSets[g0][g1] = struct{}{}
		adjSets[g1][g0] = struct{}{}
	}
	idx := m.Indices
	if len(idx) >= 3 {
		for t := 0; t+2 < len(idx); t += 3 {
			i0, i1, i2 := int(idx[t]), int(idx[t+1]), int(idx[t+2])
			if i0 < nVerts && i1 < nVerts && i2 < nVerts {
				addEdge(i0, i1)
				addEdge(i1, i2)
				addEdge(i2, i0)
			}
		}
	} else {
		for t := 0; t+2 < nVerts; t += 3 {
			addEdge(t, t+1)
			addEdge(t+1, t+2)
			addEdge(t+2, t)
		}
	}
	adj := make([][]int, nGroups)
	for g, set := range adjSets {
		if len(set) == 0 {
			continue
		}
		nbs := make([]int, 0, len(set))
		for nb := range set {
			nbs = append(nbs, nb)
		}
		slices.Sort(nbs)
		adj[g] = nbs
	}

	// Initialize sparse weight map per welded group by averaging member vertices.
	cur := make([]map[uint16]float64, nGroups)
	for g, members := range groupVerts {
		gw := make(map[uint16]float64, 4)
		invN := 1.0 / float64(len(members))
		for _, v := range members {
			infl := unpackInfluences(ps.Joints[v], ps.Weights[v])
			sum := 0.0
			for _, e := range infl {
				sum += e.weight
			}
			if sum <= 0 {
				gw[fallbackJointFor(ps.Joints[v], jointCount)] += invN
				continue
			}
			for _, e := range infl {
				gw[e.joint] += (e.weight / sum) * invN
			}
		}
		normalizeSparseMap(gw)
		cur[g] = gw
	}
	// With locks, each group keeps its starting locked weights and only the unlocked share is smoothed.
	var lock0 []map[uint16]float64
	var lockSum []float64
	if locked != nil {
		lock0 = make([]map[uint16]float64, nGroups)
		lockSum = make([]float64, nGroups)
		for g, gw := range cur {
			lw := map[uint16]float64{}
			for _, j := range sortedJoints(gw) {
				if locked(j) {
					lw[j] = gw[j]
					lockSum[g] += gw[j]
				}
			}
			lock0[g] = lw
		}
	}

	// Iterative synchronous Laplacian smoothing.
	oneMinus := 1.0 - factor
	for range iterations {
		next := make([]map[uint16]float64, nGroups)
		for g := range nGroups {
			nbs := adj[g]
			if len(nbs) == 0 {
				next[g] = cur[g]
				continue
			}
			nm := make(map[uint16]float64, len(cur[g])+4)
			for j, w := range cur[g] {
				nm[j] += oneMinus * w
			}
			nbScale := factor / float64(len(nbs))
			for _, nb := range nbs {
				for j, w := range cur[nb] {
					nm[j] += nbScale * w
				}
			}
			normalizeSparseMap(nm)
			if locked != nil {
				u := 0.0
				for _, j := range sortedJoints(nm) {
					if locked(j) {
						delete(nm, j)
					} else {
						u += nm[j]
					}
				}
				if u > 0 {
					scale := max(0, 1-lockSum[g]) / u
					for j := range nm {
						nm[j] *= scale
					}
				}
				for j, w := range lock0[g] {
					nm[j] = w
				}
			}
			next[g] = nm
		}
		cur = next
	}

	// Pack sparse weights back to top-4 normalized influences.
	for g, members := range groupVerts {
		entries := make([]jointWeight, 0, len(cur[g]))
		for j, w := range cur[g] {
			entries = append(entries, jointWeight{joint: j, weight: w})
		}
		fb := fallbackJointFor(ps.Joints[members[0]], jointCount)
		j4, w4, n := packSettled(entries, 4, locked, nil, fb, rep)
		for _, v := range members {
			ps.Joints[v] = j4
			ps.Weights[v] = w4
			rep.Smoothed++
			rep.Vertices++
			rep.MaxInfluences = max(rep.MaxInfluences, n)
		}
	}
}

// sortedJoints returns m's joints in ascending order, so sums over m do not depend on map iteration.
func sortedJoints(m map[uint16]float64) []uint16 {
	keys := make([]uint16, 0, len(m))
	for j := range m {
		keys = append(keys, j)
	}
	slices.Sort(keys)
	return keys
}

// normalizeSparseMap drops non-positive and non-finite weights and scales the rest to sum to 1, summing in joint order so the result does not depend on map iteration.
func normalizeSparseMap(m map[uint16]float64) {
	keys := make([]uint16, 0, len(m))
	for j, w := range m {
		if w <= 0 || math.IsNaN(w) || math.IsInf(w, 0) {
			delete(m, j)
			continue
		}
		keys = append(keys, j)
	}
	slices.Sort(keys)
	sum := 0.0
	for _, j := range keys {
		sum += m[j]
	}
	if sum <= 0 {
		return
	}
	inv := 1.0 / sum
	for j, w := range m {
		m[j] = w * inv
	}
}

// MirrorBoneName returns the opposite-side bone name for common L/R naming conventions
// (.L/.R, _L/_R, -L/-R, L_/R_, L./R., L-/R-, and word-bounded Left/Right in any case).
// It reports false when name has no recognizable left/right token.
func MirrorBoneName(name string) (string, bool) {
	if name == "" {
		return "", false
	}
	// Suffix pairs: .L/.R, .l/.r, _L/_R, _l/_r, -L/-R, -l/-r.
	suffixPairs := [][2]string{
		{".L", ".R"}, {".R", ".L"},
		{".l", ".r"}, {".r", ".l"},
		{"_L", "_R"}, {"_R", "_L"},
		{"_l", "_r"}, {"_r", "_l"},
		{"-L", "-R"}, {"-R", "-L"},
		{"-l", "-r"}, {"-r", "-l"},
	}
	for _, pair := range suffixPairs {
		if strings.HasSuffix(name, pair[0]) {
			return name[:len(name)-len(pair[0])] + pair[1], true
		}
	}
	// Prefix pairs: L_/R_, l_/r_, L./R., l./r., L-/R-, l-/r-.
	prefixPairs := [][2]string{
		{"L_", "R_"}, {"R_", "L_"},
		{"l_", "r_"}, {"r_", "l_"},
		{"L.", "R."}, {"R.", "L."},
		{"l.", "r."}, {"r.", "l."},
		{"L-", "R-"}, {"R-", "L-"},
		{"l-", "r-"}, {"r-", "l-"},
	}
	for _, pair := range prefixPairs {
		if strings.HasPrefix(name, pair[0]) {
			return pair[1] + name[len(pair[0]):], true
		}
	}
	// Word-bounded Left/Right tokens (CamelCase, delimiter-separated, or whole word).
	wordPairs := [][2]string{
		{"Left", "Right"}, {"Right", "Left"},
		{"LEFT", "RIGHT"}, {"RIGHT", "LEFT"},
		{"left", "right"}, {"right", "left"},
	}
	for _, pair := range wordPairs {
		if swapped, ok := replaceSideWord(name, pair[0], pair[1]); ok {
			return swapped, true
		}
	}
	return "", false
}

// replaceSideWord replaces a word-bounded occurrence of from with to in s.
func replaceSideWord(s, from, to string) (string, bool) {
	start := 0
	for {
		idx := strings.Index(s[start:], from)
		if idx < 0 {
			return "", false
		}
		pos := start + idx
		end := pos + len(from)
		leftOK := pos == 0 || !isASCIIAlpha(s[pos-1]) || (isASCIILower(s[pos-1]) && isASCIIUpper(from[0]))
		rightOK := end == len(s) || !isASCIIAlpha(s[end]) || isASCIIUpper(s[end])
		if leftOK && rightOK {
			return s[:pos] + to + s[end:], true
		}
		start = pos + 1
	}
}

func isASCIIAlpha(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }
func isASCIILower(c byte) bool { return c >= 'a' && c <= 'z' }
func isASCIIUpper(c byte) bool { return c >= 'A' && c <= 'Z' }

// buildMirrorBoneMap maps each joint index of sk to its opposite-side joint index (or itself for center/unpaired bones) and returns the number of matched L/R pairs.
// partners, when set, pairs joints first; MirrorBoneName pairs the joints it leaves unpaired.
func buildMirrorBoneMap(sk *scenemodel.Skin, partners func(names []string) []int) ([]uint16, int) {
	n := len(sk.Joints)
	m := make([]uint16, n)
	names := make([]string, n)
	byName := make(map[string]int, n)
	for i, j := range sk.Joints {
		m[i] = uint16(i)
		if j != nil && j.Name != "" {
			names[i] = j.Name
			if _, exists := byName[j.Name]; !exists {
				byName[j.Name] = i
			}
		}
	}
	paired := make([]bool, n)
	pairs := 0
	pair := func(a, b int) {
		if a == b || a < 0 || b < 0 || a >= n || b >= n || paired[a] || paired[b] {
			return
		}
		m[a], m[b] = uint16(b), uint16(a)
		paired[a], paired[b] = true, true
		pairs++
	}
	if partners != nil {
		if p := partners(names); len(p) == n {
			for i, o := range p {
				if o > i && o < n && p[o] == i {
					pair(i, o)
				}
			}
		}
	}
	for i, name := range names {
		if name == "" || paired[i] {
			continue
		}
		swapped, ok := MirrorBoneName(name)
		if !ok {
			continue
		}
		if other, found := byName[swapped]; found {
			pair(i, other)
		}
	}
	return m, pairs
}

// DefaultMirrorTolerance is MirrorWeightsOptions.Tolerance when it is unset, in metres.
const DefaultMirrorTolerance = 1e-5

// mirrorNoMirrorCap bounds the vertices SkinWeightReport.NoMirror lists; the counts stay exact.
const mirrorNoMirrorCap = 32

// mirrorCentreSymmetryEpsilon is how far a centre-line vertex's weight on a joint may differ from its weight on the joint's partner before the vertex is rewritten.
const mirrorCentreSymmetryEpsilon = 1e-6

// MirrorWeightsOptions configures MirrorSkinWeights.
type MirrorWeightsOptions struct {
	// Axis is "x" (the default), "y" or "z".
	Axis string
	// Dir is "+to-" (the default), copying the positive side onto the negative one, or "-to+".
	Dir string
	// Tolerance, in metres of the rest pose, is how near a mirrored position must come to a source vertex to copy it as it is, and the half-width of the centre line; 0 means DefaultMirrorTolerance.
	Tolerance float64
	// Partners, when set, pairs the skin's joints by name before MirrorBoneName pairs the rest: partner[j] is j's opposite joint, or j itself.
	Partners func(names []string) []int
}

// MirrorVertex is a target vertex that had no source vertex at its mirrored position.
type MirrorVertex struct {
	Node     string     `json:"node"`
	Part     int        `json:"part"`
	Vertex   int        `json:"vertex"`
	Position [3]float64 `json:"position"`
	// Distance is from the mirrored position to the source surface point the weights came from, in metres, or -1 when the mesh had nothing on the source side and the vertex kept its weights.
	Distance float64 `json:"distance"`
}

type mirrorVertRef struct{ part, vert int }

// MirrorSkinWeights symmetrizes skin weights across opts.Axis from the source side to the target side, as Blender's vertex group Symmetrize with X-Mirror: a target vertex copies the source vertex within opts.Tolerance of its mirrored rest position, else interpolates barycentrically at the nearest point of its mesh's source-side surface, with L/R bone pairs swapped.
// Source vertices keep their weights; centre-line vertices that are not symmetric average each joint's weight with its partner's.
func MirrorSkinWeights(b *scenemodel.Built, opts MirrorWeightsOptions) (SkinWeightReport, error) {
	var rep SkinWeightReport
	axis := opts.Axis
	if axis == "" {
		axis = "x"
	}
	var axisIdx int
	switch strings.ToLower(strings.TrimSpace(axis)) {
	case "x":
		axisIdx = 0
	case "y":
		axisIdx = 1
	case "z":
		axisIdx = 2
	default:
		return rep, fmt.Errorf("mirror weights: axis must be x, y or z, got %q", axis)
	}
	dir := opts.Dir
	if dir == "" {
		dir = "+to-"
	}
	var srcSign float64
	switch dir {
	case "+to-":
		srcSign = 1
	case "-to+":
		srcSign = -1
	default:
		return rep, fmt.Errorf("mirror weights: dir must be +to- or -to+, got %q", dir)
	}
	tol := opts.Tolerance
	if tol == 0 {
		tol = DefaultMirrorTolerance
	}
	if math.IsNaN(tol) || math.IsInf(tol, 0) || tol < 0 {
		return rep, fmt.Errorf("mirror weights: tolerance must be finite and > 0, got %g", tol)
	}

	ds, ps, err := collectSkinnedParts(b)
	if err != nil {
		return rep, err
	}

	boneMaps := map[*scenemodel.Skin][]uint16{}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	// Each drawable mirrors as one mesh, so a part may copy from another part of it, as when a material splits the body down the middle.
	var groups [][]int
	groupOf := map[*scenemodel.Drawable]int{}
	for i, d := range ds {
		if _, ok := boneMaps[d.Skin]; !ok {
			bm, pairs := buildMirrorBoneMap(d.Skin, opts.Partners)
			boneMaps[d.Skin] = bm
			rep.MirroredBones += pairs
			if !d.Skin.WorldSpace {
				jms[d.Skin] = skinRestJointMatrices(d.Skin)
			}
		}
		g, ok := groupOf[d]
		if !ok {
			g = len(groups)
			groupOf[d] = g
			groups = append(groups, nil)
		}
		groups[g] = append(groups[g], i)
	}

	cell := func(p [3]float64) [3]int64 {
		return [3]int64{int64(math.Floor(p[0] / tol)), int64(math.Floor(p[1] / tol)), int64(math.Floor(p[2] / tol))}
	}
	for _, group := range groups {
		d := ds[group[0]]
		sk := d.Skin
		bm := boneMaps[sk]
		jm := jms[sk]
		jointCount := len(sk.Joints)
		remap := func(j uint16) uint16 {
			if int(j) < len(bm) {
				return bm[j]
			}
			return j
		}
		parts := make([]*scenemodel.Part, len(group))
		partIdx := make([]int, len(group))
		for gi, i := range group {
			parts[gi] = ps[i]
			for k := range d.Parts {
				if &d.Parts[k] == ps[i] {
					partIdx[gi] = k
				}
			}
		}

		// Rest world positions, sides (1 source, -1 target, 0 centre line) and the influences interpolation samples: the source as it is and the centre line once symmetric.
		wpos := make([][][3]float64, len(parts))
		side := make([][]int8, len(parts))
		resolved := make([][][]jointWeight, len(parts))
		rewrite := make([][]bool, len(parts))
		grid := map[[3]int64][]mirrorVertRef{}
		for gi, p := range parts {
			n := len(p.Mesh.Positions)
			wpos[gi] = make([][3]float64, n)
			side[gi] = make([]int8, n)
			resolved[gi] = make([][]jointWeight, n)
			rewrite[gi] = make([]bool, n)
			for v, pos := range p.Mesh.Positions {
				wp := pos
				if !sk.WorldSpace {
					wp = blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).TransformPoint(pos)
				}
				wpos[gi][v] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				infl := unpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v])
				c := wpos[gi][v][axisIdx] * srcSign
				switch {
				case c > tol:
					side[gi][v] = 1
					k := cell(wpos[gi][v])
					grid[k] = append(grid[k], mirrorVertRef{gi, v})
				case c < -tol:
					side[gi][v] = -1
				default:
					if !mirrorSymmetric(infl, remap) {
						sym := make([]jointWeight, 0, len(infl)*2)
						for _, e := range infl {
							sym = append(sym, jointWeight{joint: e.joint, weight: 0.5 * e.weight}, jointWeight{joint: remap(e.joint), weight: 0.5 * e.weight})
						}
						infl = mergeJointWeights(sym)
						rewrite[gi][v] = true
						rep.MirrorCentre++
					}
				}
				resolved[gi][v] = infl
			}
		}

		// Triangles whose corners all lie on the source side or the centre line carry the source surface; one reaching onto the target side would blend its weights in.
		var triRefs [][3]mirrorVertRef
		var triCoords [][3][3]float64
		for gi, p := range parts {
			nVerts := len(p.Mesh.Positions)
			addTri := func(i0, i1, i2 int) {
				if i0 >= nVerts || i1 >= nVerts || i2 >= nVerts {
					return
				}
				s := side[gi]
				if s[i0] < 0 || s[i1] < 0 || s[i2] < 0 || (s[i0] == 0 && s[i1] == 0 && s[i2] == 0) {
					return
				}
				triRefs = append(triRefs, [3]mirrorVertRef{{gi, i0}, {gi, i1}, {gi, i2}})
				triCoords = append(triCoords, [3][3]float64{wpos[gi][i0], wpos[gi][i1], wpos[gi][i2]})
			}
			if idx := p.Mesh.Indices; len(idx) >= 3 {
				for t := 0; t+2 < len(idx); t += 3 {
					addTri(int(idx[t]), int(idx[t+1]), int(idx[t+2]))
				}
			} else {
				for t := 0; t+2 < nVerts; t += 3 {
					addTri(t, t+1, t+2)
				}
			}
		}
		bvh := newSurfaceBVH(triCoords)

		out := make([][][]jointWeight, len(parts))
		for gi := range parts {
			out[gi] = make([][]jointWeight, len(wpos[gi]))
		}
		for gi := range parts {
			for v := range wpos[gi] {
				if side[gi][v] != -1 {
					continue
				}
				q := wpos[gi][v]
				q[axisIdx] = -q[axisIdx]
				var src []jointWeight
				if ref, ok := mirrorExactVertex(grid, wpos, q, tol, cell); ok {
					rep.MirrorExact++
					src = resolved[ref.part][ref.vert]
				} else {
					dist := -1.0
					if ti, dd := bvh.closest(q, nil); ti >= 0 {
						tr, tc := triRefs[ti], triCoords[ti]
						_, u, vv := closestPointOnTri(q, tc[0], tc[1], tc[2])
						bw := [3]float64{1 - u - vv, u, vv}
						for ci := range 3 {
							if bw[ci] <= 1e-9 {
								continue
							}
							for _, e := range resolved[tr[ci].part][tr[ci].vert] {
								src = append(src, jointWeight{joint: e.joint, weight: e.weight * bw[ci]})
							}
						}
						dist = dd
					} else if ref, dd, ok := mirrorNearestVertex(side, wpos, q); ok {
						// A mesh with no triangles on the source side, such as a point cloud.
						src = resolved[ref.part][ref.vert]
						dist = dd
					}
					if dist >= 0 {
						rep.MirrorNearest++
					} else {
						rep.MirrorMissing++
					}
					if len(rep.NoMirror) < mirrorNoMirrorCap {
						rep.NoMirror = append(rep.NoMirror, MirrorVertex{Node: d.Node.Name, Part: partIdx[gi], Vertex: v, Position: wpos[gi][v], Distance: dist})
					}
					if dist < 0 {
						continue
					}
				}
				entries := make([]jointWeight, len(src))
				for k, e := range src {
					entries[k] = jointWeight{joint: remap(e.joint), weight: e.weight}
				}
				out[gi][v] = entries
				rewrite[gi][v] = true
			}
		}

		for gi, p := range parts {
			for v := range wpos[gi] {
				rep.Vertices++
				if !rewrite[gi][v] {
					rep.MaxInfluences = max(rep.MaxInfluences, len(resolved[gi][v]))
					continue
				}
				entries := resolved[gi][v]
				fb := fallbackJointFor(p.Skin.Joints[v], jointCount)
				if side[gi][v] == -1 {
					entries = out[gi][v]
					fb = remap(fb)
				}
				j4, w4, n := packInfluences(entries, 4, fb)
				p.Skin.Joints[v] = j4
				p.Skin.Weights[v] = w4
				rep.Mirrored++
				rep.MaxInfluences = max(rep.MaxInfluences, n)
			}
		}
	}
	return rep, nil
}

// mirrorSymmetric reports whether a centre-line vertex already weighs every joint as its partner.
func mirrorSymmetric(infl []jointWeight, remap func(uint16) uint16) bool {
	weightOf := func(j uint16) float64 {
		for _, e := range infl {
			if e.joint == j {
				return e.weight
			}
		}
		return 0
	}
	for _, e := range infl {
		if math.Abs(e.weight-weightOf(remap(e.joint))) > mirrorCentreSymmetryEpsilon {
			return false
		}
	}
	return true
}

// mirrorExactVertex returns the source vertex nearest q within tol, ties to the first in part and vertex order.
func mirrorExactVertex(grid map[[3]int64][]mirrorVertRef, wpos [][][3]float64, q [3]float64, tol float64, cell func([3]float64) [3]int64) (mirrorVertRef, bool) {
	c := cell(q)
	best, bestD := mirrorVertRef{}, math.Inf(1)
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dz := int64(-1); dz <= 1; dz++ {
				for _, r := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
					dv := sub3(wpos[r.part][r.vert], q)
					d := math.Sqrt(dot3(dv, dv))
					if d <= tol && (d < bestD || d == bestD && (r.part < best.part || r.part == best.part && r.vert < best.vert)) {
						best, bestD = r, d
					}
				}
			}
		}
	}
	return best, !math.IsInf(bestD, 1)
}

// mirrorNearestVertex returns the source or centre-line vertex nearest q and its distance.
func mirrorNearestVertex(side [][]int8, wpos [][][3]float64, q [3]float64) (mirrorVertRef, float64, bool) {
	best, bestD2 := mirrorVertRef{-1, -1}, math.Inf(1)
	for gi := range wpos {
		for v, p := range wpos[gi] {
			if side[gi][v] < 0 {
				continue
			}
			dv := sub3(q, p)
			if d2 := dot3(dv, dv); d2 < bestD2 {
				best, bestD2 = mirrorVertRef{gi, v}, d2
			}
		}
	}
	return best, math.Sqrt(bestD2), best.part >= 0
}

// TransferSkinWeights transfers the skeleton and vertex skin weights from the rigged source scene src onto the target scene dst, matching each target vertex to the source by opts.Mapping (nearest-surface barycentric interpolation via surfaceBVH by default), with optional distance falloff, cutoff, blending with the target's own weights, smoothing and k-nearest vertex fallback.
// It returns a new built scene carrying src's skeleton hierarchy and dst's meshes bound to it, each vertex baked into the skin's bind space so the rest pose keeps it where dst placed it.
func TransferSkinWeights(src, dst *scenemodel.Built, opts TransferWeightsOptions) (*scenemodel.Built, SkinWeightReport, error) {
	var rep SkinWeightReport
	if src == nil || dst == nil {
		return nil, rep, errors.New("transfer weights: both source and target scenes are required")
	}
	if opts.MaxDistance < 0 || math.IsNaN(opts.MaxDistance) || math.IsInf(opts.MaxDistance, 0) {
		return nil, rep, fmt.Errorf("transfer weights: max distance must be >= 0, got %g", opts.MaxDistance)
	}
	if opts.Cutoff < 0 || math.IsNaN(opts.Cutoff) || math.IsInf(opts.Cutoff, 0) {
		return nil, rep, fmt.Errorf("transfer weights: cutoff must be >= 0, got %g", opts.Cutoff)
	}
	if opts.Keep < 0 || opts.Keep > 1 || math.IsNaN(opts.Keep) {
		return nil, rep, fmt.Errorf("transfer weights: keep must be in [0, 1], got %g", opts.Keep)
	}
	if opts.Smooth < 0 {
		return nil, rep, fmt.Errorf("transfer weights: smooth must be >= 0, got %d", opts.Smooth)
	}
	mapping, err := ParseSkinMapping(string(opts.Mapping))
	if err != nil {
		return nil, rep, fmt.Errorf("transfer weights: %w", err)
	}
	kNearest := opts.KNearest
	if kNearest <= 0 {
		kNearest = 4
	}

	// Locate the single skin on src.
	var srcSkins []*scenemodel.Skin
	seenSkin := map[*scenemodel.Skin]bool{}
	for _, d := range src.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if partSkinned(d, p) && skinLengthsMatch(p) && len(d.Skin.Joints) > 0 && !seenSkin[d.Skin] {
				seenSkin[d.Skin] = true
				srcSkins = append(srcSkins, d.Skin)
			}
		}
	}
	if len(srcSkins) == 0 {
		return nil, rep, errors.New("transfer weights: source model has no skin")
	}
	if len(srcSkins) > 1 {
		return nil, rep, fmt.Errorf("transfer weights: source model has %d skins, want 1", len(srcSkins))
	}
	srcSkin := srcSkins[0]
	restJM := skinRestJointMatrices(srcSkin)

	// Gather source vertices and triangles in rest world space.
	type srcVertex struct {
		pos     [3]float64
		joints  [4]uint16
		weights math3d.Vec4
	}
	type srcTri struct {
		v0, v1, v2 int
	}
	var srcVerts []srcVertex
	var srcTris []srcTri
	var triCoords [][3][3]float64

	for _, d := range src.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) || d.Skin != srcSkin {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !partSkinned(d, p) || !skinLengthsMatch(p) {
				continue
			}
			base := len(srcVerts)
			nVerts := len(p.Mesh.Positions)
			for v, pos := range p.Mesh.Positions {
				wp := pos
				if !srcSkin.WorldSpace {
					wp = blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], restJM).TransformPoint(pos)
				}
				w := render3d.NormalizeSkinWeights(p.Skin.Weights[v])
				srcVerts = append(srcVerts, srcVertex{
					pos:     [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)},
					joints:  p.Skin.Joints[v],
					weights: w,
				})
			}
			addTri := func(i0, i1, i2 int) {
				if i0 >= nVerts || i1 >= nVerts || i2 >= nVerts {
					return
				}
				a, b, c := srcVerts[base+i0].pos, srcVerts[base+i1].pos, srcVerts[base+i2].pos
				if norm3(cross3(sub3(b, a), sub3(c, a))) <= 1e-18 {
					return
				}
				srcTris = append(srcTris, srcTri{base + i0, base + i1, base + i2})
				triCoords = append(triCoords, [3][3]float64{a, b, c})
			}
			idx := p.Mesh.Indices
			if len(idx) >= 3 {
				for t := 0; t+2 < len(idx); t += 3 {
					addTri(int(idx[t]), int(idx[t+1]), int(idx[t+2]))
				}
			} else {
				for t := 0; t+2 < nVerts; t += 3 {
					addTri(t, t+1, t+2)
				}
			}
		}
	}
	if len(srcVerts) == 0 {
		return nil, rep, errors.New("transfer weights: source skin has no vertices")
	}

	bvh := newSurfaceBVH(triCoords)

	// Find root node in src's hierarchy where dst drawables will attach.
	root := srcSkin.Joints[0]
	if root == nil {
		return nil, rep, fmt.Errorf("transfer weights: source skin %q joint 0 has no node", srcSkin.Name)
	}
	layers := map[*scene3d.Node]bool{}
	for _, ln := range src.Layers {
		layers[ln] = true
	}
	for !layers[root] && root.Parent() != nil {
		root = root.Parent()
	}

	// Collect existing node names under root to avoid collisions.
	usedNames := map[string]bool{}
	var collectNames func(n *scene3d.Node)
	collectNames = func(n *scene3d.Node) {
		usedNames[n.Name] = true
		for _, c := range n.Children() {
			collectNames(c)
		}
	}
	collectNames(root)

	// Gather visible target drawables.
	var dstDraws []*scenemodel.Drawable
	for _, d := range dst.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		dstDraws = append(dstDraws, d)
	}
	if len(dstDraws) == 0 {
		return nil, rep, errors.New("transfer weights: target model has no visible mesh")
	}

	// kNearestWeights computes inverse-distance weighted influences from the k nearest source vertices.
	type cand struct {
		idx  int
		dist float64
	}
	kNearestWeights := func(pt [3]float64) []jointWeight {
		k := min(kNearest, len(srcVerts))
		best := make([]cand, 0, k+1)
		for i := range srcVerts {
			d := sub3(pt, srcVerts[i].pos)
			dist := math.Sqrt(dot3(d, d))
			if len(best) < k || dist < best[len(best)-1].dist {
				pos := len(best)
				for pos > 0 && (dist < best[pos-1].dist || (dist == best[pos-1].dist && i < best[pos-1].idx)) {
					pos--
				}
				if len(best) < k {
					best = append(best, cand{})
				}
				copy(best[pos+1:], best[pos:])
				best[pos] = cand{idx: i, dist: dist}
			}
		}
		var out []jointWeight
		for _, c := range best {
			invD := 1.0 / (c.dist + 1e-6)
			sv := &srcVerts[c.idx]
			for _, e := range unpackInfluences(sv.joints, sv.weights) {
				out = append(out, jointWeight{joint: e.joint, weight: e.weight * invD})
			}
		}
		return mergeJointWeights(out)
	}

	// Cache existing dst rest matrices if dst was already skinned, and map its joints onto src's by name for the weights it keeps.
	dstJMs := map[*scenemodel.Skin][]math3d.Mat4{}
	dstRemap := map[*scenemodel.Skin][]int{}
	srcJointByName := map[string]int{}
	for i, j := range srcSkin.Joints {
		if j != nil {
			if _, dup := srcJointByName[j.Name]; !dup {
				srcJointByName[j.Name] = i
			}
		}
	}
	for _, d := range dstDraws {
		if d.Skin == nil {
			continue
		}
		if _, ok := dstRemap[d.Skin]; !ok {
			remap := make([]int, len(d.Skin.Joints))
			for i, j := range d.Skin.Joints {
				remap[i] = -1
				if j == nil {
					continue
				}
				if si, ok := srcJointByName[j.Name]; ok {
					remap[i] = si
				}
			}
			dstRemap[d.Skin] = remap
		}
		if !d.Skin.WorldSpace {
			if _, ok := dstJMs[d.Skin]; !ok {
				dstJMs[d.Skin] = skinRestJointMatrices(d.Skin)
			}
		}
	}

	// cornerWeights blends the influences of source triangle ti's corners at the point of it closest to pt.
	cornerWeights := func(ti int32, pt [3]float64) []jointWeight {
		tr := srcTris[ti]
		tc := triCoords[ti]
		_, u, vv := closestPointOnTri(pt, tc[0], tc[1], tc[2])
		bw := [3]float64{1 - u - vv, u, vv}
		vs := [3]int{tr.v0, tr.v1, tr.v2}
		var entries []jointWeight
		for ci := range 3 {
			if bw[ci] <= 1e-9 {
				continue
			}
			sv := &srcVerts[vs[ci]]
			for _, e := range unpackInfluences(sv.joints, sv.weights) {
				entries = append(entries, jointWeight{joint: e.joint, weight: e.weight * bw[ci]})
			}
		}
		return mergeJointWeights(entries)
	}
	var grid *pointGrid
	if mapping == SkinMapNearest {
		pos := make([][3]float64, len(srcVerts))
		for i := range srcVerts {
			pos[i] = srcVerts[i].pos
		}
		grid = newPointGrid(pos, nil)
	}
	// match finds the source influences of the target vertex at pt with unit world normal n (zero when it has none) by the chosen mapping, and how far away it found them; ok is false when the mapping finds nothing.
	match := func(pt, n [3]float64) (entries []jointWeight, dist float64, ok bool) {
		switch mapping {
		case SkinMapNearest:
			i, d := grid.nearest(pt, [3]float64{}, false)
			if i < 0 {
				return nil, 0, false
			}
			return unpackInfluences(srcVerts[i].joints, srcVerts[i].weights), d, true
		case SkinMapProjected:
			if dot3(n, n) == 0 {
				return nil, 0, false
			}
			reach := math.Inf(1)
			if opts.Cutoff > 0 {
				reach = opts.Cutoff
			}
			best, bestTri := math.Inf(1), int32(-1)
			bvh.walk(pt, n, -reach, reach, func(ti int32) bool {
				if t, hit := rayTriSlack(pt, n, &bvh.tris[ti], 1e-6); hit && (math.Abs(t) < best || (math.Abs(t) == best && ti < bestTri)) {
					best, bestTri = math.Abs(t), ti
				}
				return true
			})
			if bestTri < 0 {
				return nil, 0, false
			}
			return cornerWeights(bestTri, pt), best, true
		}
		ti, d := bvh.closest(pt, nil)
		if ti < 0 {
			return nil, 0, false
		}
		return cornerWeights(ti, pt), d, true
	}
	// normalized scales entries to sum to share.
	normalized := func(entries []jointWeight, share float64) []jointWeight {
		sum := 0.0
		for _, e := range entries {
			sum += e.weight
		}
		if sum <= 0 || share <= 0 {
			return nil
		}
		out := make([]jointWeight, len(entries))
		for i, e := range entries {
			out[i] = jointWeight{joint: e.joint, weight: e.weight / sum * share}
		}
		return out
	}

	// Transfer weights onto every visible target drawable and bake into srcSkin's bind space.
	for _, d := range dstDraws {
		world := d.Node.WorldMatrix()
		nMat, hasNMat := worldNormalMatrix(world)
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nVerts := len(p.Mesh.Positions)
			if nVerts == 0 {
				continue
			}
			wasSkinned := partSkinned(d, p) && skinLengthsMatch(p)
			hasNorm := len(p.Mesh.Normals) == nVerts

			joints := make([][4]uint16, nVerts)
			weights := make([]math3d.Vec4, nVerts)
			worldPos := make([]math3d.Vec3, nVerts)
			var worldNorm []math3d.Vec3
			if hasNorm {
				worldNorm = make([]math3d.Vec3, nVerts)
			}

			for v, vp := range p.Mesh.Positions {
				var wp math3d.Vec3
				var wn math3d.Vec3
				if wasSkinned {
					if d.Skin.WorldSpace {
						wp = vp
						if hasNorm {
							wn = p.Mesh.Normals[v]
						}
					} else {
						bm := blendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], dstJMs[d.Skin])
						wp = bm.TransformPoint(vp)
						if hasNorm {
							if nm, ok := math3d.NormalMatrix(bm); ok {
								wn = nm.MulVec3(p.Mesh.Normals[v])
							} else {
								wn = p.Mesh.Normals[v]
							}
						}
					}
				} else {
					wp = world.TransformPoint(vp)
					if hasNorm {
						wn = p.Mesh.Normals[v]
						if hasNMat {
							nv := unit3(mulMat3Vec(nMat, [3]float64{float64(wn.X), float64(wn.Y), float64(wn.Z)}))
							wn = math3d.Vec3{X: float32(nv[0]), Y: float32(nv[1]), Z: float32(nv[2])}
						}
					}
				}
				worldPos[v] = wp
				if hasNorm {
					worldNorm[v] = wn
				}

				// The target's own influences, on the joints src shares by name.
				var own []jointWeight
				if wasSkinned {
					remap := dstRemap[d.Skin]
					for _, e := range unpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v]) {
						if int(e.joint) < len(remap) && remap[e.joint] >= 0 {
							own = append(own, jointWeight{joint: uint16(remap[e.joint]), weight: e.weight})
						}
					}
					own = mergeJointWeights(own)
				}

				pt := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				var nrm [3]float64
				if hasNorm && wn.LenSq() > 1e-12 {
					nrm = unit3([3]float64{float64(wn.X), float64(wn.Y), float64(wn.Z)})
				}
				entries, dist, ok := match(pt, nrm)
				switch {
				case !ok || (opts.Cutoff > 0 && dist > opts.Cutoff):
					rep.Unmatched++
					if len(own) > 0 {
						entries = own
					} else {
						entries = kNearestWeights(pt)
						rep.FallbackVertices++
					}
				default:
					rep.MaxDistance = max(rep.MaxDistance, dist)
					if opts.MaxDistance > 0 && dist > opts.MaxDistance {
						// Smooth distance falloff toward k-nearest vertex fallback.
						t := math.Min(1.0, (dist-opts.MaxDistance)/opts.MaxDistance)
						entries = mergeJointWeights(append(normalized(entries, 1-t), normalized(kNearestWeights(pt), t)...))
						rep.FallbackVertices++
					}
					if opts.Keep > 0 && len(own) > 0 {
						entries = mergeJointWeights(append(normalized(entries, 1-opts.Keep), normalized(own, opts.Keep)...))
					}
				}

				j4, w4, _ := packInfluences(entries, 4, 0)
				joints[v] = j4
				weights[v] = w4
				rep.Transferred++
				rep.Vertices++
			}

			ps := &scenemodel.PartSkin{Joints: joints, Weights: weights}
			if opts.Smooth > 0 {
				var srep SkinWeightReport
				smoothPartSkin(p.Mesh, ps, len(srcSkin.Joints), opts.Smooth, 0.5, nil, &srep)
				rep.Smoothed += srep.Smoothed
				rep.SmoothIterations = opts.Smooth
			}

			newPos := make([]math3d.Vec3, nVerts)
			var newNorm []math3d.Vec3
			if hasNorm {
				newNorm = make([]math3d.Vec3, nVerts)
			}
			for v := range nVerts {
				j4, w4 := joints[v], weights[v]
				nz := 0
				for _, w := range [4]float32{w4.X, w4.Y, w4.Z, w4.W} {
					if w > 0 {
						nz++
					}
				}
				rep.MaxInfluences = max(rep.MaxInfluences, nz)
				wp := worldPos[v]
				var wn math3d.Vec3
				if hasNorm {
					wn = worldNorm[v]
				}
				if srcSkin.WorldSpace {
					newPos[v] = wp
					if hasNorm {
						newNorm[v] = wn
					}
				} else {
					bm := blendRestMatrix(j4, w4, restJM)
					if invBM, ok := bm.Inverse(); ok {
						newPos[v] = invBM.TransformPoint(wp)
						if hasNorm {
							if nm, ok := math3d.NormalMatrix(invBM); ok {
								bn := nm.MulVec3(wn)
								if bn.LenSq() > 1e-12 {
									bn = bn.Norm()
								}
								newNorm[v] = bn
							} else {
								newNorm[v] = wn
							}
						}
					} else {
						newPos[v] = wp
						if hasNorm {
							newNorm[v] = wn
						}
					}
				}
			}

			m := cloneMesh(p.Mesh)
			m.Positions = newPos
			if hasNorm {
				m.Normals = newNorm
			}
			if p.Material.NormalTexture != nil && len(m.UVs) == len(m.Positions) {
				if err := gltfTangents(&m); err != nil {
					return nil, rep, fmt.Errorf("transfer weights: tangents: %w", err)
				}
			}
			p.Mesh = m
			p.Skin = ps
			p.LODs = nil
		}

		// Attach mesh node under src's skeleton root at identity per glTF 2.0 skinning rules.
		if usedNames[d.Node.Name] {
			baseName := d.Node.Name + "_transferred"
			candName := baseName
			for suffix := 2; usedNames[candName]; suffix++ {
				candName = fmt.Sprintf("%s_%d", baseName, suffix)
			}
			d.Node.Name = candName
		}
		usedNames[d.Node.Name] = true
		if par := d.Node.Parent(); par != nil {
			par.RemoveChild(d.Node)
		}
		d.Node.SetLocal(math3d.TransformIdentity())
		if err := root.AddChild(d.Node); err != nil {
			return nil, rep, fmt.Errorf("transfer weights: attach %s: %w", d.Node.Name, err)
		}
		d.Skin = srcSkin
	}

	out := &scenemodel.Built{
		Nodes3D:   src.Nodes3D,
		Drawables: dstDraws,
		Models:    src.Models,
		Meshes:    dst.Meshes,
		Materials: dst.Materials,
	}
	if srcSkin.WorldSpace {
		out.Skins = []*scenemodel.Skin{srcSkin}
	}
	return out, rep, nil
}

// MirrorJointMap maps each joint index of sk to its opposite-side joint, or to itself for centre and unpaired joints, as MirrorSkinWeights pairs them, and returns the number of pairs; partners, when set, pairs joints before MirrorBoneName pairs the rest.
func MirrorJointMap(sk *scenemodel.Skin, partners func(names []string) []int) ([]uint16, int) {
	return buildMirrorBoneMap(sk, partners)
}
