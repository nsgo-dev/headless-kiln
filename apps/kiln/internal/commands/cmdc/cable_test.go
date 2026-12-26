package cmdc

import (
	"bytes"
	"encoding/json"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"os"
	"path/filepath"
	"testing"
)

func TestCableCLIAllStylesAndDeterminism(t *testing.T) {
	dir := t.TempDir()

	for _, style := range sceneprop.CableStyles() {
		outA := filepath.Join(dir, style+"_a.glb")
		outB := filepath.Join(dir, style+"_b.glb")

		run := func(outPath string) cableResult {
			var out, errBuf bytes.Buffer
			code := Run([]string{
				"cable",
				"-style", style,
				"-anchors", "0,4,0;6,3.5,0;12,4,2",
				"-sag", "0.85",
				"-radius", "0.03",
				"-segments", "24",
				"-count", "2",
				"-wind", "0.25",
				"-seed", "9",
				"-wind-colors",
				"-o", outPath,
				"-json",
			}, bytes.NewReader(nil), &out, &errBuf)
			if code != ExitOK {
				t.Fatalf("cable %s exited %d: stderr=%s stdout=%s", style, code, errBuf.String(), out.String())
			}
			var doc cableResult
			if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
				t.Fatalf("decode json for %s: %v\n%s", style, err, out.String())
			}
			return doc
		}

		resA := run(outA)
		resB := run(outB)
		if !resA.OK || resA.Command != "cable" || resA.Style != style || resA.Spans != 2 || resA.Count != 2 {
			t.Fatalf("unexpected envelope for %s: %+v", style, resA)
		}
		if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasTangents || !resA.HasVertexColors {
			t.Fatalf("expected valid geometry, tangents and vertex colors for %s: %+v", style, resA)
		}
		if resA.Vertices != resB.Vertices || resA.Triangles != resB.Triangles || resA.Bounds != resB.Bounds {
			t.Fatalf("non-deterministic stats for %s: %+v vs %+v", style, resA, resB)
		}

		bytesA, err := os.ReadFile(outA)
		if err != nil {
			t.Fatalf("read outA: %v", err)
		}
		bytesB, err := os.ReadFile(outB)
		if err != nil {
			t.Fatalf("read outB: %v", err)
		}
		if len(bytesA) == 0 || len(bytesA) != resA.Bytes {
			t.Fatalf("GLB %s size=%d, json bytes=%d", style, len(bytesA), resA.Bytes)
		}
		if !bytes.Equal(bytesA, bytesB) {
			t.Fatalf("GLB outputs for %s are not byte-identical", style)
		}
	}
}

func TestCableCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"cable"},
		{"cable", "-o", filepath.Join(dir, "bad.obj")},
		{"cable", "extra.yaml", "-o", filepath.Join(dir, "c.glb")},
		{"cable", "-style", "unknown", "-o", filepath.Join(dir, "c.glb")},
		{"cable", "-anchors", "0,4,0", "-o", filepath.Join(dir, "c.glb")},
		{"cable", "-anchors", "bad", "-o", filepath.Join(dir, "c.glb")},
		{"cable", "-sag", "-1", "-o", filepath.Join(dir, "c.glb")},
		{"cable", "-radius", "0", "-o", filepath.Join(dir, "c.glb")},
		{"cable", "-segments", "1", "-o", filepath.Join(dir, "c.glb")},
		{"cable", "-count", "0", "-o", filepath.Join(dir, "c.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
