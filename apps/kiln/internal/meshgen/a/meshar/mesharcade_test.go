package meshar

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

func TestMeshArcadeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outUpright := filepath.Join(dir, "upright.glb")

	// JSON run for upright 2P lit cabinet with custom colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "arcade",
		"-style", "upright",
		"-players", "2",
		"-lit=true",
		"-body-color", "#1f3a70",
		"-trim-color", "#14161c",
		"-screen-color", "#38e8ff",
		"-seed", "7",
		"-json",
		"-o", outUpright,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh arcade upright exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc macdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outUpright ||
		doc.Style != "upright" || doc.Players != 2 || !doc.Lit || doc.Seed != 7 ||
		doc.Submeshes != 6 || doc.Vertices <= 0 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("expected grounded at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outUpright)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) != 6 {
		t.Fatalf("expected 6 materials in GLB, got %d", len(g.Materials))
	}

	// Plain text runs for remaining styles including -lit=false and -players=1.
	for _, tc := range []struct {
		style string
		args  []string
	}{
		{"candy", []string{"-style", "candy", "-players", "1", "-lit=false"}},
		{"cocktail", []string{"-style", "cocktail", "-players", "2"}},
		{"pinball", []string{"-style", "pinball", "-seed", "11"}},
		{"racing", []string{"-style", "racing", "-seed", "3"}},
	} {
		out := filepath.Join(dir, tc.style+".glb")
		stdout.Reset()
		stderr.Reset()
		argv := append([]string{"gen", "mesh", "arcade"}, tc.args...)
		argv = append(argv, "-o", out)
		if code := Run(argv, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh arcade %s exit %d, stderr=%s", tc.style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), out) || !strings.Contains(stdout.String(), "style="+tc.style) {
			t.Fatalf("unexpected plain stdout for %s: %q", tc.style, stdout.String())
		}
	}
}

func TestMeshArcadeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "arcade"},
		{"gen", "mesh", "arcade", "extra.glb", "-o", outPath},
		{"gen", "mesh", "arcade", "-style", "jukebox", "-o", outPath},
		{"gen", "mesh", "arcade", "-players", "0", "-o", outPath},
		{"gen", "mesh", "arcade", "-players", "3", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex color fails in author layer (ExitFailed).
	for _, flagName := range []string{"-body-color", "-trim-color", "-screen-color"} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "arcade", flagName, "bad", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("bad %s: got exit %d, want ExitFailed (%d); stderr=%s", flagName, code, ExitFailed, stderr.String())
		}
	}
}
