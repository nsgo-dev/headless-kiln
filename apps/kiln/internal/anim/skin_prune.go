package anim

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// DefaultSkinPruneMaxInfluences is the default per-vertex bone influence cap.
const DefaultSkinPruneMaxInfluences = 4

// DefaultSkinPruneThreshold is the default minimum skin weight kept before pruning.
const DefaultSkinPruneThreshold = 0.01

// SkinPruneOptions configures PruneSkinWeightsGLB.
type SkinPruneOptions struct {
	// MaxInfluences caps active bone influences per vertex (1..4, default 4).
	MaxInfluences int
	// Threshold drops weights below this value while always keeping the strongest bone (0 disables threshold pruning).
	Threshold float64
	// Quantize snaps surviving weights to integer steps of 1/N while preserving exact sum 1.0 (0 disables quantization).
	Quantize int
	// WeightFormat is the WEIGHTS_0 storage: SkinWeightFloat (default when empty), SkinWeightU8 or SkinWeightU16. The integer formats store normalized weights whose per-vertex sum is exactly 255 or 65535, and narrow JOINTS_0 to unsigned bytes when every joint index fits.
	WeightFormat string
}

// WEIGHTS_0 storage formats for SkinPruneOptions.WeightFormat.
const (
	SkinWeightFloat = "float"
	SkinWeightU8    = "u8"
	SkinWeightU16   = "u16"
)

// DefaultSkinPruneOptions returns the default skin weight pruning options.
func DefaultSkinPruneOptions() SkinPruneOptions {
	return SkinPruneOptions{
		MaxInfluences: DefaultSkinPruneMaxInfluences,
		Threshold:     DefaultSkinPruneThreshold,
		Quantize:      0,
	}
}

// SkinPruneHistogram counts skinned vertices by active bone influence bucket.
type SkinPruneHistogram struct {
	Zero     int `json:"0,omitempty"`
	One      int `json:"1"`
	Two      int `json:"2"`
	Three    int `json:"3"`
	FourPlus int `json:"4+"`
}

// SkinPruneReport summarizes skin weight optimization across all skinned primitives in a GLB.
type SkinPruneReport struct {
	MaxInfluences        int                `json:"maxInfluences"`
	Threshold            float64            `json:"threshold"`
	Quantize             int                `json:"quantize"`
	WeightFormat         string             `json:"weightFormat"`
	JointsNarrowed       int                `json:"jointsNarrowed,omitempty"`
	PrimitivesProcessed  int                `json:"primitivesProcessed"`
	VerticesProcessed    int                `json:"verticesProcessed"`
	VerticesPruned       int                `json:"verticesPruned"`
	WeightsDropped       int                `json:"weightsDropped"`
	SecondarySetsRemoved int                `json:"secondarySetsRemoved"`
	AvgInfluencesBefore  float64            `json:"avgInfluencesBefore"`
	AvgInfluencesAfter   float64            `json:"avgInfluencesAfter"`
	MaxWeightError       float64            `json:"maxWeightError"`
	HistogramBefore      SkinPruneHistogram `json:"histogramBefore"`
	HistogramAfter       SkinPruneHistogram `json:"histogramAfter"`
}

const (
	skprnGLBMagic   = 0x46546C67 // "glTF"
	skprnChunkJSON  = 0x4E4F534A // "JSON"
	skprnChunkBIN   = 0x004E4942 // "BIN\0"
	skprnCompUByte  = 5121
	skprnCompUShort = 5123
	skprnCompUInt   = 5125
	skprnCompFloat  = 5126
)

type skprnDoc struct {
	Meshes      []skprnMesh       `json:"meshes"`
	Accessors   []skprnAccessor   `json:"accessors"`
	BufferViews []skprnBufferView `json:"bufferViews"`
	Buffers     []skprnBuffer     `json:"buffers"`
}

type skprnMesh struct {
	Name       string           `json:"name"`
	Primitives []skprnPrimitive `json:"primitives"`
}

type skprnPrimitive struct {
	Attributes map[string]int `json:"attributes"`
}

type skprnAccessor struct {
	BufferView    *int   `json:"bufferView"`
	ByteOffset    int    `json:"byteOffset"`
	ComponentType int    `json:"componentType"`
	Normalized    bool   `json:"normalized"`
	Count         int    `json:"count"`
	Type          string `json:"type"`
}

type skprnBufferView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	ByteStride int `json:"byteStride"`
}

type skprnBuffer struct {
	ByteLength int    `json:"byteLength"`
	URI        string `json:"uri"`
}

type skprnInfluence struct {
	joint  uint32
	weight float64
}

type skprnAttrSet struct {
	setIdx     int
	jointsKey  string
	weightsKey string
	jointsAcc  int
	weightsAcc int
}

// PruneSkinWeightsGLB optimizes per-vertex skinning weights in a binary glTF (.glb) by
// merging duplicate and secondary joint/weight sets (JOINTS_1/WEIGHTS_1+), dropping
// negligible weights below opts.Threshold, capping active influences to opts.MaxInfluences
// (1..4), re-normalizing to 1.0, and optionally quantizing weights to 1/opts.Quantize steps.
// All meshes, materials, textures, animations, morph targets, and node hierarchies are preserved.
func PruneSkinWeightsGLB(data []byte, opts SkinPruneOptions) ([]byte, SkinPruneReport, error) {
	if err := skprnValidateOptions(opts); err != nil {
		return nil, SkinPruneReport{}, err
	}

	rawJSON, binChunk, err := skprnParseGLB(data)
	if err != nil {
		return nil, SkinPruneReport{}, err
	}

	var doc skprnDoc
	if err := json.Unmarshal(rawJSON, &doc); err != nil {
		return nil, SkinPruneReport{}, fmt.Errorf("skinprune: decode glTF JSON: %w", err)
	}

	var root map[string]json.RawMessage
	if err := json.Unmarshal(rawJSON, &root); err != nil {
		return nil, SkinPruneReport{}, fmt.Errorf("skinprune: decode root JSON: %w", err)
	}

	var bufferViews []map[string]any
	if raw, ok := root["bufferViews"]; ok {
		if err := json.Unmarshal(raw, &bufferViews); err != nil {
			return nil, SkinPruneReport{}, fmt.Errorf("skinprune: decode bufferViews: %w", err)
		}
	}

	var accessors []map[string]any
	if raw, ok := root["accessors"]; ok {
		if err := json.Unmarshal(raw, &accessors); err != nil {
			return nil, SkinPruneReport{}, fmt.Errorf("skinprune: decode accessors: %w", err)
		}
	}

	var meshes []map[string]any
	if raw, ok := root["meshes"]; ok {
		if err := json.Unmarshal(raw, &meshes); err != nil {
			return nil, SkinPruneReport{}, fmt.Errorf("skinprune: decode meshes: %w", err)
		}
	}

	bin := make([]byte, len(binChunk))
	copy(bin, binChunk)

	rep := SkinPruneReport{
		MaxInfluences: opts.MaxInfluences,
		Threshold:     opts.Threshold,
		Quantize:      opts.Quantize,
		WeightFormat:  opts.WeightFormat,
	}
	if rep.WeightFormat == "" {
		rep.WeightFormat = SkinWeightFloat
	}
	weightSteps := skprnWeightSteps(opts.WeightFormat)

	var totalInfBefore int64
	var totalInfAfter int64

	for mIdx, mesh := range doc.Meshes {
		for pIdx, prim := range mesh.Primitives {
			sets := skprnFindSkinAttrSets(prim.Attributes)
			if len(sets) == 0 {
				continue
			}

			// Read JOINTS_k / WEIGHTS_k for every present set.
			jointSets := make([][][4]uint32, len(sets))
			weightSets := make([][][4]float64, len(sets))
			vertCount := -1
			valid := true
			for sIdx, set := range sets {
				js, okJ := skprnReadJoints(&doc, binChunk, set.jointsAcc)
				ws, okW := skprnReadWeights(&doc, binChunk, set.weightsAcc)
				if !okJ || !okW || len(js) != len(ws) {
					valid = false
					break
				}
				if vertCount < 0 {
					vertCount = len(js)
				} else if len(js) != vertCount {
					valid = false
					break
				}
				jointSets[sIdx] = js
				weightSets[sIdx] = ws
			}
			if !valid || vertCount <= 0 {
				continue
			}

			rep.PrimitivesProcessed++
			rep.VerticesProcessed += vertCount

			outJoints := make([][4]uint16, vertCount)
			outWeights := make([][4]float32, vertCount)
			outTicks := make([][4]uint16, vertCount)
			maxJoint := uint16(0)

			for v := 0; v < vertCount; v++ {
				infs, origByJoint := skprnCollectVertexInfluences(jointSets, weightSets, v)
				countBefore := len(infs)
				totalInfBefore += int64(countBefore)
				skprnRecordHistogram(&rep.HistogramBefore, countBefore)

				pruned := skprnPruneVertex(infs, opts)
				countAfter := len(pruned)
				totalInfAfter += int64(countAfter)
				skprnRecordHistogram(&rep.HistogramAfter, countAfter)

				if countAfter < countBefore {
					rep.VerticesPruned++
					rep.WeightsDropped += countBefore - countAfter
				}

				if errW := skprnVertexMaxWeightError(origByJoint, pruned); errW > rep.MaxWeightError {
					rep.MaxWeightError = errW
				}

				for slot := 0; slot < 4; slot++ {
					if slot < len(pruned) {
						j := pruned[slot].joint
						if j > math.MaxUint16 {
							j = math.MaxUint16
						}
						outJoints[v][slot] = uint16(j)
						outWeights[v][slot] = float32(pruned[slot].weight)
						if weightSteps > 0 {
							outTicks[v][slot] = uint16(math.Round(pruned[slot].weight * float64(weightSteps)))
						}
						maxJoint = max(maxJoint, uint16(j))
					} else {
						outJoints[v][slot] = 0
						outWeights[v][slot] = 0
					}
				}
			}

			// Append new JOINTS_0 bufferView & accessor.
			for len(bin)%4 != 0 {
				bin = append(bin, 0)
			}
			jOff := len(bin)
			jComp := skprnCompUShort
			var jBytes []byte
			if weightSteps > 0 && maxJoint <= math.MaxUint8 {
				jComp = skprnCompUByte
				rep.JointsNarrowed++
				jBytes = make([]byte, vertCount*4)
				for i, j4 := range outJoints {
					for k := 0; k < 4; k++ {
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
			jAccIdx := len(accessors)
			accessors = append(accessors, map[string]any{
				"bufferView":    jBVIdx,
				"componentType": jComp,
				"count":         vertCount,
				"type":          "VEC4",
			})

			// Append new WEIGHTS_0 bufferView & accessor.
			for len(bin)%4 != 0 {
				bin = append(bin, 0)
			}
			wOff := len(bin)
			var wBytes []byte
			switch weightSteps {
			case math.MaxUint8:
				wBytes = make([]byte, vertCount*4)
				for i, t4 := range outTicks {
					for k := 0; k < 4; k++ {
						wBytes[i*4+k] = byte(t4[k])
					}
				}
			case math.MaxUint16:
				wBytes = make([]byte, vertCount*8)
				for i, t4 := range outTicks {
					for k := 0; k < 4; k++ {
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
			wAccIdx := len(accessors)
			wAcc := map[string]any{
				"bufferView":    wBVIdx,
				"componentType": skprnCompFloat,
				"count":         vertCount,
				"type":          "VEC4",
			}
			// NSGo Game's scene exporter only writes float weights (https://github.com/nsgo-dev/nsgo-game/issues/4043), so integer weights exist only on this rewrite path.
			switch weightSteps {
			case math.MaxUint8:
				wAcc["componentType"] = skprnCompUByte
				wAcc["normalized"] = true
			case math.MaxUint16:
				wAcc["componentType"] = skprnCompUShort
				wAcc["normalized"] = true
			}
			accessors = append(accessors, wAcc)

			// Update primitive attributes and drop secondary JOINTS_1/WEIGHTS_1+ sets.
			if mIdx < len(meshes) {
				if rawPrims, ok := meshes[mIdx]["primitives"].([]any); ok && pIdx < len(rawPrims) {
					if pMap, ok := rawPrims[pIdx].(map[string]any); ok {
						if attrs, ok := pMap["attributes"].(map[string]any); ok {
							attrs["JOINTS_0"] = jAccIdx
							attrs["WEIGHTS_0"] = wAccIdx
							for _, set := range sets {
								if set.setIdx >= 1 {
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
	}

	if rep.VerticesProcessed > 0 {
		rep.AvgInfluencesBefore = float64(totalInfBefore) / float64(rep.VerticesProcessed)
		rep.AvgInfluencesAfter = float64(totalInfAfter) / float64(rep.VerticesProcessed)
	}

	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}

	if len(bin) > 0 || len(doc.Buffers) > 0 {
		encBufs, err := json.Marshal([]map[string]any{{"byteLength": len(bin)}})
		if err != nil {
			return nil, SkinPruneReport{}, err
		}
		root["buffers"] = encBufs
	}
	if len(bufferViews) > 0 {
		encBVs, err := json.Marshal(bufferViews)
		if err != nil {
			return nil, SkinPruneReport{}, err
		}
		root["bufferViews"] = encBVs
	}
	if len(accessors) > 0 {
		encAccs, err := json.Marshal(accessors)
		if err != nil {
			return nil, SkinPruneReport{}, err
		}
		root["accessors"] = encAccs
	}
	if len(meshes) > 0 {
		encMeshes, err := json.Marshal(meshes)
		if err != nil {
			return nil, SkinPruneReport{}, err
		}
		root["meshes"] = encMeshes
	}

	outGLB, err := skprnEncodeGLB(root, bin)
	if err != nil {
		return nil, SkinPruneReport{}, err
	}
	return outGLB, rep, nil
}

func skprnValidateOptions(opts SkinPruneOptions) error {
	if opts.MaxInfluences < 1 || opts.MaxInfluences > 4 {
		return fmt.Errorf("skinprune: max-influences must be between 1 and 4, got %d", opts.MaxInfluences)
	}
	if math.IsNaN(opts.Threshold) || math.IsInf(opts.Threshold, 0) || opts.Threshold < 0 || opts.Threshold > 1 {
		return fmt.Errorf("skinprune: threshold must be finite and in [0, 1], got %g", opts.Threshold)
	}
	if opts.Quantize < 0 {
		return fmt.Errorf("skinprune: quantize must be >= 0, got %d", opts.Quantize)
	}
	switch opts.WeightFormat {
	case "", SkinWeightFloat, SkinWeightU8, SkinWeightU16:
	default:
		return fmt.Errorf("skinprune: weight format must be %s, %s or %s, got %q", SkinWeightFloat, SkinWeightU8, SkinWeightU16, opts.WeightFormat)
	}
	return nil
}

// skprnWeightSteps returns the normalized integer maximum for an integer weight format, or 0 for float storage.
func skprnWeightSteps(format string) int {
	switch format {
	case SkinWeightU8:
		return math.MaxUint8
	case SkinWeightU16:
		return math.MaxUint16
	}
	return 0
}

func skprnParseGLB(data []byte) ([]byte, []byte, error) {
	if len(data) < 20 {
		return nil, nil, errors.New("skinprune: input is too short to be a valid GLB")
	}
	if binary.LittleEndian.Uint32(data[0:4]) != skprnGLBMagic {
		return nil, nil, errors.New("skinprune: invalid GLB magic header")
	}
	if version := binary.LittleEndian.Uint32(data[4:8]); version != 2 {
		return nil, nil, fmt.Errorf("skinprune: unsupported GLB version %d", version)
	}
	jLen := int(binary.LittleEndian.Uint32(data[12:16]))
	if binary.LittleEndian.Uint32(data[16:20]) != skprnChunkJSON {
		return nil, nil, errors.New("skinprune: missing JSON chunk in GLB")
	}
	if jLen < 0 || 20+jLen > len(data) {
		return nil, nil, errors.New("skinprune: truncated GLB JSON chunk")
	}
	rawJSON := bytes.TrimSpace(data[20 : 20+jLen])

	var binChunk []byte
	rest := data[20+jLen:]
	if len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		cType := binary.LittleEndian.Uint32(rest[4:8])
		if cType == skprnChunkBIN {
			if bLen < 0 || 8+bLen > len(rest) {
				return nil, nil, errors.New("skinprune: truncated GLB BIN chunk")
			}
			binChunk = rest[8 : 8+bLen]
		}
	}
	return rawJSON, binChunk, nil
}

func skprnEncodeGLB(root map[string]json.RawMessage, bin []byte) ([]byte, error) {
	jb, err := json.Marshal(root)
	if err != nil {
		return nil, fmt.Errorf("skinprune: encode glTF JSON: %w", err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}

	hasBin := len(bin) > 0
	totalLen := 12 + 8 + len(jb)
	if hasBin {
		totalLen += 8 + len(bin)
	}

	var out bytes.Buffer
	out.Grow(totalLen)
	_ = binary.Write(&out, binary.LittleEndian, uint32(skprnGLBMagic))
	_ = binary.Write(&out, binary.LittleEndian, uint32(2))
	_ = binary.Write(&out, binary.LittleEndian, uint32(totalLen))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jb)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(skprnChunkJSON))
	out.Write(jb)
	if hasBin {
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(bin)))
		_ = binary.Write(&out, binary.LittleEndian, uint32(skprnChunkBIN))
		out.Write(bin)
	}
	return slices.Clone(out.Bytes()), nil
}

func skprnFindSkinAttrSets(attrs map[string]int) []skprnAttrSet {
	if _, ok := attrs["JOINTS_0"]; !ok {
		return nil
	}
	if _, ok := attrs["WEIGHTS_0"]; !ok {
		return nil
	}
	var sets []skprnAttrSet
	for k, jAcc := range attrs {
		if !strings.HasPrefix(k, "JOINTS_") {
			continue
		}
		idxStr := strings.TrimPrefix(k, "JOINTS_")
		idx, err := strconv.Atoi(idxStr)
		if err != nil || idx < 0 {
			continue
		}
		wKey := "WEIGHTS_" + idxStr
		wAcc, ok := attrs[wKey]
		if !ok {
			continue
		}
		sets = append(sets, skprnAttrSet{
			setIdx:     idx,
			jointsKey:  k,
			weightsKey: wKey,
			jointsAcc:  jAcc,
			weightsAcc: wAcc,
		})
	}
	sort.Slice(sets, func(i, j int) bool {
		return sets[i].setIdx < sets[j].setIdx
	})
	return sets
}

func skprnAccessorSlice(doc *skprnDoc, bin []byte, accIdx, elemSize int) ([]byte, int, int, int, bool) {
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

func skprnReadJoints(doc *skprnDoc, bin []byte, accIdx int) ([][4]uint32, bool) {
	if accIdx < 0 || accIdx >= len(doc.Accessors) {
		return nil, false
	}
	acc := doc.Accessors[accIdx]
	if acc.Type != "VEC4" {
		return nil, false
	}
	var elemSize int
	switch acc.ComponentType {
	case skprnCompUByte:
		elemSize = 4
	case skprnCompUShort:
		elemSize = 8
	case skprnCompUInt:
		elemSize = 16
	default:
		return nil, false
	}
	buf, off, stride, count, ok := skprnAccessorSlice(doc, bin, accIdx, elemSize)
	if !ok {
		return nil, false
	}
	out := make([][4]uint32, count)
	for i := 0; i < count; i++ {
		base := off + i*stride
		switch acc.ComponentType {
		case skprnCompUByte:
			out[i] = [4]uint32{uint32(buf[base]), uint32(buf[base+1]), uint32(buf[base+2]), uint32(buf[base+3])}
		case skprnCompUShort:
			for k := 0; k < 4; k++ {
				out[i][k] = uint32(binary.LittleEndian.Uint16(buf[base+k*2 : base+k*2+2]))
			}
		case skprnCompUInt:
			for k := 0; k < 4; k++ {
				out[i][k] = binary.LittleEndian.Uint32(buf[base+k*4 : base+k*4+4])
			}
		}
	}
	return out, true
}

func skprnReadWeights(doc *skprnDoc, bin []byte, accIdx int) ([][4]float64, bool) {
	if accIdx < 0 || accIdx >= len(doc.Accessors) {
		return nil, false
	}
	acc := doc.Accessors[accIdx]
	if acc.Type != "VEC4" {
		return nil, false
	}
	var elemSize int
	switch acc.ComponentType {
	case skprnCompFloat:
		elemSize = 16
	case skprnCompUByte:
		elemSize = 4
	case skprnCompUShort:
		elemSize = 8
	default:
		return nil, false
	}
	buf, off, stride, count, ok := skprnAccessorSlice(doc, bin, accIdx, elemSize)
	if !ok {
		return nil, false
	}
	out := make([][4]float64, count)
	for i := 0; i < count; i++ {
		base := off + i*stride
		switch acc.ComponentType {
		case skprnCompFloat:
			for k := 0; k < 4; k++ {
				bits := binary.LittleEndian.Uint32(buf[base+k*4 : base+k*4+4])
				out[i][k] = float64(math.Float32frombits(bits))
			}
		case skprnCompUByte:
			for k := 0; k < 4; k++ {
				out[i][k] = float64(buf[base+k]) / 255.0
			}
		case skprnCompUShort:
			for k := 0; k < 4; k++ {
				out[i][k] = float64(binary.LittleEndian.Uint16(buf[base+k*2:base+k*2+2])) / 65535.0
			}
		}
	}
	return out, true
}

// skprnCollectVertexInfluences collects all positive finite (joint, weight) pairs across
// all attribute sets for vertex v, merging duplicate joint indices and sorting deterministically.
func skprnCollectVertexInfluences(jointSets [][][4]uint32, weightSets [][][4]float64, v int) ([]skprnInfluence, map[uint32]float64) {
	byJoint := make(map[uint32]float64, 4*len(jointSets))
	for s := range jointSets {
		jv := jointSets[s][v]
		wv := weightSets[s][v]
		for slot := 0; slot < 4; slot++ {
			w := wv[slot]
			if math.IsNaN(w) || math.IsInf(w, 0) || w <= 0 {
				continue
			}
			byJoint[jv[slot]] += w
		}
	}
	infs := make([]skprnInfluence, 0, len(byJoint))
	for j, w := range byJoint {
		if w > 0 {
			infs = append(infs, skprnInfluence{joint: j, weight: w})
		}
	}
	skprnSortInfluences(infs)
	return infs, byJoint
}

func skprnSortInfluences(infs []skprnInfluence) {
	sort.Slice(infs, func(i, j int) bool {
		if infs[i].weight != infs[j].weight {
			return infs[i].weight > infs[j].weight
		}
		return infs[i].joint < infs[j].joint
	})
}

func skprnPruneVertex(infs []skprnInfluence, opts SkinPruneOptions) []skprnInfluence {
	if len(infs) == 0 {
		return []skprnInfluence{{joint: 0, weight: 1.0}}
	}

	// Clean: drop weights below threshold while always keeping the single strongest bone.
	kept := make([]skprnInfluence, 0, len(infs))
	kept = append(kept, infs[0])
	for i := 1; i < len(infs); i++ {
		if infs[i].weight >= opts.Threshold {
			kept = append(kept, infs[i])
		}
	}

	// Limit Total: keep at most MaxInfluences strongest bones.
	if len(kept) > opts.MaxInfluences {
		kept = kept[:opts.MaxInfluences]
	}

	// Normalize All: scale surviving weights to sum to 1.0.
	var sum float64
	for _, inf := range kept {
		sum += inf.weight
	}
	if sum <= 0 {
		return []skprnInfluence{{joint: kept[0].joint, weight: 1.0}}
	}
	inv := 1.0 / sum
	for i := range kept {
		kept[i].weight *= inv
	}

	// Optional Quantize: snap weights to integer multiples of 1/N preserving exact sum 1.0.
	if opts.Quantize > 0 {
		kept = skprnQuantizeInfluences(kept, opts.Quantize)
	}

	// Integer storage: snap to the format's normalized steps with the same largest-remainder rule, so the stored integers sum exactly to 255 or 65535.
	if steps := skprnWeightSteps(opts.WeightFormat); steps > 0 {
		kept = skprnQuantizeInfluences(kept, steps)
	}

	return kept
}

// skprnQuantizeInfluences uses the largest-remainder (Hamilton) method so integer
// ticks sum strictly to steps and final weights sum to 1.0.
func skprnQuantizeInfluences(infs []skprnInfluence, steps int) []skprnInfluence {
	type qEntry struct {
		idx   int
		joint uint32
		origW float64
		ticks int
		rem   float64
	}
	entries := make([]qEntry, len(infs))
	sumTicks := 0
	for i, inf := range infs {
		scaled := inf.weight * float64(steps)
		fl := int(math.Floor(scaled))
		entries[i] = qEntry{
			idx:   i,
			joint: inf.joint,
			origW: inf.weight,
			ticks: fl,
			rem:   scaled - float64(fl),
		}
		sumTicks += fl
	}

	deficit := steps - sumTicks
	if deficit > 0 {
		order := make([]int, len(entries))
		for i := range order {
			order[i] = i
		}
		sort.Slice(order, func(a, b int) bool {
			ea, eb := entries[order[a]], entries[order[b]]
			if ea.rem != eb.rem {
				return ea.rem > eb.rem
			}
			if ea.origW != eb.origW {
				return ea.origW > eb.origW
			}
			return ea.joint < eb.joint
		})
		for i := 0; i < deficit && i < len(order); i++ {
			entries[order[i]].ticks++
		}
	}

	out := make([]skprnInfluence, 0, len(entries))
	invSteps := 1.0 / float64(steps)
	for _, e := range entries {
		if e.ticks > 0 {
			out = append(out, skprnInfluence{
				joint:  e.joint,
				weight: float64(e.ticks) * invSteps,
			})
		}
	}
	if len(out) == 0 {
		return []skprnInfluence{{joint: infs[0].joint, weight: 1.0}}
	}
	skprnSortInfluences(out)
	return out
}

func skprnRecordHistogram(h *SkinPruneHistogram, count int) {
	switch {
	case count <= 0:
		h.Zero++
	case count == 1:
		h.One++
	case count == 2:
		h.Two++
	case count == 3:
		h.Three++
	default:
		h.FourPlus++
	}
}

func skprnVertexMaxWeightError(orig map[uint32]float64, pruned []skprnInfluence) float64 {
	after := make(map[uint32]float64, len(pruned))
	for _, inf := range pruned {
		after[inf.joint] = inf.weight
	}
	var maxErr float64
	for j, ow := range orig {
		if d := math.Abs(after[j] - ow); d > maxErr {
			maxErr = d
		}
	}
	for j, aw := range after {
		if _, exists := orig[j]; !exists {
			if d := math.Abs(aw); d > maxErr {
				maxErr = d
			}
		}
	}
	return maxErr
}
