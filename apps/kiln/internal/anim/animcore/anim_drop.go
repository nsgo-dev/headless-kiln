package animcore

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// AnimDropOptions configures DropAnimClipsGLB and DropAnimClipsGLBBytes, which
// selectively remove animation clips from a binary glTF (.glb) asset and compact
// orphaned animation accessors, bufferViews, and BIN chunk bytes.
type AnimDropOptions struct {
	// Drop lists clip names, 0-based indices, or filepath.Match glob patterns to remove
	// (entries may also be comma-separated). Mutually exclusive with Keep and DropAll.
	Drop []string
	// Keep lists clip names, 0-based indices, or filepath.Match glob patterns to retain,
	// dropping all other clips. Mutually exclusive with Drop and DropAll.
	Keep []string
	// DropAll removes every animation clip from the GLB. Mutually exclusive with Drop and Keep.
	DropAll bool
	// DropEmpty removes any animation clip with 0 channels or 0 duration.
	DropEmpty bool
}

// DefaultAnimDropOptions returns the default options for DropAnimClipsGLB.
func DefaultAnimDropOptions() AnimDropOptions {
	return AnimDropOptions{}
}

// AnimDropReport summarizes the result of DropAnimClipsGLB / DropAnimClipsGLBBytes.
type AnimDropReport struct {
	InputClips       int      `json:"inputClips"`
	OutputClips      int      `json:"outputClips"`
	DroppedCount     int      `json:"droppedCount"`
	KeptNames        []string `json:"keptNames"`
	DroppedNames     []string `json:"droppedNames"`
	InputBytes       int      `json:"inputBytes"`
	OutputBytes      int      `json:"outputBytes"`
	BytesSaved       int      `json:"bytesSaved"`
	RemovedAccessors int      `json:"removedAccessors"`
}

// DropAnimClipsGLB removes selected animation clips from inPath, compacts orphaned
// accessors, bufferViews, and BIN chunk bytes, and writes the deterministic GLB
// atomically to outPath without altering meshes, skins, materials, or nodes.
func DropAnimClipsGLB(inPath, outPath string, opts AnimDropOptions) (AnimDropReport, error) {
	var rep AnimDropReport
	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animdrop: input path must not be empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animdrop: output path must not be empty")
	}
	in, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animdrop: read %q: %w", inPath, err)
	}
	out, rep, err := DropAnimClipsGLBBytes(in, opts)
	if err != nil {
		return rep, err
	}
	if err := adrpWriteFileAtomic(outPath, out); err != nil {
		return rep, fmt.Errorf("animdrop: write %q: %w", outPath, err)
	}
	return rep, nil
}

// DropAnimClipsGLBBytes removes selected animation clips from an in-memory binary
// glTF (.glb), garbage-collects orphaned animation accessors and bufferViews, and
// returns a 4-byte-aligned compacted GLB alongside the report.
func DropAnimClipsGLBBytes(in []byte, opts AnimDropOptions) ([]byte, AnimDropReport, error) {
	var rep AnimDropReport

	dropPats := adrpNormalizePatterns(opts.Drop)
	keepPats := adrpNormalizePatterns(opts.Keep)

	if len(dropPats) > 0 && len(keepPats) > 0 {
		return nil, rep, errors.New("animdrop: drop and keep are mutually exclusive")
	}
	if opts.DropAll && (len(dropPats) > 0 || len(keepPats) > 0) {
		return nil, rep, errors.New("animdrop: drop-all cannot be combined with drop or keep")
	}
	if !opts.DropAll && !opts.DropEmpty && len(dropPats) == 0 && len(keepPats) == 0 {
		return nil, rep, errors.New("animdrop: specify at least one of drop, keep, drop-all, or drop-empty")
	}
	for _, pat := range dropPats {
		if _, err := filepath.Match(pat, ""); err != nil {
			return nil, rep, fmt.Errorf("animdrop: invalid drop glob pattern %q: %w", pat, err)
		}
	}
	for _, pat := range keepPats {
		if _, err := filepath.Match(pat, ""); err != nil {
			return nil, rep, fmt.Errorf("animdrop: invalid keep glob pattern %q: %w", pat, err)
		}
	}

	doc, err := gltf.Load(in, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("animdrop: load glb: %w", err)
	}

	keepIndices := make([]int, 0, len(doc.Animations))
	keptNames := make([]string, 0, len(doc.Animations))
	droppedNames := make([]string, 0)

	for i, a := range doc.Animations {
		drop := false
		switch {
		case opts.DropAll:
			drop = true
		case len(dropPats) > 0:
			drop = adrpMatchesAny(dropPats, i, a.Name)
		case len(keepPats) > 0:
			drop = !adrpMatchesAny(keepPats, i, a.Name)
		}
		if !drop && opts.DropEmpty && adrpIsEmptyAnim(a) {
			drop = true
		}

		if drop {
			droppedNames = append(droppedNames, a.Name)
		} else {
			keepIndices = append(keepIndices, i)
			keptNames = append(keptNames, a.Name)
		}
	}

	outGLB, removedAccs, err := adrpCompactGLB(in, keepIndices)
	if err != nil {
		return nil, rep, fmt.Errorf("animdrop: compact glb: %w", err)
	}
	if _, err := gltf.Load(outGLB, nil); err != nil {
		return nil, rep, fmt.Errorf("animdrop: verify output glb: %w", err)
	}

	rep = AnimDropReport{
		InputClips:       len(doc.Animations),
		OutputClips:      len(keepIndices),
		DroppedCount:     len(droppedNames),
		KeptNames:        keptNames,
		DroppedNames:     droppedNames,
		InputBytes:       len(in),
		OutputBytes:      len(outGLB),
		BytesSaved:       len(in) - len(outGLB),
		RemovedAccessors: removedAccs,
	}
	return outGLB, rep, nil
}

func adrpNormalizePatterns(raw []string) []string {
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		for _, part := range strings.Split(s, ",") {
			if tok := strings.TrimSpace(part); tok != "" {
				out = append(out, tok)
			}
		}
	}
	return out
}

func adrpMatchesAny(patterns []string, clipIdx int, clipName string) bool {
	for _, pat := range patterns {
		if idx, err := strconv.Atoi(pat); err == nil && idx >= 0 && strconv.Itoa(idx) == pat && idx == clipIdx {
			return true
		}
		if pat == clipName {
			return true
		}
		if matched, err := filepath.Match(pat, clipName); err == nil && matched {
			return true
		}
	}
	return false
}

func adrpIsEmptyAnim(a gltf.Animation) bool {
	if len(a.Channels) == 0 {
		return true
	}
	hasTime := false
	var minT, maxT float32
	for _, ch := range a.Channels {
		for _, t := range ch.Times {
			if !hasTime {
				minT, maxT = t, t
				hasTime = true
			} else {
				if t < minT {
					minT = t
				}
				if t > maxT {
					maxT = t
				}
			}
		}
	}
	if !hasTime {
		return true
	}
	return maxT <= 0 || maxT <= minT
}

// adrpCompactGLB retains only animations at keepIndices, garbage-collects all
// orphaned accessors and bufferViews, remaps all surviving references, and
// writes a compacted 4-byte-aligned GLB.
func adrpCompactGLB(glb []byte, keepIndices []int) ([]byte, int, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, 0, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, 0, errors.New("truncated JSON chunk")
	}
	var oldBin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, 0, errors.New("malformed BIN chunk")
		}
		oldBin = rest[8 : 8+bLen]
	}

	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, 0, err
	}

	var (
		buffers     []map[string]json.RawMessage
		bufferViews []map[string]json.RawMessage
		accessors   []map[string]json.RawMessage
		animations  []map[string]json.RawMessage
	)
	for key, dst := range map[string]any{
		"buffers":     &buffers,
		"bufferViews": &bufferViews,
		"accessors":   &accessors,
		"animations":  &animations,
	} {
		if raw, ok := doc[key]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return nil, 0, fmt.Errorf("%s: %w", key, err)
			}
		}
	}
	if len(buffers) > 0 {
		if _, external := buffers[0]["uri"]; external {
			return nil, 0, errors.New("the first buffer has a uri, so it is not the GLB's BIN chunk")
		}
	}

	keptAcc := make([]bool, len(accessors))
	keptBV := make([]bool, len(bufferViews))

	markAccessor := func(idx int) {
		if idx >= 0 && idx < len(keptAcc) {
			keptAcc[idx] = true
		}
	}
	markBV := func(idx int) {
		if idx >= 0 && idx < len(keptBV) {
			keptBV[idx] = true
		}
	}

	// 1. Mark accessors referenced by meshes (attributes, indices, morph targets).
	if raw, ok := doc["meshes"]; ok {
		var meshes []struct {
			Primitives []struct {
				Attributes map[string]int   `json:"attributes"`
				Indices    *int             `json:"indices"`
				Targets    []map[string]int `json:"targets"`
			} `json:"primitives"`
		}
		if err := json.Unmarshal(raw, &meshes); err == nil {
			for _, m := range meshes {
				for _, p := range m.Primitives {
					for _, acc := range p.Attributes {
						markAccessor(acc)
					}
					if p.Indices != nil {
						markAccessor(*p.Indices)
					}
					for _, t := range p.Targets {
						for _, acc := range t {
							markAccessor(acc)
						}
					}
				}
			}
		}
	}

	// 2. Mark accessors referenced by skins (inverseBindMatrices).
	if raw, ok := doc["skins"]; ok {
		var skins []struct {
			InverseBindMatrices *int `json:"inverseBindMatrices"`
		}
		if err := json.Unmarshal(raw, &skins); err == nil {
			for _, s := range skins {
				if s.InverseBindMatrices != nil {
					markAccessor(*s.InverseBindMatrices)
				}
			}
		}
	}

	// 3. Mark accessors referenced by kept animations.
	outAnimations := make([]map[string]json.RawMessage, 0, len(keepIndices))
	for _, ai := range keepIndices {
		if ai < 0 || ai >= len(animations) {
			continue
		}
		rawAnim := animations[ai]
		outAnimations = append(outAnimations, rawAnim)
		if sRaw, ok := rawAnim["samplers"]; ok {
			var samplers []struct {
				Input  int `json:"input"`
				Output int `json:"output"`
			}
			if err := json.Unmarshal(sRaw, &samplers); err == nil {
				for _, s := range samplers {
					markAccessor(s.Input)
					markAccessor(s.Output)
				}
			}
		}
	}

	// 4. Conservative walk over all non-animation top-level sections for bufferViews / extension accessors.
	for k, raw := range doc {
		if k == "animations" || k == "accessors" || k == "bufferViews" || k == "buffers" {
			continue
		}
		var tree any
		if err := json.Unmarshal(raw, &tree); err == nil {
			CollectJSONBufferViews(tree, markBV, markAccessor)
		}
	}

	// 5. Mark bufferViews referenced by kept accessors (including sparse accessors).
	for i, acc := range accessors {
		if !keptAcc[i] {
			continue
		}
		if bvRaw, ok := acc["bufferView"]; ok {
			var bv int
			if err := json.Unmarshal(bvRaw, &bv); err == nil {
				markBV(bv)
			}
		}
		if spRaw, ok := acc["sparse"]; ok {
			var sp struct {
				Indices struct {
					BufferView *int `json:"bufferView"`
				} `json:"indices"`
				Values struct {
					BufferView *int `json:"bufferView"`
				} `json:"values"`
			}
			if err := json.Unmarshal(spRaw, &sp); err == nil {
				if sp.Indices.BufferView != nil {
					markBV(*sp.Indices.BufferView)
				}
				if sp.Values.BufferView != nil {
					markBV(*sp.Values.BufferView)
				}
			}
		}
	}

	// 6. Compact bufferViews and BIN chunk with 4-byte alignment.
	bvMap := make([]int, len(bufferViews))
	for i := range bvMap {
		bvMap[i] = -1
	}
	newBufferViews := make([]map[string]json.RawMessage, 0, len(bufferViews))
	var newBin []byte
	for i, bv := range bufferViews {
		if !keptBV[i] {
			continue
		}
		bufIdx := 0
		if raw, ok := bv["buffer"]; ok {
			_ = json.Unmarshal(raw, &bufIdx)
		}
		if bufIdx == 0 {
			byteOff, byteLen := 0, 0
			if raw, ok := bv["byteOffset"]; ok {
				_ = json.Unmarshal(raw, &byteOff)
			}
			if raw, ok := bv["byteLength"]; ok {
				_ = json.Unmarshal(raw, &byteLen)
			}
			if byteOff < 0 || byteLen < 0 || byteOff+byteLen > len(oldBin) {
				return nil, 0, fmt.Errorf("bufferView %d out of BIN bounds", i)
			}
			for len(newBin)%4 != 0 {
				newBin = append(newBin, 0)
			}
			newOff := len(newBin)
			newBin = append(newBin, oldBin[byteOff:byteOff+byteLen]...)
			bv["byteOffset"], _ = json.Marshal(newOff)
		}
		bvMap[i] = len(newBufferViews)
		newBufferViews = append(newBufferViews, bv)
	}

	// 7. Compact accessors and remap their bufferView references.
	accMap := make([]int, len(accessors))
	for i := range accMap {
		accMap[i] = -1
	}
	newAccessors := make([]map[string]json.RawMessage, 0, len(accessors))
	for i, acc := range accessors {
		if !keptAcc[i] {
			continue
		}
		if bvRaw, ok := acc["bufferView"]; ok {
			var bv int
			if err := json.Unmarshal(bvRaw, &bv); err == nil && bv >= 0 && bv < len(bvMap) && bvMap[bv] >= 0 {
				acc["bufferView"], _ = json.Marshal(bvMap[bv])
			}
		}
		if spRaw, ok := acc["sparse"]; ok {
			var sp map[string]json.RawMessage
			if err := json.Unmarshal(spRaw, &sp); err == nil {
				changed := false
				for _, subKey := range []string{"indices", "values"} {
					if subRaw, ok := sp[subKey]; ok {
						var sub map[string]json.RawMessage
						if err := json.Unmarshal(subRaw, &sub); err == nil {
							if bvRaw, ok := sub["bufferView"]; ok {
								var bv int
								if err := json.Unmarshal(bvRaw, &bv); err == nil && bv >= 0 && bv < len(bvMap) && bvMap[bv] >= 0 {
									sub["bufferView"], _ = json.Marshal(bvMap[bv])
									sp[subKey], _ = json.Marshal(sub)
									changed = true
								}
							}
						}
					}
				}
				if changed {
					acc["sparse"], _ = json.Marshal(sp)
				}
			}
		}
		accMap[i] = len(newAccessors)
		newAccessors = append(newAccessors, acc)
	}
	removedAccessors := len(accessors) - len(newAccessors)

	// 8. Remap accessor references in meshes.
	if raw, ok := doc["meshes"]; ok {
		var meshes []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &meshes); err == nil {
			for mi, m := range meshes {
				if pRaw, ok := m["primitives"]; ok {
					var prims []map[string]json.RawMessage
					if err := json.Unmarshal(pRaw, &prims); err == nil {
						for pi, p := range prims {
							if aRaw, ok := p["attributes"]; ok {
								var attrs map[string]int
								if err := json.Unmarshal(aRaw, &attrs); err == nil {
									for k, idx := range attrs {
										if idx >= 0 && idx < len(accMap) && accMap[idx] >= 0 {
											attrs[k] = accMap[idx]
										}
									}
									p["attributes"], _ = json.Marshal(attrs)
								}
							}
							if iRaw, ok := p["indices"]; ok {
								var idx int
								if err := json.Unmarshal(iRaw, &idx); err == nil && idx >= 0 && idx < len(accMap) && accMap[idx] >= 0 {
									p["indices"], _ = json.Marshal(accMap[idx])
								}
							}
							if tRaw, ok := p["targets"]; ok {
								var targets []map[string]int
								if err := json.Unmarshal(tRaw, &targets); err == nil {
									for ti := range targets {
										for k, idx := range targets[ti] {
											if idx >= 0 && idx < len(accMap) && accMap[idx] >= 0 {
												targets[ti][k] = accMap[idx]
											}
										}
									}
									p["targets"], _ = json.Marshal(targets)
								}
							}
							if eRaw, ok := p["extensions"]; ok {
								var tree any
								if err := json.Unmarshal(eRaw, &tree); err == nil {
									if adrpRemapJSONRefs(tree, bvMap, accMap) {
										p["extensions"], _ = json.Marshal(tree)
									}
								}
							}
							prims[pi] = p
						}
						m["primitives"], _ = json.Marshal(prims)
					}
				}
				meshes[mi] = m
			}
			doc["meshes"], _ = json.Marshal(meshes)
		}
	}

	// 9. Remap accessor references in skins.
	if raw, ok := doc["skins"]; ok {
		var skins []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &skins); err == nil {
			for si, s := range skins {
				if ibmRaw, ok := s["inverseBindMatrices"]; ok {
					var idx int
					if err := json.Unmarshal(ibmRaw, &idx); err == nil && idx >= 0 && idx < len(accMap) && accMap[idx] >= 0 {
						s["inverseBindMatrices"], _ = json.Marshal(accMap[idx])
					}
				}
				skins[si] = s
			}
			doc["skins"], _ = json.Marshal(skins)
		}
	}

	// 10. Remap accessor references in kept animations.
	for ai, rawAnim := range outAnimations {
		if sRaw, ok := rawAnim["samplers"]; ok {
			var samplers []map[string]json.RawMessage
			if err := json.Unmarshal(sRaw, &samplers); err == nil {
				for si, s := range samplers {
					for _, field := range []string{"input", "output"} {
						if fRaw, ok := s[field]; ok {
							var idx int
							if err := json.Unmarshal(fRaw, &idx); err == nil && idx >= 0 && idx < len(accMap) && accMap[idx] >= 0 {
								s[field], _ = json.Marshal(accMap[idx])
							}
						}
					}
					samplers[si] = s
				}
				rawAnim["samplers"], _ = json.Marshal(samplers)
			}
		}
		outAnimations[ai] = rawAnim
	}

	// 11. Remap bufferView and extension accessor references in other top-level sections.
	for k, raw := range doc {
		if k == "animations" || k == "accessors" || k == "bufferViews" || k == "buffers" || k == "meshes" || k == "skins" {
			continue
		}
		var tree any
		if err := json.Unmarshal(raw, &tree); err == nil {
			if adrpRemapJSONRefs(tree, bvMap, accMap) {
				doc[k], _ = json.Marshal(tree)
			}
		}
	}

	// 12. Write updated top-level tables.
	if len(outAnimations) > 0 {
		raw, err := json.Marshal(outAnimations)
		if err != nil {
			return nil, 0, err
		}
		doc["animations"] = raw
	} else {
		delete(doc, "animations")
	}

	if len(newAccessors) > 0 {
		raw, err := json.Marshal(newAccessors)
		if err != nil {
			return nil, 0, err
		}
		doc["accessors"] = raw
	} else {
		delete(doc, "accessors")
	}

	if len(newBufferViews) > 0 {
		raw, err := json.Marshal(newBufferViews)
		if err != nil {
			return nil, 0, err
		}
		doc["bufferViews"] = raw
	} else {
		delete(doc, "bufferViews")
	}

	if len(newBin) == 0 && len(newBufferViews) == 0 {
		delete(doc, "buffers")
	} else {
		if len(buffers) == 0 {
			buffers = []map[string]json.RawMessage{{}}
		}
		buffers[0]["byteLength"], _ = json.Marshal(len(newBin))
		raw, err := json.Marshal(buffers)
		if err != nil {
			return nil, 0, err
		}
		doc["buffers"] = raw
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, 0, err
	}
	return PackAnimGLB(jb, newBin), removedAccessors, nil
}

// adrpRemapJSONRefs recursively remaps "bufferView" integer fields and
// EXT_mesh_gpu_instancing accessor indices in arbitrary glTF JSON structures.
func adrpRemapJSONRefs(v any, bvMap, accMap []int) bool {
	changed := false
	switch x := v.(type) {
	case map[string]any:
		if bvF, ok := x["bufferView"].(float64); ok {
			oldIdx := int(bvF)
			if oldIdx >= 0 && oldIdx < len(bvMap) && bvMap[oldIdx] >= 0 && bvMap[oldIdx] != oldIdx {
				x["bufferView"] = bvMap[oldIdx]
				changed = true
			}
		}
		if ext, ok := x["EXT_mesh_gpu_instancing"].(map[string]any); ok {
			if attrs, ok := ext["attributes"].(map[string]any); ok {
				for ak, av := range attrs {
					if idxF, ok := av.(float64); ok {
						oldIdx := int(idxF)
						if oldIdx >= 0 && oldIdx < len(accMap) && accMap[oldIdx] >= 0 && accMap[oldIdx] != oldIdx {
							attrs[ak] = accMap[oldIdx]
							changed = true
						}
					}
				}
			}
		}
		for _, child := range x {
			if adrpRemapJSONRefs(child, bvMap, accMap) {
				changed = true
			}
		}
	case []any:
		for _, child := range x {
			if adrpRemapJSONRefs(child, bvMap, accMap) {
				changed = true
			}
		}
	}
	return changed
}

func adrpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".kiln-animdrop-*.tmp")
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
