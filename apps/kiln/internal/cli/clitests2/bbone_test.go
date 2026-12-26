package clitests2

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func TestBBoneCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "chain.glb")
	out := filepath.Join(dir, "chain-bbone.glb")
	clitest1.WriteBBoneChainGLB(t, in)

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"bbone", in, "-joints", "Bone", "-segments", "3", "-json", "-o", out}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("bbone exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc cliassetgraph.BboneResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Output != out || doc.BBoneReport == nil || doc.JointsAdded != 4 || doc.ClipsRetargeted != 1 || doc.VerticesReweighted != 8 {
		t.Fatalf("unexpected doc: %s", stdout.String())
	}
	if got := doc.Bones[0].Joints; len(got) != 4 || got[0] != "Bone.bbone.00" || got[3] != "Bone.bbone.03" {
		t.Fatalf("joints %v", got)
	}
	if info, err := os.Stat(out); err != nil || info.Size() == 0 {
		t.Fatalf("output glb missing: %v", err)
	}
}

func TestBBoneCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "chain.glb")
	out := filepath.Join(dir, "out.glb")
	clitest1.WriteBBoneChainGLB(t, in)
	for _, args := range [][]string{
		{"bbone"},
		{"bbone", in, in},
		{"bbone", in, "-o", out},
		{"bbone", in, "-joints", "Nope", "-o", out},
		{"bbone", in, "-joints", "Bone", "-segments", "1", "-o", out},
		{"bbone", in, "-joints", "Bone", "-handle", "free", "-o", out},
		{"bbone", in, "-joints", "Bone", "-o", filepath.Join(dir, "out.gltf")},
		{"bbone", filepath.Join(dir, "chain.obj"), "-joints", "Bone", "-o", out},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("args %v: got exit %d, want ExitUsage; stderr=%s", args, code, stderr.String())
		}
	}
}
