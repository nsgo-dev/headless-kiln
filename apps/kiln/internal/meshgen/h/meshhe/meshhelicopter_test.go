package meshhe

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshHelicopterCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outVTOL := filepath.Join(dir, "dropship_vtol.glb")

	// JSON VTOL run with custom length, rotor angle, glow, and PBR colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "helicopter",
		"-style", "vtol",
		"-length", "13.2",
		"-rotor-angle", "37.5",
		"-glow=true",
		"-hull-color", "#364552",
		"-glass-color", "#0c1824",
		"-trim-color", "#1f252d",
		"-json",
		"-o", outVTOL,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh helicopter exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mhlcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outVTOL ||
		doc.Style != "vtol" || doc.Length != 13.2 || doc.RotorAngle != 37.5 ||
		!doc.Glow || doc.Parts != 4 || len(doc.Materials) != 4 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outVTOL)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 4 || g.Materials[0].Name != "heli_hull" || g.Materials[1].Name != "heli_glass" ||
		g.Materials[2].Name != "heli_trim" || g.Materials[3].Name != "heli_glow" {
		t.Fatalf("unexpected glTF materials: %+v", g.Materials)
	}

	// Plain text cargo run with glow disabled.
	outCargo := filepath.Join(dir, "chinook_cargo.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "helicopter",
		"-style", "cargo",
		"-length", "14.5",
		"-rotor-angle", "60",
		"-glow=false",
		"-o", outCargo,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh helicopter cargo exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCargo) ||
		!strings.Contains(stdout.String(), "style=cargo") ||
		!strings.Contains(stdout.String(), "glow=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshHelicopterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "helicopter"},
		{"gen", "mesh", "helicopter", "extra.glb", "-o", outPath},
		{"gen", "mesh", "helicopter", "-style", "zeppelin", "-o", outPath},
		{"gen", "mesh", "helicopter", "-length", "0", "-o", outPath},
		{"gen", "mesh", "helicopter", "-length", "-4", "-o", outPath},
		{"gen", "mesh", "helicopter", "-hull-color", "invalid", "-o", outPath},
		{"gen", "mesh", "helicopter", "-glass-color", "#1234", "-o", outPath},
		{"gen", "mesh", "helicopter", "-trim-color", "#gggggg", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code == ExitOK {
			t.Fatalf("expected non-zero exit for %v, got ExitOK (stdout=%s)", args, stdout.String())
		}
	}
}
