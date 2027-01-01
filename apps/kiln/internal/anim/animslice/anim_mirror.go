package animslice

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// AnimMirrorOptions configures MirrorGLBAnimation, the Blender-style X-flipped
// pose and animation clip mirror.
type AnimMirrorOptions struct {
	// Clip names the target animation clip in the GLB, or gives its 0-based index; when empty, all clips are mirrored.
	Clip string
	// Name sets the output clip name explicitly when mirroring a single clip.
	// When empty, in-place mirroring preserves the source clip name, Suffix
	// appends to it, and KeepOriginal appends "_mirrored" to it.
	Name string
	// Suffix is appended to each mirrored clip name when Name is empty.
	Suffix string
	// KeepSides reflects each channel on its own node instead of swapping it with the node's left/right counterpart, and keeps the morph weights and clip events as they are.
	KeepSides bool
	// Axis is the mirror plane normal axis: "x" (YZ plane, default), "y" (XZ plane), or "z" (XY plane).
	Axis string
	// KeepOriginal retains the original clip(s) alongside the newly mirrored clip(s).
	KeepOriginal bool
	// Replace, with KeepOriginal, puts a mirrored clip in the place of an existing one of its name instead of adding a second.
	Replace bool
	// Pairs maps left and right nodes to each other for bones whose names do not pair them, or, with PairsFirst, ahead of the names.
	Pairs      map[int]int
	PairsFirst bool
}

// AnimMirrorClipInfo summarizes one mirrored animation clip produced by MirrorGLBAnimation.
type AnimMirrorClipInfo struct {
	SourceName string  `json:"sourceName"`
	OutputName string  `json:"outputName"`
	Duration   float64 `json:"duration"`
	Channels   int     `json:"channels"`
}

// AnimMirrorReport summarizes the result of MirrorGLBAnimation.
type AnimMirrorReport struct {
	Axis string `json:"axis"`
	// FromRest is set when the bones took their counterparts' turns from the rest pose in model space instead of their keys.
	FromRest bool `json:"fromRest,omitempty"`
	// RestMismatch names the swapped bones, left or right, whose rest pose is not its counterpart's mirror image, which the counterpart's keys pose wrongly.
	RestMismatch        []string             `json:"restMismatch,omitempty"`
	ClipsMirrored       int                  `json:"clipsMirrored"`
	BonePairsSwapped    int                  `json:"bonePairsSwapped"`
	CenterBonesMirrored int                  `json:"centerBonesMirrored"`
	ChannelsMirrored    int                  `json:"channelsMirrored"`
	Clips               []AnimMirrorClipInfo `json:"clips"`
}

type amirrPairKey struct {
	a, b int
}

// MirrorGLBAnimation mirrors animation clips in a rigged binary glTF (.glb) across
// the chosen symmetry plane (default YZ plane, -axis x), swapping left/right paired
// bone channels, morph weights and the sides the clip events name, and reflecting translation and quaternion rotation channels while
// preserving all meshes, materials, skins, node hierarchies, and untouched clips.
func MirrorGLBAnimation(glb []byte, opts AnimMirrorOptions) ([]byte, AnimMirrorReport, error) {
	var rep AnimMirrorReport

	axis, axisIdx, err := amirrParseAxis(opts.Axis)
	if err != nil {
		return nil, rep, err
	}

	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animmirror: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("animmirror: input GLB contains no animations")
	}

	clipFilter := strings.TrimSpace(opts.Clip)
	targetSet := make(map[int]bool)
	if clipFilter != "" {
		idx := animcore.FindClipIndex(doc, clipFilter)
		if idx < 0 {
			return nil, rep, diag.Usagef("animmirror: clip %q not found (available: %v)", opts.Clip, animcore.AvailableClipNames(doc))
		}
		targetSet[idx] = true
	} else {
		for ai := range doc.Animations {
			targetSet[ai] = true
		}
	}

	explicitName := strings.TrimSpace(opts.Name)
	if explicitName != "" && len(targetSet) > 1 {
		return nil, rep, fmt.Errorf("animmirror: -name %q cannot be used when mirroring %d clips; specify -clip", explicitName, len(targetSet))
	}

	bonePairs := map[int]int{}
	if !opts.KeepSides {
		bonePairs = amirrMergePairs(amirrBuildBonePairs(doc), opts.Pairs, opts.PairsFirst)
	}
	swappedPairs := make(map[amirrPairKey]struct{})
	centerBones := make(map[int]struct{})
	totalChannels := 0

	var (
		entries   = make([]animcore.AsliceAnimEntry, 0, len(doc.Animations)+len(targetSet))
		appended  = make([]animcore.AsliceAnimEntry, 0, len(targetSet))
		clipInfos = make([]AnimMirrorClipInfo, 0, len(targetSet))
	)

	for ai, srcAnim := range doc.Animations {
		if !targetSet[ai] {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		outName := MirrorClipName(srcAnim.Name, ai, explicitName, strings.TrimSpace(opts.Suffix), opts.KeepOriginal)
		mirrored, chCount := amirrMirrorClip(doc, srcAnim, outName, axisIdx, !opts.KeepSides, bonePairs, swappedPairs, centerBones)
		totalChannels += chCount

		clipInfos = append(clipInfos, AnimMirrorClipInfo{
			SourceName: srcAnim.Name,
			OutputName: outName,
			Duration:   animcore.R6(AsliceClipDuration(&mirrored)),
			Channels:   chCount,
		})

		c := mirrored
		if opts.KeepOriginal {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			appended = append(appended, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c, MirrorEvents: !opts.KeepSides})
		} else {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c, MirrorEvents: !opts.KeepSides})
		}
	}
	if opts.Replace {
		for _, add := range appended {
			entries = slices.DeleteFunc(entries, func(e animcore.AsliceAnimEntry) bool {
				return e.KeepIndex >= 0 && doc.Animations[e.KeepIndex].Name == add.New.Name
			})
		}
	}
	entries = append(entries, appended...)

	outGLB, err := AsliceRepackGLB(glb, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("animmirror: repack glb: %w", err)
	}
	if _, err := modelfile.Load(outGLB, nil); err != nil {
		return nil, rep, fmt.Errorf("animmirror: verify output glb: %w", err)
	}

	rep = AnimMirrorReport{
		Axis:                axis,
		ClipsMirrored:       len(clipInfos),
		BonePairsSwapped:    len(swappedPairs),
		CenterBonesMirrored: len(centerBones),
		ChannelsMirrored:    totalChannels,
		Clips:               clipInfos,
		RestMismatch:        amirrRestMismatch(doc, axisIdx, swappedPairs),
	}
	return outGLB, rep, nil
}

// amirrMergePairs adds to first the pairs of second whose nodes it leaves alone; swap makes second the one that is kept whole.
func amirrMergePairs(first, second map[int]int, swap bool) map[int]int {
	if swap {
		first, second = second, first
	}
	out := maps.Clone(first)
	if out == nil {
		out = map[int]int{}
	}
	for a, b := range second {
		_, hasA := first[a]
		_, hasB := first[b]
		if !hasA && !hasB {
			out[a] = b
		}
	}
	return out
}

// amirrRestTurnTol is the angle in degrees two mirrored rest rotations may differ by, past what authoring tools round.
const amirrRestTurnTol = 2.0

// amirrRestMismatch returns the names of the lower-indexed bone of each swapped pair whose rest rotation is not the other's reflected across the plane.
func amirrRestMismatch(doc *gltf.Document, axisIdx int, swapped map[amirrPairKey]struct{}) []string {
	keys := slices.SortedFunc(maps.Keys(swapped), func(a, b amirrPairKey) int { return a.a - b.a })
	var out []string
	for _, k := range keys {
		a, b := doc.Nodes[k.a].Rotation, doc.Nodes[k.b].Rotation
		r := []float32{b.X, b.Y, b.Z, b.W}
		amirrMirrorRotation(r, axisIdx)
		dot := math.Abs(float64(a.Norm().Dot(math3d.Quat{X: r[0], Y: r[1], Z: r[2], W: r[3]})))
		if 2*math.Acos(min(1, dot))*180/math.Pi > amirrRestTurnTol {
			out = append(out, doc.Nodes[k.a].Name)
		}
	}
	return out
}

func amirrParseAxis(raw string) (string, int, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "x":
		return "x", 0, nil
	case "y":
		return "y", 1, nil
	case "z":
		return "z", 2, nil
	default:
		return "", -1, fmt.Errorf("animmirror: invalid axis %q (want x, y, or z)", raw)
	}
}

// MirrorClipName is the name MirrorGLBAnimation gives the mirrored copy of clip index, named srcName: explicitName, else srcName with suffix, else srcName itself, or srcName_mirrored when the original stays.
func MirrorClipName(srcName string, index int, explicitName, suffix string, keepOriginal bool) string {
	if explicitName != "" {
		return explicitName
	}
	if suffix != "" {
		if srcName == "" {
			return fmt.Sprintf("clip_%d%s", index, suffix)
		}
		return srcName + suffix
	}
	if !keepOriginal {
		return srcName
	}
	if srcName == "" {
		return fmt.Sprintf("clip_%d_mirrored", index)
	}
	return srcName + "_mirrored"
}

func amirrMirrorClip(
	doc *gltf.Document,
	src gltf.Animation,
	outName string,
	axisIdx int,
	swapSides bool,
	bonePairs map[int]int,
	swappedPairs map[amirrPairKey]struct{},
	centerBones map[int]struct{},
) (animcore.AsliceClip, int) {
	extracted := amirrExtractClip(src)
	extracted.Name = outName

	for i := range extracted.Channels {
		ch := &extracted.Channels[i]
		if opp, ok := bonePairs[ch.Node]; ok {
			key := amirrPairKey{a: min(ch.Node, opp), b: max(ch.Node, opp)}
			swappedPairs[key] = struct{}{}
			ch.Node = opp
		} else {
			centerBones[ch.Node] = struct{}{}
		}

		switch ch.Path {
		case "translation":
			amirrMirrorTranslation(ch.Values, axisIdx)
		case "rotation":
			if ch.Interpolation == "CUBICSPLINE" {
				amirrMirrorRotationCubic(ch.Values, axisIdx)
			} else {
				amirrMirrorRotation(ch.Values, axisIdx)
			}
		case "weights":
			if swapSides {
				amirrSwapMorphs(ch.Values, ch.Stride, amirrMorphPairs(doc, ch.Node))
			}
		case "scale":
			// Scale remains unchanged under mirror reflection.
		}
	}
	return extracted, len(extracted.Channels)
}

// amirrMorphPairs returns the left and right morph targets of node's mesh, paired by their names as bones are.
func amirrMorphPairs(doc *gltf.Document, node int) [][2]int {
	if node < 0 || node >= len(doc.Nodes) || doc.Nodes[node].Mesh < 0 || doc.Nodes[node].Mesh >= len(doc.Meshes) {
		return nil
	}
	names := doc.Meshes[doc.Nodes[node].Mesh].MorphTargetNames()
	var pairs [][2]int
	for i, name := range names {
		for _, other := range amirrOppositeNames(name) {
			if j := slices.Index(names, other); j >= 0 {
				if i < j {
					pairs = append(pairs, [2]int{i, j})
				}
				break
			}
		}
	}
	return pairs
}

// amirrSwapMorphs exchanges the weights of each pair in every group of stride values, which are keys and, in a CUBICSPLINE channel, their tangents.
func amirrSwapMorphs(vals []float32, stride int, pairs [][2]int) {
	if stride <= 0 {
		return
	}
	for at := 0; at+stride <= len(vals); at += stride {
		for _, p := range pairs {
			if p[1] < stride {
				vals[at+p[0]], vals[at+p[1]] = vals[at+p[1]], vals[at+p[0]]
			}
		}
	}
}

// amirrExtractClip is AsliceExtractClip that keeps a well-formed CUBICSPLINE channel's tangents instead of sampling it at its keys.
func amirrExtractClip(src gltf.Animation) animcore.AsliceClip {
	clip := AsliceExtractClip(src)
	i := 0
	for _, ch := range src.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		if ch.Interpolation == gltf.InterpolationCubicSpline && len(ch.Values) == 3*ch.Stride*len(ch.Times) {
			clip.Channels[i].Interpolation = "CUBICSPLINE"
			clip.Channels[i].Values = slices.Clone(ch.Values)
		}
		i++
	}
	return clip
}

// amirrMirrorRotationCubic reflects CUBICSPLINE rotation triplets (inTangent, value, outTangent) like amirrMirrorRotation: tangents are reflected without normalizing, values are normalized, and nothing is unwrapped, since flipping a key's sign would break its tangents.
func amirrMirrorRotationCubic(vals []float32, axisIdx int) {
	for i := 0; i+11 < len(vals); i += 12 {
		for k := range 3 {
			off := i + 4*k
			q := [4]float64{float64(vals[off]), float64(vals[off+1]), float64(vals[off+2]), float64(vals[off+3])}
			for c := range 3 {
				if c != axisIdx {
					q[c] = -q[c]
				}
			}
			if k == 1 {
				n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
				if n < 1e-12 {
					q = [4]float64{0, 0, 0, 1}
				} else {
					for c := range q {
						q[c] /= n
					}
				}
			}
			for c := range q {
				vals[off+c] = amirrCleanZero(float32(q[c]))
			}
		}
	}
}

func amirrCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func amirrMirrorTranslation(vals []float32, axisIdx int) {
	for i := 0; i+2 < len(vals); i += 3 {
		vals[i+axisIdx] = amirrCleanZero(-vals[i+axisIdx])
	}
}

// amirrMirrorRotation reflects unit quaternions (x, y, z, w) across the plane
// perpendicular to axisIdx via M * R * M, preserving right-handed rotations.
//
//   - axis x (YZ plane): (qx, -qy, -qz, qw)
//   - axis y (XZ plane): (-qx, qy, -qz, qw)
//   - axis z (XY plane): (-qx, -qy, qz, qw)
func amirrMirrorRotation(vals []float32, axisIdx int) {
	for i := 0; i+3 < len(vals); i += 4 {
		qx := float64(vals[i])
		qy := float64(vals[i+1])
		qz := float64(vals[i+2])
		qw := float64(vals[i+3])

		switch axisIdx {
		case 0:
			qy = -qy
			qz = -qz
		case 1:
			qx = -qx
			qz = -qz
		case 2:
			qx = -qx
			qy = -qy
		}

		n := math.Sqrt(qx*qx + qy*qy + qz*qz + qw*qw)
		if n < 1e-12 {
			vals[i], vals[i+1], vals[i+2], vals[i+3] = 0, 0, 0, 1
			continue
		}
		inv := 1.0 / n
		vals[i] = amirrCleanZero(float32(qx * inv))
		vals[i+1] = amirrCleanZero(float32(qy * inv))
		vals[i+2] = amirrCleanZero(float32(qz * inv))
		vals[i+3] = amirrCleanZero(float32(qw * inv))
	}
	amirrUnwrapQuats(vals)
}

func amirrUnwrapQuats(vals []float32) {
	for i := 4; i+3 < len(vals); i += 4 {
		dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
		if dot < 0 {
			vals[i] = amirrCleanZero(-vals[i])
			vals[i+1] = amirrCleanZero(-vals[i+1])
			vals[i+2] = amirrCleanZero(-vals[i+2])
			vals[i+3] = amirrCleanZero(-vals[i+3])
		}
	}
}

// amirrBuildBonePairs returns a symmetric map of left/right paired node indices
// across the document's skeleton and node hierarchy.
func amirrBuildBonePairs(doc *gltf.Document) map[int]int {
	nameToIdx := make(map[string]int, len(doc.Nodes))

	// Prioritize skin joint nodes if duplicate node names exist.
	for _, skin := range doc.Skins {
		for _, j := range skin.Joints {
			if j >= 0 && j < len(doc.Nodes) {
				if name := doc.Nodes[j].Name; name != "" {
					if _, exists := nameToIdx[name]; !exists {
						nameToIdx[name] = j
					}
				}
			}
		}
	}
	for i, n := range doc.Nodes {
		if n.Name != "" {
			if _, exists := nameToIdx[n.Name]; !exists {
				nameToIdx[n.Name] = i
			}
		}
	}

	pairs := make(map[int]int)
	for i, n := range doc.Nodes {
		if _, paired := pairs[i]; paired || n.Name == "" {
			continue
		}
		for _, cand := range amirrOppositeNames(n.Name) {
			j, ok := nameToIdx[cand]
			if !ok || j == i {
				continue
			}
			if _, already := pairs[j]; already {
				continue
			}
			pairs[i] = j
			pairs[j] = i
			break
		}
	}
	return pairs
}

type amirrTokenPair struct {
	a, b string
}

var amirrSuffixPairs = []amirrTokenPair{
	{".Left", ".Right"},
	{"_Left", "_Right"},
	{"-Left", "-Right"},
	{" Left", " Right"},
	{".left", ".right"},
	{"_left", "_right"},
	{"-left", "-right"},
	{" left", " right"},
	{".LEFT", ".RIGHT"},
	{"_LEFT", "_RIGHT"},
	{"-LEFT", "-RIGHT"},
	{" LEFT", " RIGHT"},
	{".L", ".R"},
	{"_L", "_R"},
	{"-L", "-R"},
	{" L", " R"},
	{".l", ".r"},
	{"_l", "_r"},
	{"-l", "-r"},
	{" l", " r"},
}

var amirrPrefixPairs = []amirrTokenPair{
	{"Left", "Right"},
	{"left", "right"},
	{"LEFT", "RIGHT"},
	{"L_", "R_"},
	{"l_", "r_"},
	{"L.", "R."},
	{"l.", "r."},
	{"L-", "R-"},
	{"l-", "r-"},
	{"L ", "R "},
}

var amirrMidPairs = []amirrTokenPair{
	{"Left", "Right"},
	{"left", "right"},
	{"LEFT", "RIGHT"},
	{"_L_", "_R_"},
	{".L.", ".R."},
	{"-L-", "-R-"},
	{" L ", " R "},
	{"_l_", "_r_"},
	{".l.", ".r."},
	{"-l-", "-r-"},
	{" l ", " r "},
	{":L_", ":R_"},
	{":l_", ":r_"},
}

// amirrOppositeNames returns ordered candidate opposite-side bone names for name
// across Blender, Mixamo, Unreal, and Unity naming conventions.
func amirrOppositeNames(name string) []string {
	var cands []string
	add := func(s string) {
		if s != "" && s != name && !slices.Contains(cands, s) {
			cands = append(cands, s)
		}
	}

	// 1. Direct side suffixes (e.g. UpperArm.L, Leg_R, Hand-l, Arm_Left).
	for _, p := range amirrSuffixPairs {
		if strings.HasSuffix(name, p.a) {
			add(strings.TrimSuffix(name, p.a) + p.b)
		} else if strings.HasSuffix(name, p.b) {
			add(strings.TrimSuffix(name, p.b) + p.a)
		}
	}

	// 2. Blender numeric-suffixed side markers (e.g. Arm.L.001 <-> Arm.R.001).
	if stem, numSuffix, ok := amirrSplitNumericSuffix(name); ok {
		for _, p := range amirrSuffixPairs {
			if strings.HasSuffix(stem, p.a) {
				add(strings.TrimSuffix(stem, p.a) + p.b + numSuffix)
			} else if strings.HasSuffix(stem, p.b) {
				add(strings.TrimSuffix(stem, p.b) + p.a + numSuffix)
			}
		}
	}

	// 3. Direct side prefixes (e.g. LeftArm, RightHand, L_Thigh, R_Foot).
	for _, p := range amirrPrefixPairs {
		if strings.HasPrefix(name, p.a) {
			add(p.b + strings.TrimPrefix(name, p.a))
		} else if strings.HasPrefix(name, p.b) {
			add(p.a + strings.TrimPrefix(name, p.b))
		}
	}

	// 4. Mid-string / namespace-prefixed markers (e.g. mixamorig:LeftHand, Bip01_L_Hand).
	for _, p := range amirrMidPairs {
		if strings.Contains(name, p.a) {
			add(strings.ReplaceAll(name, p.a, p.b))
		}
		if strings.Contains(name, p.b) {
			add(strings.ReplaceAll(name, p.b, p.a))
		}
	}

	return cands
}

func amirrSplitNumericSuffix(name string) (stem, suffix string, ok bool) {
	i := len(name)
	for i > 0 && name[i-1] >= '0' && name[i-1] <= '9' {
		i--
	}
	if i == len(name) || i <= 1 {
		return "", "", false
	}
	sep := name[i-1]
	if sep != '.' && sep != '_' && sep != '-' {
		return "", "", false
	}
	return name[:i-1], name[i-1:], true
}
