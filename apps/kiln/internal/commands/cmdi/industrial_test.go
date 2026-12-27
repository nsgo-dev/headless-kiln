package cmdi

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestIndustrialCLIDeterminismAndJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "scaffold_a.glb")
	outB := filepath.Join(dir, "scaffold_b.glb")

	run := func(outPath string) industrialResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"industrial",
			"-type", "scaffolding",
			"-tiers", "3",
			"-weathered", "0.45",
			"-seed", "19",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("industrial exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc industrialResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "industrial" || resA.Type != "scaffolding" || resA.Tiers != 3 || resA.Seed != 19 {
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

func TestIndustrialCLIAllPresetsAndScene(t *testing.T) {
	dir := t.TempDir()

	for _, preset := range scenebiome.IndustrialTypes() {
		outGLB := filepath.Join(dir, preset+".glb")
		outScene := filepath.Join(dir, preset+".scene.yaml")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"industrial",
			"-type", preset,
			"-tiers", "2",
			"-weathered", "0.35",
			"-seed", "5",
			"-scene", outScene,
			"-o", outGLB,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("industrial %s exited %d: stderr=%s", preset, code, errBuf.String())
		}
		var doc industrialResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json (%s): %v", preset, err)
		}
		if !doc.OK || doc.Type != preset || doc.SceneFile != outScene || doc.Triangles <= 0 || !doc.HasTangents {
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

func TestIndustrialCLIInvalidFlags(t *testing.T) {
	dir := t.TempDir()
	outGLB := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"industrial", "-type", "scaffolding"}},
		{"bad extension", []string{"industrial", "-o", filepath.Join(dir, "out.obj")}},
		{"unknown type", []string{"industrial", "-type", "reactor-core", "-o", outGLB}},
		{"negative width", []string{"industrial", "-width", "-1", "-o", outGLB}},
		{"zero height override", []string{"industrial", "-height", "0", "-o", outGLB}},
		{"tiers out of range", []string{"industrial", "-tiers", "99", "-o", outGLB}},
		{"weathered out of range", []string{"industrial", "-weathered", "1.5", "-o", outGLB}},
		{"positional args", []string{"industrial", "-o", outGLB, "extra"}},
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
