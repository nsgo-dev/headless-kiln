package authormeshsplit

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
)

const (
	mskcGLBMagic   = uint32(0x46546C67) // "glTF"
	mskcGLBVersion = uint32(2)
	mskcChunkJSON  = uint32(0x4E4F534A) // "JSON"
	mskcChunkBIN   = uint32(0x004E4942) // "BIN\0"

	mskcCompUnsignedByte  = 5121
	mskcCompUnsignedShort = 5123
	mskcCompUnsignedInt   = 5125
	mskcCompFloat         = 5126

	mskcZeroWeightEps = 1e-6
)

// MeshSkinCheckOptions configures CheckMeshSkinGLB and CheckMeshSkinGLBBytes validation gates.
type MeshSkinCheckOptions struct {
	// Tolerance is the maximum allowed |sum(weights) - 1.0| per skinned vertex (must be > 0).
	Tolerance float64
	// MaxJoints fails the gate when > 0 and TotalJoints exceeds MaxJoints.
	MaxJoints int
	// RequireSkin fails the gate when true and SkinCount == 0.
	RequireSkin bool
	// StrictWeights fails the gate on any weight or joint-index defect.
	StrictWeights bool
}

// DefaultMeshSkinCheckOptions returns the default skin check options.
func DefaultMeshSkinCheckOptions() MeshSkinCheckOptions {
	return MeshSkinCheckOptions{
		Tolerance:     1e-3,
		MaxJoints:     0,
		RequireSkin:   false,
		StrictWeights: true,
	}
}

// MeshSkinCheckReport summarizes skinning, bone-weight, joint-index, and budget diagnostics for a GLB asset.
type MeshSkinCheckReport struct {
	Input                  string   `json:"input,omitempty"`
	FileBytes              int64    `json:"fileBytes,omitempty"`
	SkinCount              int      `json:"skinCount"`
	TotalJoints            int      `json:"totalJoints"`
	UsedJoints             int      `json:"usedJoints"`
	UnusedJoints           int      `json:"unusedJoints"`
	SkinnedPrimitives      int      `json:"skinnedPrimitives"`
	SkinnedVertices        int      `json:"skinnedVertices"`
	UnskinnedPrimitives    int      `json:"unskinnedPrimitives"`
	UnnormalizedVertices   int      `json:"unnormalizedVertices"`
	ZeroWeightVertices     int      `json:"zeroWeightVertices"`
	NegativeWeightVertices int      `json:"negativeWeightVertices"`
	NaNWeightVertices      int      `json:"nanWeightVertices"`
	OutOfRangeJointVerts   int      `json:"outOfRangeJointVerts"`
	MaxWeightSumError      float64  `json:"maxWeightSumError"`
	MaxInfluencesPerVert   int      `json:"maxInfluencesPerVert"`
	AvgInfluencesPerVert   float64  `json:"avgInfluencesPerVert"`
	JointNames             []string `json:"jointNames,omitempty"`
	Violations             []string `json:"violations,omitempty"`
	Pass                   bool     `json:"pass"`
}

type mskcBuffer struct {
	URI        string `json:"uri"`
	ByteLength int    `json:"byteLength"`
}

type mskcBufferView struct {
	Buffer     int `json:"buffer"`
	ByteOffset int `json:"byteOffset"`
	ByteLength int `json:"byteLength"`
	ByteStride int `json:"byteStride"`
}

type mskcAccessor struct {
	BufferView    *int   `json:"bufferView"`
	ByteOffset    int    `json:"byteOffset"`
	ComponentType int    `json:"componentType"`
	Count         int    `json:"count"`
	Type          string `json:"type"`
	Normalized    bool   `json:"normalized"`
}

type mskcPrimitive struct {
	Attributes map[string]int `json:"attributes"`
}

type mskcMesh struct {
	Name       string          `json:"name"`
	Primitives []mskcPrimitive `json:"primitives"`
}

type mskcNode struct {
	Name string `json:"name"`
	Mesh *int   `json:"mesh"`
	Skin *int   `json:"skin"`
}

type mskcSkin struct {
	Name   string `json:"name"`
	Joints []int  `json:"joints"`
}

type mskcGLTFDoc struct {
	Buffers     []mskcBuffer     `json:"buffers"`
	BufferViews []mskcBufferView `json:"bufferViews"`
	Accessors   []mskcAccessor   `json:"accessors"`
	Meshes      []mskcMesh       `json:"meshes"`
	Nodes       []mskcNode       `json:"nodes"`
	Skins       []mskcSkin       `json:"skins"`
}

func mskcValidateOptions(opts MeshSkinCheckOptions) error {
	if math.IsNaN(opts.Tolerance) || math.IsInf(opts.Tolerance, 0) || opts.Tolerance <= 0 {
		return fmt.Errorf("meshskincheck: tolerance must be finite and > 0, got %v", opts.Tolerance)
	}
	if opts.MaxJoints < 0 {
		return fmt.Errorf("meshskincheck: max-joints must be >= 0, got %d", opts.MaxJoints)
	}
	return nil
}

func mskcParseGLB(in []byte) (mskcGLTFDoc, []byte, error) {
	if len(in) < 12 {
		return mskcGLTFDoc{}, nil, errors.New("meshskincheck: input too short to be a valid GLB")
	}
	magic := binary.LittleEndian.Uint32(in[0:4])
	version := binary.LittleEndian.Uint32(in[4:8])
	totalLen := binary.LittleEndian.Uint32(in[8:12])
	if magic != mskcGLBMagic {
		return mskcGLTFDoc{}, nil, fmt.Errorf("meshskincheck: invalid GLB magic 0x%08x", magic)
	}
	if version != mskcGLBVersion {
		return mskcGLTFDoc{}, nil, fmt.Errorf("meshskincheck: unsupported GLB version %d", version)
	}
	if int(totalLen) < 12 || int(totalLen) > len(in) {
		return mskcGLTFDoc{}, nil, fmt.Errorf("meshskincheck: invalid GLB length %d (file size %d)", totalLen, len(in))
	}

	var (
		doc     mskcGLTFDoc
		hasJSON bool
		binData []byte
	)

	offset := 12
	for offset+8 <= int(totalLen) {
		chunkLen := int(binary.LittleEndian.Uint32(in[offset : offset+4]))
		chunkType := binary.LittleEndian.Uint32(in[offset+4 : offset+8])
		offset += 8
		if chunkLen < 0 || offset+chunkLen > int(totalLen) {
			return mskcGLTFDoc{}, nil, fmt.Errorf("meshskincheck: truncated GLB chunk at offset %d", offset-8)
		}
		chunkData := in[offset : offset+chunkLen]
		offset += chunkLen

		switch chunkType {
		case mskcChunkJSON:
			if err := json.Unmarshal(chunkData, &doc); err != nil {
				return mskcGLTFDoc{}, nil, fmt.Errorf("meshskincheck: decode GLB JSON chunk: %w", err)
			}
			hasJSON = true
		case mskcChunkBIN:
			if binData == nil {
				binData = chunkData
			}
		}
	}

	if !hasJSON {
		return mskcGLTFDoc{}, nil, errors.New("meshskincheck: GLB missing JSON chunk")
	}
	return doc, binData, nil
}

func mskcResolveBuffer(doc *mskcGLTFDoc, binData []byte, bufIdx int) ([]byte, error) {
	if bufIdx < 0 || bufIdx >= len(doc.Buffers) {
		if bufIdx == 0 && len(doc.Buffers) == 0 && binData != nil {
			return binData, nil
		}
		return nil, fmt.Errorf("meshskincheck: buffer index %d out of range (count=%d)", bufIdx, len(doc.Buffers))
	}
	uri := strings.TrimSpace(doc.Buffers[bufIdx].URI)
	if uri == "" {
		if bufIdx == 0 {
			return binData, nil
		}
		return nil, fmt.Errorf("meshskincheck: buffer %d has no URI and no BIN chunk", bufIdx)
	}
	if strings.HasPrefix(uri, "data:") {
		_, payload, ok := strings.Cut(uri, ",")
		if !ok {
			return nil, fmt.Errorf("meshskincheck: malformed data URI in buffer %d", bufIdx)
		}
		decoded, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			return nil, fmt.Errorf("meshskincheck: decode base64 buffer %d: %w", bufIdx, err)
		}
		return decoded, nil
	}
	return nil, fmt.Errorf("meshskincheck: external buffer URI %q is not supported in GLB", uri)
}

func mskcAccessorSlice(doc *mskcGLTFDoc, binData []byte, accIdx int, elemBytes int) (mskcAccessor, []byte, int, int, error) {
	if accIdx < 0 || accIdx >= len(doc.Accessors) {
		return mskcAccessor{}, nil, 0, 0, fmt.Errorf("meshskincheck: accessor index %d out of range", accIdx)
	}
	acc := doc.Accessors[accIdx]
	if acc.Count < 0 {
		return mskcAccessor{}, nil, 0, 0, fmt.Errorf("meshskincheck: accessor %d has negative count %d", accIdx, acc.Count)
	}
	if acc.BufferView == nil {
		return acc, nil, 0, elemBytes, nil
	}
	bvIdx := *acc.BufferView
	if bvIdx < 0 || bvIdx >= len(doc.BufferViews) {
		return mskcAccessor{}, nil, 0, 0, fmt.Errorf("meshskincheck: accessor %d bufferView %d out of range", accIdx, bvIdx)
	}
	bv := doc.BufferViews[bvIdx]
	if bv.ByteOffset < 0 || bv.ByteLength < 0 || acc.ByteOffset < 0 {
		return mskcAccessor{}, nil, 0, 0, fmt.Errorf("meshskincheck: accessor %d has negative byte offset or length", accIdx)
	}
	buf, err := mskcResolveBuffer(doc, binData, bv.Buffer)
	if err != nil {
		return mskcAccessor{}, nil, 0, 0, err
	}
	if bv.ByteOffset+bv.ByteLength > len(buf) {
		return mskcAccessor{}, nil, 0, 0, fmt.Errorf("meshskincheck: bufferView %d exceeds buffer %d length (%d > %d)",
			bvIdx, bv.Buffer, bv.ByteOffset+bv.ByteLength, len(buf))
	}
	stride := bv.ByteStride
	if stride == 0 {
		stride = elemBytes
	}
	if stride < elemBytes {
		return mskcAccessor{}, nil, 0, 0, fmt.Errorf("meshskincheck: bufferView %d byteStride %d < element size %d", bvIdx, stride, elemBytes)
	}
	start := bv.ByteOffset + acc.ByteOffset
	if acc.Count > 0 {
		end := start + (acc.Count-1)*stride + elemBytes
		if end > bv.ByteOffset+bv.ByteLength {
			return mskcAccessor{}, nil, 0, 0, fmt.Errorf("meshskincheck: accessor %d exceeds bufferView %d bounds", accIdx, bvIdx)
		}
	}
	return acc, buf, start, stride, nil
}

func mskcDecodeJointsVec4(doc *mskcGLTFDoc, binData []byte, accIdx int) ([][4]int, error) {
	if accIdx < 0 || accIdx >= len(doc.Accessors) {
		return nil, fmt.Errorf("meshskincheck: JOINTS accessor %d out of range", accIdx)
	}
	accMeta := doc.Accessors[accIdx]
	if accMeta.Type != "VEC4" {
		return nil, fmt.Errorf("meshskincheck: JOINTS accessor %d must have type VEC4, got %q", accIdx, accMeta.Type)
	}
	var elemBytes int
	switch accMeta.ComponentType {
	case mskcCompUnsignedByte:
		elemBytes = 4
	case mskcCompUnsignedShort:
		elemBytes = 8
	case mskcCompUnsignedInt:
		elemBytes = 16
	default:
		return nil, fmt.Errorf("meshskincheck: JOINTS accessor %d has unsupported componentType %d", accIdx, accMeta.ComponentType)
	}

	acc, buf, start, stride, err := mskcAccessorSlice(doc, binData, accIdx, elemBytes)
	if err != nil {
		return nil, err
	}
	out := make([][4]int, acc.Count)
	if buf == nil {
		return out, nil
	}
	for i := range acc.Count {
		base := start + i*stride
		switch acc.ComponentType {
		case mskcCompUnsignedByte:
			out[i] = [4]int{int(buf[base]), int(buf[base+1]), int(buf[base+2]), int(buf[base+3])}
		case mskcCompUnsignedShort:
			out[i] = [4]int{
				int(binary.LittleEndian.Uint16(buf[base : base+2])),
				int(binary.LittleEndian.Uint16(buf[base+2 : base+4])),
				int(binary.LittleEndian.Uint16(buf[base+4 : base+6])),
				int(binary.LittleEndian.Uint16(buf[base+6 : base+8])),
			}
		case mskcCompUnsignedInt:
			out[i] = [4]int{
				int(binary.LittleEndian.Uint32(buf[base : base+4])),
				int(binary.LittleEndian.Uint32(buf[base+4 : base+8])),
				int(binary.LittleEndian.Uint32(buf[base+8 : base+12])),
				int(binary.LittleEndian.Uint32(buf[base+12 : base+16])),
			}
		}
	}
	return out, nil
}

func mskcDecodeWeightsVec4(doc *mskcGLTFDoc, binData []byte, accIdx int) ([][4]float64, error) {
	if accIdx < 0 || accIdx >= len(doc.Accessors) {
		return nil, fmt.Errorf("meshskincheck: WEIGHTS accessor %d out of range", accIdx)
	}
	accMeta := doc.Accessors[accIdx]
	if accMeta.Type != "VEC4" {
		return nil, fmt.Errorf("meshskincheck: WEIGHTS accessor %d must have type VEC4, got %q", accIdx, accMeta.Type)
	}
	var elemBytes int
	switch accMeta.ComponentType {
	case mskcCompFloat:
		elemBytes = 16
	case mskcCompUnsignedByte:
		elemBytes = 4
	case mskcCompUnsignedShort:
		elemBytes = 8
	default:
		return nil, fmt.Errorf("meshskincheck: WEIGHTS accessor %d has unsupported componentType %d", accIdx, accMeta.ComponentType)
	}

	acc, buf, start, stride, err := mskcAccessorSlice(doc, binData, accIdx, elemBytes)
	if err != nil {
		return nil, err
	}
	out := make([][4]float64, acc.Count)
	if buf == nil {
		return out, nil
	}
	for i := range acc.Count {
		base := start + i*stride
		switch acc.ComponentType {
		case mskcCompFloat:
			out[i] = [4]float64{
				float64(math.Float32frombits(binary.LittleEndian.Uint32(buf[base : base+4]))),
				float64(math.Float32frombits(binary.LittleEndian.Uint32(buf[base+4 : base+8]))),
				float64(math.Float32frombits(binary.LittleEndian.Uint32(buf[base+8 : base+12]))),
				float64(math.Float32frombits(binary.LittleEndian.Uint32(buf[base+12 : base+16]))),
			}
		case mskcCompUnsignedByte:
			out[i] = [4]float64{
				float64(buf[base]) / 255.0,
				float64(buf[base+1]) / 255.0,
				float64(buf[base+2]) / 255.0,
				float64(buf[base+3]) / 255.0,
			}
		case mskcCompUnsignedShort:
			out[i] = [4]float64{
				float64(binary.LittleEndian.Uint16(buf[base:base+2])) / 65535.0,
				float64(binary.LittleEndian.Uint16(buf[base+2:base+4])) / 65535.0,
				float64(binary.LittleEndian.Uint16(buf[base+4:base+6])) / 65535.0,
				float64(binary.LittleEndian.Uint16(buf[base+6:base+8])) / 65535.0,
			}
		}
	}
	return out, nil
}

type mskcMeshSkinBinding struct {
	meshIdx int
	skinIdx int // -1 if unskinned
}

type mskcJointKey struct {
	skinIdx  int
	jointIdx int
}

// CheckMeshSkinGLB reads a GLB file from inPath and validates its skins,
// bone weights, joint indices, influence counts, and rig budgets.
// Returns (report, nil) even when Pass is false so callers can emit the full
// report before exiting non-zero.
func CheckMeshSkinGLB(inPath string, opts MeshSkinCheckOptions) (MeshSkinCheckReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshSkinCheckReport{}, errors.New("meshskincheck: input path is required")
	}
	if err := mskcValidateOptions(opts); err != nil {
		return MeshSkinCheckReport{}, err
	}
	raw, err := os.ReadFile(inPath)
	if err != nil {
		return MeshSkinCheckReport{}, fmt.Errorf("meshskincheck: read %s: %w", inPath, err)
	}
	rep, err := CheckMeshSkinGLBBytes(raw, opts)
	if err != nil {
		return MeshSkinCheckReport{}, err
	}
	rep.Input = inPath
	return rep, nil
}

// CheckMeshSkinGLBBytes parses a GLB binary in memory and validates its skins,
// bone weights, joint indices, influence counts, and rig budgets.
// Returns (report, nil) even when Pass is false so callers can emit the full
// report before exiting non-zero.
func CheckMeshSkinGLBBytes(in []byte, opts MeshSkinCheckOptions) (MeshSkinCheckReport, error) {
	if err := mskcValidateOptions(opts); err != nil {
		return MeshSkinCheckReport{}, err
	}
	doc, binData, err := mskcParseGLB(in)
	if err != nil {
		return MeshSkinCheckReport{}, err
	}

	rep := MeshSkinCheckReport{
		FileBytes: int64(len(in)),
		SkinCount: len(doc.Skins),
		Pass:      true,
	}

	jointNameSet := make(map[string]struct{})
	for _, sk := range doc.Skins {
		rep.TotalJoints += len(sk.Joints)
		for _, nodeIdx := range sk.Joints {
			name := ""
			if nodeIdx >= 0 && nodeIdx < len(doc.Nodes) {
				name = strings.TrimSpace(doc.Nodes[nodeIdx].Name)
			}
			if name == "" {
				name = fmt.Sprintf("joint_%d", nodeIdx)
			}
			jointNameSet[name] = struct{}{}
		}
	}
	if len(jointNameSet) > 0 {
		rep.JointNames = make([]string, 0, len(jointNameSet))
		for name := range jointNameSet {
			rep.JointNames = append(rep.JointNames, name)
		}
		sort.Strings(rep.JointNames)
	}

	// Collect unique (meshIdx, skinIdx) bindings from nodes, then any unreferenced meshes.
	var bindings []mskcMeshSkinBinding
	seenBinding := make(map[mskcMeshSkinBinding]bool)
	seenMesh := make(map[int]bool)

	for _, node := range doc.Nodes {
		if node.Mesh == nil {
			continue
		}
		mi := *node.Mesh
		if mi < 0 || mi >= len(doc.Meshes) {
			return MeshSkinCheckReport{}, fmt.Errorf("meshskincheck: node %q references out-of-range mesh %d", node.Name, mi)
		}
		si := -1
		if node.Skin != nil {
			si = *node.Skin
			if si < 0 || si >= len(doc.Skins) {
				return MeshSkinCheckReport{}, fmt.Errorf("meshskincheck: node %q references out-of-range skin %d", node.Name, si)
			}
		}
		seenMesh[mi] = true
		b := mskcMeshSkinBinding{meshIdx: mi, skinIdx: si}
		if !seenBinding[b] {
			seenBinding[b] = true
			bindings = append(bindings, b)
		}
	}
	for mi := range doc.Meshes {
		if !seenMesh[mi] {
			si := -1
			if len(doc.Skins) == 1 {
				si = 0
			}
			bindings = append(bindings, mskcMeshSkinBinding{meshIdx: mi, skinIdx: si})
		}
	}

	usedJoints := make(map[mskcJointKey]struct{})
	var totalInfluences int64

	for _, b := range bindings {
		mesh := doc.Meshes[b.meshIdx]
		for pi, prim := range mesh.Primitives {
			jAcc, hasJ0 := prim.Attributes["JOINTS_0"]
			wAcc, hasW0 := prim.Attributes["WEIGHTS_0"]
			if !hasJ0 && !hasW0 {
				rep.UnskinnedPrimitives++
				continue
			}
			if hasJ0 != hasW0 {
				return MeshSkinCheckReport{}, fmt.Errorf("meshskincheck: mesh %d primitive %d has mismatched JOINTS_0/WEIGHTS_0 attributes", b.meshIdx, pi)
			}

			joints0, err := mskcDecodeJointsVec4(&doc, binData, jAcc)
			if err != nil {
				return MeshSkinCheckReport{}, err
			}
			weights0, err := mskcDecodeWeightsVec4(&doc, binData, wAcc)
			if err != nil {
				return MeshSkinCheckReport{}, err
			}
			if len(joints0) != len(weights0) {
				return MeshSkinCheckReport{}, fmt.Errorf("meshskincheck: mesh %d primitive %d JOINTS_0 count %d != WEIGHTS_0 count %d",
					b.meshIdx, pi, len(joints0), len(weights0))
			}

			// Also decode optional secondary influence sets (JOINTS_1/WEIGHTS_1, etc.).
			extraJoints := make([][][4]int, 0)
			extraWeights := make([][][4]float64, 0)
			for set := 1; ; set++ {
				jk := fmt.Sprintf("JOINTS_%d", set)
				wk := fmt.Sprintf("WEIGHTS_%d", set)
				ejAcc, okJ := prim.Attributes[jk]
				ewAcc, okW := prim.Attributes[wk]
				if !okJ && !okW {
					break
				}
				if okJ != okW {
					return MeshSkinCheckReport{}, fmt.Errorf("meshskincheck: mesh %d primitive %d has mismatched %s/%s attributes", b.meshIdx, pi, jk, wk)
				}
				ej, err := mskcDecodeJointsVec4(&doc, binData, ejAcc)
				if err != nil {
					return MeshSkinCheckReport{}, err
				}
				ew, err := mskcDecodeWeightsVec4(&doc, binData, ewAcc)
				if err != nil {
					return MeshSkinCheckReport{}, err
				}
				if len(ej) != len(joints0) || len(ew) != len(joints0) {
					return MeshSkinCheckReport{}, fmt.Errorf("meshskincheck: mesh %d primitive %d %s/%s vertex count mismatch", b.meshIdx, pi, jk, wk)
				}
				extraJoints = append(extraJoints, ej)
				extraWeights = append(extraWeights, ew)
			}

			skinIdx := b.skinIdx
			if skinIdx < 0 && len(doc.Skins) == 1 {
				skinIdx = 0
			}
			skinJointCount := 0
			if skinIdx >= 0 && skinIdx < len(doc.Skins) {
				skinJointCount = len(doc.Skins[skinIdx].Joints)
			}

			rep.SkinnedPrimitives++
			vertCount := len(joints0)
			rep.SkinnedVertices += vertCount

			for vi := range vertCount {
				hasNaN := false
				hasNeg := false
				hasOOR := false
				sum := 0.0
				influences := 0

				inspectPair := func(j int, w float64) {
					if math.IsNaN(w) || math.IsInf(w, 0) {
						hasNaN = true
						return
					}
					if w < 0 {
						hasNeg = true
					}
					sum += w
					if w > 0 {
						if j < 0 || j >= skinJointCount {
							hasOOR = true
						}
					}
					if w > mskcZeroWeightEps {
						influences++
						if skinIdx >= 0 && j >= 0 && j < skinJointCount {
							usedJoints[mskcJointKey{skinIdx: skinIdx, jointIdx: j}] = struct{}{}
						}
					}
				}

				for k := range 4 {
					inspectPair(joints0[vi][k], weights0[vi][k])
				}
				for s := range extraJoints {
					for k := range 4 {
						inspectPair(extraJoints[s][vi][k], extraWeights[s][vi][k])
					}
				}

				if hasNaN {
					rep.NaNWeightVertices++
				}
				if hasNeg {
					rep.NegativeWeightVertices++
				}
				if hasOOR {
					rep.OutOfRangeJointVerts++
				}
				if !hasNaN {
					sumErr := math.Abs(sum - 1.0)
					if sumErr > rep.MaxWeightSumError {
						rep.MaxWeightSumError = sumErr
					}
					if sum <= mskcZeroWeightEps {
						rep.ZeroWeightVertices++
					}
					if sumErr > opts.Tolerance {
						rep.UnnormalizedVertices++
					}
				}

				totalInfluences += int64(influences)
				if influences > rep.MaxInfluencesPerVert {
					rep.MaxInfluencesPerVert = influences
				}
			}
		}
	}

	rep.UsedJoints = len(usedJoints)
	rep.UnusedJoints = rep.TotalJoints - rep.UsedJoints
	if rep.UnusedJoints < 0 {
		rep.UnusedJoints = 0
	}
	if rep.SkinnedVertices > 0 {
		rep.AvgInfluencesPerVert = float64(totalInfluences) / float64(rep.SkinnedVertices)
	}

	mskcEvaluateGates(&rep, opts)
	return rep, nil
}

func mskcEvaluateGates(rep *MeshSkinCheckReport, opts MeshSkinCheckOptions) {
	var violations []string
	if opts.RequireSkin && rep.SkinCount == 0 {
		violations = append(violations, "mesh has no skin (skins=0)")
	}
	if opts.MaxJoints > 0 && rep.TotalJoints > opts.MaxJoints {
		violations = append(violations, fmt.Sprintf("total joint count %d exceeds max-joints %d", rep.TotalJoints, opts.MaxJoints))
	}
	if opts.StrictWeights {
		if rep.UnnormalizedVertices > 0 {
			violations = append(violations, fmt.Sprintf("%d vertices have unnormalized bone weights (max sum error %.6g > tolerance %.6g)",
				rep.UnnormalizedVertices, rep.MaxWeightSumError, opts.Tolerance))
		}
		if rep.ZeroWeightVertices > 0 {
			violations = append(violations, fmt.Sprintf("%d vertices have zero bone weight", rep.ZeroWeightVertices))
		}
		if rep.NegativeWeightVertices > 0 {
			violations = append(violations, fmt.Sprintf("%d vertices have negative bone weights", rep.NegativeWeightVertices))
		}
		if rep.NaNWeightVertices > 0 {
			violations = append(violations, fmt.Sprintf("%d vertices have NaN or infinite bone weights", rep.NaNWeightVertices))
		}
		if rep.OutOfRangeJointVerts > 0 {
			violations = append(violations, fmt.Sprintf("%d vertices reference out-of-range joint indices", rep.OutOfRangeJointVerts))
		}
	}
	rep.Violations = violations
	rep.Pass = len(violations) == 0
}
