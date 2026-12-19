package animslice

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// AnimMirrorXOptions configures MirrorAnimXGLB and MirrorAnimXGLBBytes,
// mirroring GLB skeletal or node animations across the YZ plane (X -> -X).
type AnimMirrorXOptions struct {
	// Clip targets a single animation clip by name or 0-based index.
	// When empty, all clips in the GLB are mirrored.
	Clip string
	// SwapLR swaps animation channel targets between matched Left/Right bone pairs.
	// When false, transforms are reflected in-place without swapping targets.
	SwapLR bool
	// Rename sets an explicit name for the mirrored clip when targeting a single clip.
	Rename string
	// Suffix appends a string (e.g. "_mirrored") to each mirrored clip name when non-empty.
	Suffix string
	// Append keeps the original clip(s) and appends the mirrored clip(s) to the output GLB.
	Append bool
}

// DefaultAnimMirrorXOptions returns the default options for MirrorAnimXGLB.
func DefaultAnimMirrorXOptions() AnimMirrorXOptions {
	return AnimMirrorXOptions{
		SwapLR: true,
	}
}

// AnimMirrorXClipReport summarizes one mirrored animation clip.
type AnimMirrorXClipReport struct {
	SourceName       string  `json:"sourceName"`
	OutputName       string  `json:"outputName"`
	Duration         float64 `json:"duration"`
	Channels         int     `json:"channels"`
	SwappedChannels  int     `json:"swappedChannels"`
	MirroredChannels int     `json:"mirroredChannels"`
}

// AnimMirrorXReport summarizes the result of MirrorAnimXGLB / MirrorAnimXGLBBytes.
type AnimMirrorXReport struct {
	ProcessedClips   int                     `json:"processedClips"`
	PairedLRNodes    int                     `json:"pairedLRNodes"`
	SwappedChannels  int                     `json:"swappedChannels"`
	MirroredChannels int                     `json:"mirroredChannels"`
	Append           bool                    `json:"append"`
	Clips            []AnimMirrorXClipReport `json:"clips"`
}

// MirrorAnimXGLB reads a binary glTF (.glb) from inPath, mirrors its animation(s)
// across the YZ plane (X -> -X), and writes the resulting GLB atomically to outPath.
func MirrorAnimXGLB(inPath, outPath string, opts AnimMirrorXOptions) (AnimMirrorXReport, error) {
	var rep AnimMirrorXReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animmirrorx: input path must not be empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animmirrorx: output path must not be empty")
	}

	in, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animmirrorx: read input: %w", err)
	}
	out, rep, err := MirrorAnimXGLBBytes(in, opts)
	if err != nil {
		return rep, err
	}
	if err := amrxWriteFileAtomic(outPath, out); err != nil {
		return rep, fmt.Errorf("animmirrorx: write output: %w", err)
	}
	return rep, nil
}

// MirrorAnimXGLBBytes mirrors animation clips in a binary glTF (.glb) byte slice
// across the YZ plane (X -> -X), optionally pairing and swapping Left/Right bone
// channel targets and appending the mirrored clips alongside the originals.
func MirrorAnimXGLBBytes(in []byte, opts AnimMirrorXOptions) ([]byte, AnimMirrorXReport, error) {
	var rep AnimMirrorXReport

	doc, err := gltf.Load(in, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animmirrorx: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("animmirrorx: input GLB contains no animations")
	}

	clipFilter := strings.TrimSpace(opts.Clip)
	targetSet := make(map[int]bool, len(doc.Animations))
	if clipFilter != "" {
		idx := amrxFindClip(doc, clipFilter)
		if idx < 0 {
			return nil, rep, fmt.Errorf("animmirrorx: clip %q not found (available: %v)", opts.Clip, animcore.AvailableClipNames(doc))
		}
		targetSet[idx] = true
	} else {
		for ai := range doc.Animations {
			targetSet[ai] = true
		}
	}

	rename := strings.TrimSpace(opts.Rename)
	if rename != "" && len(targetSet) > 1 {
		return nil, rep, fmt.Errorf("animmirrorx: rename %q cannot be used when mirroring %d clips; specify -clip", rename, len(targetSet))
	}

	var bonePairs map[int]int
	if opts.SwapLR {
		bonePairs = amrxBuildBonePairs(doc)
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations)+len(targetSet))
	appended := make([]animcore.AsliceAnimEntry, 0, len(targetSet))
	clipReports := make([]AnimMirrorXClipReport, 0, len(targetSet))
	totalSwapped := 0
	totalMirrored := 0

	for ai, srcAnim := range doc.Animations {
		if !targetSet[ai] {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		outName := amrxOutputClipName(srcAnim.Name, ai, rename, opts.Suffix, opts.Append)
		mirrored, swapped, mirroredCh := amrxMirrorClip(srcAnim, outName, bonePairs)
		totalSwapped += swapped
		totalMirrored += mirroredCh

		clipReports = append(clipReports, AnimMirrorXClipReport{
			SourceName:       srcAnim.Name,
			OutputName:       outName,
			Duration:         animcore.R6(AsliceClipDuration(&mirrored)),
			Channels:         len(mirrored.Channels),
			SwappedChannels:  swapped,
			MirroredChannels: mirroredCh,
		})

		c := mirrored
		if opts.Append {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			appended = append(appended, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c})
		} else {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c})
		}
	}
	entries = append(entries, appended...)

	outGLB, err := AsliceRepackGLB(in, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("animmirrorx: repack glb: %w", err)
	}
	if _, err := gltf.Load(outGLB, nil); err != nil {
		return nil, rep, fmt.Errorf("animmirrorx: verify output glb: %w", err)
	}

	rep = AnimMirrorXReport{
		ProcessedClips:   len(clipReports),
		PairedLRNodes:    len(bonePairs),
		SwappedChannels:  totalSwapped,
		MirroredChannels: totalMirrored,
		Append:           opts.Append,
		Clips:            clipReports,
	}
	return outGLB, rep, nil
}

func amrxFindClip(doc *gltf.Document, selector string) int {
	if idx := animcore.FindAnimationIndex(doc, selector); idx >= 0 {
		return idx
	}
	if idx, err := strconv.Atoi(selector); err == nil && idx >= 0 && idx < len(doc.Animations) {
		return idx
	}
	return -1
}

func amrxOutputClipName(srcName string, index int, rename, suffix string, appendMode bool) string {
	if rename != "" {
		return rename
	}
	if suffix != "" {
		if srcName == "" {
			return fmt.Sprintf("clip_%d%s", index, suffix)
		}
		return srcName + suffix
	}
	if appendMode {
		if srcName == "" {
			return fmt.Sprintf("clip_%d_mirrored", index)
		}
		return srcName + "_mirrored"
	}
	return srcName
}

func amrxExtractClip(a gltf.Animation) animcore.AsliceClip {
	channels := make([]animcore.AsliceChannel, 0, len(a.Channels))
	for _, ch := range a.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		interp := "LINEAR"
		switch ch.Interpolation {
		case gltf.InterpolationStep:
			interp = "STEP"
		case gltf.InterpolationCubicSpline:
			if len(ch.Values) == 3*ch.Stride*len(ch.Times) {
				interp = "CUBICSPLINE"
			}
		}
		times := slices.Clone(ch.Times)
		var vals []float32
		if ch.Interpolation == gltf.InterpolationCubicSpline && interp != "CUBICSPLINE" {
			vals = make([]float32, 0, len(times)*ch.Stride)
			for _, t := range times {
				vals = append(vals, animcore.SampleOrigChannelFlat(ch, t)...)
			}
		} else {
			vals = slices.Clone(ch.Values)
		}
		channels = append(channels, animcore.AsliceChannel{
			Node:          ch.TargetNode,
			Path:          string(ch.Path),
			Interpolation: interp,
			Times:         times,
			Values:        vals,
			Stride:        ch.Stride,
		})
	}
	return animcore.AsliceClip{
		Name:     a.Name,
		Channels: channels,
	}
}

func amrxMirrorClip(src gltf.Animation, outName string, bonePairs map[int]int) (clip animcore.AsliceClip, swapped, mirrored int) {
	clip = amrxExtractClip(src)
	clip.Name = outName

	for i := range clip.Channels {
		ch := &clip.Channels[i]
		if bonePairs != nil {
			if opp, ok := bonePairs[ch.Node]; ok {
				ch.Node = opp
				swapped++
			}
		}

		switch ch.Path {
		case "translation":
			amrxMirrorTranslationX(ch.Values)
			mirrored++
		case "rotation":
			if ch.Interpolation == "CUBICSPLINE" {
				amrxMirrorRotationCubicX(ch.Values)
			} else {
				amrxMirrorRotationX(ch.Values)
			}
			mirrored++
		case "scale", "weights":
			// Scale and morph weights are invariant under X-plane reflection.
		}
	}
	return clip, swapped, mirrored
}

func amrxCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

// amrxMirrorTranslationX reflects VEC3 translation values (and CUBICSPLINE tangents)
// across the YZ plane: (tx, ty, tz) -> (-tx, ty, tz).
func amrxMirrorTranslationX(vals []float32) {
	for i := 0; i+2 < len(vals); i += 3 {
		vals[i] = amrxCleanZero(-vals[i])
	}
}

// amrxMirrorRotationX reflects unit quaternions across the YZ plane via M * R * M:
// (qx, qy, qz, qw) -> (qx, -qy, -qz, qw), preserving unit length.
func amrxMirrorRotationX(vals []float32) {
	for i := 0; i+3 < len(vals); i += 4 {
		amrxReflectQuatAt(vals, i, true)
	}
}

// amrxMirrorRotationCubicX reflects CUBICSPLINE rotation triplets
// (inTangent, value, outTangent) across the YZ plane. Tangents are reflected
// linearly without normalization; quaternion values are normalized.
func amrxMirrorRotationCubicX(vals []float32) {
	for i := 0; i+11 < len(vals); i += 12 {
		amrxReflectQuatAt(vals, i, false)
		amrxReflectQuatAt(vals, i+4, true)
		amrxReflectQuatAt(vals, i+8, false)
	}
}

func amrxReflectQuatAt(vals []float32, off int, normalize bool) {
	qx := float64(vals[off])
	qy := -float64(vals[off+1])
	qz := -float64(vals[off+2])
	qw := float64(vals[off+3])

	if !normalize {
		vals[off] = amrxCleanZero(float32(qx))
		vals[off+1] = amrxCleanZero(float32(qy))
		vals[off+2] = amrxCleanZero(float32(qz))
		vals[off+3] = amrxCleanZero(float32(qw))
		return
	}

	n := math.Sqrt(qx*qx + qy*qy + qz*qz + qw*qw)
	if n < 1e-12 {
		vals[off], vals[off+1], vals[off+2], vals[off+3] = 0, 0, 0, 1
		return
	}
	inv := 1.0 / n
	vals[off] = amrxCleanZero(float32(qx * inv))
	vals[off+1] = amrxCleanZero(float32(qy * inv))
	vals[off+2] = amrxCleanZero(float32(qz * inv))
	vals[off+3] = amrxCleanZero(float32(qw * inv))
}

// amrxBuildBonePairs returns a symmetric 1-to-1 map of Left/Right paired node
// indices that exist in doc.Nodes.
func amrxBuildBonePairs(doc *gltf.Document) map[int]int {
	nameToIdx := make(map[string]int, len(doc.Nodes))

	// Prioritize skin joint nodes when duplicate node names exist.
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
		for _, cand := range amrxOppositeNames(n.Name) {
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

type amrxTokenPair struct {
	a, b string
}

var amrxSuffixPairs = []amrxTokenPair{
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

var amrxPrefixPairs = []amrxTokenPair{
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

var amrxMidPairs = []amrxTokenPair{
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

// amrxOppositeNames returns ordered candidate opposite-side bone names across
// Blender, Mixamo, Unreal, and Unity naming conventions.
func amrxOppositeNames(name string) []string {
	var cands []string
	add := func(s string) {
		if s != "" && s != name && !slices.Contains(cands, s) {
			cands = append(cands, s)
		}
	}

	// 1. Direct side suffixes (e.g. Arm.L, Leg_R, Hand-l, Arm_Left).
	for _, p := range amrxSuffixPairs {
		if strings.HasSuffix(name, p.a) {
			add(strings.TrimSuffix(name, p.a) + p.b)
		} else if strings.HasSuffix(name, p.b) {
			add(strings.TrimSuffix(name, p.b) + p.a)
		}
	}

	// 2. Blender numeric-suffixed side markers (e.g. Arm.L.001 <-> Arm.R.001).
	if stem, numSuffix, ok := amrxSplitNumericSuffix(name); ok {
		for _, p := range amrxSuffixPairs {
			if strings.HasSuffix(stem, p.a) {
				add(strings.TrimSuffix(stem, p.a) + p.b + numSuffix)
			} else if strings.HasSuffix(stem, p.b) {
				add(strings.TrimSuffix(stem, p.b) + p.a + numSuffix)
			}
		}
	}

	// 3. Direct side prefixes (e.g. LeftLeg, RightLeg, L_Arm, R_Arm).
	for _, p := range amrxPrefixPairs {
		if strings.HasPrefix(name, p.a) {
			add(p.b + strings.TrimPrefix(name, p.a))
		} else if strings.HasPrefix(name, p.b) {
			add(p.a + strings.TrimPrefix(name, p.b))
		}
	}

	// 4. Mid-string / namespace-prefixed markers (e.g. mixamorig:LeftArm, Bip01_L_Hand).
	for _, p := range amrxMidPairs {
		if strings.Contains(name, p.a) {
			add(strings.ReplaceAll(name, p.a, p.b))
		}
		if strings.Contains(name, p.b) {
			add(strings.ReplaceAll(name, p.b, p.a))
		}
	}

	return cands
}

func amrxSplitNumericSuffix(name string) (stem, suffix string, ok bool) {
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

func amrxWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".kiln-animmirrorx-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}
