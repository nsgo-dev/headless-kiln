package cmdf

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestForgeCLIDeterminismAndJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "hearth_a.glb")
	outB := filepath.Join(dir, "hearth_b.glb")

	run := func(outPath string) forgeResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"forge",
			"-type", "stone-hearth",
			"-finish", "dwarven",
			"-lit=true",
			"-seed", "19",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("forge exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc forgeResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "forge" || resA.Type != "stone-hearth" || resA.Style != "dwarven" || !resA.Lit || resA.Seed != 19 {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.Output != outA || resA.File != outA {
		t.Fatalf("output path mismatch: output=%q file=%q want %q", resA.Output, resA.File, outA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || resA.Bounds == nil || len(resA.Materials) == 0 {
		t.Fatalf("expected valid geometry and bounds: %+v", resA)
	}
	if math.Abs(resA.Bounds.Min[1]) > 1e-4 {
		t.Fatalf("expected floor-grounded MinY=0, got %.6f", resA.Bounds.Min[1])
	}
	if resA.Vertices != resB.Vertices || resA.Triangles != resB.Triangles || *resA.Bounds != *resB.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", resA, resB)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read outA: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read outB: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("GLB outputs are not byte-identical")
	}
}

func TestForgeCLIAllPresetsAndScene(t *testing.T) {
	dir := t.TempDir()
	styles := scenebiome.ForgeStyles()

	for i, preset := range scenebiome.ForgeTypes() {
		style := styles[i%len(styles)]
		litFlag := "-lit=true"
		wantLit := true
		if i%2 == 1 {
			litFlag = "-lit=false"
			wantLit = false
		}
		outGLB := filepath.Join(dir, preset+".glb")
		outScene := filepath.Join(dir, preset+".scene.yaml")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"forge",
			"-type", preset,
			"-finish", style,
			litFlag,
			"-seed", "5",
			"-scene", outScene,
			"-o", outGLB,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("forge %s/%s exited %d: stderr=%s", preset, style, code, errBuf.String())
		}
		var doc forgeResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json (%s): %v", preset, err)
		}
		if !doc.OK || doc.Type != preset || doc.Style != style || doc.Lit != wantLit || doc.SceneFile != outScene || doc.Triangles <= 0 || !doc.HasTangents {
			t.Errorf("unexpected result for %s: %+v", preset, doc)
		}
		if doc.Bounds == nil || math.Abs(doc.Bounds.Min[1]) > 1e-4 {
			t.Errorf("expected floor-grounded bounds for %s: %+v", preset, doc.Bounds)
		}

		info, err := os.Stat(outGLB)
		if err != nil || info.Size() == 0 || int(info.Size()) != doc.Bytes {
			t.Errorf("GLB %s stat=%v err=%v jsonBytes=%d", outGLB, info, err, doc.Bytes)
		}

		sceneBytes, err := os.ReadFile(outScene)
		if err != nil {
			t.Fatalf("read scene %s: %v", outScene, err)
		}
		parsedScene, err := sceneformat.Parse(sceneBytes)
		if err != nil {
			t.Fatalf("parse scene %s: %v", outScene, err)
		}
		if err := sceneformat.Validate(parsedScene); err != nil {
			t.Fatalf("validate scene %s: %v", outScene, err)
		}
	}
}

func TestForgeCLIInvalidFlags(t *testing.T) {
	dir := t.TempDir()
	outGLB := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"forge", "-type", "stone-hearth"}},
		{"bad extension", []string{"forge", "-o", filepath.Join(dir, "out.obj")}},
		{"unknown type", []string{"forge", "-type", "plasma-cannon", "-o", outGLB}},
		{"unknown style", []string{"forge", "-finish", "neon", "-o", outGLB}},
		{"negative width", []string{"forge", "-width", "-1", "-o", outGLB}},
		{"zero depth override", []string{"forge", "-depth", "0", "-o", outGLB}},
		{"zero height override", []string{"forge", "-height", "0", "-o", outGLB}},
		{"positional args", []string{"forge", "-o", outGLB, "extra"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			code := Run(tc.args, bytes.NewReader(nil), &out, &errBuf)
			if code != ExitUsage {
				t.Fatalf("%s: got exit code %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, errBuf.String())
			}
		})
	}
}
