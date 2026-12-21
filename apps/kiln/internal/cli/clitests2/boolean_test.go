package clitests2

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func TestCLIBooleanDifferenceUnionIntersect(t *testing.T) {
	dir := t.TempDir()
	basePath := filepath.Join(dir, "base.glb")
	cutterPath := filepath.Join(dir, "cutter.glb")

	base, err := cadcore.Box(2, 2, 2)
	if err != nil {
		t.Fatalf("cad.Box(base): %v", err)
	}
	clitest1.WriteCADPolyGLB(t, basePath, "base", base)

	cutter, err := cadcore.Box(2, 2, 2)
	if err != nil {
		t.Fatalf("cad.Box(cutter): %v", err)
	}
	clitest1.WriteCADPolyGLB(t, cutterPath, "cutter", cutter)

	cases := []struct {
		op      string
		offset  string
		scale   string
		wantVol float64
		wantOp  string // the reported op when it differs from op
	}{
		// Through-hole of 1x2x1 in 2x2x2 cube -> volume 6.0.
		{op: "difference", offset: "0,0,0", scale: "0.5,1.5,0.5", wantVol: 6.0},
		// subtract, as the former kiln csg called it, is difference.
		{op: "subtract", offset: "0,0,0", scale: "0.5,1.5,0.5", wantVol: 6.0, wantOp: "difference"},
		// Two 2x2x2 cubes shifted by +1 on X -> union volume 12.0 (< 16 and > 8).
		{op: "union", offset: "1,0,0", scale: "1", wantVol: 12.0},
		// Two 2x2x2 cubes shifted by +1 on X -> intersect volume 4.0.
		{op: "intersect", offset: "1,0,0", scale: "1", wantVol: 4.0},
	}

	for _, tc := range cases {
		outPath := filepath.Join(dir, tc.op+".glb")
		var stdout, stderr bytes.Buffer
		args := []string{
			"boolean", basePath, cutterPath,
			"-op", tc.op,
			"-offset", tc.offset,
			"-scale", tc.scale,
			"-o", outPath,
			"-json",
		}
		code := cliassetgraph.Run(args, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("boolean %s exit=%d stderr=%s stdout=%s", tc.op, code, stderr.String(), stdout.String())
		}
		var res cliassemble2.BooleanResult
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal %s: %v\n%s", tc.op, err, stdout.String())
		}
		if !res.OK || !res.Watertight {
			t.Fatalf("boolean %s not ok/watertight: %+v", tc.op, res)
		}
		wantOp := tc.op
		if tc.wantOp != "" {
			wantOp = tc.wantOp
		}
		if string(res.Op) != wantOp {
			t.Fatalf("boolean %s op=%q", tc.op, res.Op)
		}
		if res.BaseTriangles != 12 || res.CutterTriangles != 12 {
			t.Fatalf("boolean %s input tris base=%d cutter=%d, want 12 each", tc.op, res.BaseTriangles, res.CutterTriangles)
		}
		if res.ResultTriangles <= 0 || res.ResultVertices <= 0 || res.CutFaceTriangles <= 0 {
			t.Fatalf("boolean %s unexpected counts: %+v", tc.op, res)
		}
		if math.Abs(res.ResultVolume-tc.wantVol) > 1e-3 {
			t.Errorf("boolean %s volume = %v, want %v", tc.op, res.ResultVolume, tc.wantVol)
		}
		if res.Bounds == nil {
			t.Errorf("boolean %s missing bounds", tc.op)
		}

		// Reload GLB to verify round-trip integrity.
		loaded, ds, err := climesh.LoadMeshInput(outPath)
		if err != nil || loaded == nil || loaded.Built == nil {
			t.Fatalf("reload %s failed: err=%v ds=%+v", outPath, err, ds)
		}
		if len(loaded.Built.Drawables) == 0 || len(loaded.Built.Drawables[0].Parts) == 0 {
			t.Fatalf("reloaded %s has no drawable parts", outPath)
		}
	}
}

func TestCLIBooleanCutMaterialPlacementAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	basePath := filepath.Join(dir, "wall.glb")
	cutterPath := filepath.Join(dir, "door.glb")

	base, err := cadcore.Box(4, 3, 0.5)
	if err != nil {
		t.Fatalf("cad.Box(wall): %v", err)
	}
	clitest1.WriteCADPolyGLB(t, basePath, "wall", base)

	cutter, err := cadcore.Box(1, 2, 1)
	if err != nil {
		t.Fatalf("cad.Box(door): %v", err)
	}
	clitest1.WriteCADPolyGLB(t, cutterPath, "door", cutter)

	out1 := filepath.Join(dir, "wall_cut_1.glb")
	out2 := filepath.Join(dir, "wall_cut_2.glb")

	runOnce := func(outPath string) cliassemble2.BooleanResult {
		var stdout, stderr bytes.Buffer
		args := []string{
			"boolean", basePath, cutterPath,
			"-op", "difference",
			"-offset", "0,-0.5,0",
			"-rot", "0,0,0",
			"-scale", "1.0,1.0,1.2",
			"-cut-material", "door_jamb",
			"-cut-color", "#8B5A2B",
			"-auto-uv",
			"-recalc-normals",
			"-o", outPath,
			"-json",
		}
		code := cliassetgraph.Run(args, nil, &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("boolean exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var res cliassemble2.BooleanResult
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
		return res
	}

	r1 := runOnce(out1)
	r2 := runOnce(out2)

	// Base volume = 4*3*0.5 = 6.0; doorway cutout = 1*2*0.5 = 1.0 -> 5.0.
	if math.Abs(r1.ResultVolume-5.0) > 1e-3 {
		t.Fatalf("ResultVolume = %v, want ~5.0", r1.ResultVolume)
	}
	if !slices.Contains(r1.Materials, "door_jamb") {
		t.Fatalf("Materials = %v, want door_jamb", r1.Materials)
	}
	if r1.ResultTriangles != r2.ResultTriangles || r1.CutFaceTriangles != r2.CutFaceTriangles {
		t.Fatalf("report not deterministic: %+v vs %+v", r1, r2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("GLB bytes differ across identical CLI runs (%d vs %d bytes)", len(b1), len(b2))
	}

	// Verify GLB JSON chunk preserves door_jamb material name, TEXCOORD_0, NORMAL, and TANGENT attributes.
	if len(b1) < 20 || string(b1[:4]) != "glTF" {
		t.Fatalf("out1 is not a valid GLB")
	}
	jsonLen := binary.LittleEndian.Uint32(b1[12:16])
	var gltfDoc struct {
		Materials []struct {
			Name string `json:"name"`
		} `json:"materials"`
		Meshes []struct {
			Primitives []struct {
				Attributes map[string]int `json:"attributes"`
			} `json:"primitives"`
		} `json:"meshes"`
	}
	if err := json.Unmarshal(b1[20:20+jsonLen], &gltfDoc); err != nil {
		t.Fatalf("unmarshal GLB JSON chunk: %v", err)
	}
	foundJamb := false
	for _, m := range gltfDoc.Materials {
		if m.Name == "door_jamb" {
			foundJamb = true
		}
	}
	if !foundJamb {
		t.Fatalf("door_jamb material not found in GLB materials: %+v", gltfDoc.Materials)
	}
	for mi, mesh := range gltfDoc.Meshes {
		for pi, prim := range mesh.Primitives {
			for _, attr := range []string{"POSITION", "NORMAL", "TEXCOORD_0", "TANGENT"} {
				if _, ok := prim.Attributes[attr]; !ok {
					t.Errorf("GLB mesh[%d].prim[%d] missing attribute %s (got %v)", mi, pi, attr, prim.Attributes)
				}
			}
		}
	}

	// Verify GLB round-trip loads both material parts cleanly via loadMeshInput.
	loaded, _, err := climesh.LoadMeshInput(out1)
	if err != nil || loaded == nil || loaded.Built == nil {
		t.Fatalf("reload %s: %v", out1, err)
	}
	partCount := 0
	for _, d := range loaded.Built.Drawables {
		for _, p := range d.Parts {
			partCount++
			if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
				t.Errorf("part %d missing UVs (%d vs %d)", partCount, len(p.Mesh.UVs), len(p.Mesh.Positions))
			}
			if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
				t.Errorf("part %d missing Normals (%d vs %d)", partCount, len(p.Mesh.Normals), len(p.Mesh.Positions))
			}
		}
	}
	if partCount != 2 {
		t.Fatalf("expected 2 material parts in reloaded GLB, got %d", partCount)
	}
}

func TestCLIBooleanUsageErrors(t *testing.T) {
	badCalls := [][]string{
		{"boolean", "only_one.glb"},
		{"boolean", "a.glb", "b.glb", "-op", "xor"},
		{"boolean", "a.glb", "b.glb", "-offset", "1,2"},
		{"boolean", "a.glb", "b.glb", "-scale", "0"},
		{"boolean", "a.glb", "b.glb", "-cut-color", "zzzzzz"},
	}
	for _, args := range badCalls {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(append(slices.Clone(args), "-json"), nil, &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Errorf("Run(%v) exit=%d, want ExitUsage (%d)", args, code, clicore.ExitUsage)
		}
		var env clicore.JSONResult
		if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
			t.Errorf("Run(%v) invalid -json envelope: %v\n%s", args, err, stdout.String())
		} else if env.OK || env.Error == "" {
			t.Errorf("Run(%v) expected ok=false with error, got %+v", args, env)
		}
	}
}
