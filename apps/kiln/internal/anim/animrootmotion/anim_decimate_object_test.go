package animrootmotion

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

const adecArmKeys = 61

// adecBuildArmGLB builds Root -> Elbow -> Hand, 0.3 m apart along X. Root swings around Z on a half sine with alternating 0.4 degree noise that local tolerances keep; Elbow bends linearly.
func adecBuildArmGLB(t *testing.T) []byte {
	t.Helper()
	var bin []byte
	var bufferViews []map[string]any
	var accessors []map[string]any
	addAcc := func(vals []float32, typ string, comps int, minmax bool) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		bufferViews = append(bufferViews, map[string]any{"buffer": 0, "byteOffset": off, "byteLength": len(vals) * 4})
		acc := map[string]any{"bufferView": len(bufferViews) - 1, "componentType": 5126, "count": len(vals) / comps, "type": typ}
		if minmax {
			acc["min"] = []float32{vals[0]}
			acc["max"] = []float32{vals[len(vals)-1]}
		}
		accessors = append(accessors, acc)
		return len(accessors) - 1
	}
	rotZ := func(deg float64) []float32 {
		h := deg * math.Pi / 360
		return []float32{0, 0, float32(math.Sin(h)), float32(math.Cos(h))}
	}
	times := make([]float32, adecArmKeys)
	var rootRot, elbowRot []float32
	for i := range adecArmKeys {
		u := float64(i) / float64(adecArmKeys-1)
		times[i] = float32(u * 2)
		noise := 0.4
		if i%2 == 1 {
			noise = -noise
		}
		rootRot = append(rootRot, rotZ(30*math.Sin(u*math.Pi)+noise)...)
		elbowRot = append(elbowRot, rotZ(20*u)...)
	}
	tAcc := addAcc(times, "SCALAR", 1, true)
	rootAcc := addAcc(rootRot, "VEC4", 4, false)
	elbowAcc := addAcc(elbowRot, "VEC4", 4, false)
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes": []map[string]any{
			{"name": "Root", "children": []int{1}},
			{"name": "Elbow", "translation": []float32{0.3, 0, 0}, "children": []int{2}},
			{"name": "Hand", "translation": []float32{0.3, 0, 0}},
		},
		"animations": []map[string]any{{
			"name": "wave",
			"samplers": []map[string]any{
				{"input": tAcc, "output": rootAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": elbowAcc, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "rotation"}},
				{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
			},
		}},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return animcore.PackAnimGLB(jb, bin)
}

func adecRunArm(t *testing.T, opts AnimDecimateOptions) (AnimDecimateReport, []byte, []byte) {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "arm.glb")
	out := filepath.Join(dir, "out.glb")
	src := adecBuildArmGLB(t)
	if err := os.WriteFile(in, src, 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := DecimateAnimGLB(in, out, opts)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return rep, src, b
}

func adecChannelKeys(t *testing.T, glb []byte, ci int) int {
	t.Helper()
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	return len(doc.Animations[0].Channels[ci].Times)
}

// adecResampledErrors plays both files with the glTF sampler at every source key time and returns, per node, the largest distance between their shell vertices.
func adecResampledErrors(t *testing.T, src, out []byte, shell float32) []float64 {
	t.Helper()
	a, err := gltf.Load(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	errs := make([]float64, len(a.Nodes))
	verts := []math3d.Vec3{{X: shell}, {Y: shell}, {Z: shell}}
	for _, tm := range a.Animations[0].Channels[0].Times {
		a.Animations[0].Apply(a, tm)
		b.Animations[0].Apply(b, tm)
		if err := a.ComputeWorldMatrices(); err != nil {
			t.Fatal(err)
		}
		if err := b.ComputeWorldMatrices(); err != nil {
			t.Fatal(err)
		}
		for n := range a.Nodes {
			for _, v := range verts {
				pa := a.Nodes[n].WorldMatrix.TransformPoint(v)
				pb := b.Nodes[n].WorldMatrix.TransformPoint(v)
				d := math.Sqrt(float64((pa.X-pb.X)*(pa.X-pb.X) + (pa.Y-pb.Y)*(pa.Y-pb.Y) + (pa.Z-pb.Z)*(pa.Z-pb.Z)))
				errs[n] = max(errs[n], d)
			}
		}
	}
	return errs
}

// adecFloatSlack absorbs float32 storage and playback rounding at arm length.
const adecFloatSlack = 2e-6

func TestAnimDecimateObjectSpaceArm(t *testing.T) {
	_, _, localOut := adecRunArm(t, DefaultAnimDecimateOptions())
	localRoot := adecChannelKeys(t, localOut, 0)
	if localRoot < adecArmKeys-2 {
		t.Fatalf("local mode should keep the root noise keys, kept %d of %d", localRoot, adecArmKeys)
	}

	const tol = 0.01
	rep, src, objOut := adecRunArm(t, AnimDecimateOptions{ErrorSpace: "object", Tol: tol, TolSet: true})
	objRoot := adecChannelKeys(t, objOut, 0)
	if objRoot >= localRoot || objRoot <= 2 {
		t.Fatalf("object mode root keys = %d, want fewer than local %d and more than 2", objRoot, localRoot)
	}
	t.Logf("root keys: source %d, local %d, object %d", adecArmKeys, localRoot, objRoot)
	if got := adecChannelKeys(t, objOut, 1); got != 2 {
		t.Fatalf("linear elbow bend should reduce to 2 keys, got %d", got)
	}
	for n, e := range adecResampledErrors(t, src, objOut, adecDefaultShell) {
		if e > tol+adecFloatSlack {
			t.Fatalf("node %d resampled error %.6g exceeds tol %g", n, e, tol)
		}
	}
	cr := rep.Clips[0]
	if rep.ErrorSpace != "object" || cr.MaxObjectError <= 0 || cr.MaxObjectError > tol || cr.MaxObjectErrorBone == "" {
		t.Fatalf("unexpected object report: %+v", rep)
	}
	if cr.EstimatedBytesAfter >= cr.EstimatedBytesBefore {
		t.Fatalf("estimated bytes %d -> %d did not shrink", cr.EstimatedBytesBefore, cr.EstimatedBytesAfter)
	}

	// A tight tolerance keeps the noise: removing a root key moves the hand by millimeters.
	_, _, tightOut := adecRunArm(t, AnimDecimateOptions{ErrorSpace: "object", Tol: 1e-4, TolSet: true})
	if got := adecChannelKeys(t, tightOut, 0); got < adecArmKeys-2 {
		t.Fatalf("tight object tolerance kept %d root keys, want nearly all", got)
	}
}

func TestAnimDecimateObjectSpaceBoneTol(t *testing.T) {
	const tol, handTol = 0.01, 0.002
	_, _, base := adecRunArm(t, AnimDecimateOptions{ErrorSpace: "object", Tol: tol, TolSet: true})
	_, src, over := adecRunArm(t, AnimDecimateOptions{ErrorSpace: "object", Tol: tol, TolSet: true, BoneTols: []AnimDecimateBoneTol{{Pattern: "HAND", Tol: handTol}}})
	if b, o := adecChannelKeys(t, base, 0), adecChannelKeys(t, over, 0); o <= b {
		t.Fatalf("hand override kept %d root keys, want more than %d", o, b)
	}
	errs := adecResampledErrors(t, src, over, adecDefaultShell)
	if errs[2] > handTol+adecFloatSlack || errs[1] > tol+adecFloatSlack {
		t.Fatalf("errors %v exceed elbow %g or hand %g", errs, tol, handTol)
	}

	// Globs match case-insensitively and the first match wins.
	_, _, glob := adecRunArm(t, AnimDecimateOptions{ErrorSpace: "object", Tol: tol, TolSet: true, BoneTols: []AnimDecimateBoneTol{{Pattern: "*AN?", Tol: handTol}, {Pattern: "hand", Tol: 1}}})
	if !bytes.Equal(glob, over) {
		t.Fatal("glob override should match the exact-name override")
	}
}

func TestAnimDecimateObjectSpaceDeterminism(t *testing.T) {
	opts := AnimDecimateOptions{ErrorSpace: "object", Tol: 0.005, TolSet: true, CollapseConstant: true, BoneTols: []AnimDecimateBoneTol{{Pattern: "elbow", Tol: 0.001}}}
	_, _, a := adecRunArm(t, opts)
	_, _, b := adecRunArm(t, opts)
	if !bytes.Equal(a, b) {
		t.Fatal("object-space decimation is not deterministic")
	}
}

func TestAnimDecimateLocalUnchangedByReport(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.glb")
	if err := os.WriteFile(in, adecBuildTestGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}
	outDefault := filepath.Join(dir, "default.glb")
	outReport := filepath.Join(dir, "report.glb")
	repDefault, err := DecimateAnimGLB(in, outDefault, DefaultAnimDecimateOptions())
	if err != nil {
		t.Fatal(err)
	}
	opts := DefaultAnimDecimateOptions()
	opts.ErrorSpace = "local"
	opts.Report = true
	repReport, err := DecimateAnimGLB(in, outReport, opts)
	if err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(outDefault)
	b, _ := os.ReadFile(outReport)
	if !bytes.Equal(a, b) {
		t.Fatal("-report changed local-mode output")
	}
	js, err := json.Marshal(repDefault)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"errorSpace", "estimatedBytesBefore", "maxObjectError"} {
		if bytes.Contains(js, []byte(field)) {
			t.Fatalf("default report gained %q: %s", field, js)
		}
	}
	if repReport.ErrorSpace != "local" || repReport.Clips[0].EstimatedBytesBefore == 0 || repReport.Clips[0].MaxObjectErrorBone == "" {
		t.Fatalf("report fields missing: %+v", repReport)
	}
}

func TestAnimDecimateObjectSpaceValidation(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "in.glb")
	out := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(in, adecBuildArmGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, opts := range map[string]AnimDecimateOptions{
		"space":   {ErrorSpace: "world"},
		"shell":   {ErrorSpace: "object", Shell: -1, ShellSet: true},
		"tol":     {ErrorSpace: "object", Tol: math.NaN(), TolSet: true},
		"pattern": {ErrorSpace: "object", BoneTols: []AnimDecimateBoneTol{{Pattern: "[", Tol: 1}}},
	} {
		if _, err := DecimateAnimGLB(in, out, opts); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if _, err := ParseAnimDecimateBoneTols("Head=0.0003, *Finger*=0.002"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"Head", "=1", "Head=-1", "Head=x", "[=1"} {
		if _, err := ParseAnimDecimateBoneTols(bad); err == nil {
			t.Errorf("ParseAnimDecimateBoneTols(%q) accepted", bad)
		}
	}
}
