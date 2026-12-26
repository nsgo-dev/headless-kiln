package clitests2

import (
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// shapePackModels writes a sphere with a morph target and a clip that drives it, and two copies deformed with their normals, and returns the meshes and paths, the base first.
func shapePackModels(t *testing.T, dir string) (meshes []render3d.Mesh, paths []string) {
	t.Helper()
	base := clitest3.SdefSphere(1, 8, 12, clitest3.SdefIdentity)
	stretched := func(xz, y float32) render3d.Mesh {
		m := clitest3.SdefSphere(1, 8, 12, func(p math3d.Vec3) math3d.Vec3 { return math3d.Vec3{X: xz * p.X, Y: y * p.Y, Z: xz * p.Z} })
		for i, n := range m.Normals {
			m.Normals[i] = math3d.Vec3{X: n.X / xz, Y: n.Y / y, Z: n.Z / xz}.Norm()
		}
		return m
	}
	tall, wide := stretched(1, 1.5), stretched(1.2, 0.7)
	inflate := scenemodel.MorphTarget{Name: "inflate", Positions: make([]math3d.Vec3, len(base.Positions))}
	for i, n := range base.Normals {
		inflate.Positions[i] = n.Scale(0.1)
	}
	meshes = []render3d.Mesh{base, tall, wide}
	paths = []string{filepath.Join(dir, "base.glb"), filepath.Join(dir, "tall.glb"), filepath.Join(dir, "wide.glb")}
	clitest3.SdefWriteGLB(t, paths[0], []render3d.Mesh{base}, []scenemodel.MorphTarget{inflate}, clitest3.PulseClip)
	clitest3.SdefWriteGLB(t, paths[1], []render3d.Mesh{tall}, nil, nil)
	clitest3.SdefWriteGLB(t, paths[2], []render3d.Mesh{wide}, nil, nil)
	return meshes, paths
}

// checkVectors fails when a vector of got is farther than 2e-6 from the one want returns for its index.
func checkVectors(t *testing.T, label string, got []math3d.Vec3, want func(i int) math3d.Vec3) {
	t.Helper()
	if len(got) == 0 {
		t.Errorf("%s: no vectors", label)
	}
	for i, g := range got {
		if e := clitest3.SdefDist(g, want(i)); e > 2e-6 {
			t.Errorf("%s: vector %d is %v, %v from %v", label, i, g, e, want(i))
			return
		}
	}
}

// TestShapeTakesOverBlendshape checks that shape join, list and mix -bake do what kiln blendshape did: pack the scaled differences of position and normal of each variant, list them with their default weights, and bake a weighted sum into a mesh without targets.
func TestShapeTakesOverBlendshape(t *testing.T) {
	dir := t.TempDir()
	m, p := shapePackModels(t, dir)
	base, tall, wide := m[0], m[1], m[2]
	packed := filepath.Join(dir, "packed.glb")
	clitest4.RunShape(t, "join", p[0], "-from", p[1], "-from", p[2], "-names", "tall,squash", "-normals", "-scale", "0.5", "-o", packed)
	d := clitest3.SdefLoadParts(t, packed)[0]
	if got := d.MorphTargetNames(); !slices.Equal(got, []string{"inflate", "tall", "squash"}) {
		t.Fatalf("targets %v", got)
	}
	for name, v := range map[string]render3d.Mesh{"tall": tall, "squash": wide} {
		mt := clitest3.MorphByName(t, d, name)
		checkVectors(t, name+" positions", mt.Positions, func(i int) math3d.Vec3 { return v.Positions[i].Sub(base.Positions[i]).Scale(0.5) })
		checkVectors(t, name+" normals", mt.Normals, func(i int) math3d.Vec3 { return v.Normals[i].Sub(base.Normals[i]).Scale(0.5) })
	}

	list := clitest4.RunShape(t, "list", packed)
	if len(list.Shapes) != 3 {
		t.Fatalf("list %+v", list.Shapes)
	}
	if s := list.Shapes[1]; s.Name != "tall" || s.Weight != 0 || s.Vertices == 0 || s.Vertices > s.TotalVertices || math.Abs(s.MaxDelta-0.25) > 1e-5 || s.MeanDelta <= 0 || s.MeanDelta > s.MaxDelta || s.BoundsRatio <= 0 || !s.HasNormals {
		t.Errorf("list of tall: %+v", s)
	}

	baked := filepath.Join(dir, "baked.glb")
	mix := clitest4.RunShape(t, "mix", packed, "-weights", "tall=0.5,squash=-0.25", "-bake", "-strip-targets", "-o", baked)
	if !slices.Equal(mix.Mix.Stripped, []string{"inflate", "tall", "squash"}) {
		t.Errorf("stripped %v", mix.Mix.Stripped)
	}
	bd := clitest3.SdefLoadParts(t, baked)[0]
	if got := bd.MorphTargetNames(); len(got) != 0 {
		t.Errorf("baked model keeps targets %v", got)
	}
	blend := func(b, x, y math3d.Vec3) math3d.Vec3 { return b.Add(x.Sub(b).Scale(0.25)).Add(y.Sub(b).Scale(-0.125)) }
	checkVectors(t, "baked positions", bd.Parts[0].Mesh.Positions, func(i int) math3d.Vec3 { return blend(base.Positions[i], tall.Positions[i], wide.Positions[i]) })
	checkVectors(t, "baked normals", bd.Parts[0].Mesh.Normals, func(i int) math3d.Vec3 { return blend(base.Normals[i], tall.Normals[i], wide.Normals[i]).Norm() })

	// Without the old targets the clip that drove them goes too.
	fresh := filepath.Join(dir, "fresh.glb")
	join := clitest4.RunShape(t, "join", p[0], "-from", p[1], "-keep-existing=false", "-o", fresh)
	if got := clitest3.SdefLoadParts(t, fresh)[0].MorphTargetNames(); !slices.Equal(got, []string{"tall"}) || !slices.Equal(join.Join.Dropped, []string{"inflate"}) {
		t.Errorf("-keep-existing=false: targets %v, dropped %v", got, join.Join.Dropped)
	}

	for _, args := range [][]string{
		{"shape", "join", p[0], "-from", p[1], "-scale", "0", "-o", fresh},
		{"shape", "mix", packed, "-weights", "tall=1", "-name", "x", "-strip-targets", "-o", fresh},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d\n%s", args, code, clicore.ExitUsage, stderr)
		}
	}
}

// TestShapeCheckAudit checks that shape check audits the deltas, which -set none does alone.
func TestShapeCheckAudit(t *testing.T) {
	_, p := shapePackModels(t, t.TempDir())
	res := clitest4.RunShape(t, "check", p[0], "-set", "none")
	if res.Check != nil || res.Audit == nil || !res.Audit.Passed || res.Audit.TargetCount != 1 || len(res.Diagnostics) != 0 {
		t.Errorf("check -set none: %+v %+v", res.Audit, res.Diagnostics)
	}
	res = clitest4.RunShape(t, "check", p[1], "-set", "none")
	if res.Audit.Passed || len(res.Diagnostics) != 1 || res.Diagnostics[0].Code != "shape-deltas" {
		t.Errorf("check -set none of a model without targets: %+v %+v", res.Audit, res.Diagnostics)
	}
	if code, stdout, _ := clitest1.RunCapture(t, "shape", "check", p[0]); code != clicore.ExitFailed || !strings.Contains(stdout, "arkit: 0/52 present") || !strings.Contains(stdout, "audit: PASS (1 targets") {
		t.Errorf("shape check: exit %d\n%s", code, stdout)
	}
	if code, _, _ := clitest1.RunCapture(t, "shape", "from-poses", p[0], "-poses", "pulse", "-set", "none"); code != clicore.ExitUsage {
		t.Errorf("from-poses -set none: exit %d, want %d", code, clicore.ExitUsage)
	}
}

// TestBlendshapeAndMorphFlagsPointAtShape checks what the removed command and flags print.
func TestBlendshapeAndMorphFlagsPointAtShape(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"blendshape", "face.glb", "-list"}, "kiln shape list"},
		{[]string{"morph", "face.glb", "-list"}, "kiln shape list"},
		{[]string{"morph", "face.glb", "-pack", "facial", "-audit"}, "kiln shape check"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, tc.args...); code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("kiln %v: exit %d, want %d naming %s\n%s", tc.args, code, clicore.ExitUsage, tc.want, stderr)
		}
	}
}
