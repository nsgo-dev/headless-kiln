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

func TestClothSimCLIPressureInflatesBall(t *testing.T) {
	dir := t.TempDir()
	ball := filepath.Join(dir, "ball.glb")
	clitest1.WriteClothTestBallGLB(t, ball)
	common := []string{ball, "-pin", "none", "-gravity", "0", "-turbulence", "0", "-stiffness", "0.3", "-frames", "12"}
	doc := clitest1.RunClothSimJSON(t, append(common, "-pressure", "2", "-internal-springs", "-o", filepath.Join(dir, "a.glb"))...)
	p := doc.Stats.Pressure
	if p == nil || !p.Closed || p.FinalVolume < p.RestVolume*1.05 || doc.Stats.InternalSprings == 0 {
		t.Fatalf("want a closed ball inflated with internal springs, got %+v", doc.Stats)
	}
	// -pressure-factor is -pressure-scale under Blender's Python name.
	a := clitest1.RunClothSimJSON(t, append(common, "-pressure", "2", "-pressure-scale", "0.5", "-o", filepath.Join(dir, "b.glb"))...)
	b := clitest1.RunClothSimJSON(t, append(common, "-pressure", "2", "-pressure-factor", "0.5", "-o", filepath.Join(dir, "c.glb"))...)
	if a.Stats.Pressure.FinalVolume != b.Stats.Pressure.FinalVolume {
		t.Fatalf("-pressure-scale and -pressure-factor differ: %v vs %v", a.Stats.Pressure.FinalVolume, b.Stats.Pressure.FinalVolume)
	}
}

func TestClothSimCLIWithoutPressureFlagsIsUnchanged(t *testing.T) {
	dir := t.TempDir()
	// The output stem names the mesh node, so both runs write cloth.glb.
	plain, zero := filepath.Join(dir, "a", "cloth.glb"), filepath.Join(dir, "b", "cloth.glb")
	base := []string{"-preset", "flag", "-res", "6,4", "-frames", "6", "-wind", "3,0,0.5"}
	doc := clitest1.RunClothSimJSON(t, append(base, "-o", plain)...)
	if doc.Stats.Pressure != nil || doc.Stats.InternalSprings != 0 {
		t.Fatalf("plain clothsim reports pressure: %+v", doc.Stats)
	}
	clitest1.RunClothSimJSON(t, append(base, "-pressure", "4", "-pressure-scale", "0", "-shrink-min", "0", "-o", zero)...)
	a, _ := os.ReadFile(plain)
	b, _ := os.ReadFile(zero)
	if len(a) == 0 || !bytes.Equal(a, b) {
		t.Fatal("zero pressure scale changed the cloth")
	}
}

func TestClothSimCLIPressureUsageErrors(t *testing.T) {
	dir := t.TempDir()
	ball := filepath.Join(dir, "ball.glb")
	clitest1.WriteClothTestBallGLB(t, ball)
	out := filepath.Join(dir, "out.glb")
	for _, args := range [][]string{
		{ball, "-pressure-scale", "1", "-pressure-factor", "1"},
		{ball, "-pressure-scale", "-1"},
		{ball, "-target-volume", "-0.1"},
		{"-pressure-vgroup", "color:r"},
		{ball, "-pressure-vgroup", "color:q"},
		{ball, "-pressure-vgroup", "group:top"},
		{ball, "-internal-spring-max-length", "0.2"},
		{ball, "-internal-springs", "-internal-spring-max-diversion", "90"},
		{ball, "-internal-springs", "-internal-spring-max-length", "-1"},
		{ball, "-shrink-min", "1"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append(append([]string{"clothsim"}, args...), "-o", out), strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("args %v: exit %d, want ExitUsage; %s", args, code, stderr.String())
		}
	}
}
