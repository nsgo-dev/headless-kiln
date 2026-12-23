package meshbar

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

func TestMeshBarricadeCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// JSON run for curved scifi cover with custom colors.
	outSciFi := filepath.Join(dir, "scifi_cover.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "barricade",
		"-style", "scifi",
		"-length", "3.0",
		"-height", "1.2",
		"-curve", "35",
		"-body-color", "#2b323c",
		"-accent-color", "#00d4ff",
		"-seed", "7",
		"-json",
		"-o", outSciFi,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh barricade scifi exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbrcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outSciFi ||
		doc.Style != "scifi" || doc.Parts != 3 || doc.Materials != 3 ||
		doc.BodyColor != "#2b323c" || doc.AccentColor != "#00d4ff" ||
		doc.Triangles <= 0 || math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	raw, err := os.ReadFile(outSciFi)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 materials in scifi GLB, got %d", len(g.Materials))
	}

	// Plain text runs for the remaining styles.
	for _, style := range []string{"sandbag", "jersey", "spikes", "sawhorse"} {
		outPath := filepath.Join(dir, style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "barricade",
			"-style", style,
			"-curve", "15",
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh barricade %s exit %d, stderr=%s", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), "style="+style) {
			t.Fatalf("unexpected plain stdout for %s: %q", style, stdout.String())
		}
		data, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read %s glb: %v", style, err)
		}
		if _, err := gltf.Load(data, nil); err != nil {
			t.Fatalf("gltf.Load(%s) failed: %v", style, err)
		}
	}
}

func TestMeshBarricadeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "barricade"},
		{"gen", "mesh", "barricade", "extra.glb", "-o", outPath},
		{"gen", "mesh", "barricade", "-style", "hedge", "-o", outPath},
		{"gen", "mesh", "barricade", "-length", "0", "-o", outPath},
		{"gen", "mesh", "barricade", "-height", "-1", "-o", outPath},
		{"gen", "mesh", "barricade", "-curve", "-1", "-o", outPath},
		{"gen", "mesh", "barricade", "-curve", "91", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"gen", "mesh", "barricade", "-body-color", "badhex", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad body-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "barricade", "-accent-color", "#12", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("bad accent-color: got exit %d, want ExitFailed (%d); stderr=%s", code, ExitFailed, stderr.String())
	}
}
