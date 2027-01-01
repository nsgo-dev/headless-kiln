package animslice

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// AnimMergeSource is one source animation binary glTF (.glb) to merge onto a base rigged GLB.
type AnimMergeSource struct {
	// Name is the source file path or label used in reports and filename-derived clip naming.
	Name string
	// GLB is the raw binary glTF bytes of the source animation asset.
	GLB []byte
}

// AnimMergeOptions configures MergeGLBAnimations.
type AnimMergeOptions struct {
	// BaseFile is the display path or name of the base GLB recorded in AnimMergeReport.
	BaseFile string
	// KeepBaseClips retains animations already present in the base GLB when true.
	// When false, base animations are dropped and replaced by the merged source clips.
	KeepBaseClips bool
	// RenameFromFile names single-clip source files after their filename stem.
	RenameFromFile bool
}

// AnimMergeClipInfo describes one animation clip in the merged output GLB.
type AnimMergeClipInfo struct {
	Name     string  `json:"name"`
	Source   string  `json:"source"`
	Duration float64 `json:"duration"`
	Channels int     `json:"channels"`
}

// AnimMergeReport summarizes a multi-GLB animation clip merge.
type AnimMergeReport struct {
	BaseFile        string              `json:"baseFile"`
	SourceFiles     []string            `json:"sourceFiles"`
	BaseClipsKept   int                 `json:"baseClipsKept"`
	ClipsAdded      int                 `json:"clipsAdded"`
	TotalClips      int                 `json:"totalClips"`
	ChannelsMapped  int                 `json:"channelsMapped"`
	ChannelsSkipped int                 `json:"channelsSkipped"`
	Clips           []AnimMergeClipInfo `json:"clips"`
}

type amergeTargetKey struct {
	node int
	path string
}

type amergeNodeMatcher struct {
	exact    map[string]int
	lower    map[string]int
	stripped map[string]int
	compact  map[string]int
}

func amergeNewNodeMatcher(doc *gltf.Document) amergeNodeMatcher {
	m := amergeNodeMatcher{
		exact:    make(map[string]int, len(doc.Nodes)),
		lower:    make(map[string]int, len(doc.Nodes)),
		stripped: make(map[string]int, len(doc.Nodes)),
		compact:  make(map[string]int, len(doc.Nodes)),
	}
	for i, n := range doc.Nodes {
		name := strings.TrimSpace(n.Name)
		if name == "" {
			continue
		}
		if _, exists := m.exact[name]; !exists {
			m.exact[name] = i
		}
		low := strings.ToLower(name)
		if _, exists := m.lower[low]; !exists {
			m.lower[low] = i
		}
		strip := strings.ToLower(amergeStripBonePrefix(name))
		if strip != "" {
			if _, exists := m.stripped[strip]; !exists {
				m.stripped[strip] = i
			}
		}
		comp := amergeCompactBoneName(strip)
		if comp != "" {
			if _, exists := m.compact[comp]; !exists {
				m.compact[comp] = i
			}
		}
	}
	return m
}

func (m amergeNodeMatcher) match(name string) (int, bool) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return -1, false
	}
	if idx, ok := m.exact[trimmed]; ok {
		return idx, true
	}
	low := strings.ToLower(trimmed)
	if idx, ok := m.lower[low]; ok {
		return idx, true
	}
	strip := strings.ToLower(amergeStripBonePrefix(trimmed))
	if strip != "" {
		if idx, ok := m.stripped[strip]; ok {
			return idx, true
		}
	}
	comp := amergeCompactBoneName(strip)
	if comp != "" {
		if idx, ok := m.compact[comp]; ok {
			return idx, true
		}
	}
	return -1, false
}

// amergeStripBonePrefix strips common DCC/rig namespace prefixes such as
// "mixamorig:", "mixamorig1:", "Armature|", "DEF-", and "Bip01 ".
func amergeStripBonePrefix(name string) string {
	s := strings.TrimSpace(name)
	for {
		prev := s
		// Strip hierarchy / namespace delimiters (e.g. "Armature|mixamorig:Hips").
		if idx := strings.LastIndexAny(s, "|:/"); idx >= 0 && idx+1 < len(s) {
			s = strings.TrimSpace(s[idx+1:])
		}
		low := strings.ToLower(s)
		switch {
		case strings.HasPrefix(low, "mixamorig"):
			rest := s[len("mixamorig"):]
			for len(rest) > 0 && rest[0] >= '0' && rest[0] <= '9' {
				rest = rest[1:]
			}
			rest = strings.TrimLeft(rest, ":_-. ")
			if rest != "" {
				s = rest
			}
		case strings.HasPrefix(low, "valvebiped.bip01_"):
			s = strings.TrimSpace(s[len("valvebiped.bip01_"):])
		case strings.HasPrefix(low, "bip001 ") || strings.HasPrefix(low, "bip001_"):
			s = strings.TrimSpace(s[len("bip001_"):])
		case strings.HasPrefix(low, "bip01 ") || strings.HasPrefix(low, "bip01_"):
			s = strings.TrimSpace(s[len("bip01_"):])
		case strings.HasPrefix(low, "def-") || strings.HasPrefix(low, "def_"):
			s = strings.TrimSpace(s[4:])
		case strings.HasPrefix(low, "org-") || strings.HasPrefix(low, "org_"):
			s = strings.TrimSpace(s[4:])
		case strings.HasPrefix(low, "mch-") || strings.HasPrefix(low, "mch_"):
			s = strings.TrimSpace(s[4:])
		}
		if s == prev {
			break
		}
	}
	return s
}

func amergeCompactBoneName(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

func amergeFileStem(path string) string {
	base := filepath.Base(strings.TrimSpace(path))
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "clip"
	}
	stem := strings.TrimSpace(strings.TrimSuffix(base, filepath.Ext(base)))
	if stem == "" {
		return "clip"
	}
	return stem
}

func amergeIsGenericClipName(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return true
	}
	// Strip leading rig namespace such as "Armature|mixamo.com".
	if idx := strings.LastIndex(n, "|"); idx >= 0 && idx+1 < len(n) {
		n = strings.TrimSpace(n[idx+1:])
	}
	switch n {
	case "mixamo.com", "armatureaction", "animation", "action", "default", "take 001", "take_001":
		return true
	}
	for _, prefix := range []string{"armatureaction.", "animation.", "animation_", "action."} {
		if strings.HasPrefix(n, prefix) {
			return true
		}
	}
	return false
}

func amergeUniqueName(candidate string, used map[string]bool) string {
	base := strings.TrimSpace(candidate)
	if base == "" {
		base = "clip"
	}
	if !used[base] {
		return base
	}
	for n := 2; ; n++ {
		name := fmt.Sprintf("%s_%d", base, n)
		if !used[name] {
			return name
		}
	}
}

func amergeResolveClipName(rawName, stem string, singleClip, renameFromFile bool, used map[string]bool) string {
	var candidate string
	switch {
	case renameFromFile && singleClip:
		candidate = stem
	case amergeIsGenericClipName(rawName):
		candidate = stem
	default:
		candidate = strings.TrimSpace(rawName)
		// A name already taken gives way to the file's own, the clip's name kept behind it when the file holds more than that clip.
		if used[candidate] && stem != "" {
			if singleClip {
				candidate = stem
			} else {
				candidate = stem + "_" + candidate
			}
		}
	}
	name := amergeUniqueName(candidate, used)
	used[name] = true
	return name
}

func amergeMapClip(srcDoc *gltf.Document, srcAnim gltf.Animation, matcher amergeNodeMatcher) (animcore.AsliceClip, int, int) {
	channels := make([]animcore.AsliceChannel, 0, len(srcAnim.Channels))
	seen := make(map[amergeTargetKey]bool, len(srcAnim.Channels))
	mapped := 0
	skipped := 0

	for _, ch := range srcAnim.Channels {
		if len(ch.Times) == 0 || ch.Stride <= 0 {
			skipped++
			continue
		}
		if ch.TargetNode < 0 || ch.TargetNode >= len(srcDoc.Nodes) {
			skipped++
			continue
		}
		srcNodeName := srcDoc.Nodes[ch.TargetNode].Name
		baseNode, ok := matcher.match(srcNodeName)
		if !ok {
			skipped++
			continue
		}
		key := amergeTargetKey{node: baseNode, path: string(ch.Path)}
		if seen[key] {
			skipped++
			continue
		}
		seen[key] = true

		interp := "LINEAR"
		if ch.Interpolation == gltf.InterpolationStep {
			interp = "STEP"
		}
		times := slices.Clone(ch.Times)
		var vals []float32
		if ch.Interpolation == gltf.InterpolationCubicSpline {
			vals = make([]float32, 0, len(times)*ch.Stride)
			for _, t := range times {
				vals = append(vals, animcore.SampleOrigChannelFlat(ch, t)...)
			}
		} else {
			vals = slices.Clone(ch.Values)
		}
		if ch.Path == gltf.PathRotation {
			asliceUnwrapQuats(vals)
		}

		channels = append(channels, animcore.AsliceChannel{
			Node:          baseNode,
			Path:          string(ch.Path),
			Interpolation: interp,
			Times:         times,
			Values:        vals,
			Stride:        ch.Stride,
		})
		mapped++
	}

	return animcore.AsliceClip{
		Name:     srcAnim.Name,
		Channels: channels,
	}, mapped, skipped
}

// MergeGLBAnimations merges animation clips from one or more source animation GLBs onto a
// base rigged GLB, matching target bone names (exact, case-insensitive, and prefix-normalized
// for Mixamo/Blender exports) while preserving all base meshes, materials, skins, textures,
// and node hierarchies untouched.
func MergeGLBAnimations(baseGLB []byte, sources []AnimMergeSource, opts AnimMergeOptions) ([]byte, AnimMergeReport, error) {
	var rep AnimMergeReport
	if len(sources) == 0 {
		return nil, rep, errors.New("animmerge: at least one source animation GLB is required")
	}

	baseDoc, err := modelfile.Load(baseGLB, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animmerge: load base glb: %w", err)
	}

	matcher := amergeNewNodeMatcher(baseDoc)
	usedNames := make(map[string]bool)
	entries := make([]animcore.AsliceAnimEntry, 0, len(baseDoc.Animations)+len(sources))
	clips := make([]AnimMergeClipInfo, 0, len(baseDoc.Animations)+len(sources))
	sourceNames := make([]string, 0, len(sources))

	baseLabel := strings.TrimSpace(opts.BaseFile)
	if baseLabel == "" {
		baseLabel = "base"
	}

	baseClipsKept := 0
	if opts.KeepBaseClips {
		for i, a := range baseDoc.Animations {
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: i, ExtrasFrom: -1})
			if name := strings.TrimSpace(a.Name); name != "" {
				usedNames[name] = true
			}
			clips = append(clips, AnimMergeClipInfo{
				Name:     a.Name,
				Source:   baseLabel,
				Duration: animcore.R6(animcore.AsliceAnimDuration(a)),
				Channels: len(a.Channels),
			})
			baseClipsKept++
		}
	}

	clipsAdded := 0
	channelsMapped := 0
	channelsSkipped := 0

	for si, src := range sources {
		srcLabel := strings.TrimSpace(src.Name)
		if srcLabel == "" {
			srcLabel = fmt.Sprintf("source_%d.glb", si+1)
		}
		sourceNames = append(sourceNames, srcLabel)

		srcDoc, err := modelfile.Load(src.GLB, nil)
		if err != nil {
			return nil, rep, fmt.Errorf("animmerge: load source %q: %w", srcLabel, err)
		}

		stem := amergeFileStem(srcLabel)
		singleClip := len(srcDoc.Animations) == 1

		for _, srcAnim := range srcDoc.Animations {
			mappedClip, mapped, skipped := amergeMapClip(srcDoc, srcAnim, matcher)
			channelsMapped += mapped
			channelsSkipped += skipped
			if len(mappedClip.Channels) == 0 {
				continue
			}

			mappedClip.Name = amergeResolveClipName(srcAnim.Name, stem, singleClip, opts.RenameFromFile, usedNames)
			clipCopy := mappedClip
			// The clip keeps its keys' times, so its extras, events among them, come along as they are.
			entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: -1, New: &clipCopy, Extras: srcAnim.Extras})
			clips = append(clips, AnimMergeClipInfo{
				Name:     clipCopy.Name,
				Source:   srcLabel,
				Duration: animcore.R6(AsliceClipDuration(&clipCopy)),
				Channels: len(clipCopy.Channels),
			})
			clipsAdded++
		}
	}

	outGLB, err := AsliceRepackGLB(baseGLB, entries)
	if err != nil {
		return nil, rep, fmt.Errorf("animmerge: repack glb: %w", err)
	}

	if _, err := modelfile.Load(outGLB, nil); err != nil {
		return nil, rep, fmt.Errorf("animmerge: verify output glb: %w", err)
	}

	rep = AnimMergeReport{
		BaseFile:        baseLabel,
		SourceFiles:     sourceNames,
		BaseClipsKept:   baseClipsKept,
		ClipsAdded:      clipsAdded,
		TotalClips:      len(clips),
		ChannelsMapped:  channelsMapped,
		ChannelsSkipped: channelsSkipped,
		Clips:           clips,
	}
	return outGLB, rep, nil
}
