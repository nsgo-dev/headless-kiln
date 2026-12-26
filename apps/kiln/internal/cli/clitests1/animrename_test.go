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

func arnmWriteTestGLB(t *testing.T, path string) {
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
	tAcc := addFloatAcc([]float32{0.0, 1.0}, "SCALAR", 1, true)
	vAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0}, "VEC3", 3, false)

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes": []map[string]any{
			{"name": "mixamorig:Hips", "mesh": 0, "children": []int{1, 2}},
			{"name": "mixamorig:Arm.L"},
			{"name": "mixamorig:Arm.R"},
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
				"name": "Armature|Take 001",
				"samplers": []map[string]any{
					{"input": tAcc, "output": vAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
			{
				"name": "Armature|Run Forward",
				"samplers": []map[string]any{
					{"input": tAcc, "output": vAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
			{
				"name": "Take 001",
				"samplers": []map[string]any{
					{"input": tAcc, "output": vAcc, "interpolation": "LINEAR"},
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

func TestAnimRenameCLIJSONAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outJSON := filepath.Join(dir, "out_json.glb")
	outText := filepath.Join(dir, "out_text.glb")
	arnmWriteTestGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t,
		"animrename", inPath,
		"-strip-clip-prefix", "Armature|",
		"-clip-map", "Take 001=idle",
		"-add-clip-prefix", "hero_",
		"-strip-node-prefix", "mixamorig:",
		"-node-replace", ".L=_l,.R=_r",
		"-lowercase-clips",
		"-o", outJSON,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("animrename json exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var resp struct {
		OK           bool   `json:"ok"`
		Command      string `json:"command"`
		Output       string `json:"output"`
		TotalClips   int    `json:"totalClips"`
		ClipsRenamed int    `json:"clipsRenamed"`
		TotalNodes   int    `json:"totalNodes"`
		NodesRenamed int    `json:"nodesRenamed"`
		ClipRenames  []struct {
			Index int    `json:"index"`
			From  string `json:"from"`
			To    string `json:"to"`
		} `json:"clipRenames"`
		NodeRenames []struct {
			Index int    `json:"index"`
			From  string `json:"from"`
			To    string `json:"to"`
		} `json:"nodeRenames"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animrename" || resp.Output != outJSON {
		t.Fatalf("unexpected envelope: %+v", resp)
	}
	if resp.TotalClips != 3 || resp.ClipsRenamed != 3 || len(resp.ClipRenames) != 3 {
		t.Fatalf("unexpected clip renames: %+v", resp)
	}
	if resp.TotalNodes != 3 || resp.NodesRenamed != 3 || len(resp.NodeRenames) != 3 {
		t.Fatalf("unexpected node renames: %+v", resp)
	}

	raw, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantClips := []string{"hero_idle", "hero_run_forward", "hero_idle_2"}
	for i, w := range wantClips {
		if doc.Animations[i].Name != w {
			t.Errorf("animation[%d].Name = %q, want %q", i, doc.Animations[i].Name, w)
		}
	}
	wantNodes := []string{"Hips", "Arm_l", "Arm_r"}
	for i, w := range wantNodes {
		if doc.Nodes[i].Name != w {
			t.Errorf("node[%d].Name = %q, want %q", i, doc.Nodes[i].Name, w)
		}
	}

	// Text output smoke test.
	code, stdout, stderr = clitest1.RunCapture(t, "animrename", inPath, "-strip-node-prefix", "mixamorig:", "-o", outText)
	if code != clicore.ExitOK {
		t.Fatalf("animrename text exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "animrename:") || !strings.Contains(stdout, "wrote") {
		t.Fatalf("unexpected stdout: %s", stdout)
	}
}

func TestAnimRenameCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	outPath := filepath.Join(dir, "out.glb")
	arnmWriteTestGLB(t, inPath)

	// Missing -o -> usage error.
	code, _, stderr := clitest1.RunCapture(t, "animrename", inPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-o") {
		t.Fatalf("missing -o: code=%d stderr=%s", code, stderr)
	}

	// Malformed -clip-map -> usage error.
	code, _, stderr = clitest1.RunCapture(t, "animrename", inPath, "-clip-map", "badpair", "-o", outPath)
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-clip-map") {
		t.Fatalf("bad -clip-map: code=%d stderr=%s", code, stderr)
	}

	// A name the model does not have -> usage error, and no file.
	for _, flag := range []string{"-clip-map", "-node-map"} {
		code, _, stderr = clitest1.RunCapture(t, "animrename", inPath, flag, "nope=x", "-o", outPath)
		if code != clicore.ExitUsage || !strings.Contains(stderr, flag+": no ") || !strings.Contains(stderr, `"nope"`) {
			t.Fatalf("%s with an unknown name: code=%d stderr=%s", flag, code, stderr)
		}
		if _, err := os.Stat(outPath); err == nil {
			t.Fatalf("%s with an unknown name wrote a file", flag)
		}
	}

	// Duplicate clip name with -dedup=false -> ExitFailed with JSON envelope.
	code, stdout, _ := clitest1.RunCapture(t,
		"animrename", inPath,
		"-strip-clip-prefix", "Armature|",
		"-dedup=false",
		"-o", outPath,
		"-json",
	)
	if code != clicore.ExitFailed {
		t.Fatalf("duplicate with -dedup=false: code=%d want %d", code, clicore.ExitFailed)
	}
	var failDoc struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &failDoc); err != nil {
		t.Fatalf("parse failure json: %v\nstdout=%s", err, stdout)
	}
	if failDoc.OK || !strings.Contains(failDoc.Error, "duplicate clip name") {
		t.Fatalf("expected duplicate clip error json, got %+v", failDoc)
	}
}
