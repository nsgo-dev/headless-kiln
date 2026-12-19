package animslice

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// AnimMirrorOptions configures MirrorGLBAnimation, the Blender-style X-flipped
// pose and animation clip mirror.
type AnimMirrorOptions struct {
	// Clip names the target animation clip in the GLB; when empty, all clips are mirrored.
	Clip string
	// Name sets the output clip name explicitly when mirroring a single clip.
	// When empty, in-place mirroring preserves the source clip name and KeepOriginal
	// appends "_mirrored" to the source clip name.
	Name string
	// Axis is the mirror plane normal axis: "x" (YZ plane, default), "y" (XZ plane), or "z" (XY plane).
	Axis string
	// KeepOriginal retains the original clip(s) alongside the newly mirrored clip(s).
	KeepOriginal bool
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
	Axis                string               `json:"axis"`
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
// bone channels and reflecting translation and quaternion rotation channels while
// preserving all meshes, materials, skins, node hierarchies, and untouched clips.
func MirrorGLBAnimation(glb []byte, opts AnimMirrorOptions) ([]byte, AnimMirrorReport, error) {
	var rep AnimMirrorReport

	axis, axisIdx, err := amirrParseAxis(opts.Axis)
	if err != nil {
		return nil, rep, err
	}

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animmirror: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("animmirror: input GLB contains no animations")
	}

	clipFilter := strings.TrimSpace(opts.Clip)
	targetSet := make(map[int]bool)
	if clipFilter != "" {
		idx := animcore.FindAnimationIndex(doc, clipFilter)
		if idx < 0 {
			return nil, rep, fmt.Errorf("animmirror: clip %q not found (available: %v)", opts.Clip, animcore.AvailableClipNames(doc))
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

	bonePairs := amirrBuildBonePairs(doc)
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

		outName := amirrOutputClipName(srcAnim.Name, ai, explicitName, opts.KeepOriginal)
		mirrored, chCount := amirrMirrorClip(srcAnim, outName, axisIdx, bonePairs, swappedPairs, centerBones)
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
			appended = append(appended, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c})
		} else {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c})
		}
	}
	entries = append(entries, appended...)

	outGLB, err := AsliceRepackGLB(glb, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("animmirror: repack glb: %w", err)
	}
	if _, err := gltf.Load(outGLB, nil); err != nil {
		return nil, rep, fmt.Errorf("animmirror: verify output glb: %w", err)
	}

	rep = AnimMirrorReport{
		Axis:                axis,
		ClipsMirrored:       len(clipInfos),
		BonePairsSwapped:    len(swappedPairs),
		CenterBonesMirrored: len(centerBones),
		ChannelsMirrored:    totalChannels,
		Clips:               clipInfos,
	}
	return outGLB, rep, nil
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

func amirrOutputClipName(srcName string, index int, explicitName string, keepOriginal bool) string {
	if explicitName != "" {
		return explicitName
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
	src gltf.Animation,
	outName string,
	axisIdx int,
	bonePairs map[int]int,
	swappedPairs map[amirrPairKey]struct{},
	centerBones map[int]struct{},
) (animcore.AsliceClip, int) {
	extracted := AsliceExtractClip(src)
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
			amirrMirrorRotation(ch.Values, axisIdx)
		case "scale", "weights":
			// Scale and morph weights remain unchanged under mirror reflection.
		}
	}
	return extracted, len(extracted.Channels)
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
