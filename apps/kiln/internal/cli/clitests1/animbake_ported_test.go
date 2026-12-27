package clitests1

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// abkpWriteTestGLB writes a one-node model whose clip run moves the node along a 31-key arc and holds a constant scale.
func abkpWriteTestGLB(t *testing.T, path string) {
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

	const nKeys = 31
	times := make([]float32, nKeys)
	transVals := make([]float32, 0, nKeys*3)
	scaleVals := make([]float32, 0, nKeys*3)
	for i := range nKeys {
		u := float64(i) / float64(nKeys-1)
		times[i] = float32(u)
		transVals = append(transVals, float32(u*3.0), float32(0.1*math.Sin(u*math.Pi)), 0)
		scaleVals = append(scaleVals, 1, 1, 1)
	}
	tAcc := addFloatAcc(times, "SCALAR", 1, true)
	transAcc := addFloatAcc(transVals, "VEC3", 3, false)
	scaleAcc := addFloatAcc(scaleVals, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0},
		},
		"meshes": []map[string]any{
			{
				"name": "Mesh",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "run",
				"samplers": []map[string]any{
					{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": scaleAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "scale"}},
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

// TestAnimBakeCLIChannelsAndClipIndex holds the flags animdedup brought: -channels leaves other paths' keys alone, and -clip takes a 0-based index.
func TestAnimBakeCLIChannelsAndClipIndex(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "run.glb")
	outPath := filepath.Join(dir, "out.glb")
	abkpWriteTestGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t, "animcompress", inPath, "-clip", "0", "-channels", "translation", "-o", outPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range doc.Animations[0].Channels {
		switch ch.Path {
		case gltf.PathScale:
			if len(ch.Times) != 31 {
				t.Errorf("-channels translation collapsed the scale channel to %d keys", len(ch.Times))
			}
		case gltf.PathTranslation:
			if len(ch.Times) >= 31 {
				t.Errorf("translation kept %d keys, want fewer than 31", len(ch.Times))
			}
		}
	}

	// Without -channels the constant scale collapses to one key.
	if code, _, stderr := clitest1.RunCapture(t, "animcompress", inPath, "-o", outPath); code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	raw, _ = os.ReadFile(outPath)
	doc, err = gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range doc.Animations[0].Channels {
		if ch.Path == gltf.PathScale && len(ch.Times) != 1 {
			t.Errorf("scale kept %d keys, want 1", len(ch.Times))
		}
	}

	code, stdout, _ = clitest1.RunCapture(t, "animcompress", inPath, "-clip", "1", "-o", outPath, "-json")
	if code == clicore.ExitOK || !strings.Contains(stdout, `clip \"1\" not found`) {
		t.Fatalf("-clip 1 of one clip: exit=%d stdout=%s", code, stdout)
	}
	code, stdout, _ = clitest1.RunCapture(t, "animcompress", inPath, "-channels", "pose", "-o", outPath, "-json")
	if code == clicore.ExitOK || !strings.Contains(stdout, "invalid channel") {
		t.Fatalf("-channels pose: exit=%d stdout=%s", code, stdout)
	}
}

// TestAnimBakeCLIObjectSpace holds -error-space object, which animdecimate brought: it reports the largest object-space error per clip and its bone.
func TestAnimBakeCLIObjectSpace(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "run.glb")
	outPath := filepath.Join(dir, "out.glb")
	abkpWriteTestGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t, "animcompress", inPath, "-error-space", "object", "-tol", "0.001", "-bone-tol", "root=0.002", "-o", outPath)
	if code != clicore.ExitOK {
		t.Fatalf("object exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, `clip "run": keys=62->`) || !strings.Contains(stdout, "bone=Root") {
		t.Fatalf("unexpected object output:\n%s", stdout)
	}

	code, stdout, stderr = clitest1.RunCapture(t, "animcompress", inPath, "-error-space", "object", "-o", outPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("object json exit=%d stderr=%s", code, stderr)
	}
	var res struct {
		Decimate *struct {
			ErrorSpace string `json:"errorSpace"`
			Output     string `json:"output"`
			Clips      []struct {
				OutputKeyframes   int `json:"outputKeyframes"`
				OriginalKeyframes int `json:"originalKeyframes"`
			} `json:"clips"`
		} `json:"decimate"`
		KeyframesBefore *int `json:"keyframesBefore"`
	}
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout)
	}
	if res.Decimate == nil || res.Decimate.ErrorSpace != "object" || res.Decimate.Output != outPath || len(res.Decimate.Clips) != 1 {
		t.Fatalf("unexpected decimate report: %s", stdout)
	}
	if c := res.Decimate.Clips[0]; c.OutputKeyframes >= c.OriginalKeyframes {
		t.Fatalf("object space kept every key: %+v", c)
	}
	if res.KeyframesBefore != nil {
		t.Fatalf("object space also wrote the local compression report: %s", stdout)
	}

	for _, args := range [][]string{
		{"-tol", "0.001"},
		{"-bone-tol", "Head=0.001"},
		{"-error-space", "world"},
		{"-error-space", "object", "-bone-tol", "Head"},
		{"-error-space", "object", "-fps", "24"},
		{"-error-space", "object", "-drop-rest"},
		{"-error-space", "object", "-channels", "rotation"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"animcompress", inPath, "-o", outPath}, args...)...); code != clicore.ExitUsage {
			t.Fatalf("%v: expected ExitUsage (%d), got %d", args, clicore.ExitUsage, code)
		}
	}
}
