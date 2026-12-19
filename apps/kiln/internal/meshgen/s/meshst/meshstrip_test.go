package meshst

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func mstpWriteTestGLB(t *testing.T, path string) {
	t.Helper()
	var bin bytes.Buffer
	type bv struct {
		off, length, target int
	}
	var bvs []bv
	addBV := func(data []byte, target int) int {
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
		off := bin.Len()
		bin.Write(data)
		bvs = append(bvs, bv{off: off, length: len(data), target: target})
		return len(bvs) - 1
	}
	packF32 := func(vals ...float32) []byte {
		b := make([]byte, len(vals)*4)
		for i, v := range vals {
			binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(v))
		}
		return b
	}
	packU16 := func(vals ...uint16) []byte {
		b := make([]byte, len(vals)*2)
		for i, v := range vals {
			binary.LittleEndian.PutUint16(b[i*2:], v)
		}
		return b
	}

	const n = 6
	pos := make([]float32, 0, n*3)
	norm := make([]float32, 0, n*3)
	uv0 := make([]float32, 0, n*2)
	uv1 := make([]float32, 0, n*2)
	tan := make([]float32, 0, n*4)
	col := make([]float32, 0, n*4)
	idx := make([]uint16, 0, n)
	for i := 0; i < n; i++ {
		f := float32(i)
		pos = append(pos, f*0.2, float32(i%2), 0)
		norm = append(norm, 0, 0, 1)
		uv0 = append(uv0, f/6, 0.5)
		uv1 = append(uv1, 1-f/6, 0.5)
		tan = append(tan, 1, 0, 0, 1)
		col = append(col, 1, 0.5, 0.25, 1)
		idx = append(idx, uint16(i))
	}

	bvPos := addBV(packF32(pos...), 34962)
	bvNorm := addBV(packF32(norm...), 34962)
	bvUV0 := addBV(packF32(uv0...), 34962)
	bvUV1 := addBV(packF32(uv1...), 34962)
	bvTan := addBV(packF32(tan...), 34962)
	bvCol := addBV(packF32(col...), 34962)
	bvIdx := addBV(packU16(idx...), 34963)
	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}

	bvJSON := make([]map[string]any, 0, len(bvs))
	for _, v := range bvs {
		m := map[string]any{"buffer": 0, "byteOffset": v.off, "byteLength": v.length}
		if v.target != 0 {
			m["target"] = v.target
		}
		bvJSON = append(bvJSON, m)
	}

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"extras": map[string]any{"source": "cli-test"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes":  []map[string]any{{"name": "prop", "mesh": 0}},
		"meshes": []map[string]any{
			{
				"name": "prop_mesh",
				"primitives": []map[string]any{
					{
						"attributes": map[string]int{
							"POSITION":   0,
							"NORMAL":     1,
							"TEXCOORD_0": 2,
							"TEXCOORD_1": 3,
							"TANGENT":    4,
							"COLOR_0":    5,
						},
						"indices": 6,
					},
				},
			},
		},
		"accessors": []map[string]any{
			{"bufferView": bvPos, "componentType": 5126, "count": n, "type": "VEC3", "min": []float64{0, 0, 0}, "max": []float64{1, 1, 0}},
			{"bufferView": bvNorm, "componentType": 5126, "count": n, "type": "VEC3"},
			{"bufferView": bvUV0, "componentType": 5126, "count": n, "type": "VEC2"},
			{"bufferView": bvUV1, "componentType": 5126, "count": n, "type": "VEC2"},
			{"bufferView": bvTan, "componentType": 5126, "count": n, "type": "VEC4"},
			{"bufferView": bvCol, "componentType": 5126, "count": n, "type": "VEC4"},
			{"bufferView": bvIdx, "componentType": 5123, "count": n, "type": "SCALAR"},
		},
		"bufferViews": bvJSON,
		"buffers":     []map[string]any{{"byteLength": bin.Len()}},
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, 0x20)
	}
	bb := bin.Bytes()
	total := 12 + 8 + len(jb) + 8 + len(bb)
	out := make([]byte, 0, total)
	var hdr [12]byte
	binary.LittleEndian.PutUint32(hdr[0:4], 0x46546C67)
	binary.LittleEndian.PutUint32(hdr[4:8], 2)
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(total))
	out = append(out, hdr[:]...)
	var ch [8]byte
	binary.LittleEndian.PutUint32(ch[0:4], uint32(len(jb)))
	binary.LittleEndian.PutUint32(ch[4:8], 0x4E4F534A)
	out = append(out, ch[:]...)
	out = append(out, jb...)
	binary.LittleEndian.PutUint32(ch[0:4], uint32(len(bb)))
	binary.LittleEndian.PutUint32(ch[4:8], 0x004E4942)
	out = append(out, ch[:]...)
	out = append(out, bb...)

	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func TestMeshStripCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outPath := filepath.Join(dir, "prop-stripped.glb")
	mstpWriteTestGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshstrip", inPath,
		"-drop-uv1",
		"-drop-tangents",
		"-drop-colors",
		"-drop-extras",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshstrip exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mstpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshstrip" || doc.Output != outPath {
		t.Fatalf("unexpected envelope: %+v", doc)
	}
	if doc.OutputBytes >= doc.InputBytes || doc.BytesSaved <= 0 || doc.SavingsPct <= 0 {
		t.Fatalf("expected byte savings: %+v", doc)
	}
	wantAttrs := []string{"COLOR_0", "TANGENT", "TEXCOORD_1"}
	if !slices.Equal(doc.StrippedAttributes, wantAttrs) {
		t.Fatalf("StrippedAttributes = %v, want %v", doc.StrippedAttributes, wantAttrs)
	}
	if doc.RemovedAccessors != 3 || doc.RemovedBufferViews != 3 {
		t.Fatalf("RemovedAccessors=%d RemovedBufferViews=%d, want 3/3", doc.RemovedAccessors, doc.RemovedBufferViews)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if _, err := gltf.Load(outBytes, nil); err != nil {
		t.Fatalf("gltf.Load on CLI output failed: %v", err)
	}

	// Text mode output check.
	outText := filepath.Join(dir, "prop-text.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshstrip", inPath,
		"-drop-uv1",
		"-o", outText,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshstrip text mode exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outText) || !strings.Contains(stdout.String(), "saved") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestMeshStripCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outPath := filepath.Join(dir, "out.glb")
	mstpWriteTestGLB(t, inPath)

	// Missing input argument.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshstrip", "-drop-uv1", "-o", outPath}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("expected ExitUsage for missing input, got %d", code)
	}

	// Missing -o flag.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshstrip", inPath, "-drop-uv1"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("expected ExitUsage for missing -o, got %d", code)
	}

	// Missing strip/compact flag.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshstrip", inPath, "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("expected ExitUsage when no strip flag set, got %d", code)
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("expected JSON failure envelope: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "meshstrip" {
		t.Fatalf("unexpected failure envelope: %+v", failDoc)
	}

	// Missing input file.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshstrip", filepath.Join(dir, "missing.glb"), "-drop-uv1", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("expected ExitFailed for missing file, got %d", code)
	}
}
