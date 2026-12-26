package clitests14

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestMaskColorsAreOptIn holds the generators that can bake a wind or moss mask into COLOR_0, which glTF multiplies into the base colour, to writing it only when their flag asks for it, and the generators that place their rocks and trees to never writing it.
func TestMaskColorsAreOptIn(t *testing.T) {
	colored := func(t *testing.T, path string) bool {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		g, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range g.Meshes {
			for _, p := range m.Primitives {
				if _, ok := p.Attributes["COLOR_0"]; ok {
					return true
				}
			}
		}
		return false
	}
	run := func(t *testing.T, args ...string) {
		t.Helper()
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s", strings.Join(args, " "), code, stderr)
		}
	}
	for _, tc := range []struct{ args, flag string }{
		{"gen mesh rock -type boulder", "-moss-vcolor"},
		{"gen mesh tree -style pine -build cards", "-wind-colors"},
		{"gen mesh tree -style pine -build solid", "-wind-colors"},
		{"gen mesh flag", "-wind-colors"},
		{"gen mesh billboard", "-wind-colors"},
	} {
		t.Run(tc.args, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "out.glb")
			args := append(strings.Fields(tc.args), "-o", out)
			run(t, args...)
			if colored(t, out) {
				t.Error("COLOR_0 is written by default")
			}
			run(t, append(args, tc.flag)...)
			if !colored(t, out) {
				t.Errorf("%s writes no COLOR_0", tc.flag)
			}
		})
	}
	t.Run("biome", func(t *testing.T) {
		dir := t.TempDir()
		run(t, "gen", "kit", "biome", "-out-dir", dir)
		files, err := filepath.Glob(filepath.Join(dir, "*.glb"))
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, f := range files {
			if base := filepath.Base(f); strings.HasPrefix(base, "rock_") || strings.HasPrefix(base, "tree_") {
				n++
				if colored(t, f) {
					t.Errorf("%s has a COLOR_0", base)
				}
			}
		}
		if n < 2 {
			t.Errorf("found %d rock and tree models in %v", n, files)
		}
	})
}
