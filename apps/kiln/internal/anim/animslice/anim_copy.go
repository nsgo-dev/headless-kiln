package animslice

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// AnimCopyOptions configures CopyAnimGLB.
type AnimCopyOptions struct {
	// Clips is an ordered list of clips to keep, each a name, a 0-based index or a filepath.Match glob, optionally renaming a name or index via "src=dst"; a glob keeps every clip it matches in original order.
	// Elements may also be comma-separated. When empty, all clips are kept in original order (minus Exclude).
	Clips []string
	// Exclude is a list of source clips to drop, each a name, a 0-based index or a filepath.Match glob.
	// Elements may also be comma-separated.
	Exclude []string
	// DropEmpty drops every clip that has no channels or no duration.
	DropEmpty bool
	// Clone is a list of "src=dst" pairs to duplicate existing clips under new names,
	// appended after kept clips. Elements may also be comma-separated.
	Clone []string
	// Sort sorts resulting clips alphabetically by output name for deterministic engine indexing.
	Sort bool
	// Dedup appends _2, _3, ... when duplicate output clip names occur; when false, duplicates return an error.
	Dedup bool
}

// AnimCopyClipEntry describes one animation clip written to the output GLB.
type AnimCopyClipEntry struct {
	SourceName  string  `json:"sourceName"`
	OutputName  string  `json:"outputName"`
	Channels    int     `json:"channels"`
	DurationSec float64 `json:"durationSec"`
	Cloned      bool    `json:"cloned,omitempty"`
}

// AnimCopyReport summarizes the result of CopyAnimGLB.
type AnimCopyReport struct {
	Input        string              `json:"input"`
	Output       string              `json:"output"`
	InputClips   int                 `json:"inputClips"`
	OutputClips  int                 `json:"outputClips"`
	ClonedClips  int                 `json:"clonedClips"`
	DroppedClips int                 `json:"droppedClips"`
	Sorted       bool                `json:"sorted,omitempty"`
	Dedup        bool                `json:"dedup,omitempty"`
	Clips        []AnimCopyClipEntry `json:"clips"`
}

type acpyClipSpec struct {
	src string
	dst string
}

type acpyPlannedClip struct {
	srcIdx     int
	sourceName string
	outputName string
	cloned     bool
}

// CopyAnimGLB selects, reorders, excludes, renames, or clones animation clips in inPath and writes
// the deterministic GLB atomically to outPath while preserving all meshes, materials, skins, nodes,
// and exact channel/sampler/interpolation data (LINEAR, STEP, CUBICSPLINE).
func CopyAnimGLB(inPath, outPath string, opts AnimCopyOptions) (AnimCopyReport, error) {
	var rep AnimCopyReport

	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animcopy: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animcopy: output path is required")
	}

	clipSpecs, err := acpyParseClipSpecs(opts.Clips)
	if err != nil {
		return rep, fmt.Errorf("animcopy: -clips: %w", err)
	}
	excludePats := acpyParseNameList(opts.Exclude)
	for _, pat := range excludePats {
		if _, err := filepath.Match(pat, ""); err != nil {
			return rep, fmt.Errorf("animcopy: -exclude: invalid glob %q: %w", pat, err)
		}
	}
	for _, spec := range clipSpecs {
		if !acpyIsGlob(spec.src) {
			continue
		}
		if _, err := filepath.Match(spec.src, ""); err != nil {
			return rep, fmt.Errorf("animcopy: -clips: invalid glob %q: %w", spec.src, err)
		}
		if spec.dst != "" {
			return rep, fmt.Errorf("animcopy: -clips: cannot rename the clips glob %q matches", spec.src)
		}
	}
	cloneSpecs, err := acpyParseCloneSpecs(opts.Clone)
	if err != nil {
		return rep, fmt.Errorf("animcopy: -clone: %w", err)
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animcopy: read %q: %w", inPath, err)
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animcopy: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animcopy: input GLB contains no animations")
	}

	for _, pat := range excludePats { // a glob may match nothing, but a name or index of no clip is a mistake
		if !acpyIsGlob(pat) && acpyFindClipIndex(doc, pat) < 0 {
			return rep, diag.Usagef("animcopy: -exclude clip %q not found (available: %v)", pat, acpyAvailableClipNames(doc))
		}
	}

	planned := make([]acpyPlannedClip, 0, len(doc.Animations)+len(cloneSpecs))
	dropped := func(idx int) bool {
		a := doc.Animations[idx]
		return acpyMatchesAny(excludePats, idx, acpyClipBaseName(a, idx)) || (opts.DropEmpty && acpyIsEmptyAnim(a))
	}

	// 1. Select kept clips in requested (or original) order, applying -exclude and -drop-empty.
	if len(clipSpecs) > 0 {
		for _, spec := range clipSpecs {
			if acpyIsGlob(spec.src) {
				matched := false
				for i, a := range doc.Animations {
					srcName := acpyClipBaseName(a, i)
					if ok, _ := filepath.Match(spec.src, srcName); !ok {
						continue
					}
					matched = true
					if !dropped(i) {
						planned = append(planned, acpyPlannedClip{srcIdx: i, sourceName: srcName, outputName: a.Name})
					}
				}
				if !matched {
					return rep, fmt.Errorf("animcopy: clip pattern %q matches no clip (available: %v)", spec.src, acpyAvailableClipNames(doc))
				}
				continue
			}
			idx := acpyFindClipIndex(doc, spec.src)
			if idx < 0 {
				return rep, diag.Usagef("animcopy: clip %q not found (available: %v)", spec.src, acpyAvailableClipNames(doc))
			}
			srcName := acpyClipBaseName(doc.Animations[idx], idx)
			if acpyMatchesAny(excludePats, -1, spec.src) || dropped(idx) {
				continue
			}
			outName := spec.dst
			if outName == "" {
				outName = doc.Animations[idx].Name
			}
			planned = append(planned, acpyPlannedClip{
				srcIdx:     idx,
				sourceName: srcName,
				outputName: outName,
				cloned:     false,
			})
		}
	} else {
		for i, a := range doc.Animations {
			srcName := acpyClipBaseName(a, i)
			if dropped(i) {
				continue
			}
			planned = append(planned, acpyPlannedClip{
				srcIdx:     i,
				sourceName: srcName,
				outputName: a.Name,
				cloned:     false,
			})
		}
	}

	// 2. Append cloned clips after kept clips.
	for _, spec := range cloneSpecs {
		idx := acpyFindClipIndex(doc, spec.src)
		if idx < 0 {
			return rep, diag.Usagef("animcopy: clone source clip %q not found (available: %v)", spec.src, acpyAvailableClipNames(doc))
		}
		planned = append(planned, acpyPlannedClip{
			srcIdx:     idx,
			sourceName: acpyClipBaseName(doc.Animations[idx], idx),
			outputName: spec.dst,
			cloned:     true,
		})
	}

	// 3. Enforce unique output clip names (or disambiguate with _2, _3, ... when Dedup is true).
	usedNames := make(map[string]bool, len(planned))
	for i := range planned {
		name := planned[i].outputName
		if name == "" {
			continue
		}
		if usedNames[name] {
			if !opts.Dedup {
				return rep, fmt.Errorf("animcopy: duplicate output clip name %q (use -dedup to disambiguate)", name)
			}
			for suffix := 2; ; suffix++ {
				cand := fmt.Sprintf("%s_%d", name, suffix)
				if !usedNames[cand] {
					name = cand
					break
				}
			}
			planned[i].outputName = name
		}
		usedNames[name] = true
	}

	// 4. Optional alphabetical sort by output clip name.
	if opts.Sort {
		slices.SortStableFunc(planned, func(a, b acpyPlannedClip) int {
			return strings.Compare(a.outputName, b.outputName)
		})
	}

	// 5. Build repack entries and report metadata.
	entries := make([]animcore.AsliceAnimEntry, 0, len(planned))
	clipEntries := make([]AnimCopyClipEntry, 0, len(planned))
	usedSrcIdx := make(map[int]bool, len(planned))
	clonedCount := 0

	for i, p := range planned {
		srcAnim := doc.Animations[p.srcIdx]
		usedSrcIdx[p.srcIdx] = true
		if p.cloned {
			clonedCount++
		}

		if !p.cloned && p.outputName == srcAnim.Name {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: p.srcIdx, ExtrasFrom: -1})
		} else {
			clip := acpyExtractClip(srcAnim, p.outputName)
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: p.srcIdx, New: &clip})
		}

		displayOut := p.outputName
		if displayOut == "" {
			displayOut = fmt.Sprintf("anim_%d", i)
		}
		clipEntries = append(clipEntries, AnimCopyClipEntry{
			SourceName:  p.sourceName,
			OutputName:  displayOut,
			Channels:    len(srcAnim.Channels),
			DurationSec: animcore.AsliceAnimDuration(srcAnim),
			Cloned:      p.cloned,
		})
	}

	outGLB, err := AsliceRepackGLB(glb, entries)
	if err != nil {
		return rep, fmt.Errorf("animcopy: repack glb: %w", err)
	}
	outDoc, err := modelfile.Load(outGLB, nil)
	if err != nil {
		return rep, fmt.Errorf("animcopy: verify output glb: %w", err)
	}
	if err := acpyWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animcopy: write %q: %w", outPath, err)
	}

	rep = AnimCopyReport{
		Input:        inPath,
		Output:       outPath,
		InputClips:   len(doc.Animations),
		OutputClips:  len(outDoc.Animations),
		ClonedClips:  clonedCount,
		DroppedClips: len(doc.Animations) - len(usedSrcIdx),
		Sorted:       opts.Sort,
		Dedup:        opts.Dedup,
		Clips:        clipEntries,
	}
	return rep, nil
}

func acpyParseClipSpecs(raw []string) ([]acpyClipSpec, error) {
	var out []acpyClipSpec
	for _, item := range raw {
		for _, part := range strings.Split(item, ",") {
			entry := strings.TrimSpace(part)
			if entry == "" {
				continue
			}
			if src, dst, ok := strings.Cut(entry, "="); ok {
				src = strings.TrimSpace(src)
				dst = strings.TrimSpace(dst)
				if src == "" {
					return nil, fmt.Errorf("invalid clip spec %q (source name must not be empty)", entry)
				}
				if dst == "" {
					return nil, fmt.Errorf("invalid clip spec %q (target name must not be empty)", entry)
				}
				out = append(out, acpyClipSpec{src: src, dst: dst})
			} else {
				out = append(out, acpyClipSpec{src: entry})
			}
		}
	}
	return out, nil
}

func acpyParseCloneSpecs(raw []string) ([]acpyClipSpec, error) {
	var out []acpyClipSpec
	for _, item := range raw {
		for _, part := range strings.Split(item, ",") {
			entry := strings.TrimSpace(part)
			if entry == "" {
				continue
			}
			src, dst, ok := strings.Cut(entry, "=")
			if !ok {
				return nil, fmt.Errorf("invalid clone pair %q (expected src=dst)", entry)
			}
			src = strings.TrimSpace(src)
			dst = strings.TrimSpace(dst)
			if src == "" {
				return nil, fmt.Errorf("invalid clone pair %q (source name must not be empty)", entry)
			}
			if dst == "" {
				return nil, fmt.Errorf("invalid clone pair %q (target name must not be empty)", entry)
			}
			out = append(out, acpyClipSpec{src: src, dst: dst})
		}
	}
	return out, nil
}

func acpyParseNameList(raw []string) []string {
	var out []string
	for _, item := range raw {
		for _, part := range strings.Split(item, ",") {
			if name := strings.TrimSpace(part); name != "" {
				out = append(out, name)
			}
		}
	}
	return out
}

func acpyIsGlob(pattern string) bool {
	return strings.ContainsAny(pattern, "*?[")
}

// acpyMatchesAny reports whether a pattern names the clip: its name, its 0-based index (when idx >= 0) or a glob over its name.
func acpyMatchesAny(patterns []string, idx int, name string) bool {
	for _, pat := range patterns {
		if pat == name {
			return true
		}
		if n, err := strconv.Atoi(pat); err == nil && idx >= 0 && n == idx && strconv.Itoa(n) == pat {
			return true
		}
		if ok, err := filepath.Match(pat, name); err == nil && ok {
			return true
		}
	}
	return false
}

// acpyIsEmptyAnim reports whether a clip has no channels or no time span.
func acpyIsEmptyAnim(a gltf.Animation) bool {
	hasTime := false
	var minT, maxT float32
	for _, ch := range a.Channels {
		for _, t := range ch.Times {
			if !hasTime {
				minT, maxT = t, t
				hasTime = true
			}
			minT, maxT = min(minT, t), max(maxT, t)
		}
	}
	return !hasTime || maxT <= 0 || maxT <= minT
}

func acpyFindClipIndex(doc *gltf.Document, name string) int {
	if idx := animcore.FindClipIndex(doc, name); idx >= 0 {
		return idx
	}
	for i, a := range doc.Animations {
		if a.Name == "" && fmt.Sprintf("anim_%d", i) == name {
			return i
		}
	}
	return -1
}

func acpyClipBaseName(a gltf.Animation, idx int) string {
	if a.Name != "" {
		return a.Name
	}
	return fmt.Sprintf("anim_%d", idx)
}

func acpyAvailableClipNames(doc *gltf.Document) []string {
	out := make([]string, 0, len(doc.Animations))
	for i, a := range doc.Animations {
		out = append(out, acpyClipBaseName(a, i))
	}
	return out
}

func acpyExtractClip(src gltf.Animation, outName string) animcore.AsliceClip {
	channels := make([]animcore.AsliceChannel, 0, len(src.Channels))
	for _, ch := range src.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			continue
		}
		channels = append(channels, acpyExtractChannel(ch))
	}
	return animcore.AsliceClip{
		Name:     outName,
		Channels: channels,
	}
}

func acpyExtractChannel(ch gltf.AnimationChannel) animcore.AsliceChannel {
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

func acpyWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-animcopy-*.tmp")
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
