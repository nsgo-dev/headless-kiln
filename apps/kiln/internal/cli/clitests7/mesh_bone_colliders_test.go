package clitests7

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

// TestMeshBoneColliders rigs the plain humanoid and fits a capsule per bone with kiln mesh -collision bones: each is a child of its joint named <bone>-capsulecolonly, NSGo Game's loader reads back the colliders kiln fitted, together they cover the body, the file is the same at every run, and a model without a skin or a shape bones cannot fit is refused.
func TestMeshBoneColliders(t *testing.T) {
	dir := t.TempDir()
	rigged, rr := clitest4.RigModel(t, dir, clitest2.RigHuman)
	var outs [][]byte
	var mr climesh.MeshResult
	for run := range 2 {
		out := filepath.Join(dir, []string{"hit.glb", "again.glb"}[run])
		code, stdout, stderr := clitest1.RunCapture(t, "mesh", rigged, "-collision", "bones", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("kiln mesh -collision bones: exit %d, stdout=%s stderr=%s", code, stdout, stderr)
		}
		clitest1.DecodeOne(t, stdout, &mr)
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		outs = append(outs, data)
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Error("two runs wrote different files")
	}
	c := mr.Collision
	if c == nil || c.Mode != "bones" || len(c.Colliders) != len(rr.Bones) {
		t.Fatalf("collision %+v, want one collider per each of the %d bones", c, len(rr.Bones))
	}
	if c.Coverage < 0.95 {
		t.Errorf("the bone colliders cover %.3f of the body, want at least 0.95", c.Coverage)
	}

	doc := clitest2.LoadGLBDoc(t, filepath.Join(dir, "hit.glb"))
	children := 0
	for _, n := range doc.Nodes {
		bone, ok := strings.CutSuffix(n.Name, "-capsulecolonly")
		if !ok {
			continue
		}
		if n.Parent < 0 || doc.Nodes[n.Parent].Name != bone {
			t.Errorf("collider %q is not a child of the joint %q", n.Name, bone)
		}
		children++
	}
	if children != len(c.Colliders) {
		t.Errorf("%d collider nodes, want %d", children, len(c.Colliders))
	}

	// kiln check measures the colliders the loader builds from the file, which must be the ones fitted.
	code, stdout, stderr := clitest1.RunCapture(t, "check", filepath.Join(dir, "hit.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln check: exit %d, stdout=%s stderr=%s", code, stdout, stderr)
	}
	var cr struct {
		Collision *clicore.CollisionReport `json:"collision"`
	}
	clitest1.DecodeOne(t, stdout, &cr)
	if cr.Collision == nil || len(cr.Collision.Colliders) != len(c.Colliders) || cr.Collision.Coverage != c.Coverage {
		t.Errorf("kiln check reads %+v, want the %d fitted colliders covering %.4f", cr.Collision, len(c.Colliders), c.Coverage)
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{clitest2.RigHuman, "-collision", "bones", "-o", filepath.Join(dir, "x.glb")}, "needs a skinned model"},
		{[]string{rigged, "-collision", "bones:sphere", "-o", filepath.Join(dir, "x.glb")}, "capsule or box"},
	} {
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"mesh"}, tc.args...)...)
		if code != clicore.ExitUsage || !strings.Contains(stdout+stderr, tc.want) {
			t.Errorf("%v: exit %d, stdout=%s stderr=%s; want a usage error mentioning %q", tc.args, code, stdout, stderr, tc.want)
		}
	}
}
