package clitests5

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func TestHelperBoneCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "chain.glb")
	out := filepath.Join(dir, "chain-helper.glb")
	clitest1.WriteBBoneChainGLB(t, in)

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"helperbone", in, "-joints", "Child", "-push", "0.05", "-json", "-o", out}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("helperbone exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc climatops.HelperboneResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Output != out || doc.HelperBonesReport == nil || doc.JointsAdded != 1 || doc.ClipsRetargeted != 1 || doc.VerticesReweighted == 0 {
		t.Fatalf("unexpected doc: %s", stdout.String())
	}
	if b := doc.Bones[0]; b.Helper != "Child.helper" || b.Parent != "Bone" {
		t.Fatalf("bone report %+v", b)
	}
	if info, err := os.Stat(out); err != nil || info.Size() == 0 {
		t.Fatalf("output glb missing: %v", err)
	}
}

func TestHelperBoneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "chain.glb")
	out := filepath.Join(dir, "out.glb")
	clitest1.WriteBBoneChainGLB(t, in)
	for _, args := range [][]string{
		{"helperbone"},
		{"helperbone", in, in},
		{"helperbone", in, "-o", out},
		{"helperbone", in, "-joints", "Nope", "-o", out},
		{"helperbone", in, "-joints", "Root", "-o", out},
		{"helperbone", in, "-joints", "Child", "-ratio", "2", "-o", out},
		{"helperbone", in, "-joints", "Child", "-o", filepath.Join(dir, "out.gltf")},
		{"helperbone", filepath.Join(dir, "chain.obj"), "-joints", "Child", "-o", out},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("args %v: got exit %d, want ExitUsage; stderr=%s", args, code, stderr.String())
		}
	}
}
