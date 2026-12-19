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

func amrxWriteTestGLB(t *testing.T, path string) {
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
	hipsTransAcc := addFloatAcc([]float32{0, 0, 0, 1, 2, 3}, "VEC3", 3, false)
	armTransAcc := addFloatAcc([]float32{1, 2, 3, 2, 3, 4}, "VEC3", 3, false)
	n := math.Sqrt(0.1*0.1 + 0.2*0.2 + 0.3*0.3 + 0.927*0.927)
	qx, qy, qz, qw := float32(0.1/n), float32(0.2/n), float32(0.3/n), float32(0.927/n)
	armRotAcc := addFloatAcc([]float32{qx, qy, qz, qw, qx, qy, qz, qw}, "VEC4", 4, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Hips", "mesh": 0, "children": []int{1, 2, 3, 4}},
			{"name": "Arm.L"},
			{"name": "Arm.R"},
			{"name": "LeftLeg"},
			{"name": "RightLeg"},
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
				"name": "strafe_left",
				"samplers": []map[string]any{
					{"input": tAcc, "output": hipsTransAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": armTransAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": armRotAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 1, "path": "translation"}},
					{"sampler": 2, "target": map[string]any{"node": 1, "path": "rotation"}},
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

func TestAnimMirrorXCLIAppendAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "hero.glb")
	outPath := filepath.Join(dir, "hero_mirrored.glb")
	amrxWriteTestGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t, "animmirrorx", inPath, "-append", "-suffix", "_right", "-o", outPath, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var resp struct {
		OK               bool   `json:"ok"`
		Command          string `json:"command"`
		ProcessedClips   int    `json:"processedClips"`
		PairedLRNodes    int    `json:"pairedLRNodes"`
		SwappedChannels  int    `json:"swappedChannels"`
		MirroredChannels int    `json:"mirroredChannels"`
		Append           bool   `json:"append"`
		Clips            []struct {
			SourceName string `json:"sourceName"`
			OutputName string `json:"outputName"`
			Channels   int    `json:"channels"`
		} `json:"clips"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animmirrorx" {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.ProcessedClips != 1 || resp.PairedLRNodes != 4 || resp.SwappedChannels != 2 || resp.MirroredChannels != 3 || !resp.Append {
		t.Fatalf("unexpected report: %+v", resp)
	}
	if len(resp.Clips) != 1 || resp.Clips[0].SourceName != "strafe_left" || resp.Clips[0].OutputName != "strafe_left_right" {
		t.Fatalf("unexpected clips: %+v", resp.Clips)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 2 {
		t.Fatalf("animations=%d want 2", len(doc.Animations))
	}
	if doc.Animations[0].Name != "strafe_left" || doc.Animations[1].Name != "strafe_left_right" {
		t.Fatalf("clip names: %q, %q", doc.Animations[0].Name, doc.Animations[1].Name)
	}
}

func TestAnimMirrorXCLITextAndNoSwap(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "hero.glb")
	outPath := filepath.Join(dir, "flipped.glb")
	amrxWriteTestGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t, "animmirrorx", inPath, "-clip", "0", "-swap-lr=false", "-rename", "strafe_flipped", "-o", outPath)
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "animmirrorx: clips=1 pairedNodes=0 swapped=0 mirrored=3 append=false") {
		t.Fatalf("unexpected stdout:\n%s", stdout)
	}
	if !strings.Contains(stdout, "wrote "+outPath) {
		t.Fatalf("expected wrote line in stdout:\n%s", stdout)
	}
}

func TestAnimMirrorXCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "hero.glb")
	outPath := filepath.Join(dir, "out.glb")
	amrxWriteTestGLB(t, inPath)

	// Missing -o -> ExitUsage.
	code, _, stderr := clitest1.RunCapture(t, "animmirrorx", inPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-o") {
		t.Fatalf("missing -o: code=%d stderr=%s", code, stderr)
	}

	// Non-glb input -> ExitUsage.
	code, _, stderr = clitest1.RunCapture(t, "animmirrorx", filepath.Join(dir, "hero.gltf"), "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, ".glb") {
		t.Fatalf("non-glb input: code=%d stderr=%s", code, stderr)
	}

	// Unknown clip -> ExitFailed with JSON envelope.
	code, stdout, _ := clitest1.RunCapture(t, "animmirrorx", inPath, "-clip", "does_not_exist", "-o", outPath, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("unknown clip: code=%d want %d", code, clicore.ExitFailed)
	}
	var failDoc struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &failDoc); err != nil {
		t.Fatalf("parse failure json: %v\nstdout=%s", err, stdout)
	}
	if failDoc.OK || !strings.Contains(failDoc.Error, "not found") {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}

	// Missing input file -> ExitFailed with JSON envelope.
	code, stdout, _ = clitest1.RunCapture(t, "animmirrorx", filepath.Join(dir, "missing.glb"), "-o", outPath, "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("missing input: code=%d want %d", code, clicore.ExitFailed)
	}
	if err := json.Unmarshal([]byte(stdout), &failDoc); err != nil {
		t.Fatalf("parse failure json: %v\nstdout=%s", err, stdout)
	}
	if failDoc.OK || failDoc.Error == "" {
		t.Fatalf("expected error json, got %+v", failDoc)
	}
}
