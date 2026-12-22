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

func writeAnimMirrorTestGLB(t *testing.T, path string) {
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
	tAcc := addFloatAcc([]float32{0, 1}, "SCALAR", 1, true)
	hipsTransAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0}, "VEC3", 3, false)
	half90 := float32(math.Sin(math.Pi / 4))
	cos90 := float32(math.Cos(math.Pi / 4))
	armRotAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, half90, cos90}, "VEC4", 4, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Hips", "mesh": 0, "children": []int{1, 2}},
			{"name": "LeftArm"},
			{"name": "RightArm"},
		},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "dodge_left",
				"samplers": []map[string]any{
					{"input": tAcc, "output": hipsTransAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": armRotAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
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

func TestAnimMirrorCLIBasicAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outPath := filepath.Join(dir, "mirrored.glb")
	writeAnimMirrorTestGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t, "animmirror", inPath, "-clip", "dodge_left", "-keep-original", "-name", "dodge_right", "-o", outPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var resp struct {
		OK                  bool   `json:"ok"`
		Command             string `json:"command"`
		Axis                string `json:"axis"`
		ClipsMirrored       int    `json:"clipsMirrored"`
		BonePairsSwapped    int    `json:"bonePairsSwapped"`
		CenterBonesMirrored int    `json:"centerBonesMirrored"`
		ChannelsMirrored    int    `json:"channelsMirrored"`
		Clips               []struct {
			SourceName string  `json:"sourceName"`
			OutputName string  `json:"outputName"`
			Duration   float64 `json:"duration"`
			Channels   int     `json:"channels"`
		} `json:"clips"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animmirror" {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.Axis != "x" || resp.ClipsMirrored != 1 || resp.BonePairsSwapped != 1 || resp.CenterBonesMirrored != 1 || resp.ChannelsMirrored != 2 {
		t.Fatalf("unexpected report: %+v", resp)
	}
	if len(resp.Clips) != 1 || resp.Clips[0].SourceName != "dodge_left" || resp.Clips[0].OutputName != "dodge_right" {
		t.Fatalf("unexpected clips: %+v", resp.Clips)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	if len(doc.Animations) != 2 {
		t.Fatalf("output animations = %d, want 2", len(doc.Animations))
	}
	if doc.Animations[0].Name != "dodge_left" || doc.Animations[1].Name != "dodge_right" {
		t.Fatalf("unexpected clip names: %q, %q", doc.Animations[0].Name, doc.Animations[1].Name)
	}
}

func TestAnimMirrorCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outPath := filepath.Join(dir, "out.glb")
	writeAnimMirrorTestGLB(t, inPath)

	// Invalid axis -> usage error (ExitUsage).
	code, _, stderr := clitest1.RunCapture(t, "animmirror", inPath, "-axis", "diagonal", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-axis") {
		t.Fatalf("invalid axis: code=%d stderr=%s", code, stderr)
	}

	// Missing input file -> ExitFailed with JSON envelope.
	missing := filepath.Join(dir, "missing.glb")
	code, stdout, _ := clitest1.RunCapture(t, "animmirror", missing, "-o", outPath, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("missing input: code=%d want %d", code, clicore.ExitFailed)
	}
	var failDoc struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &failDoc); err != nil {
		t.Fatalf("parse failure json: %v\nstdout=%s", err, stdout)
	}
	if failDoc.OK || failDoc.Error == "" {
		t.Fatalf("expected error json, got %+v", failDoc)
	}

	// Missing -o -> usage error.
	code, _, stderr = clitest1.RunCapture(t, "animmirror", inPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-o") {
		t.Fatalf("missing -o: code=%d stderr=%s", code, stderr)
	}
}

// TestAnimMirrorCLISuffixAndNoSwap holds the flags animmirrorx brought: -suffix, -swap-lr=false and a 0-based -clip.
func TestAnimMirrorCLISuffixAndNoSwap(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rig.glb")
	outPath := filepath.Join(dir, "mirrored.glb")
	writeAnimMirrorTestGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t, "animmirror", inPath, "-clip", "0", "-keep-original", "-suffix", "_R", "-swap-lr=false", "-o", outPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var resp struct {
		BonePairsSwapped int `json:"bonePairsSwapped"`
		Clips            []struct {
			OutputName string `json:"outputName"`
		} `json:"clips"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if resp.BonePairsSwapped != 0 || len(resp.Clips) != 1 || resp.Clips[0].OutputName != "dodge_left_R" {
		t.Fatalf("unexpected report: %s", stdout)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	// LeftArm (node 1) keeps its channels: nothing moved to RightArm (node 2).
	for _, ch := range doc.Animations[1].Channels {
		if ch.TargetNode == 2 {
			t.Fatalf("-swap-lr=false moved a channel to RightArm: %+v", ch)
		}
	}
}
