package animslice

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// AnimExtractOptions configures ExtractAnimGLB.
type AnimExtractOptions struct {
	// Clip names a single animation clip to extract; empty extracts all clips.
	Clip string
	// Mask is a comma-separated case-insensitive substring filter on target node names
	// (e.g. "Spine,Arm,Hand,Head"). Empty matches all nodes.
	Mask string
	// InvertMask excludes nodes matching Mask instead of keeping them (requires Mask).
	InvertMask bool
	// Channels is a comma-separated subset of "translation", "rotation", "scale", "weights",
	// or "all". Empty defaults to "all".
	Channels string
	// StripMeshes removes meshes, materials, textures, and images from the output GLB while
	// preserving the node hierarchy, skins, and extracted animations.
	StripMeshes bool
	// ZeroStart shifts each extracted clip's timestamps so its earliest keyframe starts at t = 0.0.
	ZeroStart bool
	// Rename renames the extracted clip (only valid when extracting a single clip).
	Rename string
}

// AnimExtractReport summarizes the result of ExtractAnimGLB.
type AnimExtractReport struct {
	Input          string  `json:"input"`
	Output         string  `json:"output"`
	ClipsBefore    int     `json:"clipsBefore"`
	ClipsAfter     int     `json:"clipsAfter"`
	ChannelsBefore int     `json:"channelsBefore"`
	ChannelsAfter  int     `json:"channelsAfter"`
	MeshesStripped int     `json:"meshesStripped"`
	InputBytes     int     `json:"inputBytes"`
	OutputBytes    int     `json:"outputBytes"`
	Duration       float64 `json:"duration"`
}

type aextClipEntry struct {
	srcIdx     int
	unmodified bool
	clip       animcore.AsliceClip
	// shift is how far ZeroStart moved the keys earlier; the clip's events move with them.
	shift    float64
	pointers []animcore.PointerSpan
}

// events maps the source clip's events onto the extracted clip, nil when the keys kept their times.
func (e aextClipEntry) events() []animcore.AsliceEventSource {
	if e.shift == 0 {
		return nil
	}
	return []animcore.AsliceEventSource{{Anim: e.srcIdx, Map: animcore.CevxWindow(e.shift, math.Inf(1), e.shift)}}
}

// ExtractAnimGLB extracts a named clip (or all clips) and/or a filtered bone/channel subset
// from inPath into a standalone deterministic GLB written atomically to outPath. When
// opts.StripMeshes is true, meshes, materials, textures, and images are stripped while
// preserving the complete node hierarchy, skins, and extracted animations.
func ExtractAnimGLB(inPath, outPath string, opts AnimExtractOptions) (AnimExtractReport, error) {
	var rep AnimExtractReport

	if strings.TrimSpace(inPath) == "" {
		return rep, errors.New("animextract: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return rep, errors.New("animextract: output path is required")
	}

	channelSet, err := aextParseChannels(opts.Channels)
	if err != nil {
		return rep, fmt.Errorf("animextract: %w", err)
	}
	maskTokens := aextParseMask(opts.Mask)
	if opts.InvertMask && len(maskTokens) == 0 {
		return rep, errors.New("animextract: -invert-mask requires -mask")
	}

	glb, err := os.ReadFile(inPath)
	if err != nil {
		return rep, fmt.Errorf("animextract: read %q: %w", inPath, err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return rep, fmt.Errorf("animextract: load glb: %w", err)
	}
	if len(doc.Animations) == 0 {
		return rep, errors.New("animextract: input GLB contains no animations")
	}

	var selectedIndices []int
	if clipName := strings.TrimSpace(opts.Clip); clipName != "" {
		idx := aextFindClipIndex(doc, clipName)
		if idx < 0 {
			return rep, fmt.Errorf("animextract: clip %q not found (available: %v)", clipName, aextAvailableClipNames(doc))
		}
		selectedIndices = []int{idx}
	} else {
		selectedIndices = make([]int, len(doc.Animations))
		for i := range doc.Animations {
			selectedIndices[i] = i
		}
	}

	rename := strings.TrimSpace(opts.Rename)
	if rename != "" && len(selectedIndices) > 1 {
		return rep, errors.New("animextract: -rename requires a single extracted clip (use -clip)")
	}

	channelsBefore := 0
	for _, a := range doc.Animations {
		channelsBefore += len(a.Channels)
	}

	extracted := make([]aextClipEntry, 0, len(selectedIndices))
	channelsAfter := 0
	var maxDur float64

	for _, srcIdx := range selectedIndices {
		srcAnim := doc.Animations[srcIdx]
		kept := make([]animcore.AsliceChannel, 0, len(srcAnim.Channels))
		for _, ch := range srcAnim.Channels {
			if len(ch.Times) == 0 || ch.Stride <= 0 {
				continue
			}
			if !channelSet[string(ch.Path)] {
				continue
			}
			if len(maskTokens) > 0 {
				nodeName := ""
				if ch.TargetNode >= 0 && ch.TargetNode < len(doc.Nodes) {
					nodeName = doc.Nodes[ch.TargetNode].Name
				}
				matched := aextMatchesMask(nodeName, maskTokens)
				if opts.InvertMask {
					if matched {
						continue
					}
				} else if !matched {
					continue
				}
			}
			kept = append(kept, aextExtractChannel(ch))
		}
		if len(kept) == 0 {
			continue
		}

		var shift float64
		pointers := []animcore.PointerSpan(nil)
		if opts.ZeroStart {
			start := math.Inf(1)
			for _, ch := range kept {
				for _, t := range ch.Times {
					start = min(start, float64(t))
				}
			}
			if shift = aextShiftZeroStart(kept); shift != 0 {
				pointers = []animcore.PointerSpan{{Anim: srcIdx, From: start, To: math.Inf(1), Scale: 1}}
			}
		}
		shifted := shift != 0

		outName := srcAnim.Name
		if rename != "" {
			outName = rename
		}

		clip := animcore.AsliceClip{
			Name:     outName,
			Channels: kept,
		}
		if dur := AsliceClipDuration(&clip); dur > maxDur {
			maxDur = dur
		}
		channelsAfter += len(kept)
		unmodified := !opts.StripMeshes && !shifted && len(kept) == len(srcAnim.Channels) && outName == srcAnim.Name
		extracted = append(extracted, aextClipEntry{
			srcIdx:     srcIdx,
			unmodified: unmodified,
			clip:       clip,
			shift:      shift,
			pointers:   pointers,
		})
	}

	if len(extracted) == 0 {
		return rep, errors.New("animextract: no animation channels matched the filter criteria")
	}

	var outGLB []byte
	if opts.StripMeshes {
		outGLB, err = aextRepackStrippedGLB(glb, extracted)
	} else {
		entries := make([]animcore.AsliceAnimEntry, 0, len(extracted))
		for i := range extracted {
			if extracted[i].unmodified {
				entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: extracted[i].srcIdx, ExtrasFrom: -1})
			} else {
				c := extracted[i].clip
				entries = append(entries, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: extracted[i].srcIdx, New: &c, Events: extracted[i].events(), Pointers: extracted[i].pointers})
			}
		}
		outGLB, err = AsliceRepackGLB(glb, entries)
	}
	if err != nil {
		return rep, fmt.Errorf("animextract: repack glb: %w", err)
	}

	outDoc, err := gltf.Load(outGLB, nil)
	if err != nil {
		return rep, fmt.Errorf("animextract: verify output glb: %w", err)
	}
	if err := aextWriteFileAtomic(outPath, outGLB); err != nil {
		return rep, fmt.Errorf("animextract: write %q: %w", outPath, err)
	}

	meshesStripped := 0
	if opts.StripMeshes {
		meshesStripped = len(doc.Meshes)
	}

	rep = AnimExtractReport{
		Input:          inPath,
		Output:         outPath,
		ClipsBefore:    len(doc.Animations),
		ClipsAfter:     len(outDoc.Animations),
		ChannelsBefore: channelsBefore,
		ChannelsAfter:  channelsAfter,
		MeshesStripped: meshesStripped,
		InputBytes:     len(glb),
		OutputBytes:    len(outGLB),
		Duration:       animcore.R6(maxDur),
	}
	return rep, nil
}

func aextParseChannels(raw string) (map[string]bool, error) {
	all := func() map[string]bool {
		return map[string]bool{
			string(gltf.PathTranslation): true,
			string(gltf.PathRotation):    true,
			string(gltf.PathScale):       true,
			string(gltf.PathWeights):     true,
		}
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return all(), nil
	}
	set := make(map[string]bool, 4)
	anyToken := false
	for _, part := range strings.Split(trimmed, ",") {
		tok := strings.ToLower(strings.TrimSpace(part))
		if tok == "" {
			continue
		}
		anyToken = true
		switch tok {
		case "all":
			return all(), nil
		case string(gltf.PathTranslation), string(gltf.PathRotation), string(gltf.PathScale), string(gltf.PathWeights):
			set[tok] = true
		default:
			return nil, fmt.Errorf("invalid channel %q (want translation, rotation, scale, weights, or all)", tok)
		}
	}
	if !anyToken {
		return all(), nil
	}
	return set, nil
}

func aextParseMask(raw string) []string {
	var tokens []string
	for _, part := range strings.Split(raw, ",") {
		tok := strings.ToLower(strings.TrimSpace(part))
		if tok != "" {
			tokens = append(tokens, tok)
		}
	}
	return tokens
}

func aextMatchesMask(nodeName string, tokens []string) bool {
	lower := strings.ToLower(nodeName)
	for _, tok := range tokens {
		if strings.Contains(lower, tok) {
			return true
		}
	}
	return false
}

func aextFindClipIndex(doc *gltf.Document, name string) int {
	if idx := animcore.FindAnimationIndex(doc, name); idx >= 0 {
		return idx
	}
	for i, a := range doc.Animations {
		if a.Name == "" && fmt.Sprintf("anim_%d", i) == name {
			return i
		}
	}
	return -1
}

func aextAvailableClipNames(doc *gltf.Document) []string {
	out := make([]string, 0, len(doc.Animations))
	for i, a := range doc.Animations {
		if a.Name != "" {
			out = append(out, a.Name)
		} else {
			out = append(out, fmt.Sprintf("anim_%d", i))
		}
	}
	return out
}

func aextExtractChannel(ch gltf.AnimationChannel) animcore.AsliceChannel {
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

// aextShiftZeroStart moves the channels so the earliest key is at 0 and returns how far they moved, 0 when they already started there.
func aextShiftZeroStart(channels []animcore.AsliceChannel) float64 {
	hasTime := false
	var minT float32
	for _, ch := range channels {
		for _, t := range ch.Times {
			if !hasTime || t < minT {
				minT = t
				hasTime = true
			}
		}
	}
	if !hasTime || minT == 0 {
		return 0
	}
	for i := range channels {
		for j, t := range channels[i].Times {
			v := t - minT
			if v <= 0 {
				v = 0
			}
			channels[i].Times[j] = v
		}
	}
	return float64(minT)
}

// aextRepackStrippedGLB strips meshes, materials, textures, images, and texture samplers from glb,
// removes mesh/weights references on nodes, compacts skin inverseBindMatrices and extracted
// animations into a fresh minimal BIN chunk, and packs a deterministic GLB.
func aextRepackStrippedGLB(glb []byte, clips []aextClipEntry) ([]byte, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("truncated JSON chunk")
	}
	var oldBin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, errors.New("malformed BIN chunk")
		}
		oldBin = rest[8 : 8+bLen]
	}

	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		return nil, err
	}

	var (
		oldBVs        []map[string]json.RawMessage
		oldAccessors  []map[string]json.RawMessage
		oldAnimations []map[string]json.RawMessage
	)
	for key, dst := range map[string]any{
		"bufferViews": &oldBVs,
		"accessors":   &oldAccessors,
		"animations":  &oldAnimations,
	} {
		if raw, ok := doc[key]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return nil, fmt.Errorf("%s: %w", key, err)
			}
		}
	}

	// Remove heavy geometry and material sections.
	for _, key := range []string{"meshes", "materials", "textures", "images", "samplers"} {
		delete(doc, key)
	}

	// Strip mesh and morph weight references from nodes while preserving hierarchy and skins.
	if rawNodes, ok := doc["nodes"]; ok {
		var nodes []map[string]json.RawMessage
		if err := json.Unmarshal(rawNodes, &nodes); err != nil {
			return nil, fmt.Errorf("nodes: %w", err)
		}
		for i := range nodes {
			delete(nodes[i], "mesh")
			delete(nodes[i], "weights")
		}
		encoded, err := json.Marshal(nodes)
		if err != nil {
			return nil, err
		}
		doc["nodes"] = encoded
	}

	var (
		newBin      []byte
		newBVs      []map[string]json.RawMessage
		newAccs     []map[string]json.RawMessage
		copiedAcc   = make(map[int]int)
		copiedBV    = make(map[int]int)
		timeAccMemo = make(map[string]int)
	)

	copyBufferView := func(oldIdx int) (int, error) {
		if newIdx, ok := copiedBV[oldIdx]; ok {
			return newIdx, nil
		}
		if oldIdx < 0 || oldIdx >= len(oldBVs) {
			return 0, fmt.Errorf("bufferView %d out of range", oldIdx)
		}
		srcBV := oldBVs[oldIdx]
		byteOff, byteLen := 0, 0
		if raw, ok := srcBV["byteOffset"]; ok {
			_ = json.Unmarshal(raw, &byteOff)
		}
		if raw, ok := srcBV["byteLength"]; ok {
			_ = json.Unmarshal(raw, &byteLen)
		}
		if byteOff < 0 || byteLen < 0 || byteOff+byteLen > len(oldBin) {
			return 0, fmt.Errorf("bufferView %d out of BIN bounds", oldIdx)
		}
		for len(newBin)%4 != 0 {
			newBin = append(newBin, 0)
		}
		newOff := len(newBin)
		newBin = append(newBin, oldBin[byteOff:byteOff+byteLen]...)

		dstBV := make(map[string]json.RawMessage, len(srcBV))
		for k, v := range srcBV {
			dstBV[k] = v
		}
		dstBV["buffer"], _ = json.Marshal(0)
		dstBV["byteOffset"], _ = json.Marshal(newOff)
		dstBV["byteLength"], _ = json.Marshal(byteLen)
		newIdx := len(newBVs)
		newBVs = append(newBVs, dstBV)
		copiedBV[oldIdx] = newIdx
		return newIdx, nil
	}

	copyAccessor := func(oldIdx int) (int, error) {
		if newIdx, ok := copiedAcc[oldIdx]; ok {
			return newIdx, nil
		}
		if oldIdx < 0 || oldIdx >= len(oldAccessors) {
			return 0, fmt.Errorf("accessor %d out of range", oldIdx)
		}
		srcAcc := oldAccessors[oldIdx]
		dstAcc := make(map[string]json.RawMessage, len(srcAcc))
		for k, v := range srcAcc {
			dstAcc[k] = v
		}
		if rawBV, ok := srcAcc["bufferView"]; ok {
			var oldBV int
			if err := json.Unmarshal(rawBV, &oldBV); err != nil {
				return 0, err
			}
			newBV, err := copyBufferView(oldBV)
			if err != nil {
				return 0, err
			}
			dstAcc["bufferView"], _ = json.Marshal(newBV)
		}
		newIdx := len(newAccs)
		newAccs = append(newAccs, dstAcc)
		copiedAcc[oldIdx] = newIdx
		return newIdx, nil
	}

	// Preserve skins and remap their inverseBindMatrices accessors.
	if rawSkins, ok := doc["skins"]; ok {
		var skins []map[string]json.RawMessage
		if err := json.Unmarshal(rawSkins, &skins); err != nil {
			return nil, fmt.Errorf("skins: %w", err)
		}
		for i := range skins {
			if rawIBM, ok := skins[i]["inverseBindMatrices"]; ok {
				var oldIBM int
				if err := json.Unmarshal(rawIBM, &oldIBM); err != nil {
					return nil, err
				}
				newIBM, err := copyAccessor(oldIBM)
				if err != nil {
					return nil, err
				}
				skins[i]["inverseBindMatrices"], _ = json.Marshal(newIBM)
			}
		}
		encoded, err := json.Marshal(skins)
		if err != nil {
			return nil, err
		}
		doc["skins"] = encoded
	}

	addFloatAccessor := func(values []float32, typ string, comps int, minmax bool) int {
		for len(newBin)%4 != 0 {
			newBin = append(newBin, 0)
		}
		off := len(newBin)
		for _, v := range values {
			newBin = binary.LittleEndian.AppendUint32(newBin, math.Float32bits(v))
		}
		bvIdx := len(newBVs)
		newBVs = append(newBVs, map[string]json.RawMessage{
			"buffer":     json.RawMessage("0"),
			"byteOffset": aextMarshalRaw(off),
			"byteLength": aextMarshalRaw(4 * len(values)),
		})
		accMap := map[string]json.RawMessage{
			"bufferView":    aextMarshalRaw(bvIdx),
			"componentType": json.RawMessage("5126"),
			"count":         aextMarshalRaw(len(values) / comps),
			"type":          aextMarshalRaw(typ),
		}
		if minmax && len(values) > 0 {
			lo, hi := values[0], values[0]
			for _, v := range values[1:] {
				lo = min(lo, v)
				hi = max(hi, v)
			}
			accMap["min"] = aextMarshalRaw([]float32{lo})
			accMap["max"] = aextMarshalRaw([]float32{hi})
		}
		accIdx := len(newAccs)
		newAccs = append(newAccs, accMap)
		return accIdx
	}

	getTimeAccessor := func(times []float32) int {
		buf := make([]byte, len(times)*4)
		for i, t := range times {
			binary.LittleEndian.PutUint32(buf[i*4:], math.Float32bits(t))
		}
		key := string(buf)
		if idx, ok := timeAccMemo[key]; ok {
			return idx
		}
		idx := addFloatAccessor(times, "SCALAR", 1, true)
		timeAccMemo[key] = idx
		return idx
	}

	type aextGLTFSampler struct {
		Input         int    `json:"input"`
		Output        int    `json:"output"`
		Interpolation string `json:"interpolation"`
	}
	type aextGLTFTarget struct {
		Node int    `json:"node"`
		Path string `json:"path"`
	}
	type aextGLTFChannel struct {
		Sampler int            `json:"sampler"`
		Target  aextGLTFTarget `json:"target"`
	}

	var pointers animcore.AsliceSourcePointers
	outAnimations := make([]map[string]json.RawMessage, 0, len(clips))
	for _, entry := range clips {
		// Pointer channels at the stripped materials go with them.
		ptrs, _, err := pointers.ForEntry(glb, doc, animcore.AsliceAnimEntry{KeepIndex: -1, ExtrasFrom: entry.srcIdx, New: &entry.clip, Pointers: entry.pointers})
		if err != nil {
			return nil, fmt.Errorf("pointer channels: %w", err)
		}
		animObj := map[string]json.RawMessage{}
		if entry.srcIdx >= 0 && entry.srcIdx < len(oldAnimations) {
			if raw, ok := oldAnimations[entry.srcIdx]["extras"]; ok {
				animObj["extras"] = raw
			}
			if raw, ok := oldAnimations[entry.srcIdx]["extensions"]; ok {
				animObj["extensions"] = raw
			}
		}
		if events := entry.events(); events != nil {
			extras, err := animcore.CevxRetimeExtras(animObj["extras"], oldAnimations, events)
			if err != nil {
				return nil, fmt.Errorf("clip events: %w", err)
			}
			if extras == nil {
				delete(animObj, "extras")
			} else {
				animObj["extras"] = extras
			}
		}
		if entry.clip.Name != "" {
			animObj["name"] = aextMarshalRaw(entry.clip.Name)
		}
		samplers := make([]aextGLTFSampler, 0, len(entry.clip.Channels))
		channels := make([]aextGLTFChannel, 0, len(entry.clip.Channels))
		for _, ch := range entry.clip.Channels {
			inputAcc := getTimeAccessor(ch.Times)
			typ, comps := "VEC3", 3
			switch ch.Path {
			case "translation", "scale":
			case "rotation":
				typ, comps = "VEC4", 4
			case "weights":
				typ, comps = "SCALAR", 1
			}
			outputAcc := addFloatAccessor(ch.Values, typ, comps, false)
			samplers = append(samplers, aextGLTFSampler{
				Input:         inputAcc,
				Output:        outputAcc,
				Interpolation: ch.Interpolation,
			})
			channels = append(channels, aextGLTFChannel{
				Sampler: len(samplers) - 1,
				Target:  aextGLTFTarget{Node: ch.Node, Path: ch.Path},
			})
		}
		animObj["samplers"], animObj["channels"] = animcore.MarshalWithPointers(samplers, channels, ptrs, getTimeAccessor, addFloatAccessor)
		outAnimations = append(outAnimations, animObj)
	}

	buffers := []map[string]json.RawMessage{
		{"byteLength": aextMarshalRaw(len(newBin))},
	}
	for key, v := range map[string]any{
		"buffers":     buffers,
		"bufferViews": newBVs,
		"accessors":   newAccs,
		"animations":  outAnimations,
	} {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		doc[key] = raw
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return animcore.PackAnimGLB(jb, newBin), nil
}

func aextMarshalRaw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func aextWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp, err := os.CreateTemp(dir, ".kiln-animextract-*.tmp")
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
