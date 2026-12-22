package clitests12

import (
	"bytes"
	"encoding/json"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestVColorCLIBakeAndChannelPack(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "corner.glb")
	packOut := filepath.Join(dir, "packed.glb")
	bakeOut := filepath.Join(dir, "baked.glb")

	// L-shaped concave corner: horizontal floor (y=0) + vertical wall (z=0).
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 2},
			{X: -1, Y: 0, Z: 2},
			{X: 0, Y: 0, Z: 0},
			{X: -1, Y: 2, Z: 0},
			{X: 1, Y: 2, Z: 0},
		},
		Indices: []uint32{
			0, 3, 4,
			4, 3, 2,
			4, 2, 1,
			0, 4, 5,
			4, 6, 5,
			4, 1, 6,
		},
	}
	clitest3.WriteTestGLB(t, inPath, "corner", mesh, nil)

	// 1. RGBA channel packing: -r height -g ao -b curvature -a slope.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"vcolor", inPath,
		"-r", "height", "-g", "ao", "-b", "curvature", "-a", "slope",
		"-samples", "32",
		"-o", packOut, "-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("vcolor pack exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var res clitexpack.VcolorResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal pack json: %v\n%s", err, stdout.String())
	}
	if !res.OK || res.Mode != "pack" || res.TotalVertices == 0 || res.Samples != 32 {
		t.Fatalf("unexpected pack result: %+v", res)
	}

	reloaded, ds, err := climesh.LoadMeshInput(packOut)
	if err != nil || (len(ds) > 0 && reloaded == nil) {
		t.Fatalf("reload packed glb: %v", err)
	}
	part := reloaded.Built.Drawables[0].Parts[0]
	if len(part.VertexColors) != len(part.Mesh.Positions) || len(part.VertexColors) == 0 {
		t.Fatalf("reloaded COLOR_0 len = %d, positions = %d", len(part.VertexColors), len(part.Mesh.Positions))
	}
	findAt := func(target math3d.Vec3) math3d.Vec4 {
		for i, p := range part.Mesh.Positions {
			if p.Sub(target).Len() < 1e-4 {
				return part.VertexColors[i]
			}
		}
		t.Fatalf("vertex at %v not found in reloaded mesh", target)
		return math3d.Vec4{}
	}
	wallTop := findAt(math3d.Vec3{X: -1, Y: 2, Z: 0})
	crease := findAt(math3d.Vec3{X: 0, Y: 0, Z: 0})
	exposed := findAt(math3d.Vec3{X: 1, Y: 0, Z: 2})

	// Wall top (y=2) -> height R == 1.
	if math.Abs(float64(wallTop.X-1)) > 1e-2 {
		t.Errorf("reloaded wallTop R (height) = %v, want 1", wallTop.X)
	}
	// Inner crease (0,0,0) -> AO G < exposed floor corner, curvature B < 0.45.
	if crease.Y >= exposed.Y {
		t.Errorf("reloaded crease AO (%v) should be < exposed AO (%v)", crease.Y, exposed.Y)
	}
	if crease.Z >= 0.45 {
		t.Errorf("reloaded crease curvature = %v, want < 0.45", crease.Z)
	}

	// 2. Single-mode -bake solid with -levels and -invert + -smooth.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"vcolor", inPath,
		"-bake", "dirty",
		"-smooth", "1",
		"-levels", "0.1,0.9",
		"-invert",
		"-o", bakeOut, "-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("vcolor bake exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var resBake clitexpack.VcolorResult
	if err := json.Unmarshal(stdout.Bytes(), &resBake); err != nil {
		t.Fatalf("unmarshal bake json: %v", err)
	}
	if !resBake.OK || resBake.Mode != "dirty" || resBake.Smooth != 1 || !resBake.Invert || resBake.Levels == nil {
		t.Fatalf("unexpected bake result: %+v", resBake)
	}
}

func TestVColorCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"vcolor"},
		{"vcolor", "a.glb"},
		{"vcolor", "a.glb", "-bake", "ao", "-r", "height"},
		{"vcolor", "a.glb", "-bake", "bogus"},
		{"vcolor", "a.glb", "-r", "bogus"},
		{"vcolor", "a.glb", "-bake", "ao", "-samples", "8"},
		{"vcolor", "a.glb", "-bake", "ao", "-samples", "256"},
		{"vcolor", "a.glb", "-bake", "height", "-levels", "0.8,0.2"},
		{"vcolor", "a.glb", "-bake", "height", "-smooth", "-1"},
		{"vcolor", "a.glb", "-bake", "solid", "-color", "not-a-color"},
		{"vcolor", "a.glb", "-bake", "normal", "-ramp", "#000000,#ffffff"},
		{"vcolor", "a.glb", "-r", "height", "-ramp", "#000000,#ffffff"},
		{"vcolor", "a.glb", "-bake", "height", "-ramp", "#000000"},
		{"vcolor", "a.glb", "-bake", "height", "-gamma", "0"},
		{"vcolor", "a.glb", "-bake", "height", "-mix", "1.5"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}

// TestVColorCLIRampGammaAndWind covers the flags and fields that came from the former kiln vcol, kiln vtxbake and kiln meshcolorbake: a height ramp with -gamma and -mix, and vcol's wind mask as -r height -g radial -b random.
func TestVColorCLIRampGammaAndWind(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "tri.glb")
	clitest3.WriteTestGLB(t, inPath, "tri", render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0}, {X: 2, Y: 0.5}, {X: 1, Y: 1}},
		Indices:   []uint32{0, 1, 2},
	}, nil)

	for _, args := range [][]string{
		{"-bake", "height", "-ramp", "#000000,#ff0000", "-gamma", "2", "-mix", "0.5"},
		{"-r", "height", "-g", "radial", "-b", "random"},
		{"-bake", "ao-height"},
	} {
		out := filepath.Join(dir, "out.glb")
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append(append([]string{"vcolor", inPath}, args...), "-o", out, "-json"), nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("vcolor %v exit=%d stderr=%s", args, code, stderr.String())
		}
		var res clitexpack.VcolorResult
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal %v json: %v", args, err)
		}
		if res.TotalVertices != 3 {
			t.Fatalf("vcolor %v baked %d vertices, want 3", args, res.TotalVertices)
		}
		if args[1] == "height" && args[0] == "-bake" {
			// Height 0.5 squared is 0.25 red over black, mixed halfway with white: (0.625, 0.5, 0.5).
			if res.MaxColor[0] != 1 || math.Abs(res.MinColor[1]-0.5) > 1e-5 {
				t.Fatalf("ramp colours span %v..%v, want red up to 1 and green down to 0.5", res.MinColor, res.MaxColor)
			}
		}
	}
}
