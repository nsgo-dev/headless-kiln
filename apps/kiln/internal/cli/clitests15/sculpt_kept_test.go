package clitests15

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

const keptSculpt = `version: 1
name: kept
resolution: 40
triangles: 1500
seed: 3
aoDarken: .5
materials:
- {name: clay, color: '#a05030', roughness: .8, curvatureRoughness: .3}
- {name: metal, color: '#808890', roughness: .3, metallic: 1}
- {name: bark, surface: bark}
groups:
- {name: ring, surface: separate, resolution: 32}
primitives:
- {name: body, shape: sphere, pos: [0, 0, 0], radius: .3, material: clay, detail: [{type: fbm, layer: normal, amplitude: .004, scale: .05}]}
- {name: foot, shape: box, pos: [0, -.3, 0], size: [.3, .1, .3], k: .04, color: '#405060'}
- {name: band, shape: torus, pos: [0, .05, 0], radius: .31, tubeRadius: .03, group: ring, material: metal}
- {name: dot, op: paint, shape: sphere, pos: [0, .1, .29], radius: .06, color: '#ffe0a0', colorBlend: 0}
`

// TestSculptTakesUpKeptSurfaces builds a sculpt, edits what it looks like and builds it again: the build takes up the surfaces and measures nothing again, and writes the bytes that a build without the cache writes. An edit of its shape then takes up neither.
func TestSculptTakesUpKeptSurfaces(t *testing.T) {
	cache, dir := useBuildCache(t), t.TempDir()
	file := filepath.Join(dir, "kept.sculpt.yaml")
	build := func(src string, flags ...string) []byte {
		t.Helper()
		if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, "kept.glb")
		// A flag that is not a default leaves the finished model out of the cache.
		if code, stdout, stderr := clitest1.RunCapture(t, append([]string{"sculpt", "-smooth", "3", "-color-texture", "256", "-normal-map", "256", "-o", out, file}, flags...)...); code != clicore.ExitOK {
			t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
		}
		return clitest3.ReadFile(t, out)
	}
	entries := func() map[string]os.FileInfo {
		m := map[string]os.FileInfo{}
		paths, _ := filepath.Glob(filepath.Join(cache, "*.glb"))
		for _, p := range paths {
			info, err := os.Stat(p)
			if err != nil {
				t.Fatal(err)
			}
			m[p] = info
		}
		return m
	}
	fresh := build(keptSculpt, "-no-cache")
	if n := len(entries()); n != 0 {
		t.Fatalf("-no-cache kept %d files", n)
	}
	if !bytes.Equal(build(keptSculpt), fresh) {
		t.Fatal("a build that keeps its surfaces differs from one that does not")
	}
	was := entries()
	if len(was) != 2 {
		t.Fatalf("the build kept %d files, want its surfaces and what it measured on them", len(was))
	}
	for _, edit := range [][2]string{
		{"", ""},
		{"#a05030", "#30a050"},
		{"roughness: .3, metallic: 1", "roughness: .6"},
		{"aoDarken: .5", "aoDarken: .9"},
		{"material: metal", "material: bark"},
		{"pos: [0, .1, .29], radius: .06", "pos: [.05, .12, .28], radius: .08"},
	} {
		src := strings.Replace(keptSculpt, edit[0], edit[1], 1)
		got := build(src)
		if !bytes.Equal(got, build(src, "-no-cache")) {
			t.Errorf("%q: the build on kept surfaces differs from a fresh one", edit[1])
		}
		if edit[0] != "" && bytes.Equal(got, fresh) {
			t.Errorf("%q: the edit changes nothing", edit[1])
		}
		now := entries()
		for p, info := range was {
			if now[p] == nil || len(now) != len(was) {
				t.Errorf("%q: the build kept other files", edit[1])
				break
			}
			// A paint laid elsewhere cuts the mesh elsewhere, so some texels are measured anew.
			if !os.SameFile(now[p], info) && !strings.Contains(edit[0], "pos") {
				t.Errorf("%q: the build wrote a file it could have taken up", edit[1])
			}
		}
		was = now
	}
	moved := strings.Replace(keptSculpt, "radius: .3,", "radius: .32,", 1)
	if !bytes.Equal(build(moved), build(moved, "-no-cache")) {
		t.Error("the build of another shape took up the surfaces of this one")
	}
}
