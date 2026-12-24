package cmda

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneoffice"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestAirportCLIDeterminismAndJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "tower_a.glb")
	outB := filepath.Join(dir, "tower_b.glb")

	run := func(outPath string) airpResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"airport",
			"-type", "control-tower",
			"-finish", "night-tarmac",
			"-seed", "19",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("airport exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc airpResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "airport" || resA.Type != "control-tower" || resA.Style != "night-tarmac" || resA.Seed != 19 {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.File != outA {
		t.Fatalf("output path mismatch: file=%q want %q", resA.File, outA)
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

func TestAirportCLIAllPresetsAndScene(t *testing.T) {
	dir := t.TempDir()
	styles := sceneoffice.AirportStyles()

	for i, preset := range sceneoffice.AirportTypes() {
		style := styles[i%len(styles)]
		outGLB := filepath.Join(dir, preset+".glb")
		outScene := filepath.Join(dir, preset+".scene.yaml")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"airport",
			"-type", preset,
			"-finish", style,
			"-seed", "5",
			"-scene", outScene,
			"-o", outGLB,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("airport %s/%s exited %d: stderr=%s", preset, style, code, errBuf.String())
		}
		var doc airpResult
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

func TestAirportCLIInvalidFlags(t *testing.T) {
	dir := t.TempDir()
	outGLB := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"airport", "-type", "control-tower"}},
		{"bad extension", []string{"airport", "-o", filepath.Join(dir, "out.obj")}},
		{"unknown type", []string{"airport", "-type", "blimp-dock", "-o", outGLB}},
		{"unknown style", []string{"airport", "-finish", "underwater", "-o", outGLB}},
		{"negative width", []string{"airport", "-width", "-1", "-o", outGLB}},
		{"zero depth override", []string{"airport", "-depth", "0", "-o", outGLB}},
		{"zero height override", []string{"airport", "-height", "0", "-o", outGLB}},
		{"positional args", []string{"airport", "-o", outGLB, "extra"}},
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
