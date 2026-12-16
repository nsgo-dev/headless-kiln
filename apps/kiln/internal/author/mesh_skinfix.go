package author

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	mskfGLBMagic            uint32  = 0x46546C67 // "glTF"
	mskfGLBVersion          uint32  = 2
	mskfChunkJSON           uint32  = 0x4E4F534A // "JSON"
	mskfChunkBIN            uint32  = 0x004E4942 // "BIN\0"
	mskfCompUByte           int     = 5121
	mskfCompUShort          int     = 5123
	mskfCompUInt            int     = 5125
	mskfCompFloat           int     = 5126
	mskfDefaultPrune        float64 = 0.001
	mskfDefaultMaxInf       int     = 4
	mskfDefaultFallback     int     = 0
	mskfUnnormalizedEpsilon float64 = 1e-5
	mskfDefaultMirrorTol    float64 = 1e-4
)

// MeshSkinFixOptions configures FixMeshSkinGLB and FixMeshSkinGLBBytes.
type MeshSkinFixOptions struct {
	// PruneThreshold zeroes bone weights strictly below this value in [0, 0.5]
	// unless all 4 weights on a vertex are below it, in which case the largest weight is kept.
	PruneThreshold float64
	// MaxInfluences caps active bone influences per vertex to [1, 4].
	MaxInfluences int
	// FallbackJoint is the joint index (>= 0) assigned weight 1.0 on zero-weight vertices.
	FallbackJoint int
	// SortDescending sorts each vertex's 4 (joint, weight) pairs by weight descending,
	// with joint 0 for zero-weight slots.
	SortDescending bool
	// Mirror, "+x" or "-x", symmetrizes the weights instead of fixing every vertex: the vertices on that side of each skinned mesh's local X = 0 plane are the source, kept byte for byte, and only the other side and the centre line are rewritten, pruned, limited and renormalized as above.
	Mirror string
	// MirrorTolerance is the distance in mesh units within which a mirrored position matches a source vertex, and the half-width of the centre line.
	MirrorTolerance float64
}

// DefaultMeshSkinFixOptions returns default options for FixMeshSkinGLB.
func DefaultMeshSkinFixOptions() MeshSkinFixOptions {
	return MeshSkinFixOptions{
		PruneThreshold:  mskfDefaultPrune,
		MaxInfluences:   mskfDefaultMaxInf,
		FallbackJoint:   mskfDefaultFallback,
		SortDescending:  true,
		MirrorTolerance: mskfDefaultMirrorTol,
	}
}

// MeshSkinFixReport summarizes a FixMeshSkinGLB or FixMeshSkinGLBBytes run.
type MeshSkinFixReport struct {
	Input                string  `json:"input,omitempty"`
	Output               string  `json:"output,omitempty"`
	SkinnedPrimitives    int     `json:"skinnedPrimitives"`
	SkinnedVertices      int     `json:"skinnedVertices"`
	FixedUnnormalized    int     `json:"fixedUnnormalized"`
	FixedZeroWeight      int     `json:"fixedZeroWeight"`
	FixedOutOfRangeJoint int     `json:"fixedOutOfRangeJoint"`
	PrunedWeights        int     `json:"prunedWeights"`
	MaxWeightErrorBefore float64 `json:"maxWeightErrorBefore"`
	MaxWeightErrorAfter  float64 `json:"maxWeightErrorAfter"`
	MaxInfluences        int     `json:"maxInfluences"`
	*MeshSkinMirrorReport
}

type mskfChunk struct {
	chunkType uint32
	data      []byte
}

type mskfGLB struct {
	doc         map[string]json.RawMessage
	bin         []byte
	hasBin      bool
	extraChunks []mskfChunk
}

type mskfDocView struct {
	Nodes       []mskfNode       `json:"nodes"`
	Skins       []mskfSkin       `json:"skins"`
	Meshes      []mskfMesh       `json:"meshes"`
	Accessors   []mskfAccessor   `json:"accessors"`
	BufferViews []mskfBufferView `json:"bufferViews"`
	Buffers     []mskfBuffer     `json:"buffers"`
}

type mskfNode struct {
	Name string `json:"name"`
	Mesh *int   `json:"mesh"`
	Skin *int   `json:"skin"`
}

type mskfSkin struct {
	Joints []int `json:"joints"`
}

type mskfMesh struct {
	Primitives []mskfPrimitive `json:"primitives"`
}

type mskfPrimitive struct {
	Attributes map[string]int `json:"attributes"`
	Indices    *int           `json:"indices"`
	Mode       *int           `json:"mode"`
}

type mskfAccessor struct {
	BufferView    *int   `json:"bufferView"`
	ByteOffset    int    `json:"byteOffset"`
	ComponentType int    `json:"componentType"`
	Normalized    bool   `json:"normalized"`
	Count         int    `json:"count"`
	Type          string `json:"type"`
}

type mskfBufferView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	ByteStride int `json:"byteStride"`
}

type mskfBuffer struct {
	ByteLength int    `json:"byteLength"`
	URI        string `json:"uri"`
}

type mskfSlot struct {
	origIdx int
	joint   uint32
	weight  float64
}

// FixMeshSkinGLB reads a GLB from inPath, cleans and renormalizes per-vertex skin weights
// and joint indices across all skinned primitives, preserves all other meshes, materials,
// textures, skins, and animations losslessly, and writes the result atomically to outPath.
func FixMeshSkinGLB(inPath, outPath string, opts MeshSkinFixOptions) (MeshSkinFixReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshSkinFixReport{}, errors.New("meshskinfix: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshSkinFixReport{}, errors.New("meshskinfix: output path is required")
	}
	if err := mskfValidateOptions(opts); err != nil {
		return MeshSkinFixReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshSkinFixReport{}, fmt.Errorf("meshskinfix: resolve %s: %w", inPath, err)
	}
	inBytes, err := os.ReadFile(absIn)
	if err != nil {
		return MeshSkinFixReport{}, fmt.Errorf("meshskinfix: read %s: %w", inPath, err)
	}

	outBytes, rep, err := FixMeshSkinGLBBytes(inBytes, opts)
	if err != nil {
		return MeshSkinFixReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSkinFixReport{}, fmt.Errorf("meshskinfix: mkdir: %w", err)
	}
	if err := mskfWriteFileAtomic(outPath, outBytes); err != nil {
		return MeshSkinFixReport{}, fmt.Errorf("meshskinfix: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// FixMeshSkinGLBBytes cleans, prunes, limits per-vertex bone influences, clamps out-of-range
// joint indices, and renormalizes WEIGHTS_0 in a GLB byte slice while preserving all meshes,
// materials, textures, skins, and animations losslessly.
func FixMeshSkinGLBBytes(in []byte, opts MeshSkinFixOptions) ([]byte, MeshSkinFixReport, error) {
	if err := mskfValidateOptions(opts); err != nil {
		return nil, MeshSkinFixReport{}, err
	}
	if opts.Mirror != "" {
		return mskfMirrorGLBBytes(in, opts)
	}

	g, rawJSON, err := mskfUnpackGLB(in)
	if err != nil {
		return nil, MeshSkinFixReport{}, fmt.Errorf("meshskinfix: %w", err)
	}

	var view mskfDocView
	if err := json.Unmarshal(rawJSON, &view); err != nil {
		return nil, MeshSkinFixReport{}, fmt.Errorf("meshskinfix: decode glTF JSON: %w", err)
	}

	var bufferViews []map[string]any
	if raw, ok := g.doc["bufferViews"]; ok && len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &bufferViews); err != nil {
			return nil, MeshSkinFixReport{}, fmt.Errorf("meshskinfix: decode bufferViews: %w", err)
		}
	}

	var accessors []map[string]any
	if raw, ok := g.doc["accessors"]; ok && len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &accessors); err != nil {
			return nil, MeshSkinFixReport{}, fmt.Errorf("meshskinfix: decode accessors: %w", err)
		}
	}

	var meshes []map[string]any
	if raw, ok := g.doc["meshes"]; ok && len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &meshes); err != nil {
			return nil, MeshSkinFixReport{}, fmt.Errorf("meshskinfix: decode meshes: %w", err)
		}
	}

	var buffers []map[string]any
	if raw, ok := g.doc["buffers"]; ok && len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &buffers); err != nil {
			return nil, MeshSkinFixReport{}, fmt.Errorf("meshskinfix: decode buffers: %w", err)
		}
	}

	meshJointLimit := mskfBuildMeshJointLimits(&view)

	origBin := g.bin
	bin := make([]byte, len(origBin))
	copy(bin, origBin)

	rep := MeshSkinFixReport{
		MaxInfluences: opts.MaxInfluences,
	}

	modified := false
	for mIdx, mesh := range view.Meshes {
		jointLimit := meshJointLimit[mIdx]
		if jointLimit == 0 && len(view.Skins) == 1 && len(view.Skins[0].Joints) > 0 {
			jointLimit = len(view.Skins[0].Joints)
		}
		fallbackJoint := uint32(opts.FallbackJoint)
		if jointLimit > 0 && int(fallbackJoint) >= jointLimit {
			fallbackJoint = 0
		}

		for pIdx, prim := range mesh.Primitives {
			jAccIdx, hasJ := prim.Attributes["JOINTS_0"]
			wAccIdx, hasW := prim.Attributes["WEIGHTS_0"]
			if !hasJ || !hasW {
				continue
			}

			joints, okJ := mskfReadJoints(&view, origBin, jAccIdx)
			weights, okW := mskfReadWeights(&view, origBin, wAccIdx)
			if !okJ || !okW || len(joints) != len(weights) {
				return nil, MeshSkinFixReport{}, fmt.Errorf("meshskinfix: mesh %d primitive %d has invalid JOINTS_0/WEIGHTS_0 accessors", mIdx, pIdx)
			}
			vertCount := len(joints)
			if vertCount == 0 {
				continue
			}

			rep.SkinnedPrimitives++
			rep.SkinnedVertices += vertCount
			modified = true

			outJoints := make([][4]uint16, vertCount)
			outWeights := make([][4]float32, vertCount)

			for v := 0; v < vertCount; v++ {
				jOut, wOut := mskfFixVertex(joints[v], weights[v], jointLimit, fallbackJoint, opts, &rep)
				outJoints[v] = jOut
				outWeights[v] = wOut
			}

			// Append new JOINTS_0 bufferView & accessor (UNSIGNED_SHORT VEC4).
			for len(bin)%4 != 0 {
				bin = append(bin, 0)
			}
			jOff := len(bin)
			jBytes := make([]byte, vertCount*8)
			for i, j4 := range outJoints {
				base := i * 8
				binary.LittleEndian.PutUint16(jBytes[base:base+2], j4[0])
				binary.LittleEndian.PutUint16(jBytes[base+2:base+4], j4[1])
				binary.LittleEndian.PutUint16(jBytes[base+4:base+6], j4[2])
				binary.LittleEndian.PutUint16(jBytes[base+6:base+8], j4[3])
			}
			bin = append(bin, jBytes...)
			jBVIdx := len(bufferViews)
			bufferViews = append(bufferViews, map[string]any{
				"buffer":     0,
				"byteOffset": jOff,
				"byteLength": len(jBytes),
			})
			newJAccIdx := len(accessors)
			accessors = append(accessors, map[string]any{
				"bufferView":    jBVIdx,
				"componentType": mskfCompUShort,
				"count":         vertCount,
				"type":          "VEC4",
			})

			// Append new WEIGHTS_0 bufferView & accessor (FLOAT VEC4).
			for len(bin)%4 != 0 {
				bin = append(bin, 0)
			}
			wOff := len(bin)
			wBytes := make([]byte, vertCount*16)
			for i, w4 := range outWeights {
				base := i * 16
				binary.LittleEndian.PutUint32(wBytes[base:base+4], math.Float32bits(w4[0]))
				binary.LittleEndian.PutUint32(wBytes[base+4:base+8], math.Float32bits(w4[1]))
				binary.LittleEndian.PutUint32(wBytes[base+8:base+12], math.Float32bits(w4[2]))
				binary.LittleEndian.PutUint32(wBytes[base+12:base+16], math.Float32bits(w4[3]))
			}
			bin = append(bin, wBytes...)
			wBVIdx := len(bufferViews)
			bufferViews = append(bufferViews, map[string]any{
				"buffer":     0,
				"byteOffset": wOff,
				"byteLength": len(wBytes),
			})
			newWAccIdx := len(accessors)
			accessors = append(accessors, map[string]any{
				"bufferView":    wBVIdx,
				"componentType": mskfCompFloat,
				"count":         vertCount,
				"type":          "VEC4",
			})

			if mIdx < len(meshes) {
				if rawPrims, ok := meshes[mIdx]["primitives"].([]any); ok && pIdx < len(rawPrims) {
					if pMap, ok := rawPrims[pIdx].(map[string]any); ok {
						if attrs, ok := pMap["attributes"].(map[string]any); ok {
							attrs["JOINTS_0"] = newJAccIdx
							attrs["WEIGHTS_0"] = newWAccIdx
						}
					}
				}
			}
		}
	}

	if modified {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		g.bin = bin
		g.hasBin = true

		if len(buffers) == 0 {
			buffers = []map[string]any{{"byteLength": len(bin)}}
		} else {
			if buffers[0] == nil {
				buffers[0] = map[string]any{}
			}
			buffers[0]["byteLength"] = len(bin)
		}

		encBufs, err := json.Marshal(buffers)
		if err != nil {
			return nil, MeshSkinFixReport{}, fmt.Errorf("meshskinfix: marshal buffers: %w", err)
		}
		g.doc["buffers"] = encBufs

		encBVs, err := json.Marshal(bufferViews)
		if err != nil {
			return nil, MeshSkinFixReport{}, fmt.Errorf("meshskinfix: marshal bufferViews: %w", err)
		}
		g.doc["bufferViews"] = encBVs

		encAccs, err := json.Marshal(accessors)
		if err != nil {
			return nil, MeshSkinFixReport{}, fmt.Errorf("meshskinfix: marshal accessors: %w", err)
		}
		g.doc["accessors"] = encAccs

		encMeshes, err := json.Marshal(meshes)
		if err != nil {
			return nil, MeshSkinFixReport{}, fmt.Errorf("meshskinfix: marshal meshes: %w", err)
		}
		g.doc["meshes"] = encMeshes
	}

	outGLB, err := mskfPackGLB(g)
	if err != nil {
		return nil, MeshSkinFixReport{}, fmt.Errorf("meshskinfix: %w", err)
	}
	return outGLB, rep, nil
}

func mskfValidateOptions(opts MeshSkinFixOptions) error {
	if math.IsNaN(opts.PruneThreshold) || math.IsInf(opts.PruneThreshold, 0) || opts.PruneThreshold < 0 || opts.PruneThreshold > 0.5 {
		return fmt.Errorf("meshskinfix: prune threshold must be finite and in [0, 0.5], got %v", opts.PruneThreshold)
	}
	if opts.MaxInfluences < 1 || opts.MaxInfluences > 4 {
		return fmt.Errorf("meshskinfix: max-influences must be in [1, 4], got %d", opts.MaxInfluences)
	}
	if opts.FallbackJoint < 0 || opts.FallbackJoint > math.MaxUint16 {
		return fmt.Errorf("meshskinfix: fallback-joint must be in [0, %d], got %d", math.MaxUint16, opts.FallbackJoint)
	}
	if opts.Mirror != "" && opts.Mirror != "+x" && opts.Mirror != "-x" {
		return fmt.Errorf("meshskinfix: mirror must be +x or -x, got %q", opts.Mirror)
	}
	if opts.Mirror != "" && (math.IsNaN(opts.MirrorTolerance) || math.IsInf(opts.MirrorTolerance, 0) || opts.MirrorTolerance <= 0) {
		return fmt.Errorf("meshskinfix: mirror tolerance must be finite and > 0, got %v", opts.MirrorTolerance)
	}
	return nil
}

func mskfBuildMeshJointLimits(view *mskfDocView) map[int]int {
	limits := map[int]int{}
	for _, nd := range view.Nodes {
		if nd.Mesh == nil || nd.Skin == nil {
			continue
		}
		mIdx := *nd.Mesh
		sIdx := *nd.Skin
		if sIdx < 0 || sIdx >= len(view.Skins) {
			continue
		}
		jc := len(view.Skins[sIdx].Joints)
		if jc <= 0 {
			continue
		}
		if prev, ok := limits[mIdx]; !ok || jc < prev {
			limits[mIdx] = jc
		}
	}
	return limits
}

func mskfFixVertex(
	rawJoints [4]uint32,
	rawWeights [4]float64,
	jointLimit int,
	fallbackJoint uint32,
	opts MeshSkinFixOptions,
	rep *MeshSkinFixReport,
) ([4]uint16, [4]float32) {
	var slots [4]mskfSlot
	rawFiniteSum := 0.0
	hadInvalidWeight := false
	hadOutOfRange := false

	for k := 0; k < 4; k++ {
		w := rawWeights[k]
		j := rawJoints[k]

		if math.IsNaN(w) || math.IsInf(w, 0) {
			w = 0
			hadInvalidWeight = true
		} else {
			rawFiniteSum += w
			if w < 0 {
				w = 0
				hadInvalidWeight = true
			}
		}

		outOfRange := j > math.MaxUint16 || (jointLimit > 0 && int(j) >= jointLimit)
		if outOfRange {
			j = fallbackJoint
			w = 0
			hadOutOfRange = true
			rep.FixedOutOfRangeJoint++
		}

		slots[k] = mskfSlot{
			origIdx: k,
			joint:   j,
			weight:  w,
		}
	}

	errBefore := math.Abs(rawFiniteSum - 1.0)
	if errBefore > rep.MaxWeightErrorBefore {
		rep.MaxWeightErrorBefore = errBefore
	}
	if errBefore > mskfUnnormalizedEpsilon || hadInvalidWeight || hadOutOfRange {
		rep.FixedUnnormalized++
	}

	// Merge duplicate joints that have positive weight into their first slot.
	for i := 0; i < 4; i++ {
		if slots[i].weight <= 0 {
			continue
		}
		for k := i + 1; k < 4; k++ {
			if slots[k].weight > 0 && slots[k].joint == slots[i].joint {
				slots[i].weight += slots[k].weight
				slots[k].weight = 0
				slots[k].joint = 0
			}
		}
	}

	// Find largest positive weight.
	maxIdx := -1
	maxW := 0.0
	for k := 0; k < 4; k++ {
		if slots[k].weight > maxW {
			maxW = slots[k].weight
			maxIdx = k
		}
	}

	// Zero-weight vertex: assign fallbackJoint with weight 1.0.
	if maxIdx < 0 {
		rep.FixedZeroWeight++
		var outJ [4]uint16
		var outW [4]float32
		outJ[0] = uint16(fallbackJoint)
		outW[0] = 1.0
		return outJ, outW
	}

	// Prune weights strictly below PruneThreshold (keep the largest if all 4 are below it).
	if opts.PruneThreshold > 0 {
		allBelow := maxW < opts.PruneThreshold
		for k := 0; k < 4; k++ {
			if slots[k].weight <= 0 || slots[k].weight >= opts.PruneThreshold {
				continue
			}
			if allBelow && k == maxIdx {
				continue
			}
			slots[k].weight = 0
			slots[k].joint = 0
			rep.PrunedWeights++
		}
	}

	// Limit active influences to opts.MaxInfluences.
	var active []int
	for k := 0; k < 4; k++ {
		if slots[k].weight > 0 {
			active = append(active, k)
		}
	}
	if len(active) > opts.MaxInfluences {
		sort.Slice(active, func(a, b int) bool {
			sa, sb := slots[active[a]], slots[active[b]]
			if sa.weight != sb.weight {
				return sa.weight > sb.weight
			}
			if sa.joint != sb.joint {
				return sa.joint < sb.joint
			}
			return sa.origIdx < sb.origIdx
		})
		for _, dropIdx := range active[opts.MaxInfluences:] {
			slots[dropIdx].weight = 0
			slots[dropIdx].joint = 0
			rep.PrunedWeights++
		}
	}

	// Renormalize remaining weights to sum to 1.0.
	sum := 0.0
	for k := 0; k < 4; k++ {
		if slots[k].weight > 0 {
			sum += slots[k].weight
		} else {
			slots[k].weight = 0
			slots[k].joint = 0
		}
	}
	if sum <= 0 {
		rep.FixedZeroWeight++
		var outJ [4]uint16
		var outW [4]float32
		outJ[0] = uint16(fallbackJoint)
		outW[0] = 1.0
		return outJ, outW
	}

	for k := 0; k < 4; k++ {
		if slots[k].weight > 0 {
			slots[k].weight /= sum
		}
	}

	if opts.SortDescending {
		sort.Slice(slots[:], func(a, b int) bool {
			wa, wb := slots[a].weight, slots[b].weight
			if wa != wb {
				return wa > wb
			}
			if slots[a].joint != slots[b].joint {
				return slots[a].joint < slots[b].joint
			}
			return slots[a].origIdx < slots[b].origIdx
		})
	}

	var outJ [4]uint16
	var outW [4]float32
	bestSlot := -1
	bestF := float32(-1)
	fSum := 0.0
	for k := 0; k < 4; k++ {
		if slots[k].weight > 0 {
			fw := float32(slots[k].weight)
			outW[k] = fw
			outJ[k] = uint16(slots[k].joint)
			fSum += float64(fw)
			if fw > bestF {
				bestF = fw
				bestSlot = k
			}
		} else {
			outW[k] = 0
			outJ[k] = 0
		}
	}

	// Correct float32 rounding residual on the largest weight slot.
	if bestSlot >= 0 {
		diff := 1.0 - fSum
		if math.Abs(diff) > 0 {
			adjusted := float32(float64(outW[bestSlot]) + diff)
			if adjusted > 0 {
				outW[bestSlot] = adjusted
			}
		}
	}

	finalSum := float64(outW[0]) + float64(outW[1]) + float64(outW[2]) + float64(outW[3])
	errAfter := math.Abs(finalSum - 1.0)
	if errAfter > rep.MaxWeightErrorAfter {
		rep.MaxWeightErrorAfter = errAfter
	}

	return outJ, outW
}

func mskfAccessorSlice(doc *mskfDocView, bin []byte, accIdx, elemSize int) ([]byte, int, int, int, bool) {
	if accIdx < 0 || accIdx >= len(doc.Accessors) {
		return nil, 0, 0, 0, false
	}
	acc := doc.Accessors[accIdx]
	if acc.BufferView == nil || *acc.BufferView < 0 || *acc.BufferView >= len(doc.BufferViews) {
		return nil, 0, 0, 0, false
	}
	bv := doc.BufferViews[*acc.BufferView]
	if bv.Buffer != 0 {
		return nil, 0, 0, 0, false
	}
	stride := bv.ByteStride
	if stride == 0 {
		stride = elemSize
	}
	if stride < elemSize || acc.Count < 0 {
		return nil, 0, 0, 0, false
	}
	off := bv.ByteOffset + acc.ByteOffset
	if off < 0 || off > len(bin) {
		return nil, 0, 0, 0, false
	}
	if acc.Count > 0 {
		lastEnd := off + (acc.Count-1)*stride + elemSize
		if lastEnd > len(bin) {
			return nil, 0, 0, 0, false
		}
	}
	return bin, off, stride, acc.Count, true
}

func mskfReadJoints(doc *mskfDocView, bin []byte, accIdx int) ([][4]uint32, bool) {
	if accIdx < 0 || accIdx >= len(doc.Accessors) {
		return nil, false
	}
	acc := doc.Accessors[accIdx]
	if acc.Type != "VEC4" {
		return nil, false
	}
	var elemSize int
	switch acc.ComponentType {
	case mskfCompUByte:
		elemSize = 4
	case mskfCompUShort:
		elemSize = 8
	case mskfCompUInt:
		elemSize = 16
	default:
		return nil, false
	}
	buf, off, stride, count, ok := mskfAccessorSlice(doc, bin, accIdx, elemSize)
	if !ok {
		return nil, false
	}
	out := make([][4]uint32, count)
	for i := 0; i < count; i++ {
		base := off + i*stride
		switch acc.ComponentType {
		case mskfCompUByte:
			out[i] = [4]uint32{
				uint32(buf[base]),
				uint32(buf[base+1]),
				uint32(buf[base+2]),
				uint32(buf[base+3]),
			}
		case mskfCompUShort:
			for k := 0; k < 4; k++ {
				out[i][k] = uint32(binary.LittleEndian.Uint16(buf[base+k*2 : base+k*2+2]))
			}
		case mskfCompUInt:
			for k := 0; k < 4; k++ {
				out[i][k] = binary.LittleEndian.Uint32(buf[base+k*4 : base+k*4+4])
			}
		}
	}
	return out, true
}

func mskfReadWeights(doc *mskfDocView, bin []byte, accIdx int) ([][4]float64, bool) {
	if accIdx < 0 || accIdx >= len(doc.Accessors) {
		return nil, false
	}
	acc := doc.Accessors[accIdx]
	if acc.Type != "VEC4" {
		return nil, false
	}
	var elemSize int
	switch acc.ComponentType {
	case mskfCompUByte:
		elemSize = 4
	case mskfCompUShort:
		elemSize = 8
	case mskfCompFloat:
		elemSize = 16
	default:
		return nil, false
	}
	buf, off, stride, count, ok := mskfAccessorSlice(doc, bin, accIdx, elemSize)
	if !ok {
		return nil, false
	}
	out := make([][4]float64, count)
	for i := 0; i < count; i++ {
		base := off + i*stride
		switch acc.ComponentType {
		case mskfCompUByte:
			for k := 0; k < 4; k++ {
				out[i][k] = float64(buf[base+k]) / 255.0
			}
		case mskfCompUShort:
			for k := 0; k < 4; k++ {
				out[i][k] = float64(binary.LittleEndian.Uint16(buf[base+k*2:base+k*2+2])) / 65535.0
			}
		case mskfCompFloat:
			for k := 0; k < 4; k++ {
				out[i][k] = float64(math.Float32frombits(binary.LittleEndian.Uint32(buf[base+k*4 : base+k*4+4])))
			}
		}
	}
	return out, true
}

func mskfUnpackGLB(data []byte) (*mskfGLB, []byte, error) {
	if len(data) < 20 {
		return nil, nil, errors.New("input is too short to be a valid GLB")
	}
	if binary.LittleEndian.Uint32(data[0:4]) != mskfGLBMagic {
		return nil, nil, errors.New("invalid GLB magic header")
	}
	if ver := binary.LittleEndian.Uint32(data[4:8]); ver != mskfGLBVersion {
		return nil, nil, fmt.Errorf("unsupported GLB version %d (want 2)", ver)
	}
	totalLen := int(binary.LittleEndian.Uint32(data[8:12]))
	if totalLen < 20 || totalLen > len(data) {
		return nil, nil, fmt.Errorf("invalid GLB length %d (have %d bytes)", totalLen, len(data))
	}

	g := &mskfGLB{}
	var rawJSON []byte
	pos := 12
	for pos+8 <= totalLen {
		cLen := int(binary.LittleEndian.Uint32(data[pos : pos+4]))
		cType := binary.LittleEndian.Uint32(data[pos+4 : pos+8])
		pos += 8
		if cLen < 0 || pos+cLen > totalLen {
			return nil, nil, errors.New("truncated GLB chunk")
		}
		chunkData := make([]byte, cLen)
		copy(chunkData, data[pos:pos+cLen])
		pos += cLen

		switch {
		case cType == mskfChunkJSON && rawJSON == nil:
			rawJSON = chunkData
		case cType == mskfChunkBIN && !g.hasBin:
			g.bin = chunkData
			g.hasBin = true
		default:
			g.extraChunks = append(g.extraChunks, mskfChunk{chunkType: cType, data: chunkData})
		}
	}

	if rawJSON == nil {
		return nil, nil, errors.New("GLB missing JSON chunk")
	}
	doc := map[string]json.RawMessage{}
	if err := json.Unmarshal(rawJSON, &doc); err != nil {
		return nil, nil, fmt.Errorf("decode GLB JSON chunk: %w", err)
	}
	g.doc = doc
	return g, rawJSON, nil
}

func mskfPackGLB(g *mskfGLB) ([]byte, error) {
	jsonBytes, err := json.Marshal(g.doc)
	if err != nil {
		return nil, fmt.Errorf("encode GLB JSON: %w", err)
	}
	jPad := (4 - len(jsonBytes)%4) % 4
	jLen := len(jsonBytes) + jPad

	total := 12 + 8 + jLen
	bPad := 0
	bLen := 0
	if g.hasBin {
		bPad = (4 - len(g.bin)%4) % 4
		bLen = len(g.bin) + bPad
		total += 8 + bLen
	}
	for _, ch := range g.extraChunks {
		pad := (4 - len(ch.data)%4) % 4
		total += 8 + len(ch.data) + pad
	}

	out := make([]byte, 0, total)
	var hdr [12]byte
	binary.LittleEndian.PutUint32(hdr[0:4], mskfGLBMagic)
	binary.LittleEndian.PutUint32(hdr[4:8], mskfGLBVersion)
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(total))
	out = append(out, hdr[:]...)

	var chHdr [8]byte
	binary.LittleEndian.PutUint32(chHdr[0:4], uint32(jLen))
	binary.LittleEndian.PutUint32(chHdr[4:8], mskfChunkJSON)
	out = append(out, chHdr[:]...)
	out = append(out, jsonBytes...)
	for range jPad {
		out = append(out, 0x20)
	}

	if g.hasBin {
		binary.LittleEndian.PutUint32(chHdr[0:4], uint32(bLen))
		binary.LittleEndian.PutUint32(chHdr[4:8], mskfChunkBIN)
		out = append(out, chHdr[:]...)
		out = append(out, g.bin...)
		for range bPad {
			out = append(out, 0x00)
		}
	}

	for _, ch := range g.extraChunks {
		pad := (4 - len(ch.data)%4) % 4
		cLen := len(ch.data) + pad
		binary.LittleEndian.PutUint32(chHdr[0:4], uint32(cLen))
		binary.LittleEndian.PutUint32(chHdr[4:8], ch.chunkType)
		out = append(out, chHdr[:]...)
		out = append(out, ch.data...)
		padByte := byte(0x00)
		if ch.chunkType == mskfChunkJSON {
			padByte = 0x20
		}
		for range pad {
			out = append(out, padByte)
		}
	}
	return out, nil
}

func mskfWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshskinfix-*.tmp")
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
