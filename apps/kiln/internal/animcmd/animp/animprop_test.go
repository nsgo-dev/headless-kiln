package animp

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

func aprpTestWriteCubeGLB(t *testing.T, path string) {
	t.Helper()
	var bin []byte
	vals := []float32{0, 0, 0, 1, 0, 0, 0, 1, 0}
	for _, v := range vals {
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
	}

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes":  []map[string]any{{"name": "Coin", "mesh": 0}},
		"meshes": []map[string]any{
			{
				"name": "CoinMesh",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": 0}},
				},
			},
		},
		"buffers": []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": []map[string]any{
			{"buffer": 0, "byteOffset": 0, "byteLength": len(bin)},
		},
		"accessors": []map[string]any{
			{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"},
		},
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

func TestAnimPropCLISuccessAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "coin.glb")
	outPath := filepath.Join(dir, "coin_anim.glb")
	aprpTestWriteCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"animprop", inPath,
		"-type", "spin-bob",
		"-clip", "pickup_idle",
		"-node", "Coin",
		"-duration", "2.0",
		"-fps", "20",
		"-axis", "y",
		"-amp", "0.2",
		"-turns", "1",
		"-o", outPath,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var parsed struct {
		OK              bool    `json:"ok"`
		Command         string  `json:"command"`
		Type            string  `json:"type"`
		Clip            string  `json:"clip"`
		NodeIndex       int     `json:"nodeIndex"`
		NodeName        string  `json:"nodeName"`
		Duration        float64 `json:"duration"`
		FPS             float64 `json:"fps"`
		Channels        int     `json:"channels"`
		Keyframes       int     `json:"keyframes"`
		TotalAnimations int     `json:"totalAnimations"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Fatalf("json.Unmarshal: %v\n%s", err, stdout.String())
	}
	if !parsed.OK || parsed.Command != "animprop" || parsed.Type != "spin-bob" ||
		parsed.Clip != "pickup_idle" || parsed.NodeName != "Coin" ||
		parsed.Channels != 2 || parsed.Keyframes != 41 || parsed.TotalAnimations != 1 {
		t.Fatalf("unexpected json response: %+v", parsed)
	}

	// Append a second clip without -json.
	outPath2 := filepath.Join(dir, "coin_anim2.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"animprop", outPath,
		"-type", "pulse",
		"-o", outPath2,
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("second clip exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "animations=2") {
		t.Fatalf("expected animations=2 in stdout, got %q", stdout.String())
	}

	b, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 2 {
		t.Fatalf("expected 2 animations, got %d", len(doc.Animations))
	}
}

func TestAnimPropCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "coin.glb")
	outPath := filepath.Join(dir, "out.glb")
	aprpTestWriteCubeGLB(t, inPath)

	badArgs := [][]string{
		{"animprop"},
		{"animprop", inPath},
		{"animprop", inPath, "-o", outPath, "-type", "bogus"},
		{"animprop", inPath, "-o", outPath, "-axis", "w"},
		{"animprop", inPath, "-o", outPath, "-fps", "1"},
		{"animprop", inPath, "-o", outPath, "-fps", "200"},
		{"animprop", inPath, "-o", outPath, "-duration", "0"},
		{"animprop", inPath, "-o", outPath, "-turns", "0"},
	}
	for _, args := range badArgs {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
