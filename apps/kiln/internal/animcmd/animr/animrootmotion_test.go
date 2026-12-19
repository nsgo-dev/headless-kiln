package animr

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func writeAnimRootMotionTestGLB(t *testing.T, path string) {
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
	tAcc := addFloatAcc([]float32{0.0, 0.5, 1.0}, "SCALAR", 1, true)
	hipsAcc := addFloatAcc([]float32{
		0.0, 1.0, 0.0,
		0.0, 1.15, 1.0,
		0.0, 1.0, 2.0,
	}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Armature", "children": []int{1}, "mesh": 0},
			{"name": "Hips"},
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
				"name": "Walk",
				"samplers": []map[string]any{
					{"input": tAcc, "output": hipsAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 1, "path": "translation"}},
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

func TestAnimRootMotionCLIInPlaceJSONAndCurve(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	outPath := filepath.Join(dir, "walk_inplace.glb")
	curvePath := filepath.Join(dir, "curve.json")
	writeAnimRootMotionTestGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"animrootmotion",
		"-o", outPath,
		"-curve", curvePath,
		"-axes", "xz",
		"-json",
		inPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("expected ExitOK, got %d (stderr=%s, stdout=%s)", code, stderr.String(), stdout.String())
	}

	var env struct {
		Command string `json:"command"`
		OK      bool   `json:"ok"`
		animslice.AnimRootMotionReport
	}
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal stdout json: %v\nraw: %s", err, stdout.String())
	}
	if !env.OK || env.Command != "animrootmotion" {
		t.Fatalf("unexpected envelope: %+v", env)
	}
	if env.ProcessedClips != 1 || len(env.Clips) != 1 {
		t.Fatalf("unexpected clips: %+v", env.Clips)
	}
	c := env.Clips[0]
	if c.RootNode != "Hips" || math.Abs(c.TotalDisplacement[2]-2.0) > 1e-5 || math.Abs(c.AvgSpeed-2.0) > 1e-5 {
		t.Fatalf("unexpected clip report: %+v", c)
	}

	// Verify baked output GLB preserves Y=1.15 while locking Z=0.
	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	ch := doc.Animations[0].Channels[0]
	if math.Abs(float64(ch.Values[4])-1.15) > 1e-5 {
		t.Fatalf("expected mid-stride Y=1.15 preserved, got %v", ch.Values[4])
	}
	if math.Abs(float64(ch.Values[5])) > 1e-6 || math.Abs(float64(ch.Values[8])) > 1e-6 {
		t.Fatalf("expected Z locked to 0, got %v, %v", ch.Values[5], ch.Values[8])
	}

	// Verify curve JSON file exists and parses.
	curveBytes, err := os.ReadFile(curvePath)
	if err != nil {
		t.Fatalf("read curve json: %v", err)
	}
	var curveRep animslice.AnimRootMotionReport
	if err := json.Unmarshal(curveBytes, &curveRep); err != nil {
		t.Fatalf("unmarshal curve json: %v", err)
	}
	if len(curveRep.Clips) != 1 || len(curveRep.Clips[0].Samples) != 3 {
		t.Fatalf("unexpected curve report: %+v", curveRep)
	}
}

func TestAnimRootMotionCLIExtractOnly(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	curvePath := filepath.Join(dir, "curve.json")
	writeAnimRootMotionTestGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"animrootmotion",
		"-in-place=false",
		"-curve", curvePath,
		inPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("expected ExitOK, got %d (stderr=%s)", code, stderr.String())
	}
	outStr := stdout.String()
	if !strings.Contains(outStr, "Hips") || !strings.Contains(outStr, "inPlace=false") {
		t.Fatalf("unexpected stdout: %s", outStr)
	}
	if _, err := os.Stat(curvePath); err != nil {
		t.Fatalf("expected curve file: %v", err)
	}
}

func TestAnimRootMotionCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	writeAnimRootMotionTestGLB(t, inPath)

	// Missing -o when -in-place=true (default) -> ExitUsage.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"animrootmotion", inPath}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("missing -o: expected ExitUsage, got %d", code)
	}

	// Unknown -axes -> ExitUsage.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"animrootmotion", "-in-place=false", "-axes", "xy", inPath}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("bad -axes: expected ExitUsage, got %d", code)
	}

	// Non-GLB input -> ExitUsage.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"animrootmotion", "-in-place=false", filepath.Join(dir, "walk.txt")}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("non-glb input: expected ExitUsage, got %d", code)
	}

	// Unknown root node with -json -> ExitFailed + JSON error envelope.
	stdout.Reset()
	stderr.Reset()
	code := Run([]string{"animrootmotion", "-in-place=false", "-root-node", "MissingBone", "-json", inPath}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("unknown root-node: expected ExitFailed, got %d", code)
	}
	var env clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal failure json: %v\nraw: %s", err, stdout.String())
	}
	if env.OK || !strings.Contains(env.Error, "MissingBone") {
		t.Fatalf("unexpected failure envelope: %+v", env)
	}
}
