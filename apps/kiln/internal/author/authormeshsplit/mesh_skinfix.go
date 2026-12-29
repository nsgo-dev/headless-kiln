package authormeshsplit

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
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
	// Quantize, when > 0, snaps each vertex's weights to whole multiples of 1/Quantize that still sum to 1.
	Quantize int
	// WeightFormat stores WEIGHTS_0 as MeshSkinWeightFloat (default when empty), or as normalized MeshSkinWeightU8 or MeshSkinWeightU16 integers that sum exactly to 255 or 65535 per vertex, which also narrows JOINTS_0 to unsigned bytes when every joint index fits.
	WeightFormat string
}

// WEIGHTS_0 storage formats for MeshSkinFixOptions.WeightFormat.
const (
	MeshSkinWeightFloat = "float"
	MeshSkinWeightU8    = "u8"
	MeshSkinWeightU16   = "u16"
)

// DefaultMeshSkinFixOptions returns default options for FixMeshSkinGLB.
func DefaultMeshSkinFixOptions() MeshSkinFixOptions {
	return MeshSkinFixOptions{
		PruneThreshold: mskfDefaultPrune,
		MaxInfluences:  mskfDefaultMaxInf,
		FallbackJoint:  mskfDefaultFallback,
		SortDescending: true,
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
	// Quantize and WeightFormat echo the options when they change how weights are stored.
	Quantize     int    `json:"quantize,omitempty"`
	WeightFormat string `json:"weightFormat,omitempty"`
	// JointsNarrowed counts primitives whose JOINTS_0 was stored as unsigned bytes.
	JointsNarrowed int `json:"jointsNarrowed,omitempty"`
	// SecondarySetsRemoved counts the JOINTS_n/WEIGHTS_n sets beyond the first that were merged into it.
	SecondarySetsRemoved int `json:"secondarySetsRemoved,omitempty"`
}

type mskfChunk struct {
	ChunkType uint32 `json:"-" yaml:"-" xml:"-"`
	Data      []byte `json:"-" yaml:"-" xml:"-"`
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
	Mesh *int `json:"mesh"`
	Skin *int `json:"skin"`
}

type mskfSkin struct {
	Joints []int `json:"joints"`
}

type mskfMesh struct {
	Primitives []mskfPrimitive `json:"primitives"`
}

type mskfPrimitive struct {
	Attributes map[string]int `json:"attributes"`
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

// FixMeshSkinGLB reads a GLB or a .gltf with the files it names from inPath, cleans and renormalizes per-vertex skin weights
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

	if inBytes, err = mskfSelfContained(inBytes, filepath.Dir(absIn)); err != nil {
		return MeshSkinFixReport{}, fmt.Errorf("meshskinfix: %s: %w", inPath, err)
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
		Quantize:      opts.Quantize,
	}
	if opts.WeightFormat != "" && opts.WeightFormat != MeshSkinWeightFloat {
		rep.WeightFormat = opts.WeightFormat
	}
	weightSteps := mskfWeightSteps(opts.WeightFormat)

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
			sets := mskfSkinAttrSets(prim.Attributes)
			if len(sets) == 0 {
				continue
			}

			// Every JOINTS_n/WEIGHTS_n set feeds one list of influences per vertex, so a model with more than four influences keeps its strongest ones.
			var joints [][4]uint32
			var weights [][4]float64
			vertCount := -1
			for _, set := range sets {
				js, okJ := mskfReadJoints(&view, origBin, set.jointsAcc)
				ws, okW := mskfReadWeights(&view, origBin, set.weightsAcc)
				if !okJ || !okW || len(js) != len(ws) || (vertCount >= 0 && len(js) != vertCount) {
					return nil, MeshSkinFixReport{}, fmt.Errorf("meshskinfix: mesh %d primitive %d has invalid %s/%s accessors", mIdx, pIdx, set.jointsKey, set.weightsKey)
				}
				vertCount = len(js)
				joints = append(joints, js...)
				weights = append(weights, ws...)
			}
			if vertCount == 0 {
				continue
			}

			rep.SkinnedPrimitives++
			rep.SkinnedVertices += vertCount
			modified = true

			outJoints := make([][4]uint16, vertCount)
			outWeights := make([][4]float32, vertCount)
			outTicks := make([][4]uint16, vertCount)
			maxJoint := uint16(0)

			rawJ := make([]uint32, 4*len(sets))
			rawW := make([]float64, 4*len(sets))
			for v := 0; v < vertCount; v++ {
				for si := range sets {
					copy(rawJ[si*4:si*4+4], joints[si*vertCount+v][:])
					copy(rawW[si*4:si*4+4], weights[si*vertCount+v][:])
				}
				jOut, wOut, tOut := mskfFixVertex(rawJ, rawW, jointLimit, fallbackJoint, weightSteps, opts, &rep)
				outJoints[v] = jOut
				outWeights[v] = wOut
				outTicks[v] = tOut
				maxJoint = max(maxJoint, jOut[0], jOut[1], jOut[2], jOut[3])
			}

			// Append new JOINTS_0 bufferView & accessor (UNSIGNED_SHORT VEC4, or UNSIGNED_BYTE beside integer weights when every index fits).
			for len(bin)%4 != 0 {
				bin = append(bin, 0)
			}
			jOff := len(bin)
			jComp := mskfCompUShort
			var jBytes []byte
			if weightSteps > 0 && maxJoint <= math.MaxUint8 {
				jComp = mskfCompUByte
				rep.JointsNarrowed++
				jBytes = make([]byte, vertCount*4)
				for i, j4 := range outJoints {
					for k := range 4 {
						jBytes[i*4+k] = byte(j4[k])
					}
				}
			} else {
				jBytes = make([]byte, vertCount*8)
				for i, j4 := range outJoints {
					base := i * 8
					binary.LittleEndian.PutUint16(jBytes[base:base+2], j4[0])
					binary.LittleEndian.PutUint16(jBytes[base+2:base+4], j4[1])
					binary.LittleEndian.PutUint16(jBytes[base+4:base+6], j4[2])
					binary.LittleEndian.PutUint16(jBytes[base+6:base+8], j4[3])
				}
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
				"componentType": jComp,
				"count":         vertCount,
				"type":          "VEC4",
			})

			// Append new WEIGHTS_0 bufferView & accessor (FLOAT VEC4, or normalized UNSIGNED_BYTE or UNSIGNED_SHORT VEC4).
			for len(bin)%4 != 0 {
				bin = append(bin, 0)
			}
			wOff := len(bin)
			var wBytes []byte
			switch weightSteps {
			case math.MaxUint8:
				wBytes = make([]byte, vertCount*4)
				for i, t4 := range outTicks {
					for k := range 4 {
						wBytes[i*4+k] = byte(t4[k])
					}
				}
			case math.MaxUint16:
				wBytes = make([]byte, vertCount*8)
				for i, t4 := range outTicks {
					for k := range 4 {
						binary.LittleEndian.PutUint16(wBytes[i*8+k*2:], t4[k])
					}
				}
			default:
				wBytes = make([]byte, vertCount*16)
				for i, w4 := range outWeights {
					base := i * 16
					binary.LittleEndian.PutUint32(wBytes[base:base+4], math.Float32bits(w4[0]))
					binary.LittleEndian.PutUint32(wBytes[base+4:base+8], math.Float32bits(w4[1]))
					binary.LittleEndian.PutUint32(wBytes[base+8:base+12], math.Float32bits(w4[2]))
					binary.LittleEndian.PutUint32(wBytes[base+12:base+16], math.Float32bits(w4[3]))
				}
			}
			bin = append(bin, wBytes...)
			wBVIdx := len(bufferViews)
			bufferViews = append(bufferViews, map[string]any{
				"buffer":     0,
				"byteOffset": wOff,
				"byteLength": len(wBytes),
			})
			newWAccIdx := len(accessors)
			wAcc := map[string]any{
				"bufferView":    wBVIdx,
				"componentType": mskfCompFloat,
				"count":         vertCount,
				"type":          "VEC4",
			}
			switch weightSteps {
			case math.MaxUint8:
				wAcc["componentType"] = mskfCompUByte
				wAcc["normalized"] = true
			case math.MaxUint16:
				wAcc["componentType"] = mskfCompUShort
				wAcc["normalized"] = true
			}
			accessors = append(accessors, wAcc)

			if mIdx < len(meshes) {
				if rawPrims, ok := meshes[mIdx]["primitives"].([]any); ok && pIdx < len(rawPrims) {
					if pMap, ok := rawPrims[pIdx].(map[string]any); ok {
						if attrs, ok := pMap["attributes"].(map[string]any); ok {
							attrs["JOINTS_0"] = newJAccIdx
							attrs["WEIGHTS_0"] = newWAccIdx
							for _, set := range sets[1:] {
								delete(attrs, set.jointsKey)
								delete(attrs, set.weightsKey)
								rep.SecondarySetsRemoved++
							}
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
	if opts.Quantize < 0 {
		return fmt.Errorf("meshskinfix: quantize must be >= 0, got %d", opts.Quantize)
	}
	switch opts.WeightFormat {
	case "", MeshSkinWeightFloat, MeshSkinWeightU8, MeshSkinWeightU16:
	default:
		return fmt.Errorf("meshskinfix: weight format must be %s, %s or %s, got %q", MeshSkinWeightFloat, MeshSkinWeightU8, MeshSkinWeightU16, opts.WeightFormat)
	}
	return nil
}

// mskfWeightSteps returns the normalized integer maximum of an integer weight format, or 0 for float storage.
func mskfWeightSteps(format string) int {
	switch format {
	case MeshSkinWeightU8:
		return math.MaxUint8
	case MeshSkinWeightU16:
		return math.MaxUint16
	}
	return 0
}

type mskfAttrSet struct {
	setIdx                int
	jointsKey, weightsKey string
	jointsAcc, weightsAcc int
}

// mskfSkinAttrSets returns a primitive's JOINTS_n/WEIGHTS_n pairs in set order, or nil when it lacks JOINTS_0 or WEIGHTS_0.
func mskfSkinAttrSets(attrs map[string]int) []mskfAttrSet {
	if _, ok := attrs["JOINTS_0"]; !ok {
		return nil
	}
	if _, ok := attrs["WEIGHTS_0"]; !ok {
		return nil
	}
	var sets []mskfAttrSet
	for k, jAcc := range attrs {
		idxStr, ok := strings.CutPrefix(k, "JOINTS_")
		if !ok {
			continue
		}
		idx, err := strconv.Atoi(idxStr)
		if err != nil || idx < 0 {
			continue
		}
		wKey := "WEIGHTS_" + idxStr
		wAcc, ok := attrs[wKey]
		if !ok {
			continue
		}
		sets = append(sets, mskfAttrSet{setIdx: idx, jointsKey: k, weightsKey: wKey, jointsAcc: jAcc, weightsAcc: wAcc})
	}
	sort.Slice(sets, func(i, j int) bool { return sets[i].setIdx < sets[j].setIdx })
	return sets
}

// mskfQuantize snaps the weights, which sum to 1, to whole ticks of 1/steps by the largest-remainder rule, so the ticks sum exactly to steps; ties go to the larger weight, then the lower joint, then the earlier slot.
func mskfQuantize(slots []mskfSlot, steps int) []int {
	ticks := make([]int, len(slots))
	rem := make([]float64, len(slots))
	sum := 0
	for i, sl := range slots {
		scaled := sl.weight * float64(steps)
		ticks[i] = int(math.Floor(scaled))
		rem[i] = scaled - float64(ticks[i])
		sum += ticks[i]
	}
	order := make([]int, len(slots))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool {
		ia, ib := order[a], order[b]
		if rem[ia] != rem[ib] {
			return rem[ia] > rem[ib]
		}
		if slots[ia].weight != slots[ib].weight {
			return slots[ia].weight > slots[ib].weight
		}
		return slots[ia].joint < slots[ib].joint
	})
	for i := 0; i < steps-sum && i < len(order); i++ {
		if slots[order[i]].weight > 0 {
			ticks[order[i]]++
		}
	}
	return ticks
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

// mskfFixVertex repairs one vertex's influences, four per JOINTS_n/WEIGHTS_n set, and returns its JOINTS_0, its float WEIGHTS_0 and, when weightSteps > 0, its integer WEIGHTS_0 ticks.
func mskfFixVertex(
	rawJoints []uint32,
	rawWeights []float64,
	jointLimit int,
	fallbackJoint uint32,
	weightSteps int,
	opts MeshSkinFixOptions,
	rep *MeshSkinFixReport,
) ([4]uint16, [4]float32, [4]uint16) {
	slots := make([]mskfSlot, len(rawJoints))
	rawFiniteSum := 0.0
	hadInvalidWeight := false
	hadOutOfRange := false

	for k := range slots {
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

	fallback := func() ([4]uint16, [4]float32, [4]uint16) {
		rep.FixedZeroWeight++
		var outJ [4]uint16
		var outW [4]float32
		var outT [4]uint16
		outJ[0] = uint16(fallbackJoint)
		outW[0] = 1.0
		outT[0] = uint16(weightSteps)
		return outJ, outW, outT
	}

	// Merge duplicate joints that have positive weight into their first slot.
	for i := range slots {
		if slots[i].weight <= 0 {
			continue
		}
		for k := i + 1; k < len(slots); k++ {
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
	for k := range slots {
		if slots[k].weight > maxW {
			maxW = slots[k].weight
			maxIdx = k
		}
	}

	// Zero-weight vertex: assign fallbackJoint with weight 1.0.
	if maxIdx < 0 {
		return fallback()
	}

	// Prune weights strictly below PruneThreshold (keep the largest if all are below it).
	if opts.PruneThreshold > 0 {
		allBelow := maxW < opts.PruneThreshold
		for k := range slots {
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
	for k := range slots {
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
	for k := range slots {
		if slots[k].weight > 0 {
			sum += slots[k].weight
		} else {
			slots[k].weight = 0
			slots[k].joint = 0
		}
	}
	if sum <= 0 {
		return fallback()
	}

	for k := range slots {
		if slots[k].weight > 0 {
			slots[k].weight /= sum
		}
	}

	if opts.SortDescending {
		sort.Slice(slots, func(a, b int) bool {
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

	// Merged sets leave at most MaxInfluences (<= 4) active slots spread over all of them; move those to the first four in order.
	if len(slots) > 4 {
		packed := slots[:0:0]
		for _, sl := range slots {
			if sl.weight > 0 {
				packed = append(packed, sl)
			}
		}
		for len(packed) < 4 {
			packed = append(packed, mskfSlot{})
		}
		slots = packed[:4]
	}

	// Optional quantization to 1/Quantize, then integer storage to 1/weightSteps, each keeping the sum exactly 1.
	quantized := false
	for _, steps := range []int{opts.Quantize, weightSteps} {
		if steps <= 0 {
			continue
		}
		quantized = true
		ticks := mskfQuantize(slots, steps)
		for k := range slots {
			slots[k].weight = float64(ticks[k]) / float64(steps)
			if ticks[k] == 0 {
				slots[k].joint = 0
			}
		}
	}

	var outJ [4]uint16
	var outW [4]float32
	var outT [4]uint16
	bestSlot := -1
	bestF := float32(-1)
	fSum := 0.0
	for k := range 4 {
		if slots[k].weight > 0 {
			fw := float32(slots[k].weight)
			outW[k] = fw
			outJ[k] = uint16(slots[k].joint)
			if weightSteps > 0 {
				outT[k] = uint16(math.Round(slots[k].weight * float64(weightSteps)))
			}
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

	// Correct float32 rounding residual on the largest weight slot, unless the weights sit on exact steps.
	if bestSlot >= 0 && !quantized {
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

	return outJ, outW, outT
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
		return nil, nil, diag.ErrNotGLB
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
			g.extraChunks = append(g.extraChunks, mskfChunk{ChunkType: cType, Data: chunkData})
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
		pad := (4 - len(ch.Data)%4) % 4
		total += 8 + len(ch.Data) + pad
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
		pad := (4 - len(ch.Data)%4) % 4
		cLen := len(ch.Data) + pad
		binary.LittleEndian.PutUint32(chHdr[0:4], uint32(cLen))
		binary.LittleEndian.PutUint32(chHdr[4:8], ch.ChunkType)
		out = append(out, chHdr[:]...)
		out = append(out, ch.Data...)
		padByte := byte(0x00)
		if ch.ChunkType == mskfChunkJSON {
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
	tmp, err := atomicfile.CreateTemp(dir, ".meshskinfix-*.tmp")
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
