package cmdb

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshFootbridgeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outStone := filepath.Join(dir, "stone_bridge.glb")

	// End-to-end JSON run with custom dimensions and colors.
	var stdout, stderr bytes.Buffer
	if code := clikit.Run([]*clikit.Command{mfbrCommand}, []string{
		"gen", "mesh", "bridge",
		"-style", "stone",
		"-length", "7.5",
		"-width", "2.5",
		"-arch-height", "0.9",
		"-deck-color", "#88847c",
		"-railing-color", "#66625a",
		"-json",
		"-o", outStone,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bridge exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mfbrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outStone ||
		doc.Style != "stone" || doc.Length != 7.5 || doc.Width != 2.5 ||
		doc.ArchHeight != 0.9 || !doc.Railings || doc.Submeshes != 2 ||
		doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outStone)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 2 || g.Materials[0].Name != "bridge_deck" || g.Materials[1].Name != "bridge_rail" {
		t.Fatalf("unexpected glTF materials: %+v", g.Materials)
	}

	// Plain text run with -railings=false.
	outCatwalk := filepath.Join(dir, "catwalk_norail.glb")
	stdout.Reset()
	stderr.Reset()
	if code := clikit.Run([]*clikit.Command{mfbrCommand}, []string{
		"gen", "mesh", "bridge",
		"-style", "catwalk",
		"-length", "5.0",
		"-railings=false",
		"-o", outCatwalk,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bridge catwalk exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCatwalk) ||
		!strings.Contains(stdout.String(), "style=catwalk") ||
		!strings.Contains(stdout.String(), "submeshes=1") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	dataNoRail, err := os.ReadFile(outCatwalk)
	if err != nil {
		t.Fatalf("read no-rail glb: %v", err)
	}
	gNoRail, err := gltf.Load(dataNoRail, nil)
	if err != nil {
		t.Fatalf("gltf.Load no-rail failed: %v", err)
	}
	if len(gNoRail.Materials) != 1 || gNoRail.Materials[0].Name != "bridge_deck" {
		t.Fatalf("expected 1 material bridge_deck, got %+v", gNoRail.Materials)
	}
}

func TestMeshFootbridgeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bridge"},
		{"gen", "mesh", "bridge", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bridge", "-style", "bamboo", "-o", outPath},
		{"gen", "mesh", "bridge", "-length", "0", "-o", outPath},
		{"gen", "mesh", "bridge", "-length", "-4", "-o", outPath},
		{"gen", "mesh", "bridge", "-width", "0", "-o", outPath},
		{"gen", "mesh", "bridge", "-arch-height", "-0.1", "-o", outPath},
		{"gen", "mesh", "bridge", "-arch-height", "3.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mfbrCommand}, args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	for _, flagName := range []string{"-deck-color", "-railing-color"} {
		var stdout, stderr bytes.Buffer
		if code := clikit.Run([]*clikit.Command{mfbrCommand}, []string{"gen", "mesh", "bridge", flagName, "not-a-color", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("bad %s: got exit %d, want ExitFailed (%d); stderr=%s", flagName, code, ExitFailed, stderr.String())
		}
	}
}
