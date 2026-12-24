package cmdsa

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestSawmillCLIDeterminismAndJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "sawmill_a.glb")
	outB := filepath.Join(dir, "sawmill_b.glb")

	run := func(outPath string) swmlResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"sawmill",
			"-type", "band-sawmill",
			"-finish", "pacific-pine",
			"-seed", "19",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("sawmill exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc swmlResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "sawmill" || resA.Type != "band-sawmill" || resA.Style != "pacific-pine" || resA.Seed != 19 {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.Output != outA || resA.File != outA {
		t.Fatalf("output path mismatch: output=%q file=%q want %q", resA.Output, resA.File, outA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasUVs || !resA.HasNormals || !resA.HasTangents || resA.Bounds == nil || len(resA.Materials) < 3 {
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

func TestSawmillCLIAllPresetsAndScene(t *testing.T) {
	dir := t.TempDir()
	styles := scenewaterbody.SawmillStyles()

	for i, preset := range scenewaterbody.SawmillTypes() {
		style := styles[i%len(styles)]
		outGLB := filepath.Join(dir, preset+".glb")
		outScene := filepath.Join(dir, preset+".scene.yaml")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"sawmill",
			"-type", preset,
			"-finish", style,
			"-seed", "7",
			"-scene", outScene,
			"-o", outGLB,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("sawmill %s/%s exited %d: stderr=%s", preset, style, code, errBuf.String())
		}
		var doc swmlResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json (%s): %v", preset, err)
		}
		if !doc.OK || doc.Type != preset || doc.Style != style || doc.SceneFile != outScene || doc.Triangles <= 0 || !doc.HasTangents {
			t.Errorf("unexpected result for %s: %+v", preset, doc)
		}
		if doc.Bounds == nil || math.Abs(doc.Bounds.Min[1]) > 1e-4 {
			t.Errorf("expected floor-grounded bounds for %s: %+v", preset, doc.Bounds)
		}

		rawGLB, err := os.ReadFile(outGLB)
		if err != nil || len(rawGLB) == 0 || len(rawGLB) != doc.Bytes {
			t.Errorf("GLB %s len=%d err=%v jsonBytes=%d", outGLB, len(rawGLB), err, doc.Bytes)
		}
		if _, err := gltf.Load(rawGLB, nil); err != nil {
			t.Fatalf("gltf.Load(%s): %v", preset, err)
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

func TestSawmillCLIInvalidFlags(t *testing.T) {
	dir := t.TempDir()
	outGLB := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"sawmill", "-type", "band-sawmill"}},
		{"bad extension", []string{"sawmill", "-o", filepath.Join(dir, "out.obj")}},
		{"unknown type", []string{"sawmill", "-type", "quarry", "-o", outGLB}},
		{"unknown style", []string{"sawmill", "-finish", "neon", "-o", outGLB}},
		{"negative width", []string{"sawmill", "-width", "-1", "-o", outGLB}},
		{"zero depth override", []string{"sawmill", "-depth", "0", "-o", outGLB}},
		{"zero height override", []string{"sawmill", "-height", "0", "-o", outGLB}},
		{"positional args", []string{"sawmill", "-o", outGLB, "extra"}},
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
