package animq

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func writeAnimQuatFixTestGLB(t *testing.T, path string) {
	t.Helper()
	var bin []byte
	var bufferViews []map[string]any
	var accessors []map[string]any

	addFloatAcc := func(vals []float32, typ string, comps int, minmax bool) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		bvIdx := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{
			"buffer":     0,
			"byteOffset": off,
			"byteLength": len(vals) * 4,
		})
		acc := map[string]any{
			"bufferView":    bvIdx,
			"componentType": 5126,
			"count":         len(vals) / comps,
			"type":          typ,
		}
		if minmax && len(vals) > 0 {
			lo, hi := vals[0], vals[0]
			for _, v := range vals[1:] {
				lo = min(lo, v)
				hi = max(hi, v)
			}
			acc["min"] = []float32{lo}
			acc["max"] = []float32{hi}
		}
		idx := len(accessors)
		accessors = append(accessors, acc)
		return idx
	}

	posAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", 3, false)
	tAcc := addFloatAcc([]float32{0.0, 0.25, 0.5, 0.75}, "SCALAR", 1, true)

	s20 := float32(math.Sin(10.0 * math.Pi / 180.0))
	c20 := float32(math.Cos(10.0 * math.Pi / 180.0))
	rotAcc := addFloatAcc([]float32{
		0, -s20, 0, -c20, // k0: negative w
		0, s20, 0, c20, // k1: antipodal flip relative to k0
		0, 0, 0, 2.0, // k2: non-unit
		0, 0, 0, 0, // k3: zero quat
	}, "VEC4", 4, false)

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes":  []map[string]any{{"name": "Spine", "mesh": 0}},
		"meshes": []map[string]any{
			{
				"name":       "Tri",
				"primitives": []map[string]any{{"attributes": map[string]int{"POSITION": posAcc}}},
			},
		},
		"animations": []map[string]any{
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": tAcc, "output": rotAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "rotation"}},
				},
			},
		},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	jPad := (4 - len(jb)%4) % 4
	bPad := (4 - len(bin)%4) % 4
	total := 12 + 8 + len(jb) + jPad + 8 + len(bin) + bPad
	out := make([]byte, 0, total)
	out = binary.LittleEndian.AppendUint32(out, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(total))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(jb)+jPad))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, jb...)
	for range jPad {
		out = append(out, 0x20)
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)+bPad))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	out = append(out, bin...)
	for range bPad {
		out = append(out, 0x00)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestAnimQuatFixCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.glb")
	out := filepath.Join(dir, "out.glb")
	writeAnimQuatFixTestGLB(t, in)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"animquatfix",
		"-canonical-start",
		"-o", out,
		"-json",
		in,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var got struct {
		OK                   bool   `json:"ok"`
		Command              string `json:"command"`
		ProcessedClips       int    `json:"processedClips"`
		RotationChannels     int    `json:"rotationChannels"`
		TotalQuaternions     int    `json:"totalQuaternions"`
		FlippedSignCount     int    `json:"flippedSignCount"`
		RenormalizedCount    int    `json:"renormalizedCount"`
		RepairedInvalidCount int    `json:"repairedInvalidCount"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, stdout.String())
	}
	if !got.OK || got.Command != "animquatfix" {
		t.Fatalf("unexpected envelope: %+v", got)
	}
	if got.ProcessedClips != 1 || got.RotationChannels != 1 || got.TotalQuaternions != 4 {
		t.Fatalf("unexpected counts: %+v", got)
	}
	if got.FlippedSignCount < 1 || got.RenormalizedCount != 1 || got.RepairedInvalidCount != 1 {
		t.Fatalf("unexpected repair counts: %+v", got)
	}

	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	rot := doc.Animations[0].Channels[0]
	if rot.Values[3] < 0 {
		t.Errorf("canonical start failed: q[0].w = %v", rot.Values[3])
	}
	for k := range len(rot.Times) {
		off := k * 4
		norm := math.Sqrt(
			float64(rot.Values[off+0])*float64(rot.Values[off+0]) +
				float64(rot.Values[off+1])*float64(rot.Values[off+1]) +
				float64(rot.Values[off+2])*float64(rot.Values[off+2]) +
				float64(rot.Values[off+3])*float64(rot.Values[off+3]),
		)
		if math.Abs(norm-1.0) >= 1e-5 {
			t.Errorf("key %d norm = %v", k, norm)
		}
		if k > 0 {
			prev := (k - 1) * 4
			dot := float64(rot.Values[prev+0])*float64(rot.Values[off+0]) +
				float64(rot.Values[prev+1])*float64(rot.Values[off+1]) +
				float64(rot.Values[prev+2])*float64(rot.Values[off+2]) +
				float64(rot.Values[prev+3])*float64(rot.Values[off+3])
			if dot < 0 {
				t.Errorf("dot(q[%d], q[%d]) = %v < 0", k-1, k, dot)
			}
		}
	}
}

func TestAnimQuatFixCLIHumanOutput(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.glb")
	out := filepath.Join(dir, "out.glb")
	writeAnimQuatFixTestGLB(t, in)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"animquatfix", "-o", out, in}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "animquatfix:") || !strings.Contains(stdout.String(), "wrote ") {
		t.Fatalf("unexpected stdout: %q", stdout.String())
	}
}

func TestAnimQuatFixCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.glb")
	out := filepath.Join(dir, "out.glb")
	writeAnimQuatFixTestGLB(t, in)

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{
			name:     "missing input",
			args:     []string{"animquatfix", "-o", out},
			wantCode: ExitUsage,
		},
		{
			name:     "missing output",
			args:     []string{"animquatfix", in},
			wantCode: ExitUsage,
		},
		{
			name:     "non-glb input",
			args:     []string{"animquatfix", "-o", out, filepath.Join(dir, "in.obj")},
			wantCode: ExitUsage,
		},
		{
			name:     "non-glb output",
			args:     []string{"animquatfix", "-o", filepath.Join(dir, "out.obj"), in},
			wantCode: ExitUsage,
		},
		{
			name:     "missing clip with json",
			args:     []string{"animquatfix", "-clip", "missing", "-o", out, "-json", in},
			wantCode: ExitFailed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("exit=%d, want %d (stderr=%s stdout=%s)", code, tc.wantCode, stderr.String(), stdout.String())
			}
		})
	}
}
