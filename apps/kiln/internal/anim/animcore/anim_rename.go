package animcore

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// AnimRenamePair is an ordered old=new rename or substring replacement pair.
type AnimRenamePair struct {
	Old string `json:"old"`
	New string `json:"new"`
}

// AnimRenameOptions configures RenameAnimGLB.
type AnimRenameOptions struct {
	// ClipMap holds exact clip name replacements (old -> new), checked in order; an old that names no clip may be a clip's 0-based index, which also reaches a clip without a name.
	ClipMap []AnimRenamePair
	// StripClipPrefix strips this prefix from matching animation clip names.
	StripClipPrefix string
	// AddClipPrefix prepends this prefix to all animation clip names.
	AddClipPrefix string
	// StripNodePrefix strips this prefix from matching node/bone names.
	StripNodePrefix string
	// NodeReplace holds ordered substring replacements (old -> new) applied to node/bone names.
	NodeReplace []AnimRenamePair
	// NodeMap holds exact node/bone renames (old -> new) matched against each node's original name; a node it names takes its new name instead of StripNodePrefix and NodeReplace, so pairs such as A=B,B=A swap.
	NodeMap []AnimRenamePair
	// LowercaseClips normalizes clip names to lowercase snake/kebab-safe identifiers.
	LowercaseClips bool
	// Dedup disambiguates duplicate clip names by appending _2, _3, ... instead of returning an error.
	// When DedupExplicit is false, Dedup defaults to true.
	Dedup         bool
	DedupExplicit bool
}

// DefaultAnimRenameOptions returns the default options for RenameAnimGLB.
func DefaultAnimRenameOptions() AnimRenameOptions {
	return AnimRenameOptions{
		Dedup: true,
	}
}

// AnimRenameEntry records a single renamed animation clip or skeleton node.
type AnimRenameEntry struct {
	Index int    `json:"index"`
	From  string `json:"from"`
	To    string `json:"to"`
}

// AnimRenameReport summarizes the result of RenameAnimGLB.
type AnimRenameReport struct {
	Input        string            `json:"input"`
	Output       string            `json:"output"`
	TotalClips   int               `json:"totalClips"`
	ClipsRenamed int               `json:"clipsRenamed"`
	TotalNodes   int               `json:"totalNodes"`
	NodesRenamed int               `json:"nodesRenamed"`
	ClipRenames  []AnimRenameEntry `json:"clipRenames"`
	NodeRenames  []AnimRenameEntry `json:"nodeRenames"`
}

// ParseAnimRenamePairs parses a comma-separated list of old=new pairs.
// When allowEmptyNew is false, an empty replacement value returns an error.
func ParseAnimRenamePairs(raw string, allowEmptyNew bool) ([]AnimRenamePair, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	pairs := make([]AnimRenamePair, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}
		oldVal, newVal, ok := strings.Cut(part, "=")
		if !ok {
			return nil, fmt.Errorf("invalid rename pair %q (expected old=new)", part)
		}
		if oldVal == "" {
			return nil, fmt.Errorf("invalid rename pair %q (old value must not be empty)", part)
		}
		if !allowEmptyNew && strings.TrimSpace(newVal) == "" {
			return nil, fmt.Errorf("invalid rename pair %q (new value must not be empty)", part)
		}
		pairs = append(pairs, AnimRenamePair{Old: oldVal, New: newVal})
	}
	return pairs, nil
}

// RenameAnimGLB batch-renames glTF animation clips and/or skeleton nodes/bones in inPath
// and writes the deterministic result atomically to outPath, preserving all meshes, materials,
// skins, animations, keyframes, and node hierarchy.
func RenameAnimGLB(inPath, outPath string, opts AnimRenameOptions) (AnimRenameReport, error) {
	var rep AnimRenameReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animrename: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animrename: output path is required")
	}
	for _, p := range opts.ClipMap {
		if p.Old == "" {
			return rep, errors.New("animrename: clip-map old name must not be empty")
		}
		if strings.TrimSpace(p.New) == "" {
			return rep, fmt.Errorf("animrename: clip-map new name for %q must not be empty", p.Old)
		}
	}
	for _, p := range opts.NodeReplace {
		if p.Old == "" {
			return rep, errors.New("animrename: node-replace old substring must not be empty")
		}
	}
	for _, p := range opts.NodeMap {
		if p.Old == "" {
			return rep, errors.New("animrename: node-map old name must not be empty")
		}
		if strings.TrimSpace(p.New) == "" {
			return rep, fmt.Errorf("animrename: node-map new name for %q must not be empty", p.Old)
		}
	}

	dedup := opts.Dedup
	if !opts.DedupExplicit {
		dedup = true
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animrename: read %q: %w", inPath, err)
	}
	if _, err := modelfile.Load(glb, nil); err != nil {
		return rep, fmt.Errorf("animrename: load glb: %w", err)
	}

	if err := arnmCheckMapped(glb, opts); err != nil {
		return rep, err
	}

	outGLB, totalClips, totalNodes, clipRenames, nodeRenames, err := arnmRepackGLB(glb, opts, dedup)
	if err != nil {
		return rep, fmt.Errorf("animrename: %w", err)
	}
	if _, err := modelfile.Load(outGLB, nil); err != nil {
		return rep, fmt.Errorf("animrename: verify output glb: %w", err)
	}
	if err := arnmWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animrename: write %q: %w", outPath, err)
	}

	rep = AnimRenameReport{
		Input:        inPath,
		Output:       outPath,
		TotalClips:   totalClips,
		ClipsRenamed: len(clipRenames),
		TotalNodes:   totalNodes,
		NodesRenamed: len(nodeRenames),
		ClipRenames:  clipRenames,
		NodeRenames:  nodeRenames,
	}
	return rep, nil
}

func arnmRepackGLB(
	glb []byte,
	opts AnimRenameOptions,
	dedup bool,
) ([]byte, int, int, []AnimRenameEntry, []AnimRenameEntry, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, 0, 0, nil, nil, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, 0, 0, nil, nil, errors.New("truncated JSON chunk")
	}
	var binChunk []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, 0, 0, nil, nil, errors.New("malformed BIN chunk")
		}
		binChunk = rest[8 : 8+bLen]
	}

	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, 0, 0, nil, nil, fmt.Errorf("parse JSON chunk: %w", err)
	}

	clipRenames := make([]AnimRenameEntry, 0)
	nodeRenames := make([]AnimRenameEntry, 0)
	totalClips := 0
	totalNodes := 0

	// Rename animations.
	if rawAnims, ok := doc["animations"]; ok {
		var animations []map[string]json.RawMessage
		if err := json.Unmarshal(rawAnims, &animations); err != nil {
			return nil, 0, 0, nil, nil, fmt.Errorf("animations: %w", err)
		}
		totalClips = len(animations)
		usedNames := make(map[string]bool, len(animations))
		byIndex := arnmClipsByIndex(animations, opts)

		for i := range animations {
			origName := arnmReadStringField(animations[i], "name")
			clipOpts := opts
			if name, ok := byIndex[i]; ok {
				clipOpts.ClipMap = []AnimRenamePair{{Old: origName, New: name}}
			}
			nextName := arnmTransformClipName(origName, clipOpts)

			if nextName != "" {
				if usedNames[nextName] {
					if !dedup {
						return nil, 0, 0, nil, nil, fmt.Errorf("duplicate clip name %q at animation %d (enable dedup to disambiguate)", nextName, i)
					}
					for suffix := 2; ; suffix++ {
						cand := fmt.Sprintf("%s_%d", nextName, suffix)
						if !usedNames[cand] {
							nextName = cand
							break
						}
					}
				}
				usedNames[nextName] = true
			}

			if nextName != origName {
				encoded, err := json.Marshal(nextName)
				if err != nil {
					return nil, 0, 0, nil, nil, err
				}
				animations[i]["name"] = encoded
				clipRenames = append(clipRenames, AnimRenameEntry{
					Index: i,
					From:  origName,
					To:    nextName,
				})
			}
		}

		encodedAnims, err := json.Marshal(animations)
		if err != nil {
			return nil, 0, 0, nil, nil, err
		}
		doc["animations"] = encodedAnims
	}

	// Rename nodes/bones.
	if rawNodes, ok := doc["nodes"]; ok {
		var nodes []map[string]json.RawMessage
		if err := json.Unmarshal(rawNodes, &nodes); err != nil {
			return nil, 0, 0, nil, nil, fmt.Errorf("nodes: %w", err)
		}
		totalNodes = len(nodes)

		for i := range nodes {
			origName := arnmReadStringField(nodes[i], "name")
			if origName == "" {
				continue
			}
			nextName := arnmTransformNodeName(origName, opts)
			if nextName == "" {
				nextName = origName
			}
			if nextName != origName {
				encoded, err := json.Marshal(nextName)
				if err != nil {
					return nil, 0, 0, nil, nil, err
				}
				nodes[i]["name"] = encoded
				nodeRenames = append(nodeRenames, AnimRenameEntry{
					Index: i,
					From:  origName,
					To:    nextName,
				})
			}
		}

		if len(opts.NodeMap) > 0 {
			if err := arnmCheckJointNames(doc, nodes); err != nil {
				return nil, 0, 0, nil, nil, err
			}
		}

		encodedNodes, err := json.Marshal(nodes)
		if err != nil {
			return nil, 0, 0, nil, nil, err
		}
		doc["nodes"] = encodedNodes
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, 0, 0, nil, nil, err
	}
	return PackAnimGLB(jb, binChunk), totalClips, totalNodes, clipRenames, nodeRenames, nil
}

func arnmReadStringField(obj map[string]json.RawMessage, key string) string {
	raw, ok := obj[key]
	if !ok {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return ""
	}
	return s
}

// arnmClipsByIndex returns the new names of the clips opts.ClipMap gives by 0-based index: the pairs whose old name is no clip's name, with or without the prefix opts strips. Of two pairs for one clip the first counts, as for names.
func arnmClipsByIndex(animations []map[string]json.RawMessage, opts AnimRenameOptions) map[int]string {
	names := make(map[string]bool, len(animations))
	for _, a := range animations {
		name := arnmReadStringField(a, "name")
		names[name] = true
		names[strings.TrimPrefix(name, opts.StripClipPrefix)] = true
	}
	byIndex := map[int]string{}
	for _, p := range opts.ClipMap {
		i, err := strconv.Atoi(p.Old)
		if err != nil || i < 0 || i >= len(animations) || names[p.Old] {
			continue
		}
		if _, ok := byIndex[i]; !ok {
			byIndex[i] = p.New
		}
	}
	return byIndex
}

func arnmTransformClipName(orig string, opts AnimRenameOptions) string {
	name := orig
	mapped := false

	// 1. Check exact clip-map against the original name first.
	for _, p := range opts.ClipMap {
		if name == p.Old {
			name = p.New
			mapped = true
			break
		}
	}

	// 2. If not mapped yet, strip clip prefix and check clip-map again against the stripped name.
	if !mapped {
		if opts.StripClipPrefix != "" && strings.HasPrefix(name, opts.StripClipPrefix) {
			stripped := strings.TrimPrefix(name, opts.StripClipPrefix)
			if stripped != "" {
				name = stripped
			}
		}
		for _, p := range opts.ClipMap {
			if name == p.Old {
				name = p.New
				break
			}
		}
	}

	// 3. Optional lowercase snake/kebab-safe normalization.
	if opts.LowercaseClips && name != "" {
		name = arnmNormalizeClipName(name)
	}

	// 4. Optional prefix prepending.
	if opts.AddClipPrefix != "" && name != "" {
		name = opts.AddClipPrefix + name
	}

	return name
}

func arnmTransformNodeName(orig string, opts AnimRenameOptions) string {
	for _, p := range opts.NodeMap {
		if orig == p.Old {
			return p.New
		}
	}
	name := orig
	if opts.StripNodePrefix != "" && strings.HasPrefix(name, opts.StripNodePrefix) {
		name = strings.TrimPrefix(name, opts.StripNodePrefix)
	}
	for _, p := range opts.NodeReplace {
		name = strings.ReplaceAll(name, p.Old, p.New)
	}
	return name
}

// arnmCheckMapped is a usage error when glb lacks a clip opts.ClipMap renames, or every node of opts.NodeMap, so a mistyped name does not pass for a rename.
func arnmCheckMapped(glb []byte, opts AnimRenameOptions) error {
	if len(opts.ClipMap) == 0 && len(opts.NodeMap) == 0 {
		return nil
	}
	doc, _, err := scenecore3.UnpackGLB(glb)
	if err != nil {
		return fmt.Errorf("animrename: %w", err)
	}
	names := func(key string) ([]map[string]json.RawMessage, []string, error) {
		var items []map[string]json.RawMessage
		if raw, ok := doc[key]; ok {
			if err := json.Unmarshal(raw, &items); err != nil {
				return nil, nil, fmt.Errorf("animrename: %s: %w", key, err)
			}
		}
		out := make([]string, len(items))
		for i := range items {
			out[i] = arnmReadStringField(items[i], "name")
		}
		return items, out, nil
	}
	clips, clipNames, err := names("animations")
	if err != nil {
		return err
	}
	byIndex := arnmClipsByIndex(clips, opts)
	for _, p := range opts.ClipMap {
		i, err := strconv.Atoi(p.Old)
		_, indexed := byIndex[i]
		if err == nil && indexed || slices.ContainsFunc(clipNames, func(n string) bool {
			return n == p.Old || strings.TrimPrefix(n, opts.StripClipPrefix) == p.Old
		}) {
			continue
		}
		return diag.Usagef("-clip-map: no clip %q in the model; it has %s", p.Old, arnmNameList(clipNames))
	}
	_, nodeNames, err := names("nodes")
	if err != nil {
		return err
	}
	// One bone map may serve several rigs, of which this one lacks a few bones.
	if len(opts.NodeMap) > 0 && !slices.ContainsFunc(opts.NodeMap, func(p AnimRenamePair) bool { return slices.Contains(nodeNames, p.Old) }) {
		return diag.Usagef("-node-map: no node %q in the model; it has %s", opts.NodeMap[0].Old, arnmNameList(nodeNames))
	}
	return nil
}

// arnmNameList lists up to 12 of names for an error.
func arnmNameList(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	const most = 12
	quoted := make([]string, 0, most)
	for _, n := range names[:min(most, len(names))] {
		quoted = append(quoted, strconv.Quote(n))
	}
	list := strings.Join(quoted, ", ")
	if more := len(names) - most; more > 0 {
		list += fmt.Sprintf(" and %d more", more)
	}
	return list
}

// arnmCheckJointNames fails when two joints of one skin share a name after renaming, since tools that bind clips and bone maps by name could no longer tell them apart.
func arnmCheckJointNames(doc map[string]json.RawMessage, nodes []map[string]json.RawMessage) error {
	raw, ok := doc["skins"]
	if !ok {
		return nil
	}
	var skins []struct {
		Joints []int `json:"joints"`
	}
	if err := json.Unmarshal(raw, &skins); err != nil {
		return fmt.Errorf("skins: %w", err)
	}
	for si, sk := range skins {
		seen := make(map[string]int, len(sk.Joints))
		for _, j := range sk.Joints {
			if j < 0 || j >= len(nodes) {
				continue
			}
			name := arnmReadStringField(nodes[j], "name")
			if name == "" {
				continue
			}
			if prev, dup := seen[name]; dup && prev != j {
				return fmt.Errorf("skin %d: nodes %d and %d would both be named %q", si, prev, j, name)
			}
			seen[name] = j
		}
	}
	return nil
}

func arnmNormalizeClipName(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(trimmed))
	prevSep := false
	for _, r := range strings.ToLower(trimmed) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			prevSep = false
		case r == '-':
			if b.Len() > 0 && !prevSep {
				b.WriteRune('-')
				prevSep = true
			}
		default:
			if b.Len() > 0 && !prevSep {
				b.WriteRune('_')
				prevSep = true
			}
		}
	}
	out := strings.Trim(b.String(), "_-")
	if out == "" {
		return strings.ToLower(trimmed)
	}
	return out
}

func arnmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-animrename-*.tmp")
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
