package clitests9

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// shellSculpt is a rigged body with a mirrored wing of three overlapping feather ribbons, each its own shell, sampled finer than the body, and a group whose cut removes its only member.
const shellSculpt = `version: 1
name: winged
resolution: 48
triangles: 6000
smoothness: 0.03
mirror: x
color: '#d8d0c0'
bones:
  - {name: body, head: [0, 0.2, 0], tail: [0, 0.6, 0]}
  - {name: wing, parent: body, head: [0.2, 0.45, 0], tail: [0.6, 0.45, 0]}
groups:
  - {name: feathers, surface: separate, shells: member, resolution: 96, smooth: 1}
  - {name: gone, surface: separate}
primitives:
  - {shape: ellipsoid, pos: [0, 0.4, 0], radii: [0.2, 0.25, 0.18], bone: body}
  - shape: tube
    group: feathers
    bone: wing
    color: '#504840'
    up: [0, 1, 0]
    points:
      - {pos: [0.15, 0.45, 0], radius: 0.008, width: 0.03}
      - {pos: [0.55, 0.43, -0.05], radius: 0.007, width: 0.03}
    repeat: {count: 3, offset: [0, 0.008, 0.035]}
  - {shape: sphere, pos: [0, 0.8, 0.4], radius: 0.02, group: gone}
  - {shape: sphere, op: subtract, pos: [0, 0.8, 0.4], radius: 0.05, group: gone}
`

// TestSculptShellsCommand checks that kiln sculpt reports each feather as a shell of its own with its finer grid, writes one watertight mesh, warns sculpt-shell-empty on the group whose cut removes it, writes the same bytes twice, and that surface: fused writes the bytes of a file without the key.
func TestSculptShellsCommand(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "winged.sculpt.yaml")
	clitest2.WriteFile(t, in, shellSculpt)
	var outs [][]byte
	for run := range 2 {
		out := filepath.Join(dir, []string{"a.glb", "b.glb"}[run])
		code, st, stderr := clitest1.RunCapture(t, "sculpt", in, "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
		}
		var sr clicore.SculptResult
		clitest1.DecodeOne(t, st, &sr)
		if len(sr.Shells) != 4 {
			t.Fatalf("got shells %+v, want the three feathers and the empty group", sr.Shells)
		}
		total := 0
		for k, sh := range sr.Shells[:3] {
			if want := "primitives[1]#" + string(rune('0'+k)); sh.Group != "feathers" || sh.Member != want || sh.Resolution != 96 || sh.Triangles == 0 || sh.Voxel >= sr.Voxel/2 {
				t.Errorf("shell %d = %+v, want the feather %s at resolution 96 with a voxel under half the body's %.4g", k, sh, want, sr.Voxel)
			}
			total += sh.SampledTriangles
		}
		if sh := sr.Shells[3]; sh.Group != "gone" || sh.Member != "" || sh.SampledTriangles != 0 {
			t.Errorf("shell 3 = %+v, want the empty group gone", sh)
		}
		if sr.SampledTriangles <= total || sr.Triangles > 6600 {
			t.Errorf("sampled %d triangles (feathers %d) and kept %d, want the body's added and about 6000 kept", sr.SampledTriangles, total, sr.Triangles)
		}
		if topo, ok := sr.Topology["winged"]; !ok || !topo.Watertight {
			t.Errorf("topology = %+v, want a watertight mesh", sr.Topology)
		}
		empty := 0
		for _, d := range sr.Diagnostics {
			switch {
			case d.Code == diag.CodeSculptShellEmpty && d.Field == "groups[1]" && d.Line == 13:
				empty++
			case d.Severity != diag.Info:
				t.Errorf("unexpected %s", d.String())
			}
		}
		if empty != 1 {
			t.Errorf("got %d sculpt-shell-empty warnings on groups[1], want 1", empty)
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		outs = append(outs, b)
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Error("two runs of the same sculpt with shells wrote different .glb bytes")
	}

	// A file without surface keys writes the same bytes as one whose groups say surface: fused.
	plain := filepath.Join(dir, "plain.sculpt.yaml")
	fused := filepath.Join(dir, "fused.sculpt.yaml")
	clitest2.WriteFile(t, plain, clitest3.GroupedSculpt)
	clitest2.WriteFile(t, fused, strings.Replace(clitest3.GroupedSculpt, "  - name: fins\n", "  - name: fins\n    surface: fused\n", 1))
	var glbs [][]byte
	for _, f := range []string{plain, fused} {
		out := strings.TrimSuffix(f, ".sculpt.yaml") + ".glb"
		if code, st, stderr := clitest1.RunCapture(t, "sculpt", f, "-o", out, "-json"); code != clicore.ExitOK {
			t.Fatalf("kiln sculpt %s: exit %d, stdout=%s stderr=%s", f, code, st, stderr)
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		glbs = append(glbs, b)
	}
	if !bytes.Equal(glbs[0], glbs[1]) {
		t.Error("surface: fused wrote different bytes from a file without it")
	}
}
