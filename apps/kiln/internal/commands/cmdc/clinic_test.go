package cmdc

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneclinic"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestClinicCLIDeterminismAndJSON(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "bed_a.glb")
	outB := filepath.Join(dir, "bed_b.glb")

	run := func(outPath string) clncResult {
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"clinic",
			"-type", "hospital-bed",
			"-finish", "scifi-medbay",
			"-seed", "19",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("clinic exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc clncResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA)
	resB := run(outB)
	if !resA.OK || resA.Command != "clinic" || resA.Type != "hospital-bed" || resA.Style != "scifi-medbay" || resA.Seed != 19 {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.File != outA {
		t.Fatalf("file path mismatch: got %q want %q", resA.File, outA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasUVs || !resA.HasTangents || len(resA.Materials) < 4 {
		t.Fatalf("expected valid geometry and materials: %+v", resA)
	}
	if math.Abs(resA.Bounds.Min[1]) > 1e-3 {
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

func TestClinicCLIAllPresetsAndScene(t *testing.T) {
	dir := t.TempDir()
	styles := sceneclinic.ClinicStyles()

	for i, preset := range sceneclinic.ClinicTypes() {
		style := styles[i%len(styles)]
		outGLB := filepath.Join(dir, preset+".glb")
		outScene := filepath.Join(dir, preset+".scene.yaml")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"clinic",
			"-type", preset,
			"-finish", style,
			"-seed", "5",
			"-scene", outScene,
			"-o", outGLB,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("clinic %s/%s exited %d: stderr=%s", preset, style, code, errBuf.String())
		}
		var doc clncResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json (%s): %v", preset, err)
		}
		if !doc.OK || doc.Type != preset || doc.Style != style || doc.SceneFile != outScene || doc.Triangles <= 0 || !doc.HasTangents {
			t.Errorf("unexpected result for %s: %+v", preset, doc)
		}
		if math.Abs(doc.Bounds.Min[1]) > 1e-3 {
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

func TestClinicCLIInvalidFlags(t *testing.T) {
	dir := t.TempDir()
	outGLB := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"clinic", "-type", "hospital-bed"}},
		{"bad extension", []string{"clinic", "-o", filepath.Join(dir, "out.obj")}},
		{"unknown type", []string{"clinic", "-type", "xray-pod", "-o", outGLB}},
		{"unknown style", []string{"clinic", "-finish", "neon", "-o", outGLB}},
		{"negative width", []string{"clinic", "-width", "-1", "-o", outGLB}},
		{"zero depth override", []string{"clinic", "-depth", "0", "-o", outGLB}},
		{"zero height override", []string{"clinic", "-height", "0", "-o", outGLB}},
		{"positional args", []string{"clinic", "-o", outGLB, "extra"}},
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
