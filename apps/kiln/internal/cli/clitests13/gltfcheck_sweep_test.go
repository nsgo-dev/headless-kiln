package clitests13

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/gltfvalidate"
)

// TestGltfcheckSweep runs a spread of Kiln's writers, from generators to pipelines that read Kiln's own output, and holds every .glb they write to no glTF validation errors.
func TestGltfcheckSweep(t *testing.T) {
	dir := t.TempDir()
	// each step writes under a directory of its own, and every .glb found there is checked
	stepDir := func(name string) string { return filepath.Join(dir, name) }
	out := func(name string) string { return filepath.Join(stepDir(name), name+".glb") }
	run := func(t *testing.T, args ...string) {
		t.Helper()
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s", strings.Join(args, " "), code, stderr)
		}
	}
	steps := []struct {
		name string
		args func(t *testing.T) []string
		// covers names what the step's output must hold, so the sweep keeps reaching the skin, animation and texture writers
		covers string
	}{
		{"tree", func(*testing.T) []string { return []string{"gen", "mesh", "tree", "-o", out("tree")} }, ""},
		{"rock", func(*testing.T) []string { return []string{"gen", "mesh", "rock", "-o", out("rock")} }, ""},
		{"terrain", func(*testing.T) []string { return []string{"terrain", "-o", out("terrain")} }, ""},
		{"building", func(*testing.T) []string { return []string{"gen", "mesh", "building", "-o", out("building")} }, ""},
		{"planet", func(*testing.T) []string { return []string{"gen", "kit", "planet", "-out-dir", stepDir("planet")} }, ""},
		{"grass", func(*testing.T) []string { return []string{"gen", "mesh", "grass", "-o", out("grass")} }, ""},
		{"bush", func(*testing.T) []string { return []string{"gen", "mesh", "bush", "-o", out("bush")} }, ""},
		{"creature", func(*testing.T) []string { return []string{"gen", "mesh", "creature", "-o", out("creature")} }, ""},
		{"weapon", func(*testing.T) []string { return []string{"gen", "mesh", "weapon", "-o", out("weapon")} }, ""},
		{"vehicle", func(*testing.T) []string { return []string{"gen", "mesh", "vehicle", "-o", out("vehicle")} }, ""},
		{"crystal", func(*testing.T) []string { return []string{"gen", "kit", "crystal", "-o", out("crystal")} }, ""},
		{"dungeon", func(*testing.T) []string { return []string{"gen", "kit", "dungeon", "-o", out("dungeon")} }, ""},
		{"meshtree", func(*testing.T) []string {
			return []string{"gen", "mesh", "tree", "-build", "solid", "-o", out("meshtree")}
		}, ""},
		{"meshcrate", func(*testing.T) []string { return []string{"gen", "mesh", "crate", "-o", out("meshcrate")} }, ""},
		{"meshsword", func(*testing.T) []string { return []string{"gen", "mesh", "sword", "-o", out("meshsword")} }, ""},
		{"cad", func(t *testing.T) []string {
			return []string{"cad", clitest1.WriteTestFile(t, filepath.Join(t.TempDir(), "box.cad.yaml"), boxCAD(1)), "-o", out("cad")}
		}, ""},
		{"export", func(t *testing.T) []string {
			return []string{"export", clitest4.WriteSkinnedPBRScene(t, t.TempDir()), "-o", out("export")}
		}, "skin texture"},
		{"lodgen", func(*testing.T) []string {
			return []string{"lodgen", out("rock"), "-ratios", "1.0,0.5", "-o", out("lodgen")}
		}, ""},
		{"glbopt", func(*testing.T) []string { return []string{"glbopt", out("building"), "-o", out("glbopt")} }, ""},
		{"rig", func(*testing.T) []string { return []string{"rig", clitest2.RigHuman, "-o", out("rig")} }, "skin"},
		{"clip-walk", func(*testing.T) []string {
			return []string{"clip", "walk", out("rig"), "-in-place", "-o", out("clip-walk")}
		}, "skin animation"},
		{"matswap", func(*testing.T) []string {
			return []string{"matswap", filepath.Join("testdata", "assets-tiny.glb"), "-variant", "red", "-color", "#e02020", "-o", out("matswap")}
		}, ""},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			if err := os.MkdirAll(stepDir(s.name), 0o755); err != nil {
				t.Fatal(err)
			}
			run(t, s.args(t)...)
			var files []string
			err := filepath.WalkDir(stepDir(s.name), func(path string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() && strings.HasSuffix(path, ".glb") {
					files = append(files, path)
				}
				return err
			})
			if err != nil || len(files) == 0 {
				t.Fatalf("no .glb written under %s: %v", stepDir(s.name), err)
			}
			for _, f := range files {
				rep := gltfvalidate.ValidateFile(f, gltfvalidate.Options{})
				var text bytes.Buffer
				gltfvalidate.WriteText(&text, rep)
				if rep.Info == nil || rep.Info.DrawCallCount == 0 {
					t.Errorf("%s: nothing to draw", f)
				} else {
					has := map[string]bool{"skin": rep.Info.HasSkins, "animation": rep.Info.AnimationCount > 0, "texture": rep.Info.HasTextures}
					for _, want := range strings.Fields(s.covers) {
						if !has[want] {
							t.Errorf("%s: no %s, so the sweep no longer checks that writer", f, want)
						}
					}
				}
				if rep.Issues.NumErrors > 0 {
					t.Errorf("%s", text.String())
				} else if rep.Issues.NumWarnings > 0 {
					t.Logf("%s", text.String())
				}
			}
		})
	}
}
