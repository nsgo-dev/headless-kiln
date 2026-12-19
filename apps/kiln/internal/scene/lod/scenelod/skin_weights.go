package scenelod

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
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
	r.NoMirror = append(r.NoMirror, o.NoMirror[:min(len(o.NoMirror), max(0, MirrorNoMirrorCap-len(r.NoMirror)))]...)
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
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			if scenecore2.PartSkinned(d, &d.Parts[pi]) && scenecore2.SkinLengthsMatch(&d.Parts[pi]) {
				return true
			}
		}
	}
	return false
}

func FallbackJointFor(j4 [4]uint16, jointCount int) uint16 {
	if jointCount > 0 && int(j4[0]) < jointCount {
		return j4[0]
	}
	return 0
}

// collectSkinnedParts returns all visible skinned parts of b.
func CollectSkinnedParts(b *scenemodel.Built) ([]*scenemodel.Drawable, []*scenemodel.Part, error) {
	if b == nil {
		return nil, nil, errors.New("skin weights: nil scene")
	}
	var ds []*scenemodel.Drawable
	var ps []*scenemodel.Part
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !scenecore2.PartSkinned(d, p) || !scenecore2.SkinLengthsMatch(p) {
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
	ds, ps, err := CollectSkinnedParts(b)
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
			infl := scenecore6.UnpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v])
			if len(infl) > maxInfluences {
				rep.Limited += len(infl) - maxInfluences
			}
			fb := FallbackJointFor(p.Skin.Joints[v], jointCount)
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
	ds, ps, err := CollectSkinnedParts(b)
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
			infl := scenecore6.UnpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v])
			kept := infl[:0]
			for k, e := range infl {
				if k == 0 || e.Weight >= threshold || (isLocked != nil && isLocked(e.Joint)) {
					kept = append(kept, e)
				} else {
					rep.Cleaned++
				}
			}
			fb := FallbackJointFor(p.Skin.Joints[v], jointCount)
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
	ds, ps, err := CollectSkinnedParts(b)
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
			infl := scenecore6.UnpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v])
			fb := FallbackJointFor(p.Skin.Joints[v], jointCount)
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
	ds, ps, err := CollectSkinnedParts(b)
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
				infl := scenecore6.UnpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v])
				rep.Vertices++
				rep.MaxInfluences = max(rep.MaxInfluences, len(infl))
			}
			continue
		}

		SmoothPartSkin(p.Mesh, p.Skin, jointCount, iterations, factor, maskFunc(masks[pi]), &rep)
	}
	return rep, nil
}

// smoothPartSkin runs iterations synchronous Laplacian passes of skin weights over the triangle neighbours of mesh m, welding coincident seam vertices, and packs each vertex of ps back to its top four influences.
func SmoothPartSkin(m render3d.Mesh, ps *scenemodel.PartSkin, jointCount, iterations int, factor float64, locked func(uint16) bool, rep *SkinWeightReport) {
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
			infl := scenecore6.UnpackInfluences(ps.Joints[v], ps.Weights[v])
			sum := 0.0
			for _, e := range infl {
				sum += e.Weight
			}
			if sum <= 0 {
				gw[FallbackJointFor(ps.Joints[v], jointCount)] += invN
				continue
			}
			for _, e := range infl {
				gw[e.Joint] += (e.Weight / sum) * invN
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
		entries := make([]scenecore3.JointWeight, 0, len(cur[g]))
		for j, w := range cur[g] {
			entries = append(entries, scenecore3.JointWeight{Joint: j, Weight: w})
		}
		fb := FallbackJointFor(ps.Joints[members[0]], jointCount)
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
func BuildMirrorBoneMap(sk *scenemodel.Skin, partners func(names []string) []int) ([]uint16, int) {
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
const MirrorNoMirrorCap = 32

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

type MirrorVertRef struct {
	Part, Vert int `json:"-" yaml:"-" xml:"-"`
}

// mirrorSymmetric reports whether a centre-line vertex already weighs every joint as its partner.
func MirrorSymmetric(infl []scenecore3.JointWeight, remap func(uint16) uint16) bool {
	weightOf := func(j uint16) float64 {
		for _, e := range infl {
			if e.Joint == j {
				return e.Weight
			}
		}
		return 0
	}
	for _, e := range infl {
		if math.Abs(e.Weight-weightOf(remap(e.Joint))) > mirrorCentreSymmetryEpsilon {
			return false
		}
	}
	return true
}

// mirrorExactVertex returns the source vertex nearest q within tol, ties to the first in part and vertex order.
func MirrorExactVertex(grid map[[3]int64][]MirrorVertRef, wpos [][][3]float64, q [3]float64, tol float64, cell func([3]float64) [3]int64) (MirrorVertRef, bool) {
	c := cell(q)
	best, bestD := MirrorVertRef{}, math.Inf(1)
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dz := int64(-1); dz <= 1; dz++ {
				for _, r := range grid[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
					dv := scenecore3.Sub3(wpos[r.Part][r.Vert], q)
					d := math.Sqrt(scenecore3.Dot3(dv, dv))
					if d <= tol && (d < bestD || d == bestD && (r.Part < best.Part || r.Part == best.Part && r.Vert < best.Vert)) {
						best, bestD = r, d
					}
				}
			}
		}
	}
	return best, !math.IsInf(bestD, 1)
}

// mirrorNearestVertex returns the source or centre-line vertex nearest q and its distance.
func MirrorNearestVertex(side [][]int8, wpos [][][3]float64, q [3]float64) (MirrorVertRef, float64, bool) {
	best, bestD2 := MirrorVertRef{-1, -1}, math.Inf(1)
	for gi := range wpos {
		for v, p := range wpos[gi] {
			if side[gi][v] < 0 {
				continue
			}
			dv := scenecore3.Sub3(q, p)
			if d2 := scenecore3.Dot3(dv, dv); d2 < bestD2 {
				best, bestD2 = MirrorVertRef{gi, v}, d2
			}
		}
	}
	return best, math.Sqrt(bestD2), best.Part >= 0
}

// MirrorJointMap maps each joint index of sk to its opposite-side joint, or to itself for centre and unpaired joints, as MirrorSkinWeights pairs them, and returns the number of pairs; partners, when set, pairs joints before MirrorBoneName pairs the rest.
func MirrorJointMap(sk *scenemodel.Skin, partners func(names []string) []int) ([]uint16, int) {
	return BuildMirrorBoneMap(sk, partners)
}
