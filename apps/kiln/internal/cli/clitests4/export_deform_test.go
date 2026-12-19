package clitests4

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func deformTestPose(t *testing.T, path string, tm float32) *gltf.Document {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := range doc.Animations {
		if doc.Animations[i].Name == "swing" {
			doc.Animations[i].Apply(doc, tm)
		}
	}
	if err := doc.ComputeWorldMatrices(); err != nil {
		t.Fatal(err)
	}
	return doc
}

// deformTestSkinned is the skinned position of every vertex of doc's skinned mesh.
func deformTestSkinned(doc *gltf.Document) []math3d.Vec3 {
	var out []math3d.Vec3
	for _, n := range doc.Nodes {
		if n.Mesh < 0 || n.Skin < 0 {
			continue
		}
		sk := doc.Skins[n.Skin]
		for _, p := range doc.Meshes[n.Mesh].Primitives {
			for v, pos := range p.Positions {
				var acc math3d.Vec3
				w := p.Weights0[v]
				for c, wc := range [4]float32{w.X, w.Y, w.Z, w.W} {
					if wc != 0 {
						k := p.Joints0[v][c]
						acc = acc.Add(doc.Nodes[sk.Joints[k]].WorldMatrix.Mul(sk.InverseBindMatrices[k]).TransformPoint(pos).Scale(wc))
					}
				}
				out = append(out, acc)
			}
		}
	}
	return out
}

func TestExportDeformOnly(t *testing.T) {
	dir := t.TempDir()
	clitest3.WriteControlRigGLB(t, filepath.Join(dir, "rig.glb"))
	scenePath := filepath.Join(dir, "rig.scene.yaml")
	if err := os.WriteFile(scenePath, []byte("version: 4\nname: Rig\nlayers:\n  - name: main\n    objects:\n      - id: rig\n        model: rig.glb\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	full := filepath.Join(dir, "full.glb")
	if code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", full, "-json"); code != clicore.ExitOK {
		t.Fatalf("export: exit %d\n%s\n%s", code, stdout, stderr)
	}
	game := filepath.Join(dir, "game.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", game, "-deform-only", "-keep-bones", "tip", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("export -deform-only: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var res clibakemaps.ExportResult
	clitest1.DecodeOne(t, stdout, &res)
	if res.DeformOnly == nil || !slices.Equal(res.DeformOnly.Removed, []string{"ctrl", "ik_upper"}) || !slices.Equal(res.DeformOnly.Kept, []string{"tip"}) {
		t.Fatalf("deformOnly report %+v, want ctrl and ik_upper removed and tip kept", res.DeformOnly)
	}
	if res.Animations != 1 {
		t.Fatalf("animations %d, want the swing clip", res.Animations)
	}

	out := deformTestPose(t, game, 0)
	names := map[string]bool{}
	for _, n := range out.Nodes {
		names[n.Name] = true
	}
	if names["ctrl"] || names["ik_upper"] || !names["tip"] || !names["lower"] || !names["upper"] {
		t.Fatalf("nodes %v, want lower, upper and tip without ctrl and ik_upper", names)
	}
	if len(out.Skins) != 1 || len(out.Skins[0].Joints) != 3 {
		t.Fatalf("skins %+v, want 3 joints", out.Skins)
	}
	for _, tm := range []float32{0, 0.5, 1} {
		a, b := deformTestPose(t, full, tm), deformTestPose(t, game, tm)
		for _, n := range b.Nodes {
			i := slices.IndexFunc(a.Nodes, func(m gltf.Node) bool { return m.Name == n.Name })
			if i < 0 {
				t.Fatalf("node %q is not in the full export", n.Name)
			}
			for k := range n.WorldMatrix {
				if d := n.WorldMatrix[k] - a.Nodes[i].WorldMatrix[k]; d > 1e-5 || d < -1e-5 {
					t.Fatalf("t=%g %s world %v, want %v", tm, n.Name, n.WorldMatrix, a.Nodes[i].WorldMatrix)
				}
			}
		}
		pa, pb := deformTestSkinned(a), deformTestSkinned(b)
		if len(pa) != len(pb) || len(pa) == 0 {
			t.Fatalf("t=%g: %d and %d skinned vertices", tm, len(pa), len(pb))
		}
		for v := range pa {
			if d := pa[v].Sub(pb[v]).Len(); d > 1e-5 {
				t.Fatalf("t=%g vertex %d moved %g", tm, v, d)
			}
		}
	}
}

func TestExportDeformOnlyNoOpAndUsage(t *testing.T) {
	dir := t.TempDir()
	scenePath := clitest4.WriteSkinnedPBRScene(t, dir)
	plain := filepath.Join(dir, "plain.glb")
	if code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", plain); code != clicore.ExitOK {
		t.Fatalf("export: exit %d\n%s\n%s", code, stdout, stderr)
	}
	data, err := os.ReadFile(plain)
	if err != nil {
		t.Fatal(err)
	}
	if _, rep, err := animconstraints.DeformOnlyGLB(data, animconstraints.DeformOnlyOptions{}); err != nil || len(rep.Removed) != 0 {
		t.Fatalf("the skinned scene has unweighted joints %v (err %v), so it cannot show the no-op", rep.Removed, err)
	}
	game := filepath.Join(dir, "game.glb")
	if code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", game, "-deform-only"); code != clicore.ExitOK {
		t.Fatalf("export -deform-only: exit %d\n%s\n%s", code, stdout, stderr)
	}
	got, err := os.ReadFile(game)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) {
		t.Fatal("-deform-only changed a model whose every bone deforms")
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-keep-bones", "tip", "-o", game}, "-keep-bones needs -deform-only"},
		{[]string{"-deform-only", "-o", filepath.Join(dir, "game.stl")}, "not .stl"},
		{[]string{"-deform-only", "-keep-bones", "no_such_bone", "-o", game}, "no_such_bone"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"export", scenePath}, tc.args...)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: exit %d, stderr %q, want usage error with %q", tc.args, code, stderr, tc.want)
		}
	}
}
