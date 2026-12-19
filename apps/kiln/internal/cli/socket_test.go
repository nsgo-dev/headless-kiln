package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormeshislands"
)

func writeSocketTestGLB(t *testing.T, dir, name string, minP, maxP [3]float32, rigged bool) string {
	t.Helper()
	verts := [][3]float32{
		{minP[0], minP[1], minP[2]},
		{maxP[0], minP[1], minP[2]},
		{maxP[0], maxP[1], minP[2]},
		{minP[0], maxP[1], minP[2]},
		{minP[0], minP[1], maxP[2]},
		{maxP[0], minP[1], maxP[2]},
		{maxP[0], maxP[1], maxP[2]},
		{minP[0], maxP[1], maxP[2]},
	}
	indices := []uint16{0, 1, 2, 0, 2, 3, 4, 6, 5, 4, 7, 6}
	var bin []byte
	for _, v := range verts {
		for _, c := range v {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(c))
		}
	}
	posLen := len(bin)
	idxOff := len(bin)
	for _, idx := range indices {
		bin = binary.LittleEndian.AppendUint16(bin, idx)
	}
	idxLen := len(bin) - idxOff
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}

	nodes := []map[string]any{{"name": "MeshNode", "mesh": 0}}
	sceneNodes := []int{0}
	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"buffers": []map[string]any{
			{"byteLength": len(bin)},
		},
		"bufferViews": []map[string]any{
			{"buffer": 0, "byteOffset": 0, "byteLength": posLen, "target": 34962},
			{"buffer": 0, "byteOffset": idxOff, "byteLength": idxLen, "target": 34963},
		},
		"accessors": []map[string]any{
			{"bufferView": 0, "componentType": 5126, "count": len(verts), "type": "VEC3", "min": []float32{minP[0], minP[1], minP[2]}, "max": []float32{maxP[0], maxP[1], maxP[2]}},
			{"bufferView": 1, "componentType": 5123, "count": len(indices), "type": "SCALAR"},
		},
		"materials": []map[string]any{
			{"name": "Mat0", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.7, 0.7, 0.7, 1}}},
		},
		"meshes": []map[string]any{
			{"name": "MeshNode", "primitives": []map[string]any{{"attributes": map[string]int{"POSITION": 0}, "indices": 1, "material": 0}}},
		},
	}

	if rigged {
		nodes[0]["skin"] = 0
		nodes = append(nodes,
			map[string]any{"name": "Hips", "translation": []float64{0, 0.9, 0}, "children": []int{2, 7, 8}},
			map[string]any{"name": "Spine", "translation": []float64{0, 0.15, 0}, "children": []int{3}},
			map[string]any{"name": "Chest", "translation": []float64{0, 0.25, 0}, "children": []int{4, 5, 6}},
			map[string]any{"name": "Head", "translation": []float64{0, 0.25, 0}},
			map[string]any{"name": "LeftHand", "translation": []float64{0.55, 0, 0}},
			map[string]any{"name": "RightHand", "translation": []float64{-0.55, 0, 0}},
			map[string]any{"name": "LeftUpperLeg", "translation": []float64{0.1, -0.05, 0}, "children": []int{9}},
			map[string]any{"name": "RightUpperLeg", "translation": []float64{-0.1, -0.05, 0}, "children": []int{10}},
			map[string]any{"name": "LeftFoot", "translation": []float64{0, -0.85, 0}},
			map[string]any{"name": "RightFoot", "translation": []float64{0, -0.85, 0}},
		)
		sceneNodes = append(sceneNodes, 1)
		doc["skins"] = []map[string]any{
			{"name": "Skin0", "joints": []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, "skeleton": 1},
		}
	}
	doc["nodes"] = nodes
	doc["scenes"] = []map[string]any{{"nodes": sceneNodes}}
	doc["scene"] = 0

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	jPad := (4 - len(jb)%4) % 4
	jLen := len(jb) + jPad
	total := 12 + 8 + jLen + 8 + len(bin)
	out := make([]byte, 0, total)
	out = binary.LittleEndian.AppendUint32(out, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(total))
	out = binary.LittleEndian.AppendUint32(out, uint32(jLen))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, jb...)
	for range jPad {
		out = append(out, 0x20)
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	out = append(out, bin...)

	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, out, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSocketCLIAddListRemoveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := writeSocketTestGLB(t, dir, "hero.glb", [3]float32{-0.5, 0, -0.2}, [3]float32{0.5, 1.7, 0.2}, true)
	outPath := filepath.Join(dir, "hero-sockets.glb")
	manifestPath := filepath.Join(dir, "sockets.json")

	// 1. Add two sockets via CLI and export manifest.
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"socket",
		"-add", "socket_sword:RightHand:0,0.02,0.05:0,90,0",
		"-add", "socket_aura::0,1.0,0",
		"-manifest", manifestPath,
		"-validate",
		"-o", outPath,
		"-json",
		inPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln socket -add failed (code %d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var res socketResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("parse json output: %v\n%s", err, stdout.String())
	}
	if !res.OK || len(res.Added) != 2 || len(res.Sockets) != 2 || res.Validation == nil || !res.Validation.Passed {
		t.Fatalf("unexpected socketResult: %+v", res)
	}

	// Verify GLB round-trips through gltf.Load.
	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	gd, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load(outPath): %v", err)
	}
	if len(gd.Meshes) != 1 || len(gd.Skins) != 1 || len(gd.Materials) != 1 {
		t.Errorf("expected preserved mesh/skin/material, got meshes=%d skins=%d mats=%d", len(gd.Meshes), len(gd.Skins), len(gd.Materials))
	}

	// Verify manifest JSON file.
	mBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var mf authormeshislands.SocketManifest
	if err := json.Unmarshal(mBytes, &mf); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if mf.Version != 1 || mf.Coordinate != "gltf-yup-rh" || len(mf.Sockets) != 2 {
		t.Fatalf("unexpected manifest: %+v", mf)
	}

	// 2. List in text mode.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"socket", "-list", outPath}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln socket -list failed (code %d): %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "socket_sword") || !strings.Contains(stdout.String(), "RightHand [bone]") {
		t.Errorf("expected socket_sword parented to RightHand [bone] in list output, got:\n%s", stdout.String())
	}

	// 3. Remove one socket.
	outRemoved := filepath.Join(dir, "hero-removed.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"socket", "-remove", "socket_aura", "-o", outRemoved, "-json", outPath}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln socket -remove failed (code %d): %s", code, stderr.String())
	}
	var remRes socketResult
	if err := json.Unmarshal(stdout.Bytes(), &remRes); err != nil {
		t.Fatal(err)
	}
	if !remRes.OK || len(remRes.Removed) != 1 || len(remRes.Sockets) != 1 || remRes.Sockets[0].Name != "socket_sword" {
		t.Fatalf("unexpected remove result: %+v", remRes)
	}
}

func TestSocketCLIAutoAllPresets(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		preset    string
		rigged    bool
		minP      [3]float32
		maxP      [3]float32
		wantCount int
	}{
		{"character", true, [3]float32{-0.5, 0, -0.2}, [3]float32{0.5, 1.7, 0.2}, 9},
		{"character", false, [3]float32{-0.5, 0, -0.2}, [3]float32{0.5, 1.7, 0.2}, 9},
		{"weapon", false, [3]float32{-0.06, 0, -0.02}, [3]float32{0.06, 1.1, 0.02}, 6},
		{"vehicle", false, [3]float32{-1.0, 0, -2.0}, [3]float32{1.0, 1.4, 2.0}, 9},
		{"prop", false, [3]float32{-0.4, 0, -0.4}, [3]float32{0.4, 0.8, 0.4}, 4},
	}

	for _, tc := range cases {
		tag := tc.preset
		if tc.rigged {
			tag += "-rigged"
		}
		inPath := writeSocketTestGLB(t, dir, tag+".glb", tc.minP, tc.maxP, tc.rigged)
		outPath := filepath.Join(dir, tag+"-out.glb")
		mfPath := filepath.Join(dir, tag+"-sockets.json")

		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"socket", "-auto", tc.preset, "-validate", "-manifest", mfPath, "-o", outPath, "-json", inPath,
		}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("kiln socket -auto %s failed (code %d): stderr=%s stdout=%s", tag, code, stderr.String(), stdout.String())
		}
		var res socketResult
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("%s json unmarshal: %v", tag, err)
		}
		if !res.OK || len(res.Sockets) != tc.wantCount || res.Validation == nil || !res.Validation.Passed {
			t.Errorf("%s: got ok=%v count=%d val=%+v, want count=%d", tag, res.OK, len(res.Sockets), res.Validation, tc.wantCount)
		}
		if tc.rigged {
			for _, s := range res.Sockets {
				if !s.ParentIsBone {
					t.Errorf("%s: expected socket %q parented to bone, got parent=%q", tag, s.Name, s.Parent)
				}
			}
		}
	}
}

func TestSocketCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := writeSocketTestGLB(t, dir, "prop.glb", [3]float32{-0.5, 0, -0.5}, [3]float32{0.5, 1, 0.5}, false)

	badCalls := [][]string{
		{"socket"},
		{"socket", "not-a-glb.obj"},
		{"socket", "-auto", "spaceship", inPath},
		{"socket", "-add", "bad:root:1,2", inPath},
		{"socket", "-manifest", filepath.Join(dir, "bad.txt"), inPath},
		{"socket", "-o", filepath.Join(dir, "bad.obj"), inPath},
	}
	for _, args := range badCalls {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
