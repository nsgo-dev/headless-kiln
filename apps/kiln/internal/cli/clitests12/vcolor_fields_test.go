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

func TestVColorCLIRandomAndBaseColor(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "two.glb")
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0}, {X: 1}, {Y: 1}, {X: 3}, {X: 4}, {X: 3, Y: 1}},
		Indices:   []uint32{0, 1, 2, 3, 4, 5},
	}
	vc := []math3d.Vec4{{X: 1, Y: 0, Z: 0, W: 1}, {X: 1, Y: 0, Z: 0, W: 1}, {X: 1, Y: 0, Z: 0, W: 1}, {X: 0, Y: 0, Z: 1, W: 0.5}, {X: 0, Y: 0, Z: 1, W: 0.5}, {X: 0, Y: 0, Z: 1, W: 0.5}}
	clitest3.WriteTestGLB(t, in, "two", mesh, vc)

	run := func(out string, args ...string) clitexpack.VcolorResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"vcolor", in, "-o", out, "-json"}, args...), nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("vcolor %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
		}
		var res clitexpack.VcolorResult
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
		return res
	}
	colors := func(path string) []math3d.Vec4 {
		t.Helper()
		sc, _, err := climesh.LoadMeshInput(path)
		if err != nil {
			t.Fatalf("reload %s: %v", path, err)
		}
		return sc.Built.Drawables[0].Parts[0].VertexColors
	}

	randOut := filepath.Join(dir, "random.glb")
	if res := run(randOut, "-g", "random", "-seed", "3"); res.Islands != 2 || res.Mode != "pack" {
		t.Fatalf("random result = %+v, want 2 islands", res)
	}
	rc := colors(randOut)
	if rc[0].Y != rc[1].Y || rc[0].Y != rc[2].Y || rc[3].Y != rc[5].Y || rc[0].Y == rc[3].Y {
		t.Fatalf("G per island = %v, want one value per triangle", rc)
	}
	if rc[0].X != 1 || rc[3].Z != 1 {
		t.Errorf("unpacked channels changed: %v", rc)
	}

	baseOut := filepath.Join(dir, "base.glb")
	if res := run(baseOut, "-bake", "basecolor"); res.MaterialsBaked != 1 {
		t.Fatalf("basecolor result = %+v, want one baked material", res)
	}
	bc := colors(baseOut)
	for vi, w := range vc {
		c := bc[vi]
		if math.Abs(float64(c.X-w.X)) > 1e-3 || math.Abs(float64(c.Z-w.Z)) > 1e-3 || math.Abs(float64(c.W-w.W)) > 1e-3 {
			t.Errorf("vertex %d = %v, want white factor times COLOR_0 %v", vi, c, w)
		}
	}
}

// TestVColorCLIPaintFlags runs the flags that came from the former kiln vtxcolor and kiln meshvcolor: the noise, checker and material-id fields, -axis, -scale, -contrast and -blend.
func TestVColorCLIPaintFlags(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "tri.glb")
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0}, {X: 2}, {X: 1, Y: 1}},
		Indices:   []uint32{0, 1, 2},
	}
	vc := []math3d.Vec4{{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, {X: 0.5, Y: 0.5, Z: 0.5, W: 1}, {X: 0.5, Y: 0.5, Z: 0.5, W: 1}}
	clitest3.WriteTestGLB(t, in, "tri", mesh, vc)
	bake := func(args ...string) ([]math3d.Vec4, clitexpack.VcolorResult) {
		t.Helper()
		out := filepath.Join(dir, "out.glb")
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"vcolor", in, "-o", out, "-json"}, args...), nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("vcolor %v exit=%d stderr=%s", args, code, stderr.String())
		}
		var res clitexpack.VcolorResult
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
		sc, _, err := climesh.LoadMeshInput(out)
		if err != nil {
			t.Fatalf("reload: %v", err)
		}
		return sc.Built.Drawables[0].Parts[0].VertexColors, res
	}

	if c, res := bake("-bake", "height", "-axis", "x", "-blend", "multiply"); res.Axis != "x" || res.Blend != "multiply" || math.Abs(float64(c[1].X)-0.5) > 1e-3 || math.Abs(float64(c[2].X)-0.25) > 1e-3 {
		t.Errorf("height along x multiplied over grey = %v (%+v), want 0, 0.5 and 0.25", c, res)
	}
	if c, _ := bake("-bake", "checker", "-scale", "0.5"); c[0].X != 1 || c[1].X != 0 {
		t.Errorf("checker at -scale 0.5 = %v, want 1 then 0", c)
	}
	if c, _ := bake("-r", "noise", "-seed", "1"); c[0].Y != 0.5 || c[0].X < 0 || c[0].X > 1 {
		t.Errorf("noise into red = %v, want green kept", c)
	}
	if c, res := bake("-bake", "material-id", "-contrast", "1"); res.Mode != "material-id" || c[0].X <= c[0].Y {
		t.Errorf("material-id = %v (%+v), want the first palette colour, red", c, res)
	}
	for _, args := range [][]string{
		{"-bake", "height", "-axis", "w"},
		{"-bake", "height", "-blend", "lerp"},
		{"-bake", "noise", "-scale", "0"},
		{"-bake", "height", "-contrast", "-1"},
		{"-bake", "material-id", "-ramp", "#000000,#ffffff"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"vcolor", in, "-o", filepath.Join(dir, "bad.glb")}, args...), nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("vcolor %v exit=%d, want %d", args, code, clicore.ExitUsage)
		}
	}
}
