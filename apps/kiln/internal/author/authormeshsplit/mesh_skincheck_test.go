package authormeshsplit

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type mskcTestSpec struct {
	jointNames      []string
	jointsCompType  int // 5121 (u8) or 5123 (u16)
	weightsCompType int // 5126 (f32), 5121 (u8), or 5123 (u16)
	joints          [][4]uint16
	weights         [][4]float32
	unskinnedPrim   bool
	noSkin          bool
}

func mskcBuildTestGLB(t *testing.T, spec mskcTestSpec) []byte {
	t.Helper()

	var bin bytes.Buffer
	type bv struct {
		Buffer     int `json:"buffer"`
		ByteOffset int `json:"byteOffset"`
		ByteLength int `json:"byteLength"`
	}
	type acc struct {
		BufferView    int    `json:"bufferView"`
		ByteOffset    int    `json:"byteOffset"`
		ComponentType int    `json:"componentType"`
		Count         int    `json:"count"`
		Type          string `json:"type"`
		Normalized    bool   `json:"normalized,omitempty"`
	}

	var bvs []bv
	var accs []acc

	pad4 := func() {
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
	}

	// Dummy POSITION accessor for vertex count.
	vertCount := len(spec.joints)
	if vertCount == 0 {
		vertCount = 3
	}
	posStart := bin.Len()
	for i := range vertCount {
		_ = binary.Write(&bin, binary.LittleEndian, float32(i))
		_ = binary.Write(&bin, binary.LittleEndian, float32(0))
		_ = binary.Write(&bin, binary.LittleEndian, float32(0))
	}
	bvs = append(bvs, bv{Buffer: 0, ByteOffset: posStart, ByteLength: bin.Len() - posStart})
	accs = append(accs, acc{BufferView: 0, ComponentType: mskcCompFloat, Count: vertCount, Type: "VEC3"})
	pad4()

	attrs := map[string]int{"POSITION": 0}

	if !spec.noSkin && len(spec.joints) > 0 {
		jComp := spec.jointsCompType
		if jComp == 0 {
			jComp = mskcCompUnsignedShort
		}
		jStart := bin.Len()
		for _, jv := range spec.joints {
			for k := range 4 {
				switch jComp {
				case mskcCompUnsignedByte:
					bin.WriteByte(byte(jv[k]))
				case mskcCompUnsignedShort:
					_ = binary.Write(&bin, binary.LittleEndian, jv[k])
				default:
					t.Fatalf("unsupported test joints componentType %d", jComp)
				}
			}
		}
		jBV := len(bvs)
		bvs = append(bvs, bv{Buffer: 0, ByteOffset: jStart, ByteLength: bin.Len() - jStart})
		jAcc := len(accs)
		accs = append(accs, acc{BufferView: jBV, ComponentType: jComp, Count: len(spec.joints), Type: "VEC4"})
		attrs["JOINTS_0"] = jAcc
		pad4()

		wComp := spec.weightsCompType
		if wComp == 0 {
			wComp = mskcCompFloat
		}
		wStart := bin.Len()
		for _, wv := range spec.weights {
			for k := range 4 {
				switch wComp {
				case mskcCompFloat:
					_ = binary.Write(&bin, binary.LittleEndian, wv[k])
				case mskcCompUnsignedByte:
					v := int(math.Round(float64(wv[k]) * 255.0))
					if v < 0 {
						v = 0
					}
					if v > 255 {
						v = 255
					}
					bin.WriteByte(byte(v))
				case mskcCompUnsignedShort:
					v := int(math.Round(float64(wv[k]) * 65535.0))
					if v < 0 {
						v = 0
					}
					if v > 65535 {
						v = 65535
					}
					_ = binary.Write(&bin, binary.LittleEndian, uint16(v))
				default:
					t.Fatalf("unsupported test weights componentType %d", wComp)
				}
			}
		}
		wBV := len(bvs)
		bvs = append(bvs, bv{Buffer: 0, ByteOffset: wStart, ByteLength: bin.Len() - wStart})
		wAcc := len(accs)
		accs = append(accs, acc{
			BufferView:    wBV,
			ComponentType: wComp,
			Count:         len(spec.weights),
			Type:          "VEC4",
			Normalized:    wComp != mskcCompFloat,
		})
		attrs["WEIGHTS_0"] = wAcc
		pad4()
	}

	prims := []map[string]any{
		{"attributes": attrs},
	}
	if spec.unskinnedPrim {
		prims = append(prims, map[string]any{
			"attributes": map[string]int{"POSITION": 0},
		})
	}

	var nodes []map[string]any
	var skins []map[string]any
	if spec.noSkin {
		nodes = append(nodes, map[string]any{
			"name": "StaticMesh",
			"mesh": 0,
		})
	} else {
		nodes = append(nodes, map[string]any{
			"name": "SkinnedMesh",
			"mesh": 0,
			"skin": 0,
		})
		jointIndices := make([]int, len(spec.jointNames))
		for i, name := range spec.jointNames {
			jointIndices[i] = len(nodes)
			nodes = append(nodes, map[string]any{"name": name})
		}
		skins = append(skins, map[string]any{
			"name":   "Rig",
			"joints": jointIndices,
		})
	}

	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []map[string]any{{"byteLength": bin.Len()}},
		"bufferViews": bvs,
		"accessors":   accs,
		"meshes":      []map[string]any{{"name": "Body", "primitives": prims}},
		"nodes":       nodes,
	}
	if len(skins) > 0 {
		doc["skins"] = skins
	}

	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal glTF json: %v", err)
	}
	for len(jsonBytes)%4 != 0 {
		jsonBytes = append(jsonBytes, ' ')
	}
	binBytes := bin.Bytes()
	for len(binBytes)%4 != 0 {
		binBytes = append(binBytes, 0)
	}

	totalLen := uint32(12 + 8 + len(jsonBytes) + 8 + len(binBytes))
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, mskcGLBMagic)
	_ = binary.Write(&out, binary.LittleEndian, mskcGLBVersion)
	_ = binary.Write(&out, binary.LittleEndian, totalLen)
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jsonBytes)))
	_ = binary.Write(&out, binary.LittleEndian, mskcChunkJSON)
	out.Write(jsonBytes)
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(binBytes)))
	_ = binary.Write(&out, binary.LittleEndian, mskcChunkBIN)
	out.Write(binBytes)
	return out.Bytes()
}

func TestMeshSkinCheckValidRig(t *testing.T) {
	glb := mskcBuildTestGLB(t, mskcTestSpec{
		jointNames:      []string{"Spine", "Hips"},
		jointsCompType:  mskcCompUnsignedShort,
		weightsCompType: mskcCompFloat,
		joints: [][4]uint16{
			{0, 1, 0, 0},
			{1, 0, 0, 0},
			{0, 1, 0, 0},
		},
		weights: [][4]float32{
			{1.0, 0.0, 0.0, 0.0},
			{0.6, 0.4, 0.0, 0.0},
			{0.25, 0.75, 0.0, 0.0},
		},
	})

	rep, err := CheckMeshSkinGLBBytes(glb, DefaultMeshSkinCheckOptions())
	if err != nil {
		t.Fatalf("CheckMeshSkinGLBBytes: %v", err)
	}
	if !rep.Pass || len(rep.Violations) != 0 {
		t.Fatalf("expected Pass=true, got Pass=%t Violations=%v", rep.Pass, rep.Violations)
	}
	if rep.SkinCount != 1 || rep.TotalJoints != 2 || rep.UsedJoints != 2 || rep.UnusedJoints != 0 {
		t.Fatalf("unexpected joint counts: skins=%d total=%d used=%d unused=%d",
			rep.SkinCount, rep.TotalJoints, rep.UsedJoints, rep.UnusedJoints)
	}
	if rep.SkinnedPrimitives != 1 || rep.SkinnedVertices != 3 || rep.UnskinnedPrimitives != 0 {
		t.Fatalf("unexpected prim/vert counts: skinnedPrims=%d verts=%d unskinnedPrims=%d",
			rep.SkinnedPrimitives, rep.SkinnedVertices, rep.UnskinnedPrimitives)
	}
	if rep.UnnormalizedVertices != 0 || rep.ZeroWeightVertices != 0 || rep.NegativeWeightVertices != 0 ||
		rep.NaNWeightVertices != 0 || rep.OutOfRangeJointVerts != 0 {
		t.Fatalf("expected zero defects, got %+v", rep)
	}
	if rep.MaxInfluencesPerVert != 2 {
		t.Fatalf("MaxInfluencesPerVert = %d, want 2", rep.MaxInfluencesPerVert)
	}
	if math.Abs(rep.AvgInfluencesPerVert-(5.0/3.0)) > 1e-6 {
		t.Fatalf("AvgInfluencesPerVert = %.6f, want %.6f", rep.AvgInfluencesPerVert, 5.0/3.0)
	}
	wantNames := []string{"Hips", "Spine"}
	if !reflect.DeepEqual(rep.JointNames, wantNames) {
		t.Fatalf("JointNames = %v, want %v", rep.JointNames, wantNames)
	}
}

func TestMeshSkinCheckBrokenWeightsAndJoints(t *testing.T) {
	glb := mskcBuildTestGLB(t, mskcTestSpec{
		jointNames:      []string{"Root", "Tip", "UnusedBone"},
		jointsCompType:  mskcCompUnsignedShort,
		weightsCompType: mskcCompFloat,
		joints: [][4]uint16{
			{0, 1, 0, 0},  // valid normalized
			{0, 1, 0, 0},  // unnormalized (0.5 + 0.2 = 0.7)
			{0, 0, 0, 0},  // zero-weight
			{99, 0, 0, 0}, // out-of-range joint index 99 with positive weight
			{0, 1, 0, 0},  // negative weight
			{0, 1, 0, 0},  // NaN weight
		},
		weights: [][4]float32{
			{0.5, 0.5, 0, 0},
			{0.5, 0.2, 0, 0},
			{0, 0, 0, 0},
			{1.0, 0, 0, 0},
			{-0.2, 1.2, 0, 0},
			{float32(math.NaN()), 1.0, 0, 0},
		},
	})

	rep, err := CheckMeshSkinGLBBytes(glb, DefaultMeshSkinCheckOptions())
	if err != nil {
		t.Fatalf("CheckMeshSkinGLBBytes: %v", err)
	}
	if rep.Pass {
		t.Fatalf("expected Pass=false for broken rig")
	}
	if rep.TotalJoints != 3 || rep.UsedJoints != 2 || rep.UnusedJoints != 1 {
		t.Fatalf("unexpected joint usage: total=%d used=%d unused=%d", rep.TotalJoints, rep.UsedJoints, rep.UnusedJoints)
	}
	// Vertices 1 (sum=0.7) and 2 (sum=0.0) are unnormalized.
	if rep.UnnormalizedVertices != 2 {
		t.Fatalf("UnnormalizedVertices = %d, want 2", rep.UnnormalizedVertices)
	}
	if rep.ZeroWeightVertices != 1 {
		t.Fatalf("ZeroWeightVertices = %d, want 1", rep.ZeroWeightVertices)
	}
	if rep.OutOfRangeJointVerts != 1 {
		t.Fatalf("OutOfRangeJointVerts = %d, want 1", rep.OutOfRangeJointVerts)
	}
	if rep.NegativeWeightVertices != 1 {
		t.Fatalf("NegativeWeightVertices = %d, want 1", rep.NegativeWeightVertices)
	}
	if rep.NaNWeightVertices != 1 {
		t.Fatalf("NaNWeightVertices = %d, want 1", rep.NaNWeightVertices)
	}
	if len(rep.Violations) != 5 {
		t.Fatalf("expected 5 violations, got %d: %v", len(rep.Violations), rep.Violations)
	}

	// With StrictWeights=false, same defects are still reported but Pass=true.
	relaxed := DefaultMeshSkinCheckOptions()
	relaxed.StrictWeights = false
	repRelaxed, err := CheckMeshSkinGLBBytes(glb, relaxed)
	if err != nil {
		t.Fatalf("relaxed CheckMeshSkinGLBBytes: %v", err)
	}
	if !repRelaxed.Pass || len(repRelaxed.Violations) != 0 {
		t.Fatalf("expected Pass=true with StrictWeights=false, got Pass=%t Violations=%v", repRelaxed.Pass, repRelaxed.Violations)
	}
	if repRelaxed.OutOfRangeJointVerts != 1 || repRelaxed.ZeroWeightVertices != 1 {
		t.Fatalf("expected defect counts preserved when StrictWeights=false, got %+v", repRelaxed)
	}
}

func TestMeshSkinCheckUnsignedByteAndShortEncodings(t *testing.T) {
	// UNSIGNED_BYTE joints + UNSIGNED_BYTE normalized weights
	glbU8 := mskcBuildTestGLB(t, mskcTestSpec{
		jointNames:      []string{"J0", "J1"},
		jointsCompType:  mskcCompUnsignedByte,
		weightsCompType: mskcCompUnsignedByte,
		joints:          [][4]uint16{{0, 1, 0, 0}, {1, 0, 0, 0}},
		weights:         [][4]float32{{0.5, 0.5, 0, 0}, {1.0, 0, 0, 0}},
	})
	opts := DefaultMeshSkinCheckOptions()
	opts.Tolerance = 1e-2 // 8-bit quantization error <= 1/255 (~0.0039)
	repU8, err := CheckMeshSkinGLBBytes(glbU8, opts)
	if err != nil {
		t.Fatalf("u8 check: %v", err)
	}
	if !repU8.Pass || repU8.UsedJoints != 2 {
		t.Fatalf("u8 check failed: %+v", repU8)
	}

	// UNSIGNED_SHORT joints + UNSIGNED_SHORT normalized weights
	glbU16 := mskcBuildTestGLB(t, mskcTestSpec{
		jointNames:      []string{"J0", "J1"},
		jointsCompType:  mskcCompUnsignedShort,
		weightsCompType: mskcCompUnsignedShort,
		joints:          [][4]uint16{{0, 1, 0, 0}, {1, 0, 0, 0}},
		weights:         [][4]float32{{0.25, 0.75, 0, 0}, {1.0, 0, 0, 0}},
	})
	repU16, err := CheckMeshSkinGLBBytes(glbU16, DefaultMeshSkinCheckOptions())
	if err != nil {
		t.Fatalf("u16 check: %v", err)
	}
	if !repU16.Pass || repU16.UsedJoints != 2 {
		t.Fatalf("u16 check failed: %+v", repU16)
	}
}

func TestMeshSkinCheckBudgetGatesAndStaticGLB(t *testing.T) {
	rigGLB := mskcBuildTestGLB(t, mskcTestSpec{
		jointNames:      []string{"BoneA", "BoneB"},
		jointsCompType:  mskcCompUnsignedShort,
		weightsCompType: mskcCompFloat,
		joints:          [][4]uint16{{0, 1, 0, 0}},
		weights:         [][4]float32{{0.5, 0.5, 0, 0}},
		unskinnedPrim:   true,
	})

	// -max-joints 1 fails on a 2-joint rig.
	opts := DefaultMeshSkinCheckOptions()
	opts.MaxJoints = 1
	rep, err := CheckMeshSkinGLBBytes(rigGLB, opts)
	if err != nil {
		t.Fatalf("max-joints check: %v", err)
	}
	if rep.Pass || len(rep.Violations) != 1 || !strings.Contains(rep.Violations[0], "max-joints") {
		t.Fatalf("expected max-joints violation, got Pass=%t Violations=%v", rep.Pass, rep.Violations)
	}
	if rep.UnskinnedPrimitives != 1 {
		t.Fatalf("UnskinnedPrimitives = %d, want 1", rep.UnskinnedPrimitives)
	}

	// Static GLB passes by default, fails cleanly with RequireSkin=true.
	staticGLB := mskcBuildTestGLB(t, mskcTestSpec{noSkin: true})
	repStatic, err := CheckMeshSkinGLBBytes(staticGLB, DefaultMeshSkinCheckOptions())
	if err != nil {
		t.Fatalf("static default check: %v", err)
	}
	if !repStatic.Pass || repStatic.SkinCount != 0 || repStatic.UnskinnedPrimitives != 1 {
		t.Fatalf("unexpected static report: %+v", repStatic)
	}

	reqOpts := DefaultMeshSkinCheckOptions()
	reqOpts.RequireSkin = true
	repReq, err := CheckMeshSkinGLBBytes(staticGLB, reqOpts)
	if err != nil {
		t.Fatalf("static require-skin check: %v", err)
	}
	if repReq.Pass || len(repReq.Violations) != 1 || !strings.Contains(repReq.Violations[0], "no skin") {
		t.Fatalf("expected require-skin violation, got Pass=%t Violations=%v", repReq.Pass, repReq.Violations)
	}
}

func TestMeshSkinCheckDeterminismAndFile(t *testing.T) {
	glb := mskcBuildTestGLB(t, mskcTestSpec{
		jointNames:      []string{"ZBone", "ABone", "MBone"},
		jointsCompType:  mskcCompUnsignedShort,
		weightsCompType: mskcCompFloat,
		joints:          [][4]uint16{{0, 1, 0, 0}, {1, 2, 0, 0}},
		weights:         [][4]float32{{0.4, 0.6, 0, 0}, {0.3, 0.7, 0, 0}},
	})
	path := filepath.Join(t.TempDir(), "rig.glb")
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write glb: %v", err)
	}

	rep1, err := CheckMeshSkinGLB(path, DefaultMeshSkinCheckOptions())
	if err != nil {
		t.Fatalf("first CheckMeshSkinGLB: %v", err)
	}
	rep2, err := CheckMeshSkinGLB(path, DefaultMeshSkinCheckOptions())
	if err != nil {
		t.Fatalf("second CheckMeshSkinGLB: %v", err)
	}
	if !reflect.DeepEqual(rep1, rep2) {
		t.Fatalf("non-deterministic report:\nrep1=%+v\nrep2=%+v", rep1, rep2)
	}
	if rep1.Input != path || rep1.FileBytes != int64(len(glb)) {
		t.Fatalf("unexpected input/size: input=%q bytes=%d", rep1.Input, rep1.FileBytes)
	}
}

func TestMeshSkinCheckInvalidInputs(t *testing.T) {
	if _, err := CheckMeshSkinGLB("", DefaultMeshSkinCheckOptions()); err == nil {
		t.Fatal("expected error for empty path")
	}
	if _, err := CheckMeshSkinGLBBytes([]byte("not a glb"), DefaultMeshSkinCheckOptions()); err == nil {
		t.Fatal("expected error for invalid GLB bytes")
	}

	badTol := DefaultMeshSkinCheckOptions()
	badTol.Tolerance = 0
	if _, err := CheckMeshSkinGLBBytes(nil, badTol); err == nil {
		t.Fatal("expected error for tolerance=0")
	}

	nanTol := DefaultMeshSkinCheckOptions()
	nanTol.Tolerance = math.NaN()
	if _, err := CheckMeshSkinGLBBytes(nil, nanTol); err == nil {
		t.Fatal("expected error for NaN tolerance")
	}

	negJoints := DefaultMeshSkinCheckOptions()
	negJoints.MaxJoints = -1
	if _, err := CheckMeshSkinGLBBytes(nil, negJoints); err == nil {
		t.Fatal("expected error for negative max-joints")
	}
}
