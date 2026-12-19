package meshap

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshApothecaryCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMedieval := filepath.Join(dir, "medieval.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshapothecary",
		"-preset", "medieval",
		"-width", "6.8",
		"-depth", "5.4",
		"-height", "5.8",
		"-stories", "2",
		"-roof-pitch", "40",
		"-chimney=true",
		"-vials", "10",
		"-segments", "18",
		"-wall-color", "#d4c8b2",
		"-wood-color", "#4a3222",
		"-roof-color", "#3f4852",
		"-glass-color", "#8ec8d8",
		"-glow-color", "#44e8a8",
		"-seed", "7",
		"-json",
		"-o", outMedieval,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshapothecary medieval exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mapoResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshapothecary" || doc.Output != outMedieval ||
		doc.Preset != "medieval" || doc.Stories != 2 || doc.Vials != 10 || !doc.Chimney ||
		doc.Submeshes != 5 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("unexpected bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outMedieval)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 5 {
		t.Fatalf("expected 5 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text run for alchemist preset without chimney.
	outAlchemist := filepath.Join(dir, "alchemist.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshapothecary",
		"-preset", "alchemist",
		"-chimney=false",
		"-vials", "6",
		"-o", outAlchemist,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshapothecary alchemist exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outAlchemist) || !strings.Contains(stdout.String(), "preset=alchemist") || !strings.Contains(stdout.String(), "chimney=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshApothecaryCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshapothecary"},
		{"meshapothecary", "extra.glb", "-o", outPath},
		{"meshapothecary", "-preset", "unknown", "-o", outPath},
		{"meshapothecary", "-width", "0", "-o", outPath},
		{"meshapothecary", "-depth", "-1", "-o", outPath},
		{"meshapothecary", "-height", "0", "-o", outPath},
		{"meshapothecary", "-stories", "0", "-o", outPath},
		{"meshapothecary", "-stories", "5", "-o", outPath},
		{"meshapothecary", "-roof-pitch", "5", "-o", outPath},
		{"meshapothecary", "-roof-pitch", "75", "-o", outPath},
		{"meshapothecary", "-vials", "-1", "-o", outPath},
		{"meshapothecary", "-vials", "25", "-o", outPath},
		{"meshapothecary", "-segments", "7", "-o", outPath},
		{"meshapothecary", "-segments", "49", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshapothecary", "-glow-color", "invalid", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad glow-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
