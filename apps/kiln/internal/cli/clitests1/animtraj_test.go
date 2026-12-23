package clitests1

import (
	"bytes"
	"encoding/binary"
	"encoding/csv"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func atrjTestWriteGLB(t *testing.T, path string) {
	t.Helper()

	var bin []byte
	var views []map[string]any
	var accs []map[string]any

	addFloats := func(vals []float32, accType string, comps int, minmax bool) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		bv := len(views)
		views = append(views, map[string]any{
			"buffer":     0,
			"byteOffset": off,
			"byteLength": len(vals) * 4,
		})
		acc := map[string]any{
			"bufferView":    bv,
			"componentType": 5126,
			"count":         len(vals) / comps,
			"type":          accType,
		}
		if minmax && len(vals) > 0 {
			lo, hi := vals[0], vals[0]
			for _, v := range vals[1:] {
				if v < lo {
					lo = v
				}
				if v > hi {
					hi = v
				}
			}
			acc["min"] = []float32{lo}
			acc["max"] = []float32{hi}
		}
		idx := len(accs)
		accs = append(accs, acc)
		return idx
	}

	posAcc := addFloats([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", 3, false)
	tRootAcc := addFloats([]float32{0, 1}, "SCALAR", 1, true)
	vRootAcc := addFloats([]float32{0, 1, 0, 2, 1, 0}, "VEC3", 3, false)

	tFootAcc := addFloats([]float32{0.0, 0.2, 0.6, 1.0}, "SCALAR", 1, true)
	vFootAcc := addFloats([]float32{
		0, 0.50, 0,
		0, 0.02, 0,
		0, 0.02, 0,
		0, 0.50, 0,
	}, "VEC3", 3, false)

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0, 1, 2}}},
		"nodes": []map[string]any{
			{"name": "Root"},
			{"name": "Foot_L"},
			{"name": "Mesh", "mesh": 0},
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
					{"input": tRootAcc, "output": vRootAcc, "interpolation": "LINEAR"},
					{"input": tFootAcc, "output": vFootAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 1, "path": "translation"}},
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

func TestAnimTrajCLIJSONAndCSV(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	atrjTestWriteGLB(t, inPath)

	// 1. JSON export + -json stdout envelope.
	outJSON := filepath.Join(dir, "traj.json")
	code, stdout, stderr := clitest1.RunCapture(t, "animtraj", inPath, "-clip", "Walk", "-fps", "10", "-o", outJSON, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("animtraj -json failed (%d): stderr=%s stdout=%s", code, stderr, stdout)
	}
	var res clirestored.AtrjResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal stdout json: %v\n%s", err, stdout)
	}
	if !res.OK || res.Command != "animtraj" || res.AnimTrajReport == nil {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.Clip != "Walk" || res.FrameCount != 11 || res.TrackCount != 2 || res.Output != outJSON {
		t.Errorf("unexpected report metadata: clip=%q frames=%d tracks=%d out=%q", res.Clip, res.FrameCount, res.TrackCount, res.Output)
	}
	if len(res.ContactEvents) != 1 || res.ContactEvents[0].Node != "Foot_L" {
		t.Errorf("unexpected contact events: %+v", res.ContactEvents)
	}
	if _, err := os.Stat(outJSON); err != nil {
		t.Fatalf("expected JSON file at %s: %v", outJSON, err)
	}

	// 2. CSV export with -nodes filter and human-readable stdout.
	outCSV := filepath.Join(dir, "traj.csv")
	code, stdout, stderr = clitest1.RunCapture(t, "animtraj", inPath, "-fps", "10", "-joints", "Foot_L", "-format", "csv", "-o", outCSV)
	if code != clicore.ExitOK {
		t.Fatalf("animtraj -format csv failed (%d): stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "animtraj ") || !strings.Contains(stdout, "wrote "+outCSV) {
		t.Errorf("unexpected text stdout: %q", stdout)
	}
	rawCSV, err := os.ReadFile(outCSV)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(bytes.NewReader(rawCSV)).ReadAll()
	if err != nil {
		t.Fatalf("parse csv: %v", err)
	}
	if len(rows) != 12 {
		t.Fatalf("CSV rows = %d, want 12 (header + 11 frames)", len(rows))
	}
	if rows[0][0] != "frame" || rows[0][10] != "in_contact" {
		t.Errorf("unexpected CSV header: %v", rows[0])
	}
}

func TestAnimTrajCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk.glb")
	atrjTestWriteGLB(t, inPath)

	cases := []struct {
		name string
		args []string
	}{
		{"no args", []string{"animtraj"}},
		{"non-glb input", []string{"animtraj", filepath.Join(dir, "in.txt")}},
		{"low fps", []string{"animtraj", inPath, "-fps", "0.5"}},
		{"high fps", []string{"animtraj", inPath, "-fps", "300"}},
		{"negative contact height", []string{"animtraj", inPath, "-contact-height", "-0.1"}},
		{"negative contact speed", []string{"animtraj", inPath, "-contact-speed", "-0.1"}},
		{"invalid format", []string{"animtraj", inPath, "-format", "xml"}},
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
