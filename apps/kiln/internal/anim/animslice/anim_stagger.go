package animslice

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

const (
	astgDefaultStep  = 0.05
	astgDefaultOrder = "hierarchy"
	astgDefaultWrap  = "loop"
	astgTimeEps      = 1e-6
	astgCubicFPS     = 30.0
)

var astgAllChannels = []string{
	string(gltf.PathTranslation),
	string(gltf.PathRotation),
	string(gltf.PathScale),
	string(gltf.PathWeights),
}

// AnimStaggerOptions configures StaggerAnimGLB, the secondary-motion and bone-chain
// phase-stagger and overlap offsetter for glTF/GLB animation clips.
type AnimStaggerOptions struct {
	// Clip names a single animation clip to stagger; empty processes all clips in the GLB.
	Clip string
	// Step is the time delay increment per depth or order step in seconds (0 defaults to 0.05; may be positive or negative).
	Step float64
	// Order selects how target nodes are ordered: "hierarchy" (default), "name", or "index".
	Order string
	// Reverse reverses the selected node ordering (e.g. tip-to-base wave instead of base-to-tip).
	Reverse bool
	// Wrap selects how delayed tracks handle clip boundaries: "loop" (default) or "shift".
	Wrap string
	// Mask is an optional comma-separated list of joint globs (animcore.MatchJoint) filtering target node names.
	Mask string
	// Channels is a comma-separated subset of "translation", "rotation", "scale", "weights", or "all" (default "all").
	Channels string
}

// DefaultAnimStaggerOptions returns the default options for StaggerAnimGLB.
func DefaultAnimStaggerOptions() AnimStaggerOptions {
	return AnimStaggerOptions{
		Step:     astgDefaultStep,
		Order:    astgDefaultOrder,
		Wrap:     astgDefaultWrap,
		Channels: "all",
	}
}

// AnimStaggerReport summarizes the result of StaggerAnimGLB.
type AnimStaggerReport struct {
	Input             string  `json:"input"`
	Output            string  `json:"output"`
	ClipsProcessed    int     `json:"clipsProcessed"`
	NodesStaggered    int     `json:"nodesStaggered"`
	ChannelsStaggered int     `json:"channelsStaggered"`
	MaxDelaySec       float64 `json:"maxDelaySec"`
	Order             string  `json:"order"`
	Reverse           bool    `json:"reverse"`
	Wrap              string  `json:"wrap"`
	Step              float64 `json:"step"`
	Channels          string  `json:"channels"`
	OriginalDuration  float64 `json:"originalDuration"`
	NewDuration       float64 `json:"newDuration"`
	TotalAnimations   int     `json:"totalAnimations"`
	// Warnings names the KHR_animation_pointer channels the staggered clips dropped; the CLI reports them as diagnostics.
	Warnings []string `json:"-"`
}

type astgConfig struct {
	step         float64
	order        string
	reverse      bool
	wrap         string
	maskTokens   []string
	channelSet   map[string]bool
	channelsSpec string
}

// ParseAnimStaggerChannels parses a comma-separated channel filter
// ("translation", "rotation", "scale", "weights", or "all") and returns
// the deduplicated canonical list of glTF target paths.
func ParseAnimStaggerChannels(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return slices.Clone(astgAllChannels), nil
	}
	seen := make(map[string]bool, 4)
	anyProvided := false
	for _, part := range strings.Split(trimmed, ",") {
		p := strings.ToLower(strings.TrimSpace(part))
		if p == "" {
			continue
		}
		anyProvided = true
		switch p {
		case "all":
			for _, c := range astgAllChannels {
				seen[c] = true
			}
		case string(gltf.PathTranslation), string(gltf.PathRotation), string(gltf.PathScale), string(gltf.PathWeights):
			seen[p] = true
		default:
			return nil, fmt.Errorf("unknown channel %q (want translation, rotation, scale, weights, or all)", p)
		}
	}
	if !anyProvided {
		return slices.Clone(astgAllChannels), nil
	}
	out := make([]string, 0, len(seen))
	for _, p := range astgAllChannels {
		if seen[p] {
			out = append(out, p)
		}
	}
	return out, nil
}

// StaggerAnimGLB applies progressive time delays (step * rank) across ordered node/bone tracks
// in one or all animation clips of inPath to create secondary-motion follow-through and overlapping
// action, writing the deterministic GLB atomically to outPath while preserving meshes, skins,
// materials, node hierarchy, and untouched clips.
func StaggerAnimGLB(inPath, outPath string, opts AnimStaggerOptions) (AnimStaggerReport, error) {
	var rep AnimStaggerReport

	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animstagger: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animstagger: output path is required")
	}

	cfg, err := astgResolveConfig(opts)
	if err != nil {
		return rep, err
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animstagger: read %q: %w", inPath, err)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animstagger: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animstagger: input GLB contains no animations")
	}

	targetIdx := -1
	if clipName := strings.TrimSpace(opts.Clip); clipName != "" {
		targetIdx = animcore.FindClipIndex(doc, clipName)
		if targetIdx < 0 {
			return rep, diag.Usagef("animstagger: clip %q not found (available: %v)", clipName, animcore.AvailableClipNames(doc))
		}
	}

	depths := astgComputeNodeDepths(doc)

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations))
	clipsProcessed := 0
	staggeredNodeSet := make(map[int]bool)
	channelsStaggered := 0
	maxDelayAbs := 0.0
	origDurationMax := 0.0
	newDurationMax := 0.0

	for ai, srcAnim := range doc.Animations {
		if targetIdx >= 0 && ai != targetIdx {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			continue
		}

		clipsProcessed++
		clipOrigDur := animcore.AsliceAnimDuration(srcAnim)
		if clipOrigDur > origDurationMax {
			origDurationMax = clipOrigDur
		}

		delays := astgComputeNodeDelays(doc, srcAnim, depths, cfg)

		outChannels := make([]animcore.AsliceChannel, 0, len(srcAnim.Channels))
		clipModified := false
		clipNewDur := 0.0

		for _, ch := range srcAnim.Channels {
			if len(ch.Times) == 0 || ch.Stride <= 0 {
				continue
			}

			delay, matched := delays[ch.TargetNode]
			if !matched || !cfg.channelSet[string(ch.Path)] || math.Abs(delay) <= astgTimeEps {
				pass := astgPassthroughChannel(ch)
				outChannels = append(outChannels, pass)
				for _, t := range pass.Times {
					if float64(t) > clipNewDur {
						clipNewDur = float64(t)
					}
				}
				continue
			}

			var outCh animcore.AsliceChannel
			var modified bool
			if cfg.wrap == "loop" {
				if clipOrigDur <= astgTimeEps {
					outCh = astgPassthroughChannel(ch)
				} else {
					outCh = astgStaggerChannelLoop(ch, clipOrigDur, delay)
					modified = true
				}
			} else {
				outCh = astgStaggerChannelShift(ch, delay)
				modified = true
			}

			outChannels = append(outChannels, outCh)
			for _, t := range outCh.Times {
				if float64(t) > clipNewDur {
					clipNewDur = float64(t)
				}
			}
			if modified {
				clipModified = true
				channelsStaggered++
				staggeredNodeSet[ch.TargetNode] = true
				if math.Abs(delay) > maxDelayAbs {
					maxDelayAbs = math.Abs(delay)
				}
			}
		}

		if clipNewDur > newDurationMax {
			newDurationMax = clipNewDur
		}

		if !clipModified {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
		} else {
			c := animcore.AsliceClip{
				Name:     srcAnim.Name,
				Channels: outChannels,
			}
			// Pointer channels belong to no node rank, so no delay fits them.
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c, DropPointers: "animstagger"})
		}
	}

	outGLB, notes, err := AsliceRepackGLBNotes(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animstagger: repack glb: %w", err)
	}
	outDoc, err := modelfile.Load(outGLB, nil)
	if err != nil {
		return rep, fmt.Errorf("animstagger: verify output glb: %w", err)
	}
	if err := astgWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animstagger: write %q: %w", outPath, err)
	}

	rep = AnimStaggerReport{
		Input:             inPath,
		Output:            outPath,
		ClipsProcessed:    clipsProcessed,
		NodesStaggered:    len(staggeredNodeSet),
		ChannelsStaggered: channelsStaggered,
		MaxDelaySec:       animcore.R6(maxDelayAbs),
		Order:             cfg.order,
		Reverse:           cfg.reverse,
		Wrap:              cfg.wrap,
		Step:              animcore.R6(cfg.step),
		Channels:          cfg.channelsSpec,
		OriginalDuration:  animcore.R6(origDurationMax),
		NewDuration:       animcore.R6(newDurationMax),
		TotalAnimations:   len(outDoc.Animations),
		Warnings:          notes,
	}
	return rep, nil
}

func astgResolveConfig(opts AnimStaggerOptions) (astgConfig, error) {
	step := opts.Step
	if step == 0 {
		step = astgDefaultStep
	}
	if math.IsNaN(step) || math.IsInf(step, 0) {
		return astgConfig{}, fmt.Errorf("animstagger: step must be finite, got %v", opts.Step)
	}

	order := strings.ToLower(strings.TrimSpace(opts.Order))
	if order == "" {
		order = astgDefaultOrder
	}
	switch order {
	case "hierarchy", "name", "index":
	default:
		return astgConfig{}, fmt.Errorf("animstagger: unknown order %q (want hierarchy, name, or index)", opts.Order)
	}

	wrap := strings.ToLower(strings.TrimSpace(opts.Wrap))
	if wrap == "" {
		wrap = astgDefaultWrap
	}
	switch wrap {
	case "loop", "shift":
	default:
		return astgConfig{}, fmt.Errorf("animstagger: unknown wrap %q (want loop or shift)", opts.Wrap)
	}

	channels, err := ParseAnimStaggerChannels(opts.Channels)
	if err != nil {
		return astgConfig{}, fmt.Errorf("animstagger: %w", err)
	}
	channelSet := make(map[string]bool, len(channels))
	for _, c := range channels {
		channelSet[c] = true
	}
	channelsSpec := strings.Join(channels, ",")
	if len(channels) == len(astgAllChannels) {
		channelsSpec = "all"
	}

	return astgConfig{
		step:         step,
		order:        order,
		reverse:      opts.Reverse,
		wrap:         wrap,
		maskTokens:   astgParseMask(opts.Mask),
		channelSet:   channelSet,
		channelsSpec: channelsSpec,
	}, nil
}

func astgParseMask(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(trimmed, ",") {
		tok := strings.ToLower(strings.TrimSpace(part))
		if tok != "" {
			out = append(out, tok)
		}
	}
	return out
}

func astgNodeMatchesMask(doc *gltf.Document, nodeIdx int, tokens []string) bool {
	if len(tokens) == 0 {
		return true
	}
	if nodeIdx < 0 || nodeIdx >= len(doc.Nodes) {
		return false
	}
	return animcore.MatchAnyJoint(tokens, doc.Nodes[nodeIdx].Name)
}

func astgComputeNodeDepths(doc *gltf.Document) []int {
	n := len(doc.Nodes)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = -1
	}
	for p, nd := range doc.Nodes {
		for _, c := range nd.Children {
			if c >= 0 && c < n && parent[c] == -1 {
				parent[c] = p
			}
		}
	}

	depths := make([]int, n)
	for i := range n {
		d := 0
		cur := parent[i]
		for cur >= 0 && d < n {
			d++
			cur = parent[cur]
		}
		depths[i] = d
	}
	return depths
}

func astgComputeNodeDelays(doc *gltf.Document, anim gltf.Animation, depths []int, cfg astgConfig) map[int]float64 {
	seen := make(map[int]bool)
	var nodes []int
	for _, ch := range anim.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		if !cfg.channelSet[string(ch.Path)] {
			continue
		}
		if !astgNodeMatchesMask(doc, ch.TargetNode, cfg.maskTokens) {
			continue
		}
		if !seen[ch.TargetNode] {
			seen[ch.TargetNode] = true
			nodes = append(nodes, ch.TargetNode)
		}
	}

	delays := make(map[int]float64, len(nodes))
	if len(nodes) == 0 {
		return delays
	}

	switch cfg.order {
	case "hierarchy":
		minD, maxD := math.MaxInt, math.MinInt
		for _, idx := range nodes {
			d := 0
			if idx >= 0 && idx < len(depths) {
				d = depths[idx]
			}
			if d < minD {
				minD = d
			}
			if d > maxD {
				maxD = d
			}
		}
		for _, idx := range nodes {
			d := 0
			if idx >= 0 && idx < len(depths) {
				d = depths[idx]
			}
			var rank int
			if cfg.reverse {
				rank = maxD - d
			} else {
				rank = d - minD
			}
			delays[idx] = float64(rank) * cfg.step
		}

	case "name":
		sort.Slice(nodes, func(i, j int) bool {
			ni, nj := "", ""
			if nodes[i] >= 0 && nodes[i] < len(doc.Nodes) {
				ni = doc.Nodes[nodes[i]].Name
			}
			if nodes[j] >= 0 && nodes[j] < len(doc.Nodes) {
				nj = doc.Nodes[nodes[j]].Name
			}
			if ni != nj {
				return ni < nj
			}
			return nodes[i] < nodes[j]
		})
		if cfg.reverse {
			slices.Reverse(nodes)
		}
		for rank, idx := range nodes {
			delays[idx] = float64(rank) * cfg.step
		}

	case "index":
		sort.Ints(nodes)
		if cfg.reverse {
			slices.Reverse(nodes)
		}
		for rank, idx := range nodes {
			delays[idx] = float64(rank) * cfg.step
		}
	}

	return delays
}

func astgStaggerChannelLoop(ch gltf.AnimationChannel, duration, delay float64) animcore.AsliceChannel {
	stride := ch.Stride
	interp := "LINEAR"
	if ch.Interpolation == gltf.InterpolationStep {
		interp = "STEP"
	}

	times := astgBuildLoopTimes(ch, duration, delay)
	n := len(times)
	vals := make([]float32, n*stride)

	for k := 0; k < n-1; k++ {
		t := float64(times[k])
		tSrc := astgMod(t-delay, duration)
		sample := animcore.SampleOrigChannelFlat(ch, float32(tSrc))
		base := k * stride
		for c := 0; c < stride && c < len(sample); c++ {
			vals[base+c] = astgCleanZero(sample[c])
		}
	}
	// Copy exact t=0 pose to t=duration for seamless cyclic loop closure.
	copy(vals[(n-1)*stride:n*stride], vals[0:stride])

	if ch.Path == gltf.PathRotation && stride == 4 {
		astgNormalizeAndUnwrapQuats(vals)
	}

	return animcore.AsliceChannel{
		Node:          ch.TargetNode,
		Path:          string(ch.Path),
		Interpolation: interp,
		Times:         times,
		Values:        vals,
		Stride:        stride,
	}
}

func astgBuildLoopTimes(ch gltf.AnimationChannel, duration, delay float64) []float32 {
	raw := make([]float64, 0, len(ch.Times)+2)
	raw = append(raw, 0.0, duration)
	for _, tk := range ch.Times {
		shifted := astgMod(float64(tk)+delay, duration)
		raw = append(raw, shifted)
	}
	// For CUBICSPLINE, add a uniform grid so spline curvature is preserved when baked to LINEAR.
	if ch.Interpolation == gltf.InterpolationCubicSpline {
		steps := max(1, int(math.Round(duration*astgCubicFPS)))
		for k := 1; k < steps; k++ {
			raw = append(raw, float64(k)*duration/float64(steps))
		}
	}

	sort.Float64s(raw)

	out := make([]float32, 0, len(raw))
	for _, t := range raw {
		if t < 0 {
			t = 0
		}
		if t > duration {
			t = duration
		}
		if len(out) > 0 && math.Abs(t-float64(out[len(out)-1])) <= astgTimeEps {
			continue
		}
		out = append(out, astgCleanZero(float32(t)))
	}
	if len(out) < 2 {
		return []float32{0, astgCleanZero(float32(duration))}
	}
	out[0] = 0
	out[len(out)-1] = astgCleanZero(float32(duration))
	return out
}

func astgStaggerChannelShift(ch gltf.AnimationChannel, delay float64) animcore.AsliceChannel {
	stride := ch.Stride
	n := len(ch.Times)
	isCubic := ch.Interpolation == gltf.InterpolationCubicSpline
	interp := "LINEAR"
	if isCubic {
		interp = "CUBICSPLINE"
	} else if ch.Interpolation == gltf.InterpolationStep {
		interp = "STEP"
	}

	if delay > 0 {
		if isCubic && len(ch.Values) == 3*stride*n {
			needHold := float64(ch.Times[0])+delay > astgTimeEps
			outLen := n
			if needHold {
				outLen++
			}
			times := make([]float32, 0, outLen)
			vals := make([]float32, 0, outLen*3*stride)
			if needHold {
				times = append(times, 0)
				zeros := make([]float32, stride)
				vals = append(vals, zeros...)
				vals = append(vals, ch.Values[stride:2*stride]...)
				vals = append(vals, zeros...)
			}
			for k := range n {
				times = append(times, astgCleanZero(float32(float64(ch.Times[k])+delay)))
			}
			vals = append(vals, ch.Values...)
			return animcore.AsliceChannel{
				Node:          ch.TargetNode,
				Path:          string(ch.Path),
				Interpolation: "CUBICSPLINE",
				Times:         times,
				Values:        vals,
				Stride:        stride,
			}
		}

		// LINEAR / STEP (or malformed CUBICSPLINE fallback).
		flatVals := ch.Values
		if isCubic {
			interp = "LINEAR"
			flatVals = make([]float32, 0, n*stride)
			for _, tk := range ch.Times {
				flatVals = append(flatVals, animcore.SampleOrigChannelFlat(ch, tk)...)
			}
		}
		if len(flatVals) < n*stride {
			return astgPassthroughChannel(ch)
		}

		needHold := float64(ch.Times[0])+delay > astgTimeEps
		outLen := n
		if needHold {
			outLen++
		}
		times := make([]float32, 0, outLen)
		vals := make([]float32, 0, outLen*stride)
		if needHold {
			times = append(times, 0)
			vals = append(vals, flatVals[0:stride]...)
		}
		for k := range n {
			times = append(times, astgCleanZero(float32(float64(ch.Times[k])+delay)))
			vals = append(vals, flatVals[k*stride:(k+1)*stride]...)
		}
		if ch.Path == gltf.PathRotation && stride == 4 {
			astgNormalizeAndUnwrapQuats(vals)
		}
		return animcore.AsliceChannel{
			Node:          ch.TargetNode,
			Path:          string(ch.Path),
			Interpolation: interp,
			Times:         times,
			Values:        vals,
			Stride:        stride,
		}
	}

	// Negative delay in shift mode: advance track earlier and clamp to t >= 0.
	if isCubic {
		interp = "LINEAR"
	}
	tSrc0 := -delay
	lastT := float64(ch.Times[n-1])
	if tSrc0 >= lastT-astgTimeEps {
		sample := animcore.SampleOrigChannelFlat(ch, float32(lastT))
		vals := make([]float32, stride)
		for c := 0; c < stride && c < len(sample); c++ {
			vals[c] = astgCleanZero(sample[c])
		}
		if ch.Path == gltf.PathRotation && stride == 4 {
			astgNormalizeAndUnwrapQuats(vals)
		}
		return animcore.AsliceChannel{
			Node:          ch.TargetNode,
			Path:          string(ch.Path),
			Interpolation: interp,
			Times:         []float32{0},
			Values:        vals,
			Stride:        stride,
		}
	}

	times := make([]float32, 0, n)
	vals := make([]float32, 0, n*stride)

	// Sample exact pose at t_out = 0.
	s0 := animcore.SampleOrigChannelFlat(ch, float32(tSrc0))
	times = append(times, 0)
	for c := 0; c < stride && c < len(s0); c++ {
		vals = append(vals, astgCleanZero(s0[c]))
	}
	for k := range n {
		tNew := float64(ch.Times[k]) + delay
		if tNew <= astgTimeEps {
			continue
		}
		times = append(times, astgCleanZero(float32(tNew)))
		if isCubic {
			sk := animcore.SampleOrigChannelFlat(ch, ch.Times[k])
			for c := 0; c < stride && c < len(sk); c++ {
				vals = append(vals, astgCleanZero(sk[c]))
			}
		} else {
			for c := range stride {
				vals = append(vals, astgCleanZero(ch.Values[k*stride+c]))
			}
		}
	}

	if ch.Path == gltf.PathRotation && stride == 4 {
		astgNormalizeAndUnwrapQuats(vals)
	}

	return animcore.AsliceChannel{
		Node:          ch.TargetNode,
		Path:          string(ch.Path),
		Interpolation: interp,
		Times:         times,
		Values:        vals,
		Stride:        stride,
	}
}

func astgPassthroughChannel(ch gltf.AnimationChannel) animcore.AsliceChannel {
	interp := "LINEAR"
	if ch.Interpolation == gltf.InterpolationCubicSpline {
		interp = "CUBICSPLINE"
	} else if ch.Interpolation == gltf.InterpolationStep {
		interp = "STEP"
	}
	return animcore.AsliceChannel{
		Node:          ch.TargetNode,
		Path:          string(ch.Path),
		Interpolation: interp,
		Times:         slices.Clone(ch.Times),
		Values:        slices.Clone(ch.Values),
		Stride:        ch.Stride,
	}
}

func astgMod(x, m float64) float64 {
	if m <= 0 {
		return 0
	}
	r := math.Mod(x, m)
	if r < 0 {
		r += m
	}
	if r >= m || math.Abs(r-m) < 1e-12 {
		return 0
	}
	return r
}

func astgNormalizeAndUnwrapQuats(vals []float32) {
	for i := 0; i+3 < len(vals); i += 4 {
		x := float64(vals[i])
		y := float64(vals[i+1])
		z := float64(vals[i+2])
		w := float64(vals[i+3])
		norm := math.Sqrt(x*x + y*y + z*z + w*w)
		if norm < 1e-12 {
			vals[i], vals[i+1], vals[i+2], vals[i+3] = 0, 0, 0, 1
		} else {
			inv := 1.0 / norm
			vals[i] = astgCleanZero(float32(x * inv))
			vals[i+1] = astgCleanZero(float32(y * inv))
			vals[i+2] = astgCleanZero(float32(z * inv))
			vals[i+3] = astgCleanZero(float32(w * inv))
		}
		if i >= 4 {
			dot := vals[i-4]*vals[i] + vals[i-3]*vals[i+1] + vals[i-2]*vals[i+2] + vals[i-1]*vals[i+3]
			if dot < 0 {
				vals[i] = astgCleanZero(-vals[i])
				vals[i+1] = astgCleanZero(-vals[i+1])
				vals[i+2] = astgCleanZero(-vals[i+2])
				vals[i+3] = astgCleanZero(-vals[i+3])
			}
		}
	}
}

func astgCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func astgWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-animstagger-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
