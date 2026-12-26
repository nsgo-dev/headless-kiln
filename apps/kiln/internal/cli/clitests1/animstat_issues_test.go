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
)

func aaudWriteCLITestGLB(t *testing.T, path string, defective bool) {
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

	const n = 11
	times := make([]float32, n)
	trans := make([]float32, 0, n*3)
	rots := make([]float32, 0, n*4)
	scales := make([]float32, 0, n*3)
	for i := range n {
		u := float64(i) / float64(n-1)
		times[i] = float32(u)
		if defective {
			trans = append(trans, float32(0.5*u), 0, 0)
			ang := (20.0 * u) * math.Pi / 180.0
			rots = append(rots, 0, float32(2.0*math.Sin(ang/2)), 0, float32(2.0*math.Cos(ang/2)))
			scales = append(scales, 1, 1, 1)
		} else {
			y := 0.1 * math.Sin(2*math.Pi*u)
			trans = append(trans, 0, float32(y), 0)
			ang := 0.2 * math.Sin(2*math.Pi*u)
			rots = append(rots, 0, float32(math.Sin(ang/2)), 0, float32(math.Cos(ang/2)))
			scales = append(scales, float32(1+0.05*math.Sin(2*math.Pi*u)), 1, 1)
		}
	}

	tAcc := addFloatAcc(times, "SCALAR", 1, true)
	transAcc := addFloatAcc(trans, "VEC3", 3, false)
	rotAcc := addFloatAcc(rots, "VEC4", 4, false)
	scaleAcc := addFloatAcc(scales, "VEC3", 3, false)

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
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
				"name": "walk",
				"samplers": []map[string]any{
					{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": rotAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": scaleAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 0, "path": "scale"}},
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

func TestAnimStatAuditCLICleanAndText(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "clean.glb")
	aaudWriteCLITestGLB(t, inPath, false)

	code, stdout, stderr := clitest1.RunCapture(t, "animstat", inPath, "-check-loop", "-strict", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var resp struct {
		OK               bool   `json:"ok"`
		Command          string `json:"command"`
		Pass             bool   `json:"pass"`
		ClipCount        int    `json:"clipCount"`
		TotalChannels    int    `json:"totalChannels"`
		ConstantChannels int    `json:"constantChannels"`
	}
	if err := json.Unmarshal([]byte(stdout), &resp); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !resp.OK || resp.Command != "animstat" || !resp.Pass || resp.ClipCount != 1 || resp.TotalChannels != 3 || resp.ConstantChannels != 0 {
		t.Fatalf("unexpected clean response: %+v", resp)
	}

	// Human-readable output.
	code, stdout, stderr = clitest1.RunCapture(t, "animstat", inPath, "-clip", "walk", "-check-loop")
	if code != clicore.ExitOK {
		t.Fatalf("text exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "walk") || !strings.Contains(stdout, "PASS") {
		t.Fatalf("unexpected text output:\n%s", stdout)
	}
}

// TestAnimStatReport checks the CI report: the issues of the model as SARIF, with stdout left to the report.
func TestAnimStatReport(t *testing.T) {
	inPath := filepath.Join(t.TempDir(), "bad.glb")
	aaudWriteCLITestGLB(t, inPath, true)
	code, stdout, stderr := clitest1.RunCapture(t, "animstat", inPath, "-report", "sarif")
	if code != clicore.ExitOK {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	for _, want := range []string{`"non_unit_quaternion"`, `"constant_channel"`, "channels[1]"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("the SARIF report lacks %s:\n%s", want, stdout)
		}
	}
	if !strings.Contains(stderr, "FAIL") {
		t.Errorf("the text report did not go to stderr:\n%s", stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "animstat", inPath, "-report", "sarif", "-json"); code != clicore.ExitUsage {
		t.Errorf("-report on stdout with -json: exit=%d stderr=%s", code, stderr)
	}
}

func TestAnimStatAuditCLIStrictFail(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "bad.glb")
	aaudWriteCLITestGLB(t, inPath, true)

	// Without -strict -> ExitOK even when Pass is false.
	code, stdout, stderr := clitest1.RunCapture(t, "animstat", inPath, "-check-loop", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("non-strict exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var nonStrict struct {
		OK               bool `json:"ok"`
		Pass             bool `json:"pass"`
		ConstantChannels int  `json:"constantChannels"`
	}
	if err := json.Unmarshal([]byte(stdout), &nonStrict); err != nil {
		t.Fatalf("parse json: %v\nstdout=%s", err, stdout)
	}
	if !nonStrict.OK || nonStrict.Pass || nonStrict.ConstantChannels != 1 {
		t.Fatalf("unexpected non-strict response: %+v", nonStrict)
	}

	// With -strict -> ExitFailed and ok=false.
	code, stdout, _ = clitest1.RunCapture(t, "animstat", inPath, "-check-loop", "-strict", "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("strict exit=%d want %d; stdout=%s", code, clicore.ExitFailed, stdout)
	}
	var strictResp struct {
		OK    bool   `json:"ok"`
		Pass  bool   `json:"pass"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(stdout), &strictResp); err != nil {
		t.Fatalf("parse strict json: %v\nstdout=%s", err, stdout)
	}
	if !strings.Contains(strictResp.Error, "1 error issue(s)") {
		t.Fatalf("strict error %q does not count the errors", strictResp.Error)
	}
	if strictResp.OK || strictResp.Pass || strictResp.Error == "" {
		t.Fatalf("unexpected strict response: %+v", strictResp)
	}
}

func TestAnimStatAuditCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "clean.glb")
	aaudWriteCLITestGLB(t, inPath, false)

	// Missing input argument -> ExitUsage.
	code, _, _ := clitest1.RunCapture(t, "animstat")
	if code != clicore.ExitUsage {
		t.Fatalf("missing arg: code=%d want %d", code, clicore.ExitUsage)
	}

	// Non-.glb extension -> ExitUsage.
	code, _, stderr := clitest1.RunCapture(t, "animstat", filepath.Join(dir, "model.txt"))
	if code != clicore.ExitUsage || !strings.Contains(stderr, ".glb") {
		t.Fatalf("bad ext: code=%d stderr=%s", code, stderr)
	}

	// Invalid -warn-channel-keyframes -> ExitUsage.
	code, _, _ = clitest1.RunCapture(t, "animstat", inPath, "-warn-channel-keyframes", "0")
	if code != clicore.ExitUsage {
		t.Fatalf("bad warn-channel-keyframes: code=%d want %d", code, clicore.ExitUsage)
	}

	// Invalid -constant-tol -> ExitUsage.
	code, _, _ = clitest1.RunCapture(t, "animstat", inPath, "-constant-tol", "-1")
	if code != clicore.ExitUsage {
		t.Fatalf("bad constant-tol: code=%d want %d", code, clicore.ExitUsage)
	}

	// Missing input file -> ExitFailed with JSON envelope.
	code, stdout, _ := clitest1.RunCapture(t, "animstat", filepath.Join(dir, "missing.glb"), "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("missing file: code=%d want %d", code, clicore.ExitFailed)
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
}
