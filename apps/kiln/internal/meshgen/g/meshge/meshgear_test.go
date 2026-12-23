package meshge

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshGearCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outSpoked := filepath.Join(dir, "clockwork_spoked.glb")

	// JSON spoked run with custom teeth, radius, thickness, bore, spokes, and PBR colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "gear",
		"-style", "spoked",
		"-teeth", "24",
		"-radius", "0.65",
		"-thickness", "0.12",
		"-bore", "0.22",
		"-spokes", "6",
		"-gear-color", "#c9a24b",
		"-hub-color", "#363c46",
		"-json",
		"-o", outSpoked,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gear exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mgerResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSpoked ||
		doc.Style != "spoked" || doc.Teeth != 24 || doc.Spokes != 6 ||
		doc.Parts != 2 || doc.Materials != 2 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outSpoked)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 2 || g.Materials[0].Name != "gear_body" || g.Materials[1].Name != "gear_hub" {
		t.Fatalf("unexpected glTF materials: %+v", g.Materials)
	}

	// Plain text helical run with custom skew.
	outHelical := filepath.Join(dir, "industrial_helical.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "gear",
		"-style", "helical",
		"-teeth", "18",
		"-skew", "-25",
		"-o", outHelical,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh gear helical exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outHelical) ||
		!strings.Contains(stdout.String(), "style=helical") ||
		!strings.Contains(stdout.String(), "teeth=18") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshGearCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "gear"},
		{"gen", "mesh", "gear", "extra.glb", "-o", outPath},
		{"gen", "mesh", "gear", "-style", "rack", "-o", outPath},
		{"gen", "mesh", "gear", "-teeth", "5", "-o", outPath},
		{"gen", "mesh", "gear", "-teeth", "65", "-o", outPath},
		{"gen", "mesh", "gear", "-radius", "0", "-o", outPath},
		{"gen", "mesh", "gear", "-thickness", "-0.1", "-o", outPath},
		{"gen", "mesh", "gear", "-bore", "0.01", "-o", outPath},
		{"gen", "mesh", "gear", "-bore", "0.6", "-o", outPath},
		{"gen", "mesh", "gear", "-spokes", "2", "-o", outPath},
		{"gen", "mesh", "gear", "-spokes", "9", "-o", outPath},
		{"gen", "mesh", "gear", "-skew", "-50", "-o", outPath},
		{"gen", "mesh", "gear", "-skew", "50", "-o", outPath},
		{"gen", "mesh", "gear", "-gear-color", "invalid", "-o", outPath},
		{"gen", "mesh", "gear", "-hub-color", "#1234", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code == ExitOK {
			t.Fatalf("expected non-zero exit for %v, got ExitOK (stdout=%s)", args, stdout.String())
		}
	}
}
