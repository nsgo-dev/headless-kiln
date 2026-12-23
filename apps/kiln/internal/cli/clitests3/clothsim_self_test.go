package clitests3

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
)

func TestClothSimCLISelfCollision(t *testing.T) {
	dir := t.TempDir()
	base := []string{"-preset", "curtain", "-size", "1,1.4", "-resolution", "12,16", "-pin", "none", "-floor-y", "0", "-turbulence", "0", "-frames", "24"}
	offPath := filepath.Join(dir, "off.glb")
	off := clitest1.RunClothSimJSON(t, append(base, "-o", offPath)...)
	if off.Stats.SelfCollision != nil {
		t.Fatalf("self collision reported while off: %+v", off.Stats.SelfCollision)
	}
	// The output name is the mesh name, so both runs write c.glb.
	if err := os.Mkdir(filepath.Join(dir, "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	onA, onB := filepath.Join(dir, "c.glb"), filepath.Join(dir, "b", "c.glb")
	flags := []string{"-self-collision", "-self-distance", "0.02", "-self-friction", "10", "-self-impulse-clamp", "4"}
	doc := clitest1.RunClothSimJSON(t, append(append(base, flags...), "-o", onA)...)
	clitest1.RunClothSimJSON(t, append(append(base, flags...), "-o", onB)...)
	st := doc.Stats.SelfCollision
	if st == nil || st.Distance != 0.02 || st.Friction != 10 || st.ImpulseClamp != 4 || st.VertexFaceContacts+st.EdgeEdgeContacts == 0 {
		t.Fatalf("self collision stats = %+v", st)
	}
	a, _ := os.ReadFile(onA)
	b, _ := os.ReadFile(onB)
	o, _ := os.ReadFile(offPath)
	if !bytes.Equal(a, b) {
		t.Fatal("self-collision runs differ")
	}
	if bytes.Equal(a, o) {
		t.Fatal("self collision changed nothing")
	}
}

func TestClothSimCLISelfCollisionUsageErrors(t *testing.T) {
	out := filepath.Join(t.TempDir(), "c.glb")
	for _, args := range [][]string{
		{"-self-distance", "0.02"},
		{"-self-friction", "3"},
		{"-self-impulse-clamp", "1"},
		{"-self-vgroup", "color:r"},
		{"-self-collision", "-self-distance", "0"},
		{"-self-collision", "-self-distance", "2"},
		{"-self-collision", "-self-friction", "-1"},
		{"-self-collision", "-self-friction", "81"},
		{"-self-collision", "-self-impulse-clamp", "-1"},
		{"-self-collision", "-self-vgroup", "color:r"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append(append([]string{"clothsim"}, args...), "-o", out), strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("args %v: exit %d, want ExitUsage; %s", args, code, stderr.String())
		}
	}
	ball := filepath.Join(t.TempDir(), "ball.glb")
	clitest1.WriteClothTestBallGLB(t, ball)
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"clothsim", ball, "-self-collision", "-self-vgroup", "group:x", "-o", out}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
		t.Errorf("group vgroup: exit %d, want ExitUsage; %s", code, stderr.String())
	}
}
