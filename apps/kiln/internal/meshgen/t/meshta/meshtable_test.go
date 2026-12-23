package meshta

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshtelevision"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

func TestMeshTableCLIAllStyles(t *testing.T) {
	dir := t.TempDir()
	for _, style := range authormeshtelevision.ValidMeshTableStyles() {
		t.Run(style, func(t *testing.T) {
			outPath := filepath.Join(dir, style+".glb")
			var stdout, stderr bytes.Buffer
			if code := Run([]string{
				"gen", "mesh", "table",
				"-style", style,
				"-length", "1.8",
				"-width", "0.95",
				"-height", "0.80",
				"-planks", "5",
				"-seed", "7",
				"-json",
				"-o", outPath,
			}, nil, &stdout, &stderr); code != ExitOK {
				t.Fatalf("gen mesh table %s exit %d, stderr=%s stdout=%s", style, code, stderr.String(), stdout.String())
			}

			var doc mtblResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
			}
			if !doc.OK || doc.Command != "gen" || doc.Style != style || doc.Output != outPath {
				t.Fatalf("unexpected doc: %+v", doc)
			}
			if doc.Triangles <= 0 || doc.Vertices <= 0 || doc.Bytes <= 0 || doc.Parts < 2 {
				t.Fatalf("unexpected geometry stats: %+v", doc)
			}
			if math.Abs(doc.BoundsMin[1]) > 1e-5 {
				t.Fatalf("expected grounded minY=0, got %v", doc.BoundsMin[1])
			}
			if style == authormeshtelevision.MeshTableStyleWorkbench && (!doc.Shelf || !doc.Backboard) {
				t.Fatalf("expected workbench defaults shelf=true backboard=true, got shelf=%v backboard=%v", doc.Shelf, doc.Backboard)
			}
			if style == authormeshtelevision.MeshTableStyleBanquet && !doc.Runner {
				t.Fatalf("expected banquet default runner=true")
			}

			raw, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("read output glb: %v", err)
			}
			gd, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", style, err)
			}
			if len(gd.Meshes) == 0 {
				t.Fatalf("expected meshes in %s glb", style)
			}
		})
	}
}

func TestMeshTableCLIOptionsAndHumanOutput(t *testing.T) {
	dir := t.TempDir()

	// Explicit override of workbench defaults (-shelf=false -backboard=false) and custom colors
	outWB := filepath.Join(dir, "wb_minimal.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "table",
		"-style", "workbench",
		"-shelf=false",
		"-backboard=false",
		"-top-color", "#8a5c32",
		"-leg-color", "#402a18",
		"-accent-color", "#2f363d",
		"-json",
		"-o", outWB,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("workbench override exit %d, stderr=%s", code, stderr.String())
	}
	var doc mtblResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if doc.Shelf || doc.Backboard {
		t.Fatalf("expected explicit false overrides, got shelf=%v backboard=%v", doc.Shelf, doc.Backboard)
	}

	// Human-readable output without -json
	outHuman := filepath.Join(dir, "tavern_human.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "table",
		"-style", "tavern",
		"-shelf",
		"-o", outHuman,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("human output exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "generated tavern table") || !strings.Contains(stdout.String(), outHuman) {
		t.Fatalf("unexpected human stdout: %q", stdout.String())
	}
}

func TestMeshTableCLIErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_output", []string{"gen", "mesh", "table"}},
		{"bad_extension", []string{"gen", "mesh", "table", "-o", filepath.Join(dir, "table.obj")}},
		{"extra_positional", []string{"gen", "mesh", "table", "-o", out, "extra.glb"}},
		{"unknown_style", []string{"gen", "mesh", "table", "-style", "hammock", "-o", out}},
		{"bad_length", []string{"gen", "mesh", "table", "-length", "0", "-o", out}},
		{"bad_planks", []string{"gen", "mesh", "table", "-planks", "0", "-o", out}},
		{"bad_color", []string{"gen", "mesh", "table", "-top-color", "nope", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: got exit %d, want %d (stderr=%s)", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}

	// Verify -json failure envelope
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "table", "-style", "invalid", "-json", "-o", out}, nil, &stdout, &stderr); code != ExitUsage {
		t.Fatalf("json error exit %d, want %d", code, ExitUsage)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal json error: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "gen" || errDoc.Error == "" {
		t.Fatalf("unexpected json error doc: %+v", errDoc)
	}
}
