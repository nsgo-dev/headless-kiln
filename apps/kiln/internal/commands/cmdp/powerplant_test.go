package cmdp

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepreflight"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestPowerplantCLIDeterminismAndJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "tower_a.glb")
	outB := filepath.Join(dir, "tower_b.glb")

	run := func(outPath string) pwplResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"powerplant",
			"-type", "cooling-tower",
			"-finish", "soviet-concrete",
			"-seed", "19",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("powerplant exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc pwplResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "powerplant" || resA.Type != "cooling-tower" || resA.Style != "soviet-concrete" || resA.Seed != 19 {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.Output != outA || resA.File != outA {
		t.Fatalf("output path mismatch: output=%q file=%q want %q", resA.Output, resA.File, outA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasUVs || !resA.HasTangents || len(resA.Materials) == 0 {
		t.Fatalf("expected valid geometry and bounds: %+v", resA)
	}
	if math.Abs(resA.Bounds.Min[1]) > 1e-4 {
		t.Fatalf("expected floor-grounded MinY=0, got %.6f", resA.Bounds.Min[1])
	}
	if resA.Vertices != resB.Vertices || resA.Triangles != resB.Triangles || resA.Bounds != resB.Bounds {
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

func TestPowerplantCLIAllPresetsAndScene(t *testing.T) {
	dir := t.TempDir()
	styles := scenepreflight.PowerplantStyles()

	for i, preset := range scenepreflight.PowerplantTypes() {
		style := styles[i%len(styles)]
		outGLB := filepath.Join(dir, preset+".glb")
		outScene := filepath.Join(dir, preset+".scene.yaml")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"powerplant",
			"-type", preset,
			"-finish", style,
			"-seed", "5",
			"-scene", outScene,
			"-o", outGLB,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("powerplant %s/%s exited %d: stderr=%s", preset, style, code, errBuf.String())
		}
		var doc pwplResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json (%s): %v", preset, err)
		}
		if !doc.OK || doc.Type != preset || doc.Style != style || doc.SceneFile != outScene || doc.Triangles <= 0 || !doc.HasTangents {
			t.Errorf("unexpected result for %s: %+v", preset, doc)
		}
		if math.Abs(doc.Bounds.Min[1]) > 1e-4 {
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

func TestPowerplantCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")
	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"powerplant", "-type", "cooling-tower"}},
		{"bad ext", []string{"powerplant", "-type", "cooling-tower", "-o", filepath.Join(dir, "out.obj")}},
		{"positional arg", []string{"powerplant", "extra", "-o", outPath}},
		{"bad type", []string{"powerplant", "-type", "fusion-dome", "-o", outPath}},
		{"bad style", []string{"powerplant", "-finish", "neon-grid", "-o", outPath}},
		{"non-positive width", []string{"powerplant", "-width", "-1", "-o", outPath}},
		{"non-positive depth", []string{"powerplant", "-depth", "0", "-o", outPath}},
		{"non-positive height", []string{"powerplant", "-height", "-2", "-o", outPath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, bytes.NewReader(nil), &stdout, &stderr)
			if code != ExitUsage {
				t.Errorf("%s: got exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
