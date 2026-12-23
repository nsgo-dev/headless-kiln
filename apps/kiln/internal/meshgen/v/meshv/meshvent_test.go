package meshv

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshVentCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outTurbine := filepath.Join(dir, "turbine.glb")

	// JSON turbine run with custom dimensions, fan rotation, and colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "vent",
		"-style", "turbine",
		"-width", "2.2",
		"-height", "2.2",
		"-length", "0.95",
		"-fan-angle", "45",
		"-body-color", "#7d8892",
		"-trim-color", "#2b3036",
		"-json",
		"-o", outTurbine,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh vent exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mvntResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outTurbine ||
		doc.Style != "turbine" || doc.FanAngle != 45 || doc.Submeshes != 3 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outTurbine)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials (body, trim, hardware), got %d", len(g.Materials))
	}

	// Plain text duct with -grille=false.
	outOpenDuct := filepath.Join(dir, "open_duct.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "vent",
		"-style", "duct",
		"-grille=false",
		"-o", outOpenDuct,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh vent open duct exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outOpenDuct) ||
		!strings.Contains(stdout.String(), "style=duct") ||
		!strings.Contains(stdout.String(), "grille=false") ||
		!strings.Contains(stdout.String(), "submeshes=2") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	dataOpen, err := os.ReadFile(outOpenDuct)
	if err != nil {
		t.Fatalf("read open duct glb: %v", err)
	}
	gOpen, err := gltf.Load(dataOpen, nil)
	if err != nil {
		t.Fatalf("gltf.Load open duct failed: %v", err)
	}
	if len(gOpen.Materials) != 2 {
		t.Fatalf("expected 2 glTF materials without grille, got %d", len(gOpen.Materials))
	}
}

func TestMeshVentCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "vent"},
		{"gen", "mesh", "vent", "extra.glb", "-o", outPath},
		{"gen", "mesh", "vent", "-style", "chimney", "-o", outPath},
		{"gen", "mesh", "vent", "-width", "-1", "-o", outPath},
		{"gen", "mesh", "vent", "-height", "-0.5", "-o", outPath},
		{"gen", "mesh", "vent", "-length", "-2", "-o", outPath},
		{"gen", "mesh", "vent", "-fan-angle", "NaN", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "vent", "-body-color", "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad body-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "vent", "-trim-color", "#123", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad trim-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
