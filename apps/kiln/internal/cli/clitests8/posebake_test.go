package clitests8

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func pbakTestWriteAnimatedGLB(t *testing.T, path string) {
	t.Helper()

	var bin []byte
	var views []map[string]any
	var accs []map[string]any

	addBuf := func(raw []byte) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		bin = append(bin, raw...)
		idx := len(views)
		views = append(views, map[string]any{
			"buffer":     0,
			"byteOffset": off,
			"byteLength": len(raw),
		})
		return idx
	}
	addFloats := func(vals []float32, accType string, minV, maxV []float32) int {
		raw := make([]byte, len(vals)*4)
		for i, v := range vals {
			binary.LittleEndian.PutUint32(raw[i*4:], math.Float32bits(v))
		}
		bv := addBuf(raw)
		count := len(vals)
		switch accType {
		case "VEC3":
			count /= 3
		case "VEC4":
			count /= 4
		}
		acc := map[string]any{
			"bufferView":    bv,
			"componentType": 5126,
			"count":         count,
			"type":          accType,
		}
		if len(minV) > 0 {
			acc["min"] = minV
			acc["max"] = maxV
		}
		idx := len(accs)
		accs = append(accs, acc)
		return idx
	}

	posAcc := addFloats([]float32{
		0, 1, 0,
		1, 1, 0,
		0, 2, 0,
	}, "VEC3", []float32{0, 1, 0}, []float32{1, 2, 0})
	// Intentionally flipped normals (0,0,-1) while CCW triangle geometric normal is (0,0,+1).
	normAcc := addFloats([]float32{
		0, 0, -1,
		0, 0, -1,
		0, 0, -1,
	}, "VEC3", nil, nil)
	targetPosAcc := addFloats([]float32{
		0, 0, 0,
		0, 0, 0,
		0, 2, 0,
	}, "VEC3", []float32{0, 0, 0}, []float32{0, 2, 0})

	idxRaw := make([]byte, 6)
	binary.LittleEndian.PutUint16(idxRaw[0:], 0)
	binary.LittleEndian.PutUint16(idxRaw[2:], 1)
	binary.LittleEndian.PutUint16(idxRaw[4:], 2)
	idxBV := addBuf(idxRaw)
	idxAcc := len(accs)
	accs = append(accs, map[string]any{
		"bufferView":    idxBV,
		"componentType": 5123,
		"count":         3,
		"type":          "SCALAR",
	})

	timeAcc := addFloats([]float32{0, 1}, "SCALAR", []float32{0}, []float32{1})
	transAcc := addFloats([]float32{
		0, 0, 0,
		2, 4, 0,
	}, "VEC3", nil, nil)
	weightAcc := addFloats([]float32{0, 1}, "SCALAR", nil, nil)

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes": []map[string]any{
			{"name": "PropNode", "mesh": 0},
		},
		"meshes": []map[string]any{
			{
				"name":    "PropMesh",
				"weights": []float32{0},
				"primitives": []map[string]any{
					{
						"attributes": map[string]int{
							"POSITION": posAcc,
							"NORMAL":   normAcc,
						},
						"indices": idxAcc,
						"targets": []map[string]int{
							{"POSITION": targetPosAcc},
						},
					},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "Lift",
				"samplers": []map[string]any{
					{"input": timeAcc, "output": transAcc, "interpolation": "LINEAR"},
					{"input": timeAcc, "output": weightAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "weights"}},
				},
			},
		},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": views,
		"accessors":   accs,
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
		out = append(out, ' ')
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)+bPad))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	out = append(out, bin...)
	for range bPad {
		out = append(out, 0)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPoseBakeCLITimeFrameGroundRecalcNormals(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "anim.glb")
	pbakTestWriteAnimatedGLB(t, inPath)

	// 1. Bake at -time 0.5 with -json.
	outTime := filepath.Join(dir, "time.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "posebake", inPath, "-clip", "Lift", "-time", "0.5", "-o", outTime, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("posebake -time failed (%d): stderr=%s stdout=%s", code, stderr, stdout)
	}
	var res cliuv.PbakResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout)
	}
	if !res.OK || res.Command != "posebake" || res.PoseBakeReport == nil {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.Clip != "Lift" || math.Abs(res.SampleTime-0.5) > 1e-4 {
		t.Errorf("unexpected clip/time: clip=%q t=%v", res.Clip, res.SampleTime)
	}
	if res.MorphedPrimitives != 1 || res.Primitives != 1 || res.VerticesBaked != 3 || res.TrianglesBaked != 1 {
		t.Errorf("unexpected counts: %+v", res.PoseBakeReport)
	}
	// At t=0.5: translation=(1,2,0), weight=0.5 -> base y=1+2=3, top y=2+2+0.5*2=5.
	if math.Abs(res.Bounds.Min[1]-3.0) > 1e-4 || math.Abs(res.Bounds.Max[1]-5.0) > 1e-4 {
		t.Errorf("unexpected bounds at t=0.5: %+v", res.Bounds)
	}

	// Verify static output reloads cleanly with 0 skins, 0 animations, 0 morph targets.
	rawTime, err := os.ReadFile(outTime)
	if err != nil {
		t.Fatal(err)
	}
	docTime, err := gltf.Load(rawTime, nil)
	if err != nil {
		t.Fatalf("gltf.Load(outTime): %v", err)
	}
	if len(docTime.Skins) != 0 || len(docTime.Animations) != 0 || len(docTime.Meshes[0].Primitives[0].Targets) != 0 {
		t.Fatalf("expected clean static GLB, got skins=%d anims=%d targets=%d",
			len(docTime.Skins), len(docTime.Animations), len(docTime.Meshes[0].Primitives[0].Targets))
	}

	// 2. -frame 15 -fps 30 matches -time 0.5 byte-for-byte.
	outFrame := filepath.Join(dir, "frame.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "posebake", inPath, "-clip", "Lift", "-frame", "15", "-fps", "30", "-o", outFrame)
	if code != clicore.ExitOK {
		t.Fatalf("posebake -frame failed (%d): %s", code, stderr)
	}
	if !strings.Contains(stdout, "posebake:") {
		t.Errorf("expected summary on stdout, got %q", stdout)
	}
	rawFrame, err := os.ReadFile(outFrame)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(rawTime, rawFrame) {
		t.Errorf("-frame 15 -fps 30 output differs from -time 0.5 output")
	}

	// 3. -ground and -recalc-normals.
	outGR := filepath.Join(dir, "grounded_recalc.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "posebake", inPath, "-time", "0.5", "-ground", "-recalc-normals", "-o", outGR, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("posebake -ground -recalc-normals failed (%d): %s", code, stderr)
	}
	var resGR cliuv.PbakResult
	if err := json.Unmarshal([]byte(stdout), &resGR); err != nil {
		t.Fatalf("unmarshal grounded json: %v", err)
	}
	if math.Abs(resGR.Bounds.Min[1]) > 1e-4 {
		t.Errorf("grounded minY = %v, want 0", resGR.Bounds.Min[1])
	}
	rawGR, err := os.ReadFile(outGR)
	if err != nil {
		t.Fatal(err)
	}
	docGR, err := gltf.Load(rawGR, nil)
	if err != nil {
		t.Fatalf("gltf.Load(outGR): %v", err)
	}
	for i, n := range docGR.Meshes[0].Primitives[0].Normals {
		if math.Abs(float64(n.X)) > 1e-4 || math.Abs(float64(n.Y)) > 1e-4 || math.Abs(float64(n.Z-1)) > 1e-4 {
			t.Errorf("recalculated normal[%d] = %+v, want (0,0,1)", i, n)
		}
	}
}

func TestPoseBakeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "anim.glb")
	pbakTestWriteAnimatedGLB(t, inPath)
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"no args", []string{"posebake"}},
		{"missing -o", []string{"posebake", inPath}},
		{"non-glb input", []string{"posebake", filepath.Join(dir, "in.obj"), "-o", outPath}},
		{"non-glb output", []string{"posebake", inPath, "-o", filepath.Join(dir, "out.obj")}},
		{"time and frame mutually exclusive", []string{"posebake", inPath, "-time", "0.5", "-frame", "15", "-o", outPath}},
		{"negative time", []string{"posebake", inPath, "-time", "-0.1", "-o", outPath}},
		{"negative frame", []string{"posebake", inPath, "-frame", "-1", "-o", outPath}},
		{"zero fps", []string{"posebake", inPath, "-frame", "1", "-fps", "0", "-o", outPath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, _ := clitest1.RunCapture(t, tc.args...)
			if code != clicore.ExitUsage {
				t.Errorf("expected ExitUsage (%d), got %d", clicore.ExitUsage, code)
			}
		})
	}
}
