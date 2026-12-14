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
	Vertices         int `json:"vertices,omitempty"`
	MaxInfluences    int `json:"maxInfluences,omitempty"`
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
	r.Cleaned += o.Cleaned
	r.Limited += o.Limited
	r.Normalized += o.Normalized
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
	var rep SkinWeightReport
	if maxInfluences < 1 || maxInfluences > 4 {
		return rep, fmt.Errorf("limit weights: max influences must be 1 to 4, got %d", maxInfluences)
	}
	ds, ps, err := collectSkinnedParts(b)
	if err != nil {
		return rep, err
	}
	for i, p := range ps {
		jointCount := len(ds[i].Skin.Joints)
		for v := range p.Mesh.Positions {
			infl := unpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v])
			if len(infl) > maxInfluences {
				rep.Limited += len(infl) - maxInfluences
			}
			fb := fallbackJointFor(p.Skin.Joints[v], jointCount)
			j4, w4, n := packInfluences(infl, maxInfluences, fb)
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
	var rep SkinWeightReport
	if math.IsNaN(threshold) || math.IsInf(threshold, 0) || threshold < 0 || threshold > 1 {
		return rep, fmt.Errorf("clean weights: threshold must be in [0, 1], got %g", threshold)
	}
	ds, ps, err := collectSkinnedParts(b)
	if err != nil {
		return rep, err
	}
	for i, p := range ps {
		jointCount := len(ds[i].Skin.Joints)
		for v := range p.Mesh.Positions {
			infl := unpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v])
			kept := infl[:0]
			for k, e := range infl {
				if k == 0 || e.weight >= threshold {
					kept = append(kept, e)
				} else {
					rep.Cleaned++
				}
			}
			fb := fallbackJointFor(p.Skin.Joints[v], jointCount)
			j4, w4, n := packInfluences(kept, 4, fb)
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
	var rep SkinWeightReport
	ds, ps, err := collectSkinnedParts(b)
	if err != nil {
		return rep, err
	}
	for i, p := range ps {
		jointCount := len(ds[i].Skin.Joints)
		for v := range p.Mesh.Positions {
			infl := unpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v])
			fb := fallbackJointFor(p.Skin.Joints[v], jointCount)
			j4, w4, n := packInfluences(infl, 4, fb)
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

		// Group coincident vertices (UV/normal seams) so smoothing never tears seams.
		keyToGroup := make(map[weldKey]int, nVerts)
		vertGroup := make([]int, nVerts)
		groupVerts := make([][]int, 0, nVerts)
		for v, pos := range p.Mesh.Positions {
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
		idx := p.Mesh.Indices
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
			m := make(map[uint16]float64, 4)
			invN := 1.0 / float64(len(members))
			for _, v := range members {
				infl := unpackInfluences(p.Skin.Joints[v], p.Skin.Weights[v])
				sum := 0.0
				for _, e := range infl {
					sum += e.weight
				}
				if sum <= 0 {
					m[fallbackJointFor(p.Skin.Joints[v], jointCount)] += invN
					continue
				}
				for _, e := range infl {
					m[e.joint] += (e.weight / sum) * invN
				}
			}
			normalizeSparseMap(m)
			cur[g] = m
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
			fb := fallbackJointFor(p.Skin.Joints[members[0]], jointCount)
			j4, w4, n := packInfluences(entries, 4, fb)
			for _, v := range members {
				p.Skin.Joints[v] = j4
				p.Skin.Weights[v] = w4
				rep.Smoothed++
				rep.Vertices++
				rep.MaxInfluences = max(rep.MaxInfluences, n)
			}
		}
	}
	return rep, nil
}

func normalizeSparseMap(m map[uint16]float64) {
	sum := 0.0
	for j, w := range m {
		if w <= 0 || math.IsNaN(w) || math.IsInf(w, 0) {
			delete(m, j)
			continue
		}
		sum += w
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
func buildMirrorBoneMap(sk *scenemodel.Skin) ([]uint16, int) {
	n := len(sk.Joints)
	m := make([]uint16, n)
	byName := make(map[string]int, n)
	for i, j := range sk.Joints {
		m[i] = uint16(i)
		if j != nil && j.Name != "" {
			if _, exists := byName[j.Name]; !exists {
				byName[j.Name] = i
			}
		}
	}
	pairs := 0
	for i, j := range sk.Joints {
		if j == nil || j.Name == "" {
			continue
		}
		swapped, ok := MirrorBoneName(j.Name)
		if !ok {
			continue
		}
		if other, found := byName[swapped]; found && other != i {
			m[i] = uint16(other)
			if i < other {
				pairs++
			}
		}
	}
	return m, pairs
}

// MirrorSkinWeights symmetrizes skin weights across the given axis ("x", "y" or "z")
// from the source side to the target side (dir: "+to-" or "-to+"), matching mirrored
// rest-pose positions via surface BVH barycentric interpolation and swapping L/R bone pairs.
func MirrorSkinWeights(b *scenemodel.Built, axis, dir string) (SkinWeightReport, error) {
	var rep SkinWeightReport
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

	ds, ps, err := collectSkinnedParts(b)
	if err != nil {
		return rep, err
	}

	const centerEps = 1e-5
	boneMaps := map[*scenemodel.Skin][]uint16{}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range ds {
		if _, ok := boneMaps[d.Skin]; !ok {
			bm, pairs := buildMirrorBoneMap(d.Skin)
			boneMaps[d.Skin] = bm
			rep.MirroredBones += pairs
			if !d.Skin.WorldSpace {
				jms[d.Skin] = skinRestJointMatrices(d.Skin)
			}
		}
	}

	for pi, p := range ps {
		d := ds[pi]
		sk := d.Skin
		bm := boneMaps[sk]
		jm := jms[sk]
		nVerts := len(p.Mesh.Positions)
		if nVerts == 0 {
			continue
		}

		// Evaluate rest world positions and snapshot original influences.
		wpos := make([][3]float64, nVerts)
		origJoints := slices.Clone(p.Skin.Joints)
		origWeights := slices.Clone(p.Skin.Weights)
		var srcVerts []int
		for v, pos := range p.Mesh.Positions {
			wp := pos
			if !sk.WorldSpace {
				wp = blendRestMatrix(origJoints[v], origWeights[v], jm).TransformPoint(pos)
			}
			wpos[v] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			if wpos[v][axisIdx]*srcSign >= -centerEps {
				srcVerts = append(srcVerts, v)
			}
		}

		// Build surface BVH over source-side triangles for accurate mirrored barycentric lookup.
		type triRef struct{ v0, v1, v2 int }
		var triRefs []triRef
		var triCoords [][3][3]float64
		addTri := func(i0, i1, i2 int) {
			if i0 >= nVerts || i1 >= nVerts || i2 >= nVerts {
				return
			}
			// Include triangles that have at least one vertex on the source side (or centerline).
			if wpos[i0][axisIdx]*srcSign < -centerEps &&
				wpos[i1][axisIdx]*srcSign < -centerEps &&
				wpos[i2][axisIdx]*srcSign < -centerEps {
				return
			}
			triRefs = append(triRefs, triRef{i0, i1, i2})
			triCoords = append(triCoords, [3][3]float64{wpos[i0], wpos[i1], wpos[i2]})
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
		bvh := newSurfaceBVH(triCoords)

		remap := func(j uint16) uint16 {
			if int(j) < len(bm) {
				return bm[j]
			}
			return j
		}

		jointCount := len(sk.Joints)
		for v := range nVerts {
			coord := wpos[v][axisIdx]
			if math.Abs(coord) <= centerEps {
				// Centerline vertex: average its weights with its L/R-swapped weights for exact symmetry.
				orig := unpackInfluences(origJoints[v], origWeights[v])
				entries := make([]jointWeight, 0, len(orig)*2)
				for _, e := range orig {
					entries = append(entries, jointWeight{joint: e.joint, weight: 0.5 * e.weight})
					entries = append(entries, jointWeight{joint: remap(e.joint), weight: 0.5 * e.weight})
				}
				fb := fallbackJointFor(origJoints[v], jointCount)
				j4, w4, n := packInfluences(entries, 4, fb)
				p.Skin.Joints[v] = j4
				p.Skin.Weights[v] = w4
				rep.Mirrored++
				rep.Vertices++
				rep.MaxInfluences = max(rep.MaxInfluences, n)
				continue
			}
			if coord*srcSign > centerEps {
				// Source side: keep original weights, count vertex stats.
				infl := unpackInfluences(origJoints[v], origWeights[v])
				rep.Vertices++
				rep.MaxInfluences = max(rep.MaxInfluences, len(infl))
				continue
			}

			// Target side: query mirrored position on the source side.
			q := wpos[v]
			q[axisIdx] = -q[axisIdx]

			var entries []jointWeight
			if ti, _ := bvh.closest(q, nil); ti >= 0 {
				tr := triRefs[ti]
				tc := triCoords[ti]
				_, u, vv := closestPointOnTri(q, tc[0], tc[1], tc[2])
				bw := [3]float64{1 - u - vv, u, vv}
				vs := [3]int{tr.v0, tr.v1, tr.v2}
				for ci := range 3 {
					if bw[ci] <= 1e-9 {
						continue
					}
					for _, e := range unpackInfluences(origJoints[vs[ci]], origWeights[vs[ci]]) {
						entries = append(entries, jointWeight{joint: remap(e.joint), weight: e.weight * bw[ci]})
					}
				}
			} else if len(srcVerts) > 0 {
				bestV, bestD2 := srcVerts[0], math.Inf(1)
				for _, sv := range srcVerts {
					d := sub3(q, wpos[sv])
					if d2 := dot3(d, d); d2 < bestD2 {
						bestD2, bestV = d2, sv
					}
				}
				for _, e := range unpackInfluences(origJoints[bestV], origWeights[bestV]) {
					entries = append(entries, jointWeight{joint: remap(e.joint), weight: e.weight})
				}
			}

			fb := remap(fallbackJointFor(origJoints[v], jointCount))
			j4, w4, n := packInfluences(entries, 4, fb)
			p.Skin.Joints[v] = j4
			p.Skin.Weights[v] = w4
			rep.Mirrored++
			rep.Vertices++
			rep.MaxInfluences = max(rep.MaxInfluences, n)
		}
	}
	return rep, nil
}

// TransferSkinWeights transfers the skeleton and vertex skin weights from the rigged
// source scene src onto the target scene dst using nearest-surface barycentric
// interpolation via surfaceBVH, with optional distance falloff and k-nearest vertex fallback.
// It returns a new built scene carrying src's skeleton hierarchy and dst's meshes bound to it.
func TransferSkinWeights(src, dst *scenemodel.Built, opts TransferWeightsOptions) (*scenemodel.Built, SkinWeightReport, error) {
	var rep SkinWeightReport
	if src == nil || dst == nil {
		return nil, rep, errors.New("transfer weights: both source and target scenes are required")
	}
	if opts.MaxDistance < 0 || math.IsNaN(opts.MaxDistance) || math.IsInf(opts.MaxDistance, 0) {
		return nil, rep, fmt.Errorf("transfer weights: max distance must be >= 0, got %g", opts.MaxDistance)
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

	// Cache existing dst rest matrices if dst was already skinned.
	dstJMs := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range dstDraws {
		if d.Skin != nil && !d.Skin.WorldSpace {
			if _, ok := dstJMs[d.Skin]; !ok {
				dstJMs[d.Skin] = skinRestJointMatrices(d.Skin)
			}
		}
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
			newPos := make([]math3d.Vec3, nVerts)
			var newNorm []math3d.Vec3
			if hasNorm {
				newNorm = make([]math3d.Vec3, nVerts)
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

				pt := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				var entries []jointWeight
				ti, dist := bvh.closest(pt, nil)
				if ti >= 0 {
					tr := srcTris[ti]
					tc := triCoords[ti]
					_, u, vv := closestPointOnTri(pt, tc[0], tc[1], tc[2])
					bw := [3]float64{1 - u - vv, u, vv}
					vs := [3]int{tr.v0, tr.v1, tr.v2}
					for ci := range 3 {
						if bw[ci] <= 1e-9 {
							continue
						}
						sv := &srcVerts[vs[ci]]
						for _, e := range unpackInfluences(sv.joints, sv.weights) {
							entries = append(entries, jointWeight{joint: e.joint, weight: e.weight * bw[ci]})
						}
					}
					entries = mergeJointWeights(entries)
					if opts.MaxDistance > 0 && dist > opts.MaxDistance {
						// Smooth distance falloff toward k-nearest vertex fallback.
						t := math.Min(1.0, (dist-opts.MaxDistance)/opts.MaxDistance)
						kn := kNearestWeights(pt)
						knSum := 0.0
						for _, e := range kn {
							knSum += e.weight
						}
						surfSum := 0.0
						for _, e := range entries {
							surfSum += e.weight
						}
						blended := make([]jointWeight, 0, len(entries)+len(kn))
						if surfSum > 0 && 1-t > 0 {
							for _, e := range entries {
								blended = append(blended, jointWeight{joint: e.joint, weight: (e.weight / surfSum) * (1 - t)})
							}
						}
						if knSum > 0 && t > 0 {
							for _, e := range kn {
								blended = append(blended, jointWeight{joint: e.joint, weight: (e.weight / knSum) * t})
							}
						}
						entries = mergeJointWeights(blended)
						rep.FallbackVertices++
					}
				} else {
					entries = kNearestWeights(pt)
					rep.FallbackVertices++
				}

				j4, w4, n := packInfluences(entries, 4, 0)
				joints[v] = j4
				weights[v] = w4
				rep.Transferred++
				rep.Vertices++
				rep.MaxInfluences = max(rep.MaxInfluences, n)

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
			p.Skin = &scenemodel.PartSkin{Joints: joints, Weights: weights}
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
