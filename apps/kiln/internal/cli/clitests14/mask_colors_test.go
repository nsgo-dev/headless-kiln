package clitests14

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestMaskColorsAreOptIn holds the generators that can bake a wind, cloth-pin or moss mask into COLOR_0, which glTF multiplies into the base colour, to writing it only when their flag asks for it, and the generators that place their rocks, trees, shrubs and grass to never writing one. A finished tree has the shade of its crown in COLOR_0, which is a colour and no mask: a plain tree stands for it among the generators, and in a landscape only its leaves may have it.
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
	// masked reports the first COLOR_0 of a model that is not the shade of a crown: a grey that turns a little warmer, on alpha-tested leaves. Wind weights have three channels that go their own ways and are on the bark too.
	masked := func(t *testing.T, path string) string {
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
				if len(p.Colors0) == 0 {
					continue
				}
				if p.Material < 0 || g.Materials[p.Material].AlphaMode != gltf.AlphaMask {
					return m.Name + " has a COLOR_0 and is not a crown of leaves"
				}
				for _, c := range p.Colors0 {
					if c.X < 0.8*c.Y-0.01 || c.X > c.Y+0.01 || c.Z < 0.73*c.Y-0.01 || c.Z > c.Y+0.01 {
						return fmt.Sprintf("%s has the COLOR_0 %v, which is no shade", m.Name, c)
					}
				}
			}
		}
		return ""
	}
	run := func(t *testing.T, args ...string) {
		t.Helper()
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s", strings.Join(args, " "), code, stderr)
		}
	}
	for _, tc := range []struct{ args, flag string }{
		{"gen mesh rock -type boulder", "-moss-vcolor"},
		{"gen mesh tree -style pine -build cards -plain", "-wind-colors"},
		{"gen mesh tree -style pine -build solid", "-wind-colors"},
		{"gen mesh flag", "-wind-colors"},
		{"gen mesh billboard", "-wind-colors"},
		{"gen mesh grass -style flower", "-wind-colors"},
		{"gen mesh bush -type berry-bush", "-wind-colors"},
		{"gen mesh cable -style bunting", "-wind-colors"},
		{"gen mesh armor -piece cape", "-wind-colors"},
		{"gen mesh sign -type war-banner", "-wind-colors"},
		{"gen kit ruins", "-moss-vcolor"},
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
	terrain := filepath.Join(t.TempDir(), "terrain.glb")
	run(t, "terrain", "-size", "40", "-resolution", "33", "-o", terrain)
	for _, tc := range []struct {
		args     string
		prefixes []string
		trees    []string
	}{
		{"gen kit biome -out-dir DIR", []string{"rock_", "grass_"}, []string{"tree_"}},
		{"gen kit island -o DIR/isle.glb -scene DIR/isle.scene.yaml", []string{"isle_rock_", "isle_grass_"}, []string{"isle_tree_"}},
		{"ecosystem TERRAIN -out-dir DIR", []string{"rock", "grass"}, []string{"canopy", "shrub"}},
	} {
		t.Run(tc.args, func(t *testing.T) {
			dir := t.TempDir()
			args := strings.Fields(tc.args)
			for i, a := range args {
				args[i] = strings.NewReplacer("DIR", dir, "TERRAIN", terrain).Replace(a)
			}
			run(t, args...)
			for i, prefix := range append(tc.prefixes, tc.trees...) {
				files, err := filepath.Glob(filepath.Join(dir, prefix+"*.glb"))
				if err != nil {
					t.Fatal(err)
				}
				if len(files) == 0 {
					t.Errorf("no %s*.glb is written", prefix)
				}
				for _, f := range files {
					if i < len(tc.prefixes) && colored(t, f) {
						t.Errorf("%s has a COLOR_0", filepath.Base(f))
					}
					if bad := masked(t, f); bad != "" {
						t.Errorf("%s: %s", filepath.Base(f), bad)
					}
				}
			}
		})
	}
	// The cape's weights are cloth pins, so a cape made with them still pins at the shoulders, and one without falls back to the top.
	t.Run("cape pins", func(t *testing.T) {
		dir := t.TempDir()
		for _, tc := range []struct {
			flags     []string
			pin, want string
		}{
			{[]string{"-wind-colors"}, "vcolor", "vcolor"},
			{[]string{"-wind-colors"}, "auto", "vcolor"},
			{nil, "auto", "top"},
		} {
			cape := filepath.Join(dir, "cape.glb")
			run(t, append([]string{"gen", "mesh", "armor", "-piece", "cape", "-o", cape}, tc.flags...)...)
			code, stdout, stderr := clitest1.RunCapture(t, "clothsim", cape, "-pin", tc.pin, "-frames", "2", "-o", filepath.Join(dir, "sim.glb"), "-json")
			if code != clicore.ExitOK {
				t.Fatalf("clothsim -pin %s: exit %d\n%s", tc.pin, code, stderr)
			}
			var doc struct {
				Stats struct {
					Pin             string `json:"pin"`
					PinnedParticles int    `json:"pinnedParticles"`
				} `json:"stats"`
			}
			if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
				t.Fatal(err)
			}
			if doc.Stats.Pin != tc.want || doc.Stats.PinnedParticles == 0 {
				t.Errorf("a cape with %v pins %d particles by %q with -pin %s, want %q", tc.flags, doc.Stats.PinnedParticles, doc.Stats.Pin, tc.pin, tc.want)
			}
			if tc.want == "vcolor" && doc.Stats.PinnedParticles != 13 {
				t.Errorf("%d particles are pinned, want the 13 of the cape's top row", doc.Stats.PinnedParticles)
			}
		}
	})
}
