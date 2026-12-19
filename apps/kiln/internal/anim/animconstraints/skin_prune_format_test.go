package animconstraints

import (
	"encoding/json"
	"fmt"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func skprnFormatTestSpec(jointCount int) skprnTestSpec {
	names := make([]string, jointCount)
	for i := range names {
		names[i] = fmt.Sprintf("J%d", i)
	}
	const verts = 64
	spec := skprnTestSpec{jointNames: names}
	seed := uint32(12345)
	next := func() uint32 {
		seed = seed*1664525 + 1013904223
		return seed >> 8
	}
	for v := 0; v < verts; v++ {
		var j4 [4]uint16
		var w4 [4]float32
		var sum float32
		for k := 0; k < 4; k++ {
			j4[k] = uint16((v*37 + k*71) % jointCount)
			w4[k] = float32(next()%1000+1) / 1000
			sum += w4[k]
		}
		for k := range w4 {
			w4[k] /= sum
		}
		spec.joints0 = append(spec.joints0, j4)
		spec.weights0 = append(spec.weights0, w4)
	}
	return spec
}

func skprnOutputAccessors(t *testing.T, glb []byte) (joints, weights map[string]any) {
	t.Helper()
	rawJSON, _, err := skprnParseGLB(glb)
	if err != nil {
		t.Fatalf("parse output GLB: %v", err)
	}
	var root struct {
		Meshes []struct {
			Primitives []struct {
				Attributes map[string]int `json:"attributes"`
			} `json:"primitives"`
		} `json:"meshes"`
		Accessors []map[string]any `json:"accessors"`
	}
	if err := json.Unmarshal(rawJSON, &root); err != nil {
		t.Fatalf("unmarshal output JSON: %v", err)
	}
	attrs := root.Meshes[0].Primitives[0].Attributes
	return root.Accessors[attrs["JOINTS_0"]], root.Accessors[attrs["WEIGHTS_0"]]
}

// skprnRawTicks reads the stored integer WEIGHTS_0 values straight from the buffer.
func skprnRawTicks(t *testing.T, glb []byte, steps int) [][4]int {
	t.Helper()
	rawJSON, bin, err := skprnParseGLB(glb)
	if err != nil {
		t.Fatalf("parse output GLB: %v", err)
	}
	var doc skprnDoc
	if err := json.Unmarshal(rawJSON, &doc); err != nil {
		t.Fatalf("unmarshal output JSON: %v", err)
	}
	acc := doc.Accessors[doc.Meshes[0].Primitives[0].Attributes["WEIGHTS_0"]]
	bv := doc.BufferViews[*acc.BufferView]
	off := bv.ByteOffset + acc.ByteOffset
	out := make([][4]int, acc.Count)
	for i := range out {
		for k := 0; k < 4; k++ {
			if steps == math.MaxUint8 {
				out[i][k] = int(bin[off+i*4+k])
			} else {
				out[i][k] = int(bin[off+i*8+k*2]) | int(bin[off+i*8+k*2+1])<<8
			}
		}
	}
	return out
}

func TestSkinPruneWeightFormat(t *testing.T) {
	cases := []struct {
		format     string
		joints     int
		steps      int
		wantWComp  float64
		wantJComp  float64
		wantNarrow int
	}{
		{SkinWeightU8, 6, 255, skprnCompUByte, skprnCompUByte, 1},
		{SkinWeightU16, 6, 65535, skprnCompUShort, skprnCompUByte, 1},
		{SkinWeightU8, 300, 255, skprnCompUByte, skprnCompUShort, 0},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("%s_%djoints", tc.format, tc.joints), func(t *testing.T) {
			glb := skprnBuildTestGLB(t, skprnFormatTestSpec(tc.joints))
			base := SkinPruneOptions{MaxInfluences: 4, Threshold: 0.01}
			floatOut, _, err := PruneSkinWeightsGLB(glb, base)
			if err != nil {
				t.Fatalf("float PruneSkinWeightsGLB: %v", err)
			}
			opts := base
			opts.WeightFormat = tc.format
			out, rep, err := PruneSkinWeightsGLB(glb, opts)
			if err != nil {
				t.Fatalf("PruneSkinWeightsGLB: %v", err)
			}
			if rep.WeightFormat != tc.format || rep.JointsNarrowed != tc.wantNarrow {
				t.Fatalf("report weightFormat=%q jointsNarrowed=%d, want %q %d", rep.WeightFormat, rep.JointsNarrowed, tc.format, tc.wantNarrow)
			}

			jAcc, wAcc := skprnOutputAccessors(t, out)
			if wAcc["componentType"] != tc.wantWComp || wAcc["normalized"] != true {
				t.Fatalf("WEIGHTS_0 accessor = %v, want componentType %v normalized", wAcc, tc.wantWComp)
			}
			if jAcc["componentType"] != tc.wantJComp {
				t.Fatalf("JOINTS_0 componentType = %v, want %v", jAcc["componentType"], tc.wantJComp)
			}
			if n, ok := jAcc["normalized"]; ok && n != false {
				t.Fatalf("JOINTS_0 must not be normalized, got %v", n)
			}

			for v, t4 := range skprnRawTicks(t, out, tc.steps) {
				if sum := t4[0] + t4[1] + t4[2] + t4[3]; sum != tc.steps {
					t.Fatalf("v%d integer weights %v sum to %d, want %d", v, t4, sum, tc.steps)
				}
			}

			fJoints, fWeights, _ := skprnReadOutputAttr0(t, floatOut)
			qJoints, qWeights, _ := skprnReadOutputAttr0(t, out)
			tol := 1/float64(tc.steps) + 1e-6
			for v := range fWeights {
				want := map[uint32]float64{}
				for k := 0; k < 4; k++ {
					want[fJoints[v][k]] += fWeights[v][k]
				}
				got := map[uint32]float64{}
				for k := 0; k < 4; k++ {
					got[qJoints[v][k]] += qWeights[v][k]
				}
				for j, w := range want {
					if d := math.Abs(got[j] - w); d > tol {
						t.Fatalf("v%d joint %d decoded weight %g, float %g (|d|=%g > %g)", v, j, got[j], w, d, tol)
					}
				}
				for j, w := range got {
					if _, ok := want[j]; !ok && w > 0 {
						t.Fatalf("v%d gained joint %d with weight %g", v, j, w)
					}
				}
			}

			fDoc, err := gltf.Load(floatOut, nil)
			if err != nil {
				t.Fatalf("gltf.Load float output: %v", err)
			}
			qDoc, err := gltf.Load(out, nil)
			if err != nil {
				t.Fatalf("gltf.Load %s output: %v", tc.format, err)
			}
			if len(qDoc.Skins) != 1 || len(qDoc.Skins[0].Joints) != len(fDoc.Skins[0].Joints) {
				t.Fatalf("skin changed on load: %d skins", len(qDoc.Skins))
			}
			fp, qp := fDoc.Meshes[0].Primitives[0], qDoc.Meshes[0].Primitives[0]
			if len(qp.Joints0) != len(fp.Joints0) || len(qp.Weights0) != len(fp.Weights0) {
				t.Fatalf("loaded skin attribute counts differ: joints %d/%d weights %d/%d", len(qp.Joints0), len(fp.Joints0), len(qp.Weights0), len(fp.Weights0))
			}
			// Quantization can reorder tied slots and drop an influence below half a step, so compare per joint.
			byJoint := func(j [4]uint16, w [4]float32) map[uint16]float64 {
				m := map[uint16]float64{}
				for k := 0; k < 4; k++ {
					if w[k] > 0 {
						m[j[k]] += float64(w[k])
					}
				}
				return m
			}
			for v := range fp.Weights0 {
				fw := byJoint(fp.Joints0[v], [4]float32{fp.Weights0[v].X, fp.Weights0[v].Y, fp.Weights0[v].Z, fp.Weights0[v].W})
				qw := byJoint(qp.Joints0[v], [4]float32{qp.Weights0[v].X, qp.Weights0[v].Y, qp.Weights0[v].Z, qp.Weights0[v].W})
				for j, w := range fw {
					if d := math.Abs(qw[j] - w); d > tol {
						t.Fatalf("v%d joint %d loaded weight %g, float output %g", v, j, qw[j], w)
					}
				}
				for j := range qw {
					if _, ok := fw[j]; !ok {
						t.Fatalf("v%d loaded unexpected joint %d", v, j)
					}
				}
			}
		})
	}
}

// TestSkinPruneDefaultFormatUnchanged checks that the default keeps float WEIGHTS_0 and matches an explicit -weight-format float; a byte hash would tie the test to one architecture's float results.
func TestSkinPruneDefaultFormatUnchanged(t *testing.T) {
	glb := skprnBuildTestGLB(t, skprnFormatTestSpec(6))
	base := SkinPruneOptions{MaxInfluences: 4, Threshold: 0.01, Quantize: 10}
	out, _, err := PruneSkinWeightsGLB(glb, base)
	if err != nil {
		t.Fatalf("PruneSkinWeightsGLB: %v", err)
	}
	if _, wAcc := skprnOutputAccessors(t, out); wAcc["componentType"] != float64(5126) {
		t.Fatalf("default WEIGHTS_0 accessor = %v, want FLOAT (5126)", wAcc)
	}
	base.WeightFormat = SkinWeightFloat
	explicit, _, err := PruneSkinWeightsGLB(glb, base)
	if err != nil {
		t.Fatalf("PruneSkinWeightsGLB float: %v", err)
	}
	if string(explicit) != string(out) {
		t.Fatalf("-weight-format float differs from the default output")
	}
}
