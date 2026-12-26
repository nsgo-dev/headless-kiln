package authorbuild

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

const (
	mbfxGLBMagic   uint32 = 0x46546C67 // "glTF"
	mbfxGLBVersion uint32 = 2
	mbfxChunkJSON  uint32 = 0x4E4F534A // "JSON"
	mbfxChunkBIN   uint32 = 0x004E4942 // "BIN\0"

	mbfxCompByte          = 5120
	mbfxCompUnsignedByte  = 5121
	mbfxCompShort         = 5122
	mbfxCompUnsignedShort = 5123
	mbfxCompUnsignedInt   = 5125
	mbfxCompFloat         = 5126
)

// MeshBoundsFixOptions configures FixMeshBoundsGLB and FixMeshBoundsGLBBytes.
type MeshBoundsFixOptions struct {
	// Pad symmetrically expands POSITION accessor bounds (min -= Pad, max += Pad)
	// in world-space metres for vertex-shader displacement or skinned-mesh frustum culling safety.
	Pad float64
	// AllAccessors recomputes min/max for every numeric accessor, not only
	// primitive POSITION and animation sampler input accessors.
	AllAccessors bool
	// CheckOnly audits bounds without writing an output GLB, setting Pass = (FixedCount == 0).
	CheckOnly bool
}

// DefaultMeshBoundsFixOptions returns the default options for FixMeshBoundsGLB.
func DefaultMeshBoundsFixOptions() MeshBoundsFixOptions {
	return MeshBoundsFixOptions{
		Pad:          0,
		AllAccessors: false,
		CheckOnly:    false,
	}
}

// MeshBoundsFixAccessor describes one inspected glTF accessor's bounds audit and repair.
type MeshBoundsFixAccessor struct {
	Index         int       `json:"index"`
	Role          string    `json:"role"`
	Type          string    `json:"type"`
	ComponentType int       `json:"componentType"`
	Count         int       `json:"count"`
	Padded        bool      `json:"padded,omitempty"`
	MissingBefore bool      `json:"missingBefore,omitempty"`
	StaleBefore   bool      `json:"staleBefore,omitempty"`
	Fixed         bool      `json:"fixed"`
	MaxDrift      float64   `json:"maxDrift,omitempty"`
	BeforeMin     []float64 `json:"beforeMin,omitempty"`
	BeforeMax     []float64 `json:"beforeMax,omitempty"`
	AfterMin      []float64 `json:"afterMin"`
	AfterMax      []float64 `json:"afterMax"`
}

// MeshBoundsFixReport summarizes a FixMeshBoundsGLB or FixMeshBoundsGLBBytes run.
type MeshBoundsFixReport struct {
	Input          string                  `json:"input,omitempty"`
	Output         string                  `json:"output,omitempty"`
	TotalAccessors int                     `json:"totalAccessors"`
	InspectedCount int                     `json:"inspectedCount"`
	FixedCount     int                     `json:"fixedCount"`
	MissingBefore  int                     `json:"missingBefore"`
	StaleBefore    int                     `json:"staleBefore"`
	Pad            float64                 `json:"pad"`
	MaxDrift       float64                 `json:"maxDrift"`
	Pass           bool                    `json:"pass"`
	Accessors      []MeshBoundsFixAccessor `json:"accessors,omitempty"`
}

type mbfxChunk struct {
	ChunkType uint32 `json:"-" yaml:"-" xml:"-"`
	Data      []byte `json:"-" yaml:"-" xml:"-"`
}

type mbfxGLBContainer struct {
	doc         map[string]json.RawMessage
	extraChunks []mbfxChunk
	binChunk    []byte
}

type mbfxBufferView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	ByteStride int `json:"byteStride"`
}

type mbfxSparseIndices struct {
	BufferView    int `json:"bufferView"`
	ByteOffset    int `json:"byteOffset"`
	ComponentType int `json:"componentType"`
}

type mbfxSparseValues struct {
	BufferView int `json:"bufferView"`
	ByteOffset int `json:"byteOffset"`
}

type mbfxSparse struct {
	Count   int               `json:"count"`
	Indices mbfxSparseIndices `json:"indices"`
	Values  mbfxSparseValues  `json:"values"`
}

type mbfxAccessorMeta struct {
	BufferView    *int        `json:"bufferView"`
	ByteOffset    int         `json:"byteOffset"`
	ComponentType int         `json:"componentType"`
	Count         int         `json:"count"`
	Type          string      `json:"type"`
	Min           []float64   `json:"min"`
	Max           []float64   `json:"max"`
	Sparse        *mbfxSparse `json:"sparse"`
}

// FixMeshBoundsGLB reads a GLB from inPath, audits and optionally repairs accessor min/max bounds,
// and writes the repaired GLB to outPath unless opts.CheckOnly is true.
func FixMeshBoundsGLB(inPath, outPath string, opts MeshBoundsFixOptions) (MeshBoundsFixReport, error) {
	if inPath == "" {
		return MeshBoundsFixReport{}, errors.New("meshboundsfix: input path is required")
	}
	if !opts.CheckOnly && outPath == "" {
		return MeshBoundsFixReport{}, errors.New("meshboundsfix: output path is required unless check-only is set")
	}
	inBytes, err := os.ReadFile(inPath)
	if err != nil {
		return MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: read %s: %w", inPath, err)
	}
	outBytes, rep, err := FixMeshBoundsGLBBytes(inBytes, opts)
	if err != nil {
		return MeshBoundsFixReport{}, err
	}
	rep.Input = inPath
	if !opts.CheckOnly {
		if dir := filepath.Dir(outPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: create output dir: %w", err)
			}
		}
		if err := os.WriteFile(outPath, outBytes, 0o644); err != nil {
			return MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: write %s: %w", outPath, err)
		}
		rep.Output = outPath
	}
	return rep, nil
}

// FixMeshBoundsGLBBytes audits and repairs glTF accessor min/max bounds in GLB bytes
// while preserving the GLB BIN chunk byte-for-byte identically.
func FixMeshBoundsGLBBytes(in []byte, opts MeshBoundsFixOptions) ([]byte, MeshBoundsFixReport, error) {
	if math.IsNaN(opts.Pad) || math.IsInf(opts.Pad, 0) || opts.Pad < 0 {
		return nil, MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: pad must be finite and >= 0, got %v", opts.Pad)
	}

	c, err := mbfxUnpackGLB(in)
	if err != nil {
		return nil, MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: %w", err)
	}

	var rawAccessors []map[string]json.RawMessage
	if raw, ok := c.doc["accessors"]; ok && len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &rawAccessors); err != nil {
			return nil, MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: decode accessors: %w", err)
		}
	}

	var bufferViews []mbfxBufferView
	if raw, ok := c.doc["bufferViews"]; ok && len(raw) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &bufferViews); err != nil {
			return nil, MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: decode bufferViews: %w", err)
		}
	}

	posSet, err := mbfxCollectPositionAccessors(c.doc)
	if err != nil {
		return nil, MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: %w", err)
	}
	animInputSet, err := mbfxCollectAnimationInputAccessors(c.doc)
	if err != nil {
		return nil, MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: %w", err)
	}

	rep := MeshBoundsFixReport{
		TotalAccessors: len(rawAccessors),
		Pad:            opts.Pad,
		Accessors:      make([]MeshBoundsFixAccessor, 0),
	}

	for i := range rawAccessors {
		isPos := posSet[i]
		isAnim := animInputSet[i]
		if !isPos && !isAnim && !opts.AllAccessors {
			continue
		}

		accBytes, err := json.Marshal(rawAccessors[i])
		if err != nil {
			return nil, MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: accessor %d marshal: %w", i, err)
		}
		var meta mbfxAccessorMeta
		if err := json.Unmarshal(accBytes, &meta); err != nil {
			return nil, MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: accessor %d decode: %w", i, err)
		}
		if meta.Count <= 0 {
			continue
		}

		numComp, ok := mbfxTypeComponents(meta.Type)
		if !ok {
			if !isPos && !isAnim {
				continue
			}
			return nil, MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: accessor %d unsupported type %q", i, meta.Type)
		}
		if _, ok := mbfxComponentSize(meta.ComponentType); !ok {
			if !isPos && !isAnim {
				continue
			}
			return nil, MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: accessor %d unsupported componentType %d", i, meta.ComponentType)
		}

		afterMin, afterMax, err := mbfxComputeAccessorBounds(meta, bufferViews, c.binChunk)
		if err != nil {
			return nil, MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: accessor %d: %w", i, err)
		}

		padded := false
		if isPos && opts.Pad > 0 {
			for k := range numComp {
				afterMin[k] = mbfxNormalizeZero(afterMin[k] - opts.Pad)
				afterMax[k] = mbfxNormalizeZero(afterMax[k] + opts.Pad)
			}
			padded = true
		}

		entry := MeshBoundsFixAccessor{
			Index:         i,
			Role:          mbfxRoleLabel(isPos, isAnim),
			Type:          meta.Type,
			ComponentType: meta.ComponentType,
			Count:         meta.Count,
			Padded:        padded,
			BeforeMin:     meta.Min,
			BeforeMax:     meta.Max,
			AfterMin:      afterMin,
			AfterMax:      afterMax,
		}

		if len(meta.Min) != numComp || len(meta.Max) != numComp {
			entry.MissingBefore = true
			entry.Fixed = true
			rep.MissingBefore++
		} else {
			drift, stale := mbfxBoundsDrift(meta.Min, meta.Max, afterMin, afterMax, meta.ComponentType)
			entry.MaxDrift = drift
			if stale {
				entry.StaleBefore = true
				entry.Fixed = true
				rep.StaleBefore++
				if drift > rep.MaxDrift {
					rep.MaxDrift = drift
				}
			}
		}

		rep.InspectedCount++
		if entry.Fixed {
			rep.FixedCount++
			if !opts.CheckOnly {
				minRaw, err := mbfxMarshalBoundSlice(afterMin, meta.ComponentType)
				if err != nil {
					return nil, MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: accessor %d marshal min: %w", i, err)
				}
				maxRaw, err := mbfxMarshalBoundSlice(afterMax, meta.ComponentType)
				if err != nil {
					return nil, MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: accessor %d marshal max: %w", i, err)
				}
				rawAccessors[i]["min"] = minRaw
				rawAccessors[i]["max"] = maxRaw
			}
		}

		rep.Accessors = append(rep.Accessors, entry)
	}

	if opts.CheckOnly {
		rep.Pass = rep.FixedCount == 0
		return nil, rep, nil
	}

	rep.Pass = true
	if len(rawAccessors) > 0 && rep.FixedCount > 0 {
		encoded, err := json.Marshal(rawAccessors)
		if err != nil {
			return nil, MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: marshal accessors: %w", err)
		}
		c.doc["accessors"] = encoded
	}

	outGLB, err := mbfxPackGLB(c)
	if err != nil {
		return nil, MeshBoundsFixReport{}, fmt.Errorf("meshboundsfix: %w", err)
	}
	return outGLB, rep, nil
}

func mbfxRoleLabel(isPos, isAnim bool) string {
	switch {
	case isPos && isAnim:
		return "POSITION+ANIMATION_INPUT"
	case isPos:
		return "POSITION"
	case isAnim:
		return "ANIMATION_INPUT"
	default:
		return "ACCESSOR"
	}
}

func mbfxCollectPositionAccessors(doc map[string]json.RawMessage) (map[int]bool, error) {
	out := make(map[int]bool)
	raw, ok := doc["meshes"]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return out, nil
	}
	var meshes []struct {
		Primitives []struct {
			Attributes map[string]int `json:"attributes"`
		} `json:"primitives"`
	}
	if err := json.Unmarshal(raw, &meshes); err != nil {
		return nil, fmt.Errorf("decode meshes: %w", err)
	}
	for _, m := range meshes {
		for _, p := range m.Primitives {
			if idx, ok := p.Attributes["POSITION"]; ok && idx >= 0 {
				out[idx] = true
			}
		}
	}
	return out, nil
}

func mbfxCollectAnimationInputAccessors(doc map[string]json.RawMessage) (map[int]bool, error) {
	out := make(map[int]bool)
	raw, ok := doc["animations"]
	if !ok || len(raw) == 0 || string(raw) == "null" {
		return out, nil
	}
	var anims []struct {
		Samplers []struct {
			Input *int `json:"input"`
		} `json:"samplers"`
	}
	if err := json.Unmarshal(raw, &anims); err != nil {
		return nil, fmt.Errorf("decode animations: %w", err)
	}
	for _, a := range anims {
		for _, s := range a.Samplers {
			if s.Input != nil && *s.Input >= 0 {
				out[*s.Input] = true
			}
		}
	}
	return out, nil
}

func mbfxTypeComponents(accType string) (int, bool) {
	switch accType {
	case "SCALAR":
		return 1, true
	case "VEC2":
		return 2, true
	case "VEC3":
		return 3, true
	case "VEC4":
		return 4, true
	case "MAT2":
		return 4, true
	case "MAT3":
		return 9, true
	case "MAT4":
		return 16, true
	default:
		return 0, false
	}
}

func mbfxComponentSize(compType int) (int, bool) {
	switch compType {
	case mbfxCompByte, mbfxCompUnsignedByte:
		return 1, true
	case mbfxCompShort, mbfxCompUnsignedShort:
		return 2, true
	case mbfxCompUnsignedInt, mbfxCompFloat:
		return 4, true
	default:
		return 0, false
	}
}

// mbfxElementLayout returns the packed element byte size and per-component byte offsets
// within one element, accounting for glTF 2.0 MAT2/MAT3 column alignment rules.
func mbfxElementLayout(accType string, compSize int) (int, []int, error) {
	numComp, ok := mbfxTypeComponents(accType)
	if !ok {
		return 0, nil, fmt.Errorf("unsupported accessor type %q", accType)
	}
	offsets := make([]int, numComp)
	switch accType {
	case "MAT2":
		colStride := ((2*compSize + 3) / 4) * 4
		for col := range 2 {
			for row := range 2 {
				offsets[col*2+row] = col*colStride + row*compSize
			}
		}
		return 2 * colStride, offsets, nil
	case "MAT3":
		colStride := ((3*compSize + 3) / 4) * 4
		for col := range 3 {
			for row := range 3 {
				offsets[col*3+row] = col*colStride + row*compSize
			}
		}
		return 3 * colStride, offsets, nil
	default:
		for i := range numComp {
			offsets[i] = i * compSize
		}
		return numComp * compSize, offsets, nil
	}
}

func mbfxReadComponent(buf []byte, off int, compType int) (float64, error) {
	switch compType {
	case mbfxCompByte:
		return float64(int8(buf[off])), nil
	case mbfxCompUnsignedByte:
		return float64(buf[off]), nil
	case mbfxCompShort:
		return float64(int16(binary.LittleEndian.Uint16(buf[off : off+2]))), nil
	case mbfxCompUnsignedShort:
		return float64(binary.LittleEndian.Uint16(buf[off : off+2])), nil
	case mbfxCompUnsignedInt:
		return float64(binary.LittleEndian.Uint32(buf[off : off+4])), nil
	case mbfxCompFloat:
		v := float64(math.Float32frombits(binary.LittleEndian.Uint32(buf[off : off+4])))
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, fmt.Errorf("non-finite float32 value %v", v)
		}
		return mbfxNormalizeZero(v), nil
	default:
		return 0, fmt.Errorf("unsupported componentType %d", compType)
	}
}

func mbfxComputeAccessorBounds(meta mbfxAccessorMeta, bufferViews []mbfxBufferView, bin []byte) ([]float64, []float64, error) {
	compSize, ok := mbfxComponentSize(meta.ComponentType)
	if !ok {
		return nil, nil, fmt.Errorf("unsupported componentType %d", meta.ComponentType)
	}
	elemSize, compOffsets, err := mbfxElementLayout(meta.Type, compSize)
	if err != nil {
		return nil, nil, err
	}
	numComp := len(compOffsets)

	// Decode base values (or zeros if bufferView is omitted per glTF 2.0 spec).
	values := make([]float64, meta.Count*numComp)
	if meta.BufferView != nil {
		bvIdx := *meta.BufferView
		if bvIdx < 0 || bvIdx >= len(bufferViews) {
			return nil, nil, fmt.Errorf("bufferView %d out of range", bvIdx)
		}
		bv := bufferViews[bvIdx]
		if bv.Buffer != 0 {
			return nil, nil, fmt.Errorf("bufferView %d references external buffer %d (expected GLB buffer 0)", bvIdx, bv.Buffer)
		}
		stride := bv.ByteStride
		if stride == 0 {
			stride = elemSize
		}
		if stride < elemSize {
			return nil, nil, fmt.Errorf("bufferView %d byteStride %d < element size %d", bvIdx, stride, elemSize)
		}
		if bv.ByteOffset < 0 || meta.ByteOffset < 0 {
			return nil, nil, errors.New("negative byteOffset")
		}
		start := bv.ByteOffset + meta.ByteOffset
		lastEnd := start + (meta.Count-1)*stride + elemSize
		if lastEnd > len(bin) {
			return nil, nil, fmt.Errorf("accessor data [%d:%d] exceeds BIN chunk length %d", start, lastEnd, len(bin))
		}
		if bv.ByteLength > 0 && meta.ByteOffset+(meta.Count-1)*stride+elemSize > bv.ByteLength {
			return nil, nil, fmt.Errorf("accessor data exceeds bufferView %d byteLength %d", bvIdx, bv.ByteLength)
		}
		for i := range meta.Count {
			elemOff := start + i*stride
			dst := i * numComp
			for c := range numComp {
				v, err := mbfxReadComponent(bin, elemOff+compOffsets[c], meta.ComponentType)
				if err != nil {
					return nil, nil, fmt.Errorf("element %d component %d: %w", i, c, err)
				}
				values[dst+c] = v
			}
		}
	}

	// Apply sparse overrides if present.
	if meta.Sparse != nil && meta.Sparse.Count > 0 {
		sp := meta.Sparse
		if sp.Indices.BufferView < 0 || sp.Indices.BufferView >= len(bufferViews) {
			return nil, nil, fmt.Errorf("sparse indices bufferView %d out of range", sp.Indices.BufferView)
		}
		if sp.Values.BufferView < 0 || sp.Values.BufferView >= len(bufferViews) {
			return nil, nil, fmt.Errorf("sparse values bufferView %d out of range", sp.Values.BufferView)
		}
		idxBV := bufferViews[sp.Indices.BufferView]
		valBV := bufferViews[sp.Values.BufferView]
		if idxBV.Buffer != 0 || valBV.Buffer != 0 {
			return nil, nil, errors.New("sparse bufferView references non-zero buffer")
		}
		idxSize, ok := mbfxComponentSize(sp.Indices.ComponentType)
		if !ok || (sp.Indices.ComponentType != mbfxCompUnsignedByte &&
			sp.Indices.ComponentType != mbfxCompUnsignedShort &&
			sp.Indices.ComponentType != mbfxCompUnsignedInt) {
			return nil, nil, fmt.Errorf("unsupported sparse index componentType %d", sp.Indices.ComponentType)
		}
		idxStart := idxBV.ByteOffset + sp.Indices.ByteOffset
		valStart := valBV.ByteOffset + sp.Values.ByteOffset
		if idxStart < 0 || idxStart+sp.Count*idxSize > len(bin) {
			return nil, nil, errors.New("sparse indices exceed BIN chunk length")
		}
		if valStart < 0 || valStart+sp.Count*elemSize > len(bin) {
			return nil, nil, errors.New("sparse values exceed BIN chunk length")
		}
		for s := range sp.Count {
			idxVal, err := mbfxReadComponent(bin, idxStart+s*idxSize, sp.Indices.ComponentType)
			if err != nil {
				return nil, nil, fmt.Errorf("sparse index %d: %w", s, err)
			}
			elemIdx := int(idxVal)
			if elemIdx < 0 || elemIdx >= meta.Count {
				return nil, nil, fmt.Errorf("sparse index %d out of accessor range [0,%d)", elemIdx, meta.Count)
			}
			valOff := valStart + s*elemSize
			dst := elemIdx * numComp
			for c := range numComp {
				v, err := mbfxReadComponent(bin, valOff+compOffsets[c], meta.ComponentType)
				if err != nil {
					return nil, nil, fmt.Errorf("sparse value %d component %d: %w", s, c, err)
				}
				values[dst+c] = v
			}
		}
	}

	minVals := make([]float64, numComp)
	maxVals := make([]float64, numComp)
	copy(minVals, values[:numComp])
	copy(maxVals, values[:numComp])
	for i := 1; i < meta.Count; i++ {
		base := i * numComp
		for c := range numComp {
			v := values[base+c]
			if v < minVals[c] {
				minVals[c] = v
			}
			if v > maxVals[c] {
				maxVals[c] = v
			}
		}
	}
	for c := range numComp {
		minVals[c] = mbfxNormalizeZero(minVals[c])
		maxVals[c] = mbfxNormalizeZero(maxVals[c])
	}
	return minVals, maxVals, nil
}

func mbfxNormalizeZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mbfxBoundsDrift(beforeMin, beforeMax, afterMin, afterMax []float64, compType int) (float64, bool) {
	maxDrift := 0.0
	stale := false
	for i := range afterMin {
		dMin := math.Abs(beforeMin[i] - afterMin[i])
		dMax := math.Abs(beforeMax[i] - afterMax[i])
		if dMin > maxDrift {
			maxDrift = dMin
		}
		if dMax > maxDrift {
			maxDrift = dMax
		}
		if compType == mbfxCompFloat {
			tolMin := 1e-6 * math.Max(1.0, math.Abs(afterMin[i]))
			tolMax := 1e-6 * math.Max(1.0, math.Abs(afterMax[i]))
			if dMin > tolMin || dMax > tolMax {
				stale = true
			}
		} else {
			if dMin > 0 || dMax > 0 {
				stale = true
			}
		}
	}
	return maxDrift, stale
}

func mbfxMarshalBoundSlice(vals []float64, compType int) (json.RawMessage, error) {
	switch compType {
	case mbfxCompFloat:
		f32 := make([]float32, len(vals))
		for i, v := range vals {
			fv := float32(v)
			if fv == 0 {
				fv = 0
			}
			f32[i] = fv
		}
		return json.Marshal(f32)
	case mbfxCompUnsignedInt:
		u64 := make([]uint64, len(vals))
		for i, v := range vals {
			u64[i] = uint64(math.Round(v))
		}
		return json.Marshal(u64)
	default:
		i64 := make([]int64, len(vals))
		for i, v := range vals {
			i64[i] = int64(math.Round(v))
		}
		return json.Marshal(i64)
	}
}

func mbfxUnpackGLB(glb []byte) (*mbfxGLBContainer, error) {
	if len(glb) < 20 {
		return nil, diag.ErrNotGLB
	}
	magic := binary.LittleEndian.Uint32(glb[0:4])
	version := binary.LittleEndian.Uint32(glb[4:8])
	totalLen := binary.LittleEndian.Uint32(glb[8:12])
	if magic != mbfxGLBMagic {
		return nil, fmt.Errorf("invalid GLB magic 0x%08x", magic)
	}
	if version != mbfxGLBVersion {
		return nil, fmt.Errorf("unsupported GLB version %d (want 2)", version)
	}
	if int(totalLen) > len(glb) || totalLen < 20 {
		return nil, fmt.Errorf("truncated GLB (header length %d, file bytes %d)", totalLen, len(glb))
	}

	c := &mbfxGLBContainer{}
	offset := 12
	foundJSON := false
	for offset+8 <= int(totalLen) {
		chunkLen := int(binary.LittleEndian.Uint32(glb[offset : offset+4]))
		chunkType := binary.LittleEndian.Uint32(glb[offset+4 : offset+8])
		offset += 8
		if chunkLen < 0 || offset+chunkLen > int(totalLen) {
			return nil, fmt.Errorf("truncated GLB chunk (type 0x%08x, len %d)", chunkType, chunkLen)
		}
		chunkData := glb[offset : offset+chunkLen]
		offset += chunkLen

		if chunkType == mbfxChunkJSON && !foundJSON {
			var doc map[string]json.RawMessage
			if err := json.Unmarshal(chunkData, &doc); err != nil {
				return nil, fmt.Errorf("decode glTF JSON chunk: %w", err)
			}
			c.doc = doc
			foundJSON = true
		} else {
			cp := make([]byte, len(chunkData))
			copy(cp, chunkData)
			c.extraChunks = append(c.extraChunks, mbfxChunk{
				ChunkType: chunkType,
				Data:      cp,
			})
			if chunkType == mbfxChunkBIN && c.binChunk == nil {
				c.binChunk = cp
			}
		}
	}
	if !foundJSON {
		return nil, errors.New("GLB missing JSON chunk")
	}
	return c, nil
}

func mbfxPackGLB(c *mbfxGLBContainer) ([]byte, error) {
	jsonBytes, err := json.Marshal(c.doc)
	if err != nil {
		return nil, fmt.Errorf("marshal glTF JSON: %w", err)
	}
	jsonPadded := mbfxPadChunk(jsonBytes, 0x20)

	totalLen := 12 + 8 + len(jsonPadded)
	paddedExtra := make([]mbfxChunk, len(c.extraChunks))
	for i, ch := range c.extraChunks {
		padByte := byte(0x00)
		if ch.ChunkType == mbfxChunkJSON {
			padByte = 0x20
		}
		padded := mbfxPadChunk(ch.Data, padByte)
		paddedExtra[i] = mbfxChunk{ChunkType: ch.ChunkType, Data: padded}
		totalLen += 8 + len(padded)
	}

	out := make([]byte, totalLen)
	binary.LittleEndian.PutUint32(out[0:4], mbfxGLBMagic)
	binary.LittleEndian.PutUint32(out[4:8], mbfxGLBVersion)
	binary.LittleEndian.PutUint32(out[8:12], uint32(totalLen))

	pos := 12
	binary.LittleEndian.PutUint32(out[pos:pos+4], uint32(len(jsonPadded)))
	binary.LittleEndian.PutUint32(out[pos+4:pos+8], mbfxChunkJSON)
	pos += 8
	copy(out[pos:pos+len(jsonPadded)], jsonPadded)
	pos += len(jsonPadded)

	for _, ch := range paddedExtra {
		binary.LittleEndian.PutUint32(out[pos:pos+4], uint32(len(ch.Data)))
		binary.LittleEndian.PutUint32(out[pos+4:pos+8], ch.ChunkType)
		pos += 8
		copy(out[pos:pos+len(ch.Data)], ch.Data)
		pos += len(ch.Data)
	}
	return out, nil
}

func mbfxPadChunk(data []byte, pad byte) []byte {
	rem := len(data) % 4
	if rem == 0 {
		return data
	}
	padLen := 4 - rem
	out := make([]byte, len(data)+padLen)
	copy(out, data)
	for i := len(data); i < len(out); i++ {
		out[i] = pad
	}
	return out
}
