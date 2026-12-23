package clitests11

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
)

func TestTerrainCLINoiseControls(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) (int, string, string) {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(args, nil, &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}

	code, out, errOut := run("terrain", "-preset", "plateau", "-resolution", "33", "-seed", "5",
		"-noise", "hetero", "-warp", "0.4", "-terraces", "4", "-falloff", "square", "-falloff-width", "0.25",
		"-o", filepath.Join(dir, "t.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("terrain exited %d: %s %s", code, errOut, out)
	}
	var doc clitexpack.TerrainResult
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	n := doc.Stats.Noise
	if n == nil || n.Basis != "hetero" || n.Warp != 0.4 || n.Terraces != 4 || n.Falloff != "square" || n.FalloffWidth != 0.25 {
		t.Fatalf("stats.noise = %+v", n)
	}
	if doc.Stats.MinElevation != 0 {
		t.Fatalf("falloff should bring the edges to 0, min elevation %v", doc.Stats.MinElevation)
	}

	// Without the flags the preset keeps its own choices and the report carries no noise block.
	code, out, _ = run("terrain", "-preset", "canyon", "-resolution", "17", "-o", filepath.Join(dir, "c.glb"), "-json")
	if code != clicore.ExitOK || strings.Contains(out, `"noise"`) {
		t.Fatalf("default terrain reported noise controls (exit %d): %s", code, out)
	}

	outDir := filepath.Join(dir, "tiles")
	code, out, errOut = run("terraintile", "-preset", "island", "-tiles", "2", "-tile-res", "8", "-lods", "1",
		"-noise", "voronoi", "-falloff", "radial", "-terraces", "3", "-out-dir", outDir, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("terraintile exited %d: %s %s", code, errOut, out)
	}
	if _, err := os.Stat(filepath.Join(outDir, "tiles.json")); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-noise", "simplex"}, "noise basis"},
		{[]string{"-warp", "9"}, "warp"},
		{[]string{"-terraces", "-1"}, "terraces"},
		{[]string{"-falloff", "diamond"}, "falloff"},
		{[]string{"-falloff", "radial", "-falloff-width", "1.5"}, "falloff width"},
	} {
		args := append([]string{"terrain", "-resolution", "9", "-o", filepath.Join(dir, "bad.glb")}, tc.args...)
		if code, _, errOut := run(args...); code == clicore.ExitOK || !strings.Contains(errOut, tc.want) {
			t.Fatalf("%v: exit %d, stderr %q, want %q", tc.args, code, errOut, tc.want)
		}
	}
}
