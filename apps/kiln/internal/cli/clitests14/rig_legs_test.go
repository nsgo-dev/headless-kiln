package clitests14

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/character/autorig"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneautorig"
)

// catSculpt is a plain cat on four shape: leg legs.
const catSculpt = `version: 1
name: cat
mirror: x
resolution: 96
smoothness: .01
primitives:
- {name: trunk, shape: capsule, mirror: false, a: [0,.19,-.10], b: [0,.19,.09], radius: .05}
- {name: neck, shape: capsule, mirror: false, a: [0,.20,.10], b: [0,.27,.17], radius: .032}
- {name: head, shape: ellipsoid, mirror: false, pos: [0,.285,.20], radii: [.04,.04,.05]}
- {name: tail, shape: capsule, mirror: false, a: [0,.21,-.14], b: [0,.12,-.28], radius: .013}
- {name: foreleg, shape: leg, style: cat, a: [.02,.18,.111], b: [.02,0,.116]}
- {name: hindleg, shape: leg, style: cat, a: [.021,.20,-.137], b: [.021,0,-.107]}
`

// TestRigSculptedLegs rigs a cat on sculpted legs: the joints come from the legs themselves, the elbow behind the line from the shoulder to the wrist, unless the caller places one.
func TestRigSculptedLegs(t *testing.T) {
	dir := t.TempDir()
	src, model := filepath.Join(dir, "cat.sculpt.yaml"), filepath.Join(dir, "cat.glb")
	if err := os.WriteFile(src, []byte(catSculpt), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "sculpt", src, "-o", model); code != clicore.ExitOK {
		t.Fatalf("kiln sculpt: exit %d\n%s%s", code, stdout, stderr)
	}
	rigged := func(args ...string) map[string]sceneautorig.AutoRigLandmark {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"rig", model, "-template", "quadruped", "-o", filepath.Join(dir, "rigged.glb"), "-json"}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln rig: exit %d\n%s%s", code, stdout, stderr)
		}
		var rep sceneautorig.AutoRigReport
		if err := json.Unmarshal([]byte(stdout), &rep); err != nil {
			t.Fatal(err)
		}
		out := map[string]sceneautorig.AutoRigLandmark{}
		for _, l := range rep.Landmarks {
			out[l.Name] = l
		}
		return out
	}
	near := func(l sceneautorig.AutoRigLandmark, want [3]float64) {
		t.Helper()
		if math.Hypot(math.Hypot(l.Pos[0]-want[0], l.Pos[1]-want[1]), l.Pos[2]-want[2]) > .004 {
			t.Errorf("%s is at %v, want %v", l.Name, l.Pos, want)
		}
	}
	at := rigged()
	near(at["elbow.L"], [3]float64{.02, .1275, .088})
	near(at["elbow.R"], [3]float64{-.02, .1275, .088})
	near(at["knee.L"], [3]float64{.021, .0975, -.0967})
	near(at["hock.R"], [3]float64{-.021, .0638, -.1481})
	if at["pelvis"].Source != autorig.Detected {
		t.Errorf("the pelvis is %s, want detected", at["pelvis"].Source)
	}
	near(rigged("-landmark", "elbow.L=.02,.11,.09")["elbow.L"], [3]float64{.02, .11, .09})
}
