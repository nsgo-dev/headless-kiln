package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const quantizeScene = `version: 4
name: Quant
layers:
  - name: main
    objects:
      - id: crate
        x: 3
        rotY: 0.6
        scaleX: 2
        mesh: box
      - id: ball
        x: -2
        "y": 1
        mesh: sphere
      - id: chest
        posZ: 2
        mesh: box
        children:
          - id: lid
            "y": 1.05
            mesh: box
      - id: spinner
        posZ: -2
        mesh: cylinder
`

const quantizeAnimation = "type: animation\nversion: 1\nlength: 1\ntracks:\n  - property: rotY\n    keys: [{time: 0, value: 0}, {time: 1, value: 3}]\n"

const quantizeCutscene = `version: 2
kind: timeline
scene: q.scene.yaml
length: 1s
tracks:
  - id: spin
    kind: animation
    target: spinner
    clips:
      - {start: 0s, duration: 1s, animation: spin.animation.yaml}
`

// TestExportQuantizeKeepsGeometry exports one scene with and without -quantize and checks the quantized .glb is smaller, valid for KHR_mesh_quantization, deterministic and draws the same world-space surface, with the parented and animated meshes keeping float positions.
func TestExportQuantizeKeepsGeometry(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"q.scene.yaml": quantizeScene, "spin.animation.yaml": quantizeAnimation, "q.cutscene.yaml": quantizeCutscene} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scenePath, cut := filepath.Join(dir, "q.scene.yaml"), filepath.Join(dir, "q.cutscene.yaml")
	plainRes, plain := exportGLB(t, dir, "plain.glb", scenePath, "-anim", cut)
	res, quant := exportGLB(t, dir, "quant.glb", scenePath, "-anim", cut, "-quantize")
	exportGLB(t, dir, "again.glb", scenePath, "-anim", cut, "-quantize")
	plainBytes, _ := os.ReadFile(filepath.Join(dir, "plain.glb"))
	quantBytes, _ := os.ReadFile(filepath.Join(dir, "quant.glb"))
	againBytes, _ := os.ReadFile(filepath.Join(dir, "again.glb"))
	if !bytes.Equal(quantBytes, againBytes) {
		t.Errorf("two -quantize exports differ")
	}
	if bytes.Contains(plainBytes, []byte("KHR_mesh_quantization")) || plainRes.Quantize != nil {
		t.Errorf("export without -quantize wrote quantized data or a quantize report")
	}

	q := res.Quantize
	if q == nil {
		t.Fatal("no quantize report")
	}
	if q.Positions == 0 || q.Normals == 0 || q.TexCoords == 0 {
		t.Errorf("report %+v: want positions, normals and texture coordinates rewritten", q)
	}
	if q.BytesAfter >= q.BytesBefore || q.BytesAfter != len(quantBytes) || res.Bytes != len(quantBytes) || q.BytesBefore != len(plainBytes) {
		t.Errorf("bytes %d -> %d (file %d, plain %d, result %d), want smaller and matching", q.BytesBefore, q.BytesAfter, len(quantBytes), len(plainBytes), res.Bytes)
	}
	t.Logf("%d -> %d bytes, %+v", q.BytesBefore, q.BytesAfter, q)
	for _, want := range []string{"crate: chest has children", "spinner: spinner is animated"} {
		if !slices.Contains(q.FloatPositions, want) {
			t.Errorf("float positions %q, want %q", q.FloatPositions, want)
		}
	}
	checkQuantizedLayout(t, quantBytes)

	if len(quant.Animations) != len(plain.Animations) || len(quant.Nodes) != len(plain.Nodes) {
		t.Fatalf("quantized file has %d animations and %d nodes, want %d and %d", len(quant.Animations), len(quant.Nodes), len(plain.Animations), len(plain.Nodes))
	}
	for ni, pn := range plain.Nodes {
		qn := quant.Nodes[ni]
		if pn.Mesh < 0 {
			continue
		}
		pm, qm := plain.Meshes[pn.Mesh], quant.Meshes[qn.Mesh]
		for pi, pp := range pm.Primitives {
			qp := qm.Primitives[pi]
			if len(pp.Positions) != len(qp.Positions) || !slices.Equal(pp.Indices, qp.Indices) {
				t.Fatalf("%s primitive %d: vertices or indices changed", pn.Name, pi)
			}
			for v := range pp.Positions {
				a := pn.WorldMatrix.TransformPoint(pp.Positions[v])
				b := qn.WorldMatrix.TransformPoint(qp.Positions[v])
				if d := a.Sub(b).Len(); d > 1e-3 {
					t.Fatalf("%s vertex %d: world position %v, want %v (off %g)", pn.Name, v, b, a, d)
				}
				if len(pp.Normals) > v {
					na, nb := pp.Normals[v].Norm(), qp.Normals[v].Norm()
					if na.Dot(nb) < 0.999 {
						t.Fatalf("%s vertex %d: normal %v, want %v", pn.Name, v, nb, na)
					}
				}
				if len(pp.TexCoords0) > v {
					if du := pp.TexCoords0[v].Sub(qp.TexCoords0[v]); math.Abs(float64(du.X)) > 1e-4 || math.Abs(float64(du.Y)) > 1e-4 {
						t.Fatalf("%s vertex %d: uv %v, want %v", pn.Name, v, qp.TexCoords0[v], pp.TexCoords0[v])
					}
				}
			}
		}
	}

	if code, _, stderr := runCapture(t, "export", "-quantize", "-o", filepath.Join(dir, "q.obj"), scenePath); code != ExitUsage || !strings.Contains(stderr, "-quantize needs .glb") {
		t.Errorf("-quantize with .obj: exit %d, %s", code, stderr)
	}
}

// checkQuantizedLayout checks the glTF rules a quantized file must keep: the extension is required, vertex attributes start and step on 4-byte boundaries, POSITION carries its bounds, and every buffer view lies inside the one buffer, whose length is the binary chunk's.
func checkQuantizedLayout(t *testing.T, glb []byte) {
	t.Helper()
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	binLen := int(binary.LittleEndian.Uint32(glb[20+jLen:]))
	var doc struct {
		ExtensionsUsed     []string `json:"extensionsUsed"`
		ExtensionsRequired []string `json:"extensionsRequired"`
		Buffers            []struct {
			ByteLength int `json:"byteLength"`
		} `json:"buffers"`
		BufferViews []struct {
			ByteOffset int `json:"byteOffset"`
			ByteLength int `json:"byteLength"`
			ByteStride int `json:"byteStride"`
		} `json:"bufferViews"`
		Accessors []struct {
			BufferView    int       `json:"bufferView"`
			ByteOffset    int       `json:"byteOffset"`
			ComponentType int       `json:"componentType"`
			Normalized    bool      `json:"normalized"`
			Min           []float64 `json:"min"`
			Max           []float64 `json:"max"`
		} `json:"accessors"`
		Meshes []struct {
			Primitives []struct {
				Attributes map[string]int `json:"attributes"`
			} `json:"primitives"`
		} `json:"meshes"`
	}
	if err := json.Unmarshal(glb[20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(doc.ExtensionsUsed, "KHR_mesh_quantization") || !slices.Contains(doc.ExtensionsRequired, "KHR_mesh_quantization") {
		t.Errorf("extensions used %v, required %v: want KHR_mesh_quantization in both", doc.ExtensionsUsed, doc.ExtensionsRequired)
	}
	if len(doc.Buffers) != 1 || doc.Buffers[0].ByteLength > binLen || binLen-doc.Buffers[0].ByteLength > 3 {
		t.Errorf("buffers %+v, binary chunk %d bytes", doc.Buffers, binLen)
	}
	for i, v := range doc.BufferViews {
		if v.ByteOffset+v.ByteLength > doc.Buffers[0].ByteLength || v.ByteStride%4 != 0 {
			t.Errorf("buffer view %d %+v is outside the buffer or misaligned", i, v)
		}
	}
	ints := 0
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			for sem, ai := range p.Attributes {
				a := doc.Accessors[ai]
				if (doc.BufferViews[a.BufferView].ByteOffset+a.ByteOffset)%4 != 0 {
					t.Errorf("%s accessor %d starts off a 4-byte boundary", sem, ai)
				}
				if a.ComponentType != 5126 {
					ints++
					if !a.Normalized {
						t.Errorf("%s accessor %d is integer but not normalized", sem, ai)
					}
				}
				if sem == "POSITION" && (len(a.Min) != 3 || len(a.Max) != 3) {
					t.Errorf("POSITION accessor %d has no bounds", ai)
				}
			}
		}
	}
	if ints == 0 {
		t.Error("no attribute is stored as integers")
	}
}
