package cmdst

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

func TestStallCLIDeterminismJSONAndScene(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "potion_a.glb")
	outB := filepath.Join(dir, "potion_b.glb")
	sceneOut := filepath.Join(dir, "potion.scene.yaml")

	run := func(outPath, scenePath string) stallResult {
		args := []string{
			"stall",
			"-type", "potion-stall",
			"-palette", "emerald",
			"-goods", "0.85",
			"-seed", "19",
			"-o", outPath,
			"-json",
		}
		if scenePath != "" {
			args = append(args, "-scene", scenePath)
		}
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("stall exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc stallResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := run(outA, sceneOut)
	resB := run(outB, "")
	if !resA.OK || resA.Command != "stall" || resA.Type != "potion-stall" || resA.Palette != "emerald" {
		t.Fatalf("unexpected envelope: %+v", resA)
	}
	if resA.SceneFile != sceneOut {
		t.Fatalf("expected sceneFile %q, got %q", sceneOut, resA.SceneFile)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || !resA.HasUVs || !resA.HasTangents || resA.Bounds == nil || len(resA.Materials) == 0 {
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

	// Validate companion .scene.yaml against NSGo Game v4 schema.
	sceneRaw, err := os.ReadFile(sceneOut)
	if err != nil {
		t.Fatalf("read scene.yaml: %v", err)
	}
	sdoc, err := sceneformat.ParseWith(sceneRaw, sceneformat.ParseOptions{File: sceneOut})
	if err != nil {
		t.Fatalf("sceneformat.ParseWith: %v", err)
	}
	if err := sceneformat.Validate(sdoc); err != nil {
		t.Fatalf("sceneformat.Validate: %v", err)
	}
}

func TestStallCLIAllPresetsAndPalettes(t *testing.T) {
	dir := t.TempDir()
	palettes := scenebiome.MarketPalettes()

	for i, preset := range scenebiome.MarketTypes() {
		pal := palettes[i%len(palettes)]
		outPath := filepath.Join(dir, preset+"_"+pal+".glb")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			"stall",
			"-type", preset,
			"-palette", pal,
			"-seed", "7",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitOK {
			t.Fatalf("stall %s/%s exited %d: stderr=%s", preset, pal, code, errBuf.String())
		}
		var doc stallResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json (%s/%s): %v", preset, pal, err)
		}
		if !doc.OK || doc.Type != preset || doc.Palette != pal || doc.Triangles <= 0 || !doc.HasTangents {
			t.Errorf("unexpected result for %s/%s: %+v", preset, pal, doc)
		}
		if doc.Bounds == nil || math.Abs(doc.Bounds.Min[1]) > 1e-4 {
			t.Errorf("expected floor-grounded bounds for %s/%s: %+v", preset, pal, doc.Bounds)
		}
		info, err := os.Stat(outPath)
		if err != nil || info.Size() == 0 || int(info.Size()) != doc.Bytes {
			t.Errorf("GLB %s stat=%v err=%v jsonBytes=%d", outPath, info, err, doc.Bytes)
		}
	}
}

func TestStallCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	cases := [][]string{
		{"stall"},
		{"stall", "-o", filepath.Join(dir, "bad.obj")},
		{"stall", "extra.yaml", "-o", filepath.Join(dir, "stall.glb")},
		{"stall", "-type", "unknown", "-o", filepath.Join(dir, "x.glb")},
		{"stall", "-type", "produce-stall", "-palette", "cyberpunk", "-o", filepath.Join(dir, "x.glb")},
		{"stall", "-type", "produce-stall", "-width", "-2", "-o", filepath.Join(dir, "x.glb")},
		{"stall", "-type", "produce-stall", "-depth", "-1", "-o", filepath.Join(dir, "x.glb")},
		{"stall", "-type", "produce-stall", "-height", "-1", "-o", filepath.Join(dir, "x.glb")},
		{"stall", "-type", "produce-stall", "-goods", "1.5", "-o", filepath.Join(dir, "x.glb")},
		{"stall", "-type", "produce-stall", "-goods", "-0.2", "-o", filepath.Join(dir, "x.glb")},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := Run(args, bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, ExitUsage, code, errBuf.String())
		}
	}
}
