package animslice

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func acpyBuildTestGLB(t *testing.T, withAnimations bool) []byte {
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
	ibmAcc := addFloatAcc([]float32{
		1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1,
		1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1,
	}, "MAT4", 16, false)

	// Idle: 2 keyframes (0, 1.0), LINEAR translation
	tIdle := addFloatAcc([]float32{0, 1.0}, "SCALAR", 1, true)
	vIdle := addFloatAcc([]float32{0, 0, 0, 0, 0.1, 0}, "VEC3", 3, false)

	// Walk: 3 keyframes (0, 0.5, 1.0), STEP rotation + LINEAR translation
	tWalk := addFloatAcc([]float32{0, 0.5, 1.0}, "SCALAR", 1, true)
	vWalkTrans := addFloatAcc([]float32{0, 0, 0, 0, 0.2, 0.5, 0, 0, 1.0}, "VEC3", 3, false)
	vWalkRot := addFloatAcc([]float32{
		0, 0, 0, 1,
		0, 0.258819, 0, 0.965926,
		0, 0, 0, 1,
	}, "VEC4", 4, false)

	// Run: 2 keyframes (0, 0.6), CUBICSPLINE scale (3 * 3 * 2 = 18 floats)
	tRun := addFloatAcc([]float32{0, 0.6}, "SCALAR", 1, true)
	vRunCubic := addFloatAcc([]float32{
		0, 0, 0, 1, 1, 1, 0.1, 0.1, 0.1,
		0.1, 0.1, 0.1, 1.2, 1.2, 1.2, 0, 0, 0,
	}, "VEC3", 3, false)

	// Attack: 2 keyframes (0, 0.4), LINEAR translation
	tAttack := addFloatAcc([]float32{0, 0.4}, "SCALAR", 1, true)
	vAttack := addFloatAcc([]float32{0, 0, 0, 1.5, 0, 0}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0, "skin": 0, "children": []int{1}},
			{"name": "Spine"},
		},
		"materials": []map[string]any{
			{"name": "HeroMat"},
		},
		"meshes": []map[string]any{
			{
				"name": "HeroMesh",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}, "material": 0},
				},
			},
		},
		"skins": []map[string]any{
			{
				"name":                "HeroSkin",
				"inverseBindMatrices": ibmAcc,
				"joints":              []int{0, 1},
			},
		},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}

	if withAnimations {
		doc["animations"] = []map[string]any{
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": tWalk, "output": vWalkTrans, "interpolation": "LINEAR"},
					{"input": tWalk, "output": vWalkRot, "interpolation": "STEP"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
				},
			},
			{
				"name": "idle",
				"samplers": []map[string]any{
					{"input": tIdle, "output": vIdle, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
			{
				"name": "run",
				"samplers": []map[string]any{
					{"input": tRun, "output": vRunCubic, "interpolation": "CUBICSPLINE"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 1, "path": "scale"}},
				},
			},
			{
				"name": "attack",
				"samplers": []map[string]any{
					{"input": tAttack, "output": vAttack, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
		}
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return animcore.PackAnimGLB(jb, bin)
}

func acpyWriteTestGLB(t *testing.T, dir, name string, withAnimations bool) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, acpyBuildTestGLB(t, withAnimations), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAnimCopySelectReorderRenameAndInterpolations(t *testing.T) {
	dir := t.TempDir()
	inPath := acpyWriteTestGLB(t, dir, "in.glb", true)
	outPath := filepath.Join(dir, "out.glb")

	rep, err := CopyAnimGLB(inPath, outPath, AnimCopyOptions{
		Clips: []string{"idle,walk=loco_walk,run"},
	})
	if err != nil {
		t.Fatalf("CopyAnimGLB: %v", err)
	}

	if rep.InputClips != 4 || rep.OutputClips != 3 || rep.ClonedClips != 0 || rep.DroppedClips != 1 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if len(rep.Clips) != 3 {
		t.Fatalf("want 3 clip entries, got %d", len(rep.Clips))
	}
	wantOrder := []string{"idle", "loco_walk", "run"}
	for i, want := range wantOrder {
		if rep.Clips[i].OutputName != want {
			t.Fatalf("clip[%d] OutputName=%q, want %q", i, rep.Clips[i].OutputName, want)
		}
	}
	if rep.Clips[1].SourceName != "walk" || rep.Clips[1].Channels != 2 || rep.Clips[1].Cloned {
		t.Fatalf("unexpected loco_walk entry: %+v", rep.Clips[1])
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	if len(doc.Meshes) != 1 || len(doc.Materials) != 1 || len(doc.Skins) != 1 || len(doc.Nodes) != 2 {
		t.Fatalf("scene structure not preserved: meshes=%d mats=%d skins=%d nodes=%d",
			len(doc.Meshes), len(doc.Materials), len(doc.Skins), len(doc.Nodes))
	}
	if len(doc.Animations) != 3 {
		t.Fatalf("want 3 animations, got %d", len(doc.Animations))
	}
	for i, want := range wantOrder {
		if doc.Animations[i].Name != want {
			t.Fatalf("anim[%d].Name=%q, want %q", i, doc.Animations[i].Name, want)
		}
	}
	// Verify STEP interpolation preserved on renamed walk clip.
	if got := doc.Animations[1].Channels[1].Interpolation; got != gltf.InterpolationStep {
		t.Fatalf("loco_walk channel 1 interpolation=%v, want STEP", got)
	}
	// Verify CUBICSPLINE interpolation and full 18-value array preserved on run clip.
	runCh := doc.Animations[2].Channels[0]
	if runCh.Interpolation != gltf.InterpolationCubicSpline {
		t.Fatalf("run channel 0 interpolation=%v, want CUBICSPLINE", runCh.Interpolation)
	}
	if len(runCh.Values) != 18 {
		t.Fatalf("run CUBICSPLINE values len=%d, want 18", len(runCh.Values))
	}
}

func TestAnimCopyExcludeAndClone(t *testing.T) {
	dir := t.TempDir()
	inPath := acpyWriteTestGLB(t, dir, "in.glb", true)
	outPath := filepath.Join(dir, "out.glb")

	rep, err := CopyAnimGLB(inPath, outPath, AnimCopyOptions{
		Exclude: []string{"run"},
		Clone:   []string{"idle=idle_combat,attack=attack_heavy,run=run_sprint"},
	})
	if err != nil {
		t.Fatalf("CopyAnimGLB: %v", err)
	}

	if rep.InputClips != 4 || rep.OutputClips != 6 || rep.ClonedClips != 3 || rep.DroppedClips != 0 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	wantNames := []string{"walk", "idle", "attack", "idle_combat", "attack_heavy", "run_sprint"}
	gotNames := make([]string, len(rep.Clips))
	for i, c := range rep.Clips {
		gotNames[i] = c.OutputName
	}
	if !slices.Equal(gotNames, wantNames) {
		t.Fatalf("names=%v, want %v", gotNames, wantNames)
	}
	for i := 0; i < 3; i++ {
		if rep.Clips[i].Cloned {
			t.Fatalf("clip[%d] should not be marked Cloned", i)
		}
	}
	for i := 3; i < 6; i++ {
		if !rep.Clips[i].Cloned {
			t.Fatalf("clip[%d] should be marked Cloned", i)
		}
	}

	// Verify cloned CUBICSPLINE clip preserved its interpolation and values.
	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	sprintCh := doc.Animations[5].Channels[0]
	if sprintCh.Interpolation != gltf.InterpolationCubicSpline || len(sprintCh.Values) != 18 {
		t.Fatalf("cloned CUBICSPLINE channel corrupted: interp=%v len=%d", sprintCh.Interpolation, len(sprintCh.Values))
	}
}

func TestAnimCopySortAndDedup(t *testing.T) {
	dir := t.TempDir()
	inPath := acpyWriteTestGLB(t, dir, "in.glb", true)
	outErr := filepath.Join(dir, "err.glb")
	outOK := filepath.Join(dir, "ok.glb")

	// Duplicate without -dedup must error.
	_, err := CopyAnimGLB(inPath, outErr, AnimCopyOptions{
		Clips: []string{"walk,idle"},
		Clone: []string{"idle=walk"},
		Dedup: false,
	})
	if err == nil || !strings.Contains(err.Error(), "duplicate output clip name") {
		t.Fatalf("want duplicate error, got %v", err)
	}

	// Duplicate with -dedup=true and -sort=true disambiguates and sorts alphabetically.
	rep, err := CopyAnimGLB(inPath, outOK, AnimCopyOptions{
		Clips: []string{"walk,idle,walk"},
		Clone: []string{"idle=walk"},
		Dedup: true,
		Sort:  true,
	})
	if err != nil {
		t.Fatalf("CopyAnimGLB dedup+sort: %v", err)
	}
	wantNames := []string{"idle", "walk", "walk_2", "walk_3"}
	gotNames := make([]string, len(rep.Clips))
	for i, c := range rep.Clips {
		gotNames[i] = c.OutputName
	}
	if !slices.Equal(gotNames, wantNames) {
		t.Fatalf("names=%v, want %v", gotNames, wantNames)
	}
	if !rep.Sorted || !rep.Dedup {
		t.Fatalf("expected Sorted=true and Dedup=true, got %+v", rep)
	}
}

func TestAnimCopyDeterministicOutput(t *testing.T) {
	dir := t.TempDir()
	inPath := acpyWriteTestGLB(t, dir, "in.glb", true)
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	opts := AnimCopyOptions{
		Clips: []string{"run,walk=loco_walk,idle"},
		Clone: []string{"idle=idle_alt"},
		Sort:  true,
	}
	if _, err := CopyAnimGLB(inPath, out1, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := CopyAnimGLB(inPath, out2, opts); err != nil {
		t.Fatal(err)
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatal("CopyAnimGLB output is not byte-identical across repeated runs")
	}
}

func TestAnimCopyErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := acpyWriteTestGLB(t, dir, "in.glb", true)
	noAnimPath := acpyWriteTestGLB(t, dir, "noanim.glb", false)
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		in   string
		out  string
		opts AnimCopyOptions
		want string
	}{
		{"empty input", "", outPath, AnimCopyOptions{}, "input path is required"},
		{"empty output", inPath, "", AnimCopyOptions{}, "output path is required"},
		{"no animations", noAnimPath, outPath, AnimCopyOptions{}, "contains no animations"},
		{"missing clip", inPath, outPath, AnimCopyOptions{Clips: []string{"nope"}}, "not found"},
		{"missing clone src", inPath, outPath, AnimCopyOptions{Clone: []string{"nope=dst"}}, "not found"},
		{"bad clone pair", inPath, outPath, AnimCopyOptions{Clone: []string{"idle"}}, "expected src=dst"},
		{"empty clip dst", inPath, outPath, AnimCopyOptions{Clips: []string{"idle="}}, "target name must not be empty"},
		{"bad exclude glob", inPath, outPath, AnimCopyOptions{Exclude: []string{"["}}, "invalid glob"},
		{"renamed glob", inPath, outPath, AnimCopyOptions{Clips: []string{"r*=x"}}, "cannot rename"},
		{"unmatched glob", inPath, outPath, AnimCopyOptions{Clips: []string{"zz*"}}, "matches no clip"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := CopyAnimGLB(tc.in, tc.out, tc.opts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got err=%v, want substring %q", err, tc.want)
			}
		})
	}
}
