package clitests1

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func writeAnimClipTestGLB(t *testing.T, path string) {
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
	tAcc := addFloatAcc([]float32{0, 1, 2, 3}, "SCALAR", 1, true)
	trAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 2, 0, 0, 3, 0, 0}, "VEC3", 3, false)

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
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "mocap",
				"samplers": []map[string]any{
					{"input": tAcc, "output": trAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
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

func TestAnimClipCLIListAndSplit(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	writeAnimClipTestGLB(t, inPath)

	// -list with -json (no -o required).
	code, stdout, stderr := clitest1.RunCapture(t, "animclip", inPath, "-list", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("animclip -list failed (exit %d): stdout=%s stderr=%s", code, stdout, stderr)
	}
	var listRes cliassetgraph.AnimclipResult
	clitest1.DecodeOne(t, stdout, &listRes)
	if !listRes.OK || listRes.Command != "animclip" || listRes.AnimClipReport == nil {
		t.Fatalf("unexpected list result: %+v", listRes)
	}
	if listRes.InputClips != 1 || listRes.OutputClips != 1 || len(listRes.Clips) != 1 {
		t.Fatalf("unexpected list counts: %+v", listRes.AnimClipReport)
	}
	if listRes.Clips[0].Name != "mocap" || math.Abs(listRes.Clips[0].Duration-3.0) > 1e-5 {
		t.Fatalf("unexpected list clip[0]: %+v", listRes.Clips[0])
	}

	// -split into 3 named clips.
	splitOut := filepath.Join(dir, "split.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "animclip", inPath, "-split", "idle:0-1.0,walk:1.0-2.5,jump:2.5-3.0", "-o", splitOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("animclip -split failed (exit %d): stdout=%s stderr=%s", code, stdout, stderr)
	}
	var splitRes cliassetgraph.AnimclipResult
	clitest1.DecodeOne(t, stdout, &splitRes)
	if !splitRes.OK || splitRes.InputClips != 1 || splitRes.OutputClips != 3 {
		t.Fatalf("unexpected split result: %+v", splitRes)
	}
	if splitRes.Clips[0].Name != "idle" || splitRes.Clips[1].Name != "walk" || splitRes.Clips[2].Name != "jump" {
		t.Fatalf("unexpected split clip names: %+v", splitRes.Clips)
	}
	raw, err := os.ReadFile(splitOut)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load split output: %v", err)
	}
	if len(doc.Animations) != 3 {
		t.Fatalf("expected 3 animations in split GLB, got %d", len(doc.Animations))
	}
}

func TestAnimClipCLISpeedAndReverse(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	writeAnimClipTestGLB(t, inPath)

	// -speed 2.0 halves duration.
	fastOut := filepath.Join(dir, "fast.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "animclip", inPath, "-speed", "2.0", "-o", fastOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("animclip -speed failed (exit %d): stdout=%s stderr=%s", code, stdout, stderr)
	}
	var fastRes cliassetgraph.AnimclipResult
	clitest1.DecodeOne(t, stdout, &fastRes)
	if !fastRes.OK || math.Abs(fastRes.Clips[0].Duration-1.5) > 1e-5 {
		t.Fatalf("unexpected speed result: %+v", fastRes)
	}

	// -reverse swaps start and end poses.
	revOut := filepath.Join(dir, "rev.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "animclip", inPath, "-reverse", "-rename", "mocap_rev", "-o", revOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("animclip -reverse failed (exit %d): stdout=%s stderr=%s", code, stdout, stderr)
	}
	var revRes cliassetgraph.AnimclipResult
	clitest1.DecodeOne(t, stdout, &revRes)
	if !revRes.OK || revRes.Clips[0].Name != "mocap_rev" || math.Abs(revRes.Clips[0].Duration-3.0) > 1e-5 {
		t.Fatalf("unexpected reverse result: %+v", revRes)
	}
	raw, err := os.ReadFile(revOut)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load rev output: %v", err)
	}
	ch := doc.Animations[0].Channels[0]
	if math.Abs(float64(ch.Values[0])-3.0) > 1e-5 || math.Abs(float64(ch.Values[(len(ch.Times)-1)*3])-0.0) > 1e-5 {
		t.Fatalf("reverse did not swap endpoints: values=%v", ch.Values)
	}
}

func TestAnimClipCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	writeAnimClipTestGLB(t, inPath)
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no args", []string{"animclip"}, "takes one .glb"},
		{"non-glb input", []string{"animclip", "foo.txt", "-list"}, "must be a model file"},
		{"missing -o", []string{"animclip", inPath, "-reverse"}, "requires -o"},
		{"no operation", []string{"animclip", inPath, "-o", outPath}, "at least one operation"},
		{"bad speed", []string{"animclip", inPath, "-speed", "0", "-o", outPath}, "-speed"},
		{"bad split", []string{"animclip", inPath, "-split", "badspec", "-o", outPath}, "-split"},
		{"split with start", []string{"animclip", inPath, "-split", "a:0-1", "-start", "0.5", "-o", outPath}, "cannot be combined"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, stderr := clitest1.RunCapture(t, tc.args...)
			if code != clicore.ExitUsage {
				t.Fatalf("expected ExitUsage (%d), got %d; stderr=%s", clicore.ExitUsage, code, stderr)
			}
			if !strings.Contains(stderr, tc.want) {
				t.Fatalf("expected stderr to contain %q, got %q", tc.want, stderr)
			}
		})
	}
}
