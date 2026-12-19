package animslice

import (
	"bytes"
	"encoding/json"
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

const (
	armtDefaultAxes = "xz"
)

// AnimRootMotionOptions configures ExtractAnimRootMotionGLB and ExtractAnimRootMotionGLBBytes.
type AnimRootMotionOptions struct {
	// RootNode optionally names the root/hips bone (e.g. "Hips" or "Root").
	// When empty, the highest-hierarchy animated node with a translation channel is selected per clip.
	RootNode string
	// Axes selects which translation axes to extract and optionally lock: "xz" (default), "xyz", "x", or "z".
	Axes string
	// InPlace locks the extracted axes on the root node to frame 0 in the output GLB while preserving unlocked axes.
	InPlace bool
	// Clip optionally selects a single animation clip by exact name or 0-based index; empty processes all clips.
	Clip string
	// CurvePath optionally writes the extracted root-motion trajectory report as JSON to this file path.
	CurvePath string
}

// DefaultAnimRootMotionOptions returns the default options for root-motion extraction and in-place baking.
func DefaultAnimRootMotionOptions() AnimRootMotionOptions {
	return AnimRootMotionOptions{
		Axes:    armtDefaultAxes,
		InPlace: true,
	}
}

// AnimRootMotionSample holds one keyframe sample along the root node's translation trajectory.
type AnimRootMotionSample struct {
	Time  float64    `json:"time"`
	Pos   [3]float64 `json:"pos"`
	Delta [3]float64 `json:"delta"`
}

// AnimRootMotionClip summarizes extracted root-motion metrics and trajectory samples for one animation clip.
type AnimRootMotionClip struct {
	Name              string                 `json:"name"`
	RootNode          string                 `json:"rootNode"`
	Duration          float64                `json:"duration"`
	Keyframes         int                    `json:"keyframes"`
	StartPos          [3]float64             `json:"startPos"`
	EndPos            [3]float64             `json:"endPos"`
	TotalDisplacement [3]float64             `json:"totalDisplacement"`
	Distance          float64                `json:"distance"`
	NetDistance       float64                `json:"netDistance"`
	AvgSpeed          float64                `json:"avgSpeed"`
	Samples           []AnimRootMotionSample `json:"samples"`
}

// AnimRootMotionReport summarizes root-motion extraction and optional in-place baking across processed clips.
type AnimRootMotionReport struct {
	Input          string               `json:"input,omitempty"`
	Output         string               `json:"output,omitempty"`
	CurvePath      string               `json:"curvePath,omitempty"`
	Axes           string               `json:"axes"`
	InPlace        bool                 `json:"inPlace"`
	ProcessedClips int                  `json:"processedClips"`
	Clips          []AnimRootMotionClip `json:"clips"`
}

// ExtractAnimRootMotionGLB extracts root-motion translation trajectories and speed metrics from inPath,
// optionally writes the trajectory curve JSON to opts.CurvePath, and when opts.InPlace is true and outPath
// is non-empty, writes the in-place baked GLB atomically to outPath.
func ExtractAnimRootMotionGLB(inPath, outPath string, opts AnimRootMotionOptions) (AnimRootMotionReport, error) {
	var rep AnimRootMotionReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animrootmotion: input path is required")
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animrootmotion: read %q: %w", inPath, err)
	}

	outGLB, rep, err := ExtractAnimRootMotionGLBBytes(glb, opts)
	if err != nil {
		return rep, err
	}
	rep.Input = inPath

	if opts.InPlace && strings.TrimSpace(outPath) != "" {
		if err := armtWriteFileAtomic(outPath, outGLB); err != nil {
			return rep, fmt.Errorf("animrootmotion: write %q: %w", outPath, err)
		}
		rep.Output = outPath
	}

	if curvePath := strings.TrimSpace(opts.CurvePath); curvePath != "" {
		rep.CurvePath = curvePath
		if err := armtWriteJSONAtomic(curvePath, rep); err != nil {
			return rep, fmt.Errorf("animrootmotion: write curve %q: %w", curvePath, err)
		}
	}

	return rep, nil
}

// ExtractAnimRootMotionGLBBytes extracts root-motion trajectories from raw GLB bytes and,
// when opts.InPlace is true, returns the deterministic repacked GLB with extracted root axes locked to frame 0.
// When opts.InPlace is false, the returned GLB slice is nil and no repacking is performed.
func ExtractAnimRootMotionGLBBytes(glb []byte, opts AnimRootMotionOptions) ([]byte, AnimRootMotionReport, error) {
	var rep AnimRootMotionReport

	axesName, mask, err := armtParseAxes(opts.Axes)
	if err != nil {
		return nil, rep, err
	}

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animrootmotion: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return nil, rep, errors.New("animrootmotion: input GLB contains no animations")
	}

	targetClipIdx := -1
	if clipSpec := strings.TrimSpace(opts.Clip); clipSpec != "" {
		targetClipIdx, err = armtResolveClipIndex(doc, clipSpec)
		if err != nil {
			return nil, rep, err
		}
	}

	explicitRootIdx := -1
	if rootSpec := strings.TrimSpace(opts.RootNode); rootSpec != "" {
		explicitRootIdx = armtFindNodeIndex(doc, rootSpec)
		if explicitRootIdx < 0 {
			return nil, rep, fmt.Errorf("animrootmotion: root node %q not found in GLB", rootSpec)
		}
	}

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
	clipReports := make([]AnimRootMotionClip, 0, len(doc.Animations))

	for ai, srcAnim := range doc.Animations {
		if targetClipIdx >= 0 && ai != targetClipIdx {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		extracted := AsliceExtractClip(srcAnim)
		rootIdx, rootChIdx, err := armtSelectRootChannel(doc, extracted, explicitRootIdx, opts.RootNode)
		if err != nil {
			return nil, rep, err
		}

		ch := extracted.Channels[rootChIdx]
		clipRep := armtComputeClipReport(doc, extracted, rootIdx, ch, mask)
		clipReports = append(clipReports, clipRep)

		if opts.InPlace {
			bakedChannels := make([]animcore.AsliceChannel, len(extracted.Channels))
			for ci, c := range extracted.Channels {
				cloned := animcore.AsliceChannel{
					Node:          c.Node,
					Path:          c.Path,
					Interpolation: c.Interpolation,
					Times:         slices.Clone(c.Times),
					Values:        slices.Clone(c.Values),
					Stride:        c.Stride,
				}
				if ci == rootChIdx {
					armtLockChannelAxes(cloned.Values, len(cloned.Times), mask)
				}
				bakedChannels[ci] = cloned
			}
			baked := animcore.AsliceClip{
				Name:     extracted.Name,
				Channels: bakedChannels,
			}
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &baked})
		}
	}

	rep = AnimRootMotionReport{
		Axes:           axesName,
		InPlace:        opts.InPlace,
		ProcessedClips: len(clipReports),
		Clips:          clipReports,
	}

	if !opts.InPlace {
		return nil, rep, nil
	}

	outGLB, err := AsliceRepackGLB(glb, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("animrootmotion: repack glb: %w", err)
	}
	if _, err := gltf.Load(outGLB, nil); err != nil {
		return nil, rep, fmt.Errorf("animrootmotion: verify output glb: %w", err)
	}
	return outGLB, rep, nil
}

// RootMotionNode returns the index in doc.Nodes of the node whose motion is clip a's root motion: the node named rootNode when it is set, else the node ExtractAnimRootMotionGLBBytes picks, the highest-hierarchy node with a translation channel, preferring root, then hips or pelvis.
func RootMotionNode(doc *gltf.Document, a gltf.Animation, rootNode string) (int, error) {
	if name := strings.TrimSpace(rootNode); name != "" {
		idx := armtFindNodeIndex(doc, name)
		if idx < 0 {
			return -1, fmt.Errorf("root node %q not found (it is not a node of the model)", name)
		}
		return idx, nil
	}
	idx, _, err := armtSelectRootChannel(doc, AsliceExtractClip(a), -1, "")
	return idx, err
}

func armtParseAxes(raw string) (string, [3]bool, error) {
	norm := strings.ToLower(strings.TrimSpace(raw))
	if norm == "" {
		norm = armtDefaultAxes
	}
	switch norm {
	case "xz":
		return "xz", [3]bool{true, false, true}, nil
	case "xyz":
		return "xyz", [3]bool{true, true, true}, nil
	case "x":
		return "x", [3]bool{true, false, false}, nil
	case "z":
		return "z", [3]bool{false, false, true}, nil
	default:
		return "", [3]bool{}, fmt.Errorf("animrootmotion: unsupported axes %q (want xz, xyz, x, or z)", raw)
	}
}

func armtResolveClipIndex(doc *gltf.Document, clipSpec string) (int, error) {
	if idx := animcore.FindAnimationIndex(doc, clipSpec); idx >= 0 {
		return idx, nil
	}
	if idx, err := strconv.Atoi(clipSpec); err == nil && idx >= 0 && idx < len(doc.Animations) {
		return idx, nil
	}
	return -1, fmt.Errorf("animrootmotion: clip %q not found (available: %v)", clipSpec, animcore.AvailableClipNames(doc))
}

func armtFindNodeIndex(doc *gltf.Document, name string) int {
	for i := range doc.Nodes {
		if doc.Nodes[i].Name == name || armtNodeName(doc, i) == name {
			return i
		}
	}
	return -1
}

func armtSelectRootChannel(doc *gltf.Document, clip animcore.AsliceClip, explicitRootIdx int, explicitName string) (int, int, error) {
	if explicitRootIdx >= 0 {
		for ci, ch := range clip.Channels {
			if ch.Node == explicitRootIdx && ch.Path == string(gltf.PathTranslation) && len(ch.Times) > 0 && ch.Stride >= 3 {
				return explicitRootIdx, ci, nil
			}
		}
		return -1, -1, fmt.Errorf("animrootmotion: clip %q has no translation channel for root node %q", clip.Name, explicitName)
	}

	bestChIdx := -1
	bestNodeIdx := -1
	bestDepth := math.MaxInt
	bestPriority := math.MaxInt

	for ci, ch := range clip.Channels {
		if ch.Path != string(gltf.PathTranslation) || len(ch.Times) == 0 || ch.Stride < 3 {
			continue
		}
		if ch.Node < 0 || ch.Node >= len(doc.Nodes) {
			continue
		}
		depth := armtNodeDepth(doc, ch.Node)
		prio := armtRootNamePriority(doc.Nodes[ch.Node].Name)
		if bestChIdx < 0 ||
			depth < bestDepth ||
			(depth == bestDepth && prio < bestPriority) ||
			(depth == bestDepth && prio == bestPriority && ch.Node < bestNodeIdx) {
			bestChIdx = ci
			bestNodeIdx = ch.Node
			bestDepth = depth
			bestPriority = prio
		}
	}

	if bestChIdx < 0 {
		return -1, -1, fmt.Errorf("animrootmotion: clip %q contains no translation channels", clip.Name)
	}
	return bestNodeIdx, bestChIdx, nil
}

func armtNodeDepth(doc *gltf.Document, idx int) int {
	depth := 0
	visited := make(map[int]bool, 8)
	cur := idx
	for cur >= 0 && cur < len(doc.Nodes) {
		if visited[cur] {
			break
		}
		visited[cur] = true
		p := doc.Nodes[cur].Parent
		if p < 0 || p >= len(doc.Nodes) {
			break
		}
		depth++
		cur = p
	}
	return depth
}

func armtRootNamePriority(name string) int {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch {
	case lower == "root" || lower == "rootmotion" || lower == "root_motion":
		return 0
	case lower == "hips" || lower == "pelvis":
		return 1
	case strings.Contains(lower, "root") || strings.Contains(lower, "hips") || strings.Contains(lower, "pelvis"):
		return 2
	default:
		return 3
	}
}

func armtComputeClipReport(doc *gltf.Document, clip animcore.AsliceClip, rootIdx int, ch animcore.AsliceChannel, mask [3]bool) AnimRootMotionClip {
	n := len(ch.Times)
	samples := make([]AnimRootMotionSample, n)

	var (
		startPos [3]float64
		endPos   [3]float64
		prevPos  [3]float64
		distance float64
	)

	for k := range n {
		base := k * ch.Stride
		pos := [3]float64{
			float64(ch.Values[base]),
			float64(ch.Values[base+1]),
			float64(ch.Values[base+2]),
		}
		if k == 0 {
			startPos = pos
		}
		if k == n-1 {
			endPos = pos
		}

		var delta [3]float64
		if k > 0 {
			for a := range 3 {
				if mask[a] {
					delta[a] = pos[a] - prevPos[a]
				}
			}
			distance += math.Sqrt(delta[0]*delta[0] + delta[1]*delta[1] + delta[2]*delta[2])
		}
		prevPos = pos

		samples[k] = AnimRootMotionSample{
			Time: armtRound6(float64(ch.Times[k])),
			Pos: [3]float64{
				armtRound6(pos[0]),
				armtRound6(pos[1]),
				armtRound6(pos[2]),
			},
			Delta: [3]float64{
				armtRound6(delta[0]),
				armtRound6(delta[1]),
				armtRound6(delta[2]),
			},
		}
	}

	var totalDisp [3]float64
	for a := range 3 {
		if mask[a] {
			totalDisp[a] = endPos[a] - startPos[a]
		}
	}
	netDist := math.Sqrt(totalDisp[0]*totalDisp[0] + totalDisp[1]*totalDisp[1] + totalDisp[2]*totalDisp[2])

	duration := AsliceClipDuration(&clip)
	if n > 1 {
		span := float64(ch.Times[n-1]) - float64(ch.Times[0])
		if span > 0 && duration <= 0 {
			duration = span
		}
	}

	var avgSpeed float64
	if duration > 0 {
		avgSpeed = distance / duration
	}

	return AnimRootMotionClip{
		Name:      clip.Name,
		RootNode:  armtNodeName(doc, rootIdx),
		Duration:  armtRound6(duration),
		Keyframes: n,
		StartPos: [3]float64{
			armtRound6(startPos[0]),
			armtRound6(startPos[1]),
			armtRound6(startPos[2]),
		},
		EndPos: [3]float64{
			armtRound6(endPos[0]),
			armtRound6(endPos[1]),
			armtRound6(endPos[2]),
		},
		TotalDisplacement: [3]float64{
			armtRound6(totalDisp[0]),
			armtRound6(totalDisp[1]),
			armtRound6(totalDisp[2]),
		},
		Distance:    armtRound6(distance),
		NetDistance: armtRound6(netDist),
		AvgSpeed:    armtRound6(avgSpeed),
		Samples:     samples,
	}
}

func armtLockChannelAxes(vals []float32, keyCount int, mask [3]bool) {
	if keyCount <= 0 || len(vals) < 3 {
		return
	}
	ref := [3]float32{
		armtCleanZero(vals[0]),
		armtCleanZero(vals[1]),
		armtCleanZero(vals[2]),
	}
	for k := range keyCount {
		base := k * 3
		if base+2 >= len(vals) {
			break
		}
		for a := range 3 {
			if mask[a] {
				vals[base+a] = ref[a]
			} else {
				vals[base+a] = armtCleanZero(vals[base+a])
			}
		}
	}
}

func armtNodeName(doc *gltf.Document, idx int) string {
	if idx < 0 || idx >= len(doc.Nodes) {
		return fmt.Sprintf("node#%d", idx)
	}
	if name := strings.TrimSpace(doc.Nodes[idx].Name); name != "" {
		return name
	}
	return fmt.Sprintf("node#%d", idx)
}

func armtRound6(v float64) float64 {
	r := math.Round(v*1e6) / 1e6
	if math.Abs(r) < 1e-12 {
		return 0
	}
	return r
}

func armtCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func armtWriteJSONAtomic(path string, v any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	return armtWriteFileAtomic(path, buf.Bytes())
}

func armtWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".kiln-animrootmotion-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
