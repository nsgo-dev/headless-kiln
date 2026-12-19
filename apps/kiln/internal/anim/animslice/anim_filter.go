package animslice

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

var afltAllPaths = []string{
	string(gltf.PathTranslation),
	string(gltf.PathRotation),
	string(gltf.PathScale),
	string(gltf.PathWeights),
}

// AnimFilterOptions configures FilterAnimGLB.
type AnimFilterOptions struct {
	// Clip names a single animation clip to filter; empty filters all clips in the GLB.
	Clip string
	// Name overrides the output clip name (only valid when a single clip is targeted).
	// When Append is true and Name is empty, the filtered clip is named "<orig>_filtered".
	Name string
	// Include is a list of case-insensitive glob patterns (*, ?) for target node names to keep.
	// Elements may also be comma-separated. Empty includes all nodes.
	Include []string
	// Exclude is a list of case-insensitive glob patterns (*, ?) for target node names to remove.
	// Elements may also be comma-separated.
	Exclude []string
	// IncludeDescendants includes any node that has an ancestor matching Include.
	IncludeDescendants bool
	// ExcludeDescendants excludes any node that has an ancestor matching Exclude.
	ExcludeDescendants bool
	// Paths selects target property paths to keep: translation, rotation, scale, weights.
	// Elements may also be comma-separated. Empty defaults to all four paths.
	Paths []string
	// Append keeps the original clip(s) and appends filtered clip(s) instead of modifying in place.
	Append bool
	// AllowEmpty permits producing a 0-channel filtered clip instead of returning an error.
	AllowEmpty bool
}

// AnimFilterClipReport describes the filtering outcome for one processed animation clip.
type AnimFilterClipReport struct {
	SourceClip       string   `json:"sourceClip"`
	OutputClip       string   `json:"outputClip"`
	OriginalChannels int      `json:"originalChannels"`
	KeptChannels     int      `json:"keptChannels"`
	RemovedChannels  int      `json:"removedChannels"`
	KeptNodes        []string `json:"keptNodes"`
}

// AnimFilterReport summarizes the result of FilterAnimGLB.
type AnimFilterReport struct {
	Input              string                 `json:"input"`
	Output             string                 `json:"output"`
	Include            []string               `json:"include,omitempty"`
	Exclude            []string               `json:"exclude,omitempty"`
	IncludeDescendants bool                   `json:"includeDescendants,omitempty"`
	ExcludeDescendants bool                   `json:"excludeDescendants,omitempty"`
	Paths              []string               `json:"paths"`
	Append             bool                   `json:"append,omitempty"`
	AllowEmpty         bool                   `json:"allowEmpty,omitempty"`
	TotalAnimations    int                    `json:"totalAnimations"`
	ClipsProcessed     int                    `json:"clipsProcessed"`
	OriginalChannels   int                    `json:"originalChannels"`
	KeptChannels       int                    `json:"keptChannels"`
	RemovedChannels    int                    `json:"removedChannels"`
	Clips              []AnimFilterClipReport `json:"clips"`
}

// ParseAnimFilterPaths parses comma-separated glTF animation target paths
// (translation, rotation, scale, weights) and returns a deduplicated list in canonical order.
// When no non-empty paths are given, all four paths are returned.
func ParseAnimFilterPaths(raw ...string) ([]string, error) {
	seen := make(map[string]bool, 4)
	anyProvided := false
	for _, item := range raw {
		for _, part := range strings.Split(item, ",") {
			p := strings.ToLower(strings.TrimSpace(part))
			if p == "" {
				continue
			}
			anyProvided = true
			switch p {
			case string(gltf.PathTranslation), string(gltf.PathRotation), string(gltf.PathScale), string(gltf.PathWeights):
				seen[p] = true
			default:
				return nil, fmt.Errorf("unknown animation path %q (want translation, rotation, scale, or weights)", p)
			}
		}
	}
	if !anyProvided {
		return slices.Clone(afltAllPaths), nil
	}
	out := make([]string, 0, len(seen))
	for _, p := range afltAllPaths {
		if seen[p] {
			out = append(out, p)
		}
	}
	return out, nil
}

// FilterAnimGLB filters animation channels in inPath by target node name patterns (with optional
// glTF hierarchy descendant propagation) and target property paths (translation, rotation, scale,
// weights), writing the deterministic GLB atomically to outPath while preserving all meshes,
// materials, skins, node hierarchy, untouched clips, and channel interpolation modes.
func FilterAnimGLB(inPath, outPath string, opts AnimFilterOptions) (AnimFilterReport, error) {
	var rep AnimFilterReport

	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animfilter: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animfilter: output path is required")
	}

	paths, err := ParseAnimFilterPaths(opts.Paths...)
	if err != nil {
		return rep, fmt.Errorf("animfilter: %w", err)
	}
	pathSet := make(map[string]bool, len(paths))
	for _, p := range paths {
		pathSet[p] = true
	}

	includePatterns := afltParsePatterns(opts.Include)
	excludePatterns := afltParsePatterns(opts.Exclude)

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animfilter: read %q: %w", inPath, err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animfilter: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animfilter: input GLB contains no animations")
	}

	targetIdx := -1
	if clipName := strings.TrimSpace(opts.Clip); clipName != "" {
		targetIdx = animcore.FindAnimationIndex(doc, clipName)
		if targetIdx < 0 {
			return rep, fmt.Errorf("animfilter: clip %q not found (available: %v)", clipName, animcore.AvailableClipNames(doc))
		}
	}

	customName := strings.TrimSpace(opts.Name)
	targetCount := len(doc.Animations)
	if targetIdx >= 0 {
		targetCount = 1
	}
	if customName != "" && targetCount > 1 {
		return rep, errors.New("animfilter: -name requires -clip when input GLB has multiple animations")
	}

	nodeKeep := afltBuildNodeMask(doc.Nodes, includePatterns, excludePatterns, opts.IncludeDescendants, opts.ExcludeDescendants)

	entries := make([]animcore.AsliceAnimEntry, 0, len(doc.Animations)+targetCount)
	if opts.Append {
		for ai := range doc.Animations {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
		}
	}

	clipReports := make([]AnimFilterClipReport, 0, targetCount)
	totalOrig := 0
	totalKept := 0
	totalRemoved := 0

	for ai, srcAnim := range doc.Animations {
		if targetIdx >= 0 && ai != targetIdx {
			if !opts.Append {
				entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
			}
			continue
		}

		srcName := afltClipBaseName(srcAnim, ai)
		outName := srcAnim.Name
		if customName != "" {
			outName = customName
		} else if opts.Append {
			outName = srcName + "_filtered"
		}

		filteredClip, clipRep := afltFilterAnimation(srcAnim, ai, srcName, outName, doc.Nodes, nodeKeep, pathSet, len(includePatterns) > 0)
		if clipRep.KeptChannels == 0 && !opts.AllowEmpty {
			return rep, fmt.Errorf("animfilter: clip %q has 0 channels after filtering (use -allow-empty to permit empty clips)", srcName)
		}

		clipReports = append(clipReports, clipRep)
		totalOrig += clipRep.OriginalChannels
		totalKept += clipRep.KeptChannels
		totalRemoved += clipRep.RemovedChannels

		if !opts.Append && clipRep.RemovedChannels == 0 && outName == srcAnim.Name {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: ai, ExtrasFrom: -1})
		} else {
			c := filteredClip
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: ai, New: &c})
		}
	}

	outGLB, err := AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animfilter: repack glb: %w", err)
	}
	outDoc, err := gltf.Load(outGLB, nil)
	if err != nil {
		return rep, fmt.Errorf("animfilter: verify output glb: %w", err)
	}
	if err := afltWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animfilter: write %q: %w", outPath, err)
	}

	rep = AnimFilterReport{
		Input:              inPath,
		Output:             outPath,
		Include:            includePatterns,
		Exclude:            excludePatterns,
		IncludeDescendants: opts.IncludeDescendants,
		ExcludeDescendants: opts.ExcludeDescendants,
		Paths:              paths,
		Append:             opts.Append,
		AllowEmpty:         opts.AllowEmpty,
		TotalAnimations:    len(outDoc.Animations),
		ClipsProcessed:     len(clipReports),
		OriginalChannels:   totalOrig,
		KeptChannels:       totalKept,
		RemovedChannels:    totalRemoved,
		Clips:              clipReports,
	}
	return rep, nil
}

func afltParsePatterns(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		for _, part := range strings.Split(item, ",") {
			if p := strings.TrimSpace(part); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

func afltBuildNodeMask(nodes []gltf.Node, includePatterns, excludePatterns []string, includeDesc, excludeDesc bool) []bool {
	n := len(nodes)
	keep := make([]bool, n)
	if n == 0 {
		return keep
	}

	directInc := make([]bool, n)
	if len(includePatterns) == 0 {
		for i := range n {
			directInc[i] = true
		}
	} else {
		for i, nd := range nodes {
			directInc[i] = afltMatchAny(includePatterns, nd.Name)
		}
	}

	directExc := make([]bool, n)
	if len(excludePatterns) > 0 {
		for i, nd := range nodes {
			directExc[i] = afltMatchAny(excludePatterns, nd.Name)
		}
	}

	parents := afltBuildParentTable(nodes)

	for i := range n {
		inc := directInc[i]
		if !inc && includeDesc && len(includePatterns) > 0 {
			inc = afltHasMatchingAncestor(i, parents, directInc)
		}
		exc := directExc[i]
		if !exc && excludeDesc && len(excludePatterns) > 0 {
			exc = afltHasMatchingAncestor(i, parents, directExc)
		}
		keep[i] = inc && !exc
	}
	return keep
}

// afltBuildParentTable resolves each node's parent index from both Node.Parent and Node.Children
// so descendant propagation works consistently even if only one direction is populated.
func afltBuildParentTable(nodes []gltf.Node) []int {
	n := len(nodes)
	parents := make([]int, n)
	for i := range n {
		p := nodes[i].Parent
		if p < 0 || p >= n || p == i {
			p = -1
		}
		parents[i] = p
	}
	for i, nd := range nodes {
		for _, child := range nd.Children {
			if child >= 0 && child < n && child != i && parents[child] < 0 {
				parents[child] = i
			}
		}
	}
	return parents
}

func afltHasMatchingAncestor(idx int, parents []int, matched []bool) bool {
	cur := parents[idx]
	for steps := 0; cur >= 0 && cur < len(parents) && steps < len(parents); steps++ {
		if matched[cur] {
			return true
		}
		cur = parents[cur]
	}
	return false
}

func afltMatchAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if afltMatchGlob(p, name) {
			return true
		}
	}
	return false
}

// afltMatchGlob matches name against pattern case-insensitively where '*' matches zero or more
// runes and '?' matches any single rune. Runs in O(len(pattern)*len(name)) worst case without
// backtracking blowup and treats path separators and brackets as literal characters.
func afltMatchGlob(pattern, name string) bool {
	p := []rune(strings.ToLower(pattern))
	s := []rune(strings.ToLower(name))
	pi, si := 0, 0
	starIdx, matchIdx := -1, 0
	for si < len(s) {
		if pi < len(p) && (p[pi] == '?' || p[pi] == s[si]) {
			pi++
			si++
		} else if pi < len(p) && p[pi] == '*' {
			starIdx = pi
			matchIdx = si
			pi++
		} else if starIdx != -1 {
			pi = starIdx + 1
			matchIdx++
			si = matchIdx
		} else {
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

func afltFilterAnimation(
	src gltf.Animation,
	idx int,
	srcName, outName string,
	nodes []gltf.Node,
	nodeKeep []bool,
	pathSet map[string]bool,
	hasInclude bool,
) (animcore.AsliceClip, AnimFilterClipReport) {
	keptChannels := make([]animcore.AsliceChannel, 0, len(src.Channels))
	keptNodeSet := make(map[string]struct{})
	origCount := 0

	for _, ch := range src.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		origCount++

		if !pathSet[string(ch.Path)] {
			continue
		}
		if ch.TargetNode >= 0 && ch.TargetNode < len(nodeKeep) {
			if !nodeKeep[ch.TargetNode] {
				continue
			}
		} else if hasInclude {
			continue
		}

		keptChannels = append(keptChannels, afltExtractChannel(ch))
		keptNodeSet[afltNodeDisplayName(nodes, ch.TargetNode)] = struct{}{}
	}

	keptNodes := make([]string, 0, len(keptNodeSet))
	for name := range keptNodeSet {
		keptNodes = append(keptNodes, name)
	}
	slices.Sort(keptNodes)

	displayOut := outName
	if displayOut == "" {
		displayOut = afltClipBaseName(gltf.Animation{Name: outName}, idx)
	}

	clip := animcore.AsliceClip{
		Name:     outName,
		Channels: keptChannels,
	}
	rep := AnimFilterClipReport{
		SourceClip:       srcName,
		OutputClip:       displayOut,
		OriginalChannels: origCount,
		KeptChannels:     len(keptChannels),
		RemovedChannels:  origCount - len(keptChannels),
		KeptNodes:        keptNodes,
	}
	return clip, rep
}

func afltExtractChannel(ch gltf.AnimationChannel) animcore.AsliceChannel {
	n := len(ch.Times)
	stride := ch.Stride
	times := slices.Clone(ch.Times)

	if ch.Interpolation == gltf.InterpolationCubicSpline {
		vals := slices.Clone(ch.Values)
		interp := "CUBICSPLINE"
		if len(vals) != 3*stride*n {
			interp = "LINEAR"
			vals = make([]float32, 0, n*stride)
			for _, t := range times {
				vals = append(vals, animcore.SampleOrigChannelFlat(ch, t)...)
			}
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

	interp := "LINEAR"
	if ch.Interpolation == gltf.InterpolationStep {
		interp = "STEP"
	}
	return animcore.AsliceChannel{
		Node:          ch.TargetNode,
		Path:          string(ch.Path),
		Interpolation: interp,
		Times:         times,
		Values:        slices.Clone(ch.Values),
		Stride:        stride,
	}
}

func afltClipBaseName(a gltf.Animation, idx int) string {
	if a.Name != "" {
		return a.Name
	}
	return fmt.Sprintf("anim_%d", idx)
}

func afltNodeDisplayName(nodes []gltf.Node, nodeIdx int) string {
	if nodeIdx >= 0 && nodeIdx < len(nodes) && nodes[nodeIdx].Name != "" {
		return nodes[nodeIdx].Name
	}
	return fmt.Sprintf("node_%d", nodeIdx)
}

func afltWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".kiln-animfilter-*.tmp")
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
