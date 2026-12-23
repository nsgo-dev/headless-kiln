package clitests3

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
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
	base := []string{"-preset", "flag", "-resolution", "6,4", "-frames", "6", "-wind", "3,0,0.5"}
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

// TestClothSimPressureFollowsBlender runs the cases testdata/gen/cloth_pressure_blender.py records in Blender 5.2 on the same ball and checks that each pressure and internal spring setting changes the ball the way it does in Blender. Blender's cloth solver is not kiln's, so each effect is compared by its direction, and an effect Blender shows to be negligible, such as a fluid as light as air, must stay small.
func TestClothSimPressureFollowsBlender(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("clitests3", "testdata", "cloth_pressure_blender.json"))
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Runs map[string]struct {
			RestVolume  float64 `json:"restVolume"`
			FinalVolume float64 `json:"finalVolume"`
			FinalHeight float64 `json:"finalHeight"`
		} `json:"runs"`
	}
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	ball := filepath.Join(dir, "ball.glb")
	clitest1.WriteClothTestBallGLB(t, ball)
	base := []string{ball, "-pin", "none", "-turbulence", "0", "-stiffness", "0.3"}
	float := append(append([]string(nil), base...), "-gravity", "0", "-frames", "20")
	drop := append(append([]string(nil), base...), "-floor-y", "-0.4", "-frames", "40")
	probe := clitest1.RunClothSimJSON(t, append(append([]string(nil), float...), "-pressure", "0", "-o", filepath.Join(dir, "probe.glb"))...)
	rest := probe.Stats.Pressure.RestVolume
	n := 0
	run := func(common []string, args ...string) (volume, height float64, springs int) {
		n++
		doc := clitest1.RunClothSimJSON(t, append(append(append([]string(nil), common...), args...), "-o", filepath.Join(dir, fmt.Sprintf("r%d", n), "cloth.glb"))...)
		s := doc.Stats
		if s.Pressure != nil {
			volume = s.Pressure.FinalVolume / s.Pressure.RestVolume
		}
		return volume, s.BoundsMax[1] - s.BoundsMin[1], s.InternalSprings
	}
	type metric int
	const (
		volume metric = iota
		height
	)
	for _, c := range []struct {
		name           string
		blenderA       string
		blenderB       string
		m              metric
		common, kA, kB []string
	}{
		{"uniform pressure inflates", "float_uniform2", "float_plain", volume, float, []string{"-pressure", "2"}, []string{"-pressure-scale", "0"}},
		{"a larger target volume inflates", "float_target_1.25", "float_plain", volume, float, []string{"-pressure-scale", "5", "-target-volume", fmt.Sprint(rest * 1.25)}, []string{"-pressure-scale", "0"}},
		{"a smaller target volume deflates", "float_target_0.8", "float_plain", volume, float, []string{"-pressure-scale", "5", "-target-volume", fmt.Sprint(rest * 0.8)}, []string{"-pressure-scale", "0"}},
		{"pressure holds a dropped ball up", "drop_uniform1_scale20", "drop_scale0", volume, drop, []string{"-pressure", "1", "-pressure-scale", "20"}, []string{"-pressure-scale", "0"}},
		{"water inside flattens the ball", "drop_fluid_1", "drop_pressure_q20", height, drop, []string{"-fluid-density", "1"}, []string{"-pressure", "0"}},
		{"a fluid as light as air changes nothing", "drop_fluid_0.001", "drop_pressure", height, drop, []string{"-fluid-density", "0.001"}, []string{"-pressure", "0"}},
		{"internal springs resist collapse", "drop_internal", "drop_plain", height, drop, []string{"-internal-springs"}, nil},
		{"too short internal springs change nothing", "drop_internal_short", "drop_plain", height, drop, []string{"-internal-springs", "-internal-spring-max-length", "0.01"}, nil},
	} {
		ga, gb := golden.Runs[c.blenderA], golden.Runs[c.blenderB]
		if ga.RestVolume == 0 || gb.RestVolume == 0 {
			t.Fatalf("%s: golden runs %s and %s missing", c.name, c.blenderA, c.blenderB)
		}
		va, ha, _ := run(c.common, c.kA...)
		vb, hb, _ := run(c.common, c.kB...)
		blender := ga.FinalHeight/gb.FinalHeight - 1
		kiln := ha/hb - 1
		if c.m == volume {
			blender = (ga.FinalVolume/ga.RestVolume)/(gb.FinalVolume/gb.RestVolume) - 1
			kiln = va/vb - 1
		}
		switch {
		case math.Abs(blender) < 0.01:
			if math.Abs(kiln) > 0.02 {
				t.Errorf("%s: kiln changes it by %+.3f, Blender by only %+.3f", c.name, kiln, blender)
			}
		case kiln*blender <= 0 || math.Abs(kiln) < 0.01:
			t.Errorf("%s: kiln changes it by %+.3f, Blender by %+.3f", c.name, kiln, blender)
		}
		t.Logf("%s: kiln %+.3f, Blender %+.3f", c.name, kiln, blender)
	}
}
