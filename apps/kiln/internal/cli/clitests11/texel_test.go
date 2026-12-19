package clitests11

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeTwoIslandTexelTestGLB(t *testing.T, dir, name string) string {
	t.Helper()
	node := scene3d.NewNode("prop")
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			// Island 0: 1m x 1m quad, UV [0,1]^2 -> 1024 px/m at 1024px
			{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0},
			// Island 1: 1m x 1m quad, UV [0,0.25]^2 -> 256 px/m at 1024px
			{X: 0, Y: 0, Z: 2}, {X: 1, Y: 0, Z: 2}, {X: 1, Y: 1, Z: 2}, {X: 0, Y: 1, Z: 2},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
			{X: 0, Y: 0}, {X: 0.25, Y: 0}, {X: 0.25, Y: 0.25}, {X: 0, Y: 0.25},
		},
		Indices: []uint32{
			0, 1, 2, 0, 2, 3,
			4, 5, 6, 4, 6, 7,
		},
	}
	built := &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{Objects: map[string]*scene3d.Node{"prop": node}},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "prop",
				Node:   node,
				Parts:  []scenemodel.Part{{Mesh: m, Material: scenemodel.Material{Name: "mat"}}},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
	data, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func TestTexelCLICheckEqualizeSetAndStrict(t *testing.T) {
	dir := t.TempDir()
	inPath := writeTwoIslandTexelTestGLB(t, dir, "prop.glb")

	// 1. Default check mode with -json.
	code, stdout, stderr := clitest1.RunCapture(t, "texel", inPath, "-tex-size", "1024", "-target", "512", "-tolerance", "0.2", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("texel check: exit %d, stderr=%s", code, stderr)
	}
	var checkDoc cliuv.TexelResult
	clitest1.DecodeOne(t, stdout, &checkDoc)
	if !checkDoc.OK {
		t.Fatalf("non-strict check should have ok=true")
	}
	if checkDoc.IslandCount != 2 || math.Abs(checkDoc.VarianceRatio-4.0) > 0.02 {
		t.Errorf("check islands=%d variance=%v, want 2 and ~4.0", checkDoc.IslandCount, checkDoc.VarianceRatio)
	}
	if checkDoc.Passed {
		t.Errorf("expected passed=false for out-of-tolerance mesh")
	}

	// 2. Strict check fails with ExitFailed on out-of-tolerance mesh.
	code, stdout, _ = clitest1.RunCapture(t, "texel", inPath, "-mode", "check", "-tex-size", "1024", "-target", "512", "-tolerance", "0.2", "-strict", "-json")
	if code != clicore.ExitFailed {
		t.Fatalf("texel check -strict: exit %d, want %d", code, clicore.ExitFailed)
	}
	var strictDoc cliuv.TexelResult
	clitest1.DecodeOne(t, stdout, &strictDoc)
	if strictDoc.OK || strictDoc.Error == "" {
		t.Errorf("strict check expected ok=false with error, got ok=%v err=%q", strictDoc.OK, strictDoc.Error)
	}

	// 3. Equalize mode writes GLB and brings varianceRatio to ~1.0.
	eqOut := filepath.Join(dir, "prop-eq.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "texel", inPath, "-mode", "equalize", "-tex-size", "1024", "-o", eqOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("texel equalize: exit %d, stderr=%s", code, stderr)
	}
	var eqDoc cliuv.TexelResult
	clitest1.DecodeOne(t, stdout, &eqDoc)
	if !eqDoc.OK || eqDoc.File != eqOut || eqDoc.Bytes == 0 {
		t.Fatalf("equalize doc invalid: ok=%v file=%q bytes=%d", eqDoc.OK, eqDoc.File, eqDoc.Bytes)
	}
	if eqDoc.VarianceRatio >= 1.01 {
		t.Errorf("equalize varianceRatio = %v, want < 1.01", eqDoc.VarianceRatio)
	}

	// 4. Set mode scales both islands to 512 px/m, and strict check on output passes!
	setOut := filepath.Join(dir, "prop-512.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "texel", inPath, "-mode", "set", "-tex-size", "1024", "-target", "512", "-o", setOut, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("texel set: exit %d, stderr=%s", code, stderr)
	}
	var setDoc cliuv.TexelResult
	clitest1.DecodeOne(t, stdout, &setDoc)
	if !setDoc.OK || math.Abs(setDoc.MeanTD-512.0) > 1.0 || setDoc.VarianceRatio >= 1.01 {
		t.Errorf("set doc unexpected: meanTD=%v variance=%v", setDoc.MeanTD, setDoc.VarianceRatio)
	}

	// Strict check on the scaled GLB must succeed with ExitOK.
	code, stdout, stderr = clitest1.RunCapture(t, "texel", setOut, "-mode", "check", "-tex-size", "1024", "-target", "512", "-tolerance", "0.05", "-strict")
	if code != clicore.ExitOK {
		t.Fatalf("strict check after set: exit %d, stderr=%s, stdout=%s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, "texel check (1024px)") {
		t.Errorf("expected human-readable summary in stdout, got %q", stdout)
	}
}

func TestTexelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := writeTwoIslandTexelTestGLB(t, dir, "prop.glb")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no_args", []string{"texel"}, "takes one model or scene file"},
		{"bad_mode", []string{"texel", inPath, "-mode", "bogus"}, "unknown texel mode"},
		{"bad_tex_size", []string{"texel", inPath, "-tex-size", "0"}, "-tex-size must be positive"},
		{"set_no_target", []string{"texel", inPath, "-mode", "set"}, "-mode set requires -target > 0"},
		{"strict_no_target", []string{"texel", inPath, "-strict"}, "-strict requires -target > 0"},
		{"strict_non_check", []string{"texel", inPath, "-mode", "equalize", "-target", "512", "-strict"}, "-strict is only valid with -mode check"},
		{"repack_in_check", []string{"texel", inPath, "-repack"}, "-repack requires -mode equalize or -mode set"},
		{"out_in_check", []string{"texel", inPath, "-o", filepath.Join(dir, "x.glb")}, "-o requires -mode equalize or -mode set"},
		{"bad_out_ext", []string{"texel", inPath, "-mode", "equalize", "-o", filepath.Join(dir, "x.obj")}, "-o must end in .glb"},
		{"bad_tolerance", []string{"texel", inPath, "-tolerance", "1.5"}, "-tolerance must be in [0, 1)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, stderr := clitest1.RunCapture(t, tc.args...)
			if code != clicore.ExitUsage {
				t.Errorf("exit = %d, want %d (stderr=%s)", code, clicore.ExitUsage, stderr)
			}
			if !strings.Contains(stderr, tc.want) {
				t.Errorf("stderr = %q, want substring %q", stderr, tc.want)
			}
		})
	}
}
