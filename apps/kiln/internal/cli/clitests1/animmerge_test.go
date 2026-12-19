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

func writeAnimMergeTestGLB(t *testing.T, path string, nodeNames []string, clipName string) {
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
	tAcc := addFloatAcc([]float32{0, 0.5, 1.0}, "SCALAR", 1, true)
	trAcc := addFloatAcc([]float32{0, 0, 0, 0, 0.2, 0, 0, 0, 0}, "VEC3", 3, false)

	nodes := make([]map[string]any, 0, len(nodeNames))
	for i, name := range nodeNames {
		nd := map[string]any{"name": name}
		if i == 0 {
			nd["mesh"] = 0
		}
		if i+1 < len(nodeNames) {
			nd["children"] = []int{i + 1}
		}
		nodes = append(nodes, nd)
	}

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": nodes,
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
				"name": clipName,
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

func TestAnimMergeCLIBasicAndJSON(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "hero_base.glb")
	walk := filepath.Join(dir, "walk.glb")
	run := filepath.Join(dir, "run.glb")
	out := filepath.Join(dir, "hero_merged.glb")

	writeAnimMergeTestGLB(t, base, []string{"Hips", "Spine"}, "idle")
	writeAnimMergeTestGLB(t, walk, []string{"Hips", "Spine"}, "walk")
	writeAnimMergeTestGLB(t, run, []string{"mixamorig:Hips", "mixamorig:Spine"}, "mixamo.com")

	code, stdout, stderr := clitest1.RunCapture(t, "animmerge", base, walk, run, "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("animmerge exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var rep struct {
		OK              bool     `json:"ok"`
		Command         string   `json:"command"`
		Output          string   `json:"output"`
		BaseFile        string   `json:"baseFile"`
		SourceFiles     []string `json:"sourceFiles"`
		BaseClipsKept   int      `json:"baseClipsKept"`
		ClipsAdded      int      `json:"clipsAdded"`
		TotalClips      int      `json:"totalClips"`
		ChannelsMapped  int      `json:"channelsMapped"`
		ChannelsSkipped int      `json:"channelsSkipped"`
		Clips           []struct {
			Name     string  `json:"name"`
			Source   string  `json:"source"`
			Duration float64 `json:"duration"`
			Channels int     `json:"channels"`
		} `json:"clips"`
	}
	if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
		t.Fatalf("parse json: %v\n%s", err, stdout)
	}
	if !rep.OK || rep.Command != "animmerge" || rep.Output != out {
		t.Fatalf("unexpected envelope: %+v", rep)
	}
	if rep.BaseClipsKept != 1 || rep.ClipsAdded != 2 || rep.TotalClips != 3 {
		t.Fatalf("unexpected clip counts: %+v", rep)
	}
	if rep.ChannelsMapped != 2 || rep.ChannelsSkipped != 0 {
		t.Fatalf("unexpected channel counts: %+v", rep)
	}

	glbBytes, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	doc, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(doc.Animations) != 3 {
		t.Fatalf("output animations = %d, want 3", len(doc.Animations))
	}
	if doc.Animations[0].Name != "idle" || doc.Animations[1].Name != "walk" || doc.Animations[2].Name != "run" {
		t.Fatalf("got clip names [%q, %q, %q]", doc.Animations[0].Name, doc.Animations[1].Name, doc.Animations[2].Name)
	}
}

func TestAnimMergeCLIRenameFromFileAndAnimFlag(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "hero_base.glb")
	attack := filepath.Join(dir, "sword_slash.glb")
	out := filepath.Join(dir, "merged.glb")

	writeAnimMergeTestGLB(t, base, []string{"Hips"}, "idle")
	writeAnimMergeTestGLB(t, attack, []string{"Hips"}, "ArmatureAction")

	code, stdout, stderr := clitest1.RunCapture(t, "animmerge", base, "-anim", attack, "-keep-base-clips=false", "-rename-from-file", "-o", out)
	if code != clicore.ExitOK {
		t.Fatalf("animmerge exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "sword_slash") {
		t.Fatalf("expected stdout to mention sword_slash, got:\n%s", stdout)
	}

	glbBytes, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 1 || doc.Animations[0].Name != "sword_slash" {
		t.Fatalf("expected 1 animation named sword_slash, got %d (%+v)", len(doc.Animations), doc.Animations)
	}
}

func TestAnimMergeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base.glb")
	animFile := filepath.Join(dir, "walk.glb")
	out := filepath.Join(dir, "out.glb")
	writeAnimMergeTestGLB(t, base, []string{"Hips"}, "idle")
	writeAnimMergeTestGLB(t, animFile, []string{"Hips"}, "walk")

	// Fewer than 2 positional arguments (and no -anim flag).
	if code, _, _ := clitest1.RunCapture(t, "animmerge", base, "-o", out); code != clicore.ExitUsage {
		t.Fatalf("1 positional arg exit = %d, want %d", code, clicore.ExitUsage)
	}
	if code, _, _ := clitest1.RunCapture(t, "animmerge", "-o", out); code != clicore.ExitUsage {
		t.Fatalf("0 positional args exit = %d, want %d", code, clicore.ExitUsage)
	}
	// Missing -o flag.
	if code, _, _ := clitest1.RunCapture(t, "animmerge", base, animFile); code != clicore.ExitUsage {
		t.Fatalf("missing -o exit = %d, want %d", code, clicore.ExitUsage)
	}
	// Invalid output extension.
	if code, _, _ := clitest1.RunCapture(t, "animmerge", base, animFile, "-o", filepath.Join(dir, "out.obj")); code != clicore.ExitUsage {
		t.Fatalf("bad -o ext exit = %d, want %d", code, clicore.ExitUsage)
	}
}
