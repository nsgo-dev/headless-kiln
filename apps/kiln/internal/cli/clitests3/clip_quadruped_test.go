package clitests3

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestClipQuadruped rigs autorig's test dog with the quadruped template and generates its trot, a gait picked by speed and its idle with kiln clip quadruped: the roles are guessed from the template's bone names, the paws stay planted, each paw marks a footstep a cycle into the written clip, and a bad gait or auto without a speed is a usage error.
func TestClipQuadruped(t *testing.T) {
	dir := t.TempDir()
	rig, _ := clitest4.RigModel(t, dir, filepath.Join("..", "character", "autorig", "testdata", "dog.obj"), "-template", "quadruped")
	run := func(args ...string) clispatial.ClipResult {
		t.Helper()
		code, st, stderr := clitest1.RunCapture(t, append(append([]string{"clip", "quadruped"}, args...), "-o", rig, "-json", rig)...)
		var r clispatial.ClipResult
		clitest1.DecodeOne(t, st, &r)
		if code != clicore.ExitOK {
			t.Fatalf("clip quadruped %v: exit %d %s\n%s", args, code, r.Error, stderr)
		}
		return r
	}
	r := run("-gait", "trot", "-cycles", "2", "-in-place")
	q := r.Quadruped
	if q == nil || r.Clip != "trot" || q.Gait != "trot" || !q.InPlace || q.PlantError > 1e-4 || q.Clearance <= 0 || len(q.Tail) != 3 || len(q.Events) != 8 {
		t.Fatalf("trot report = %+v, want a planted, clearing two-cycle trot in place with a three-bone tail and 8 footsteps", q)
	}
	r = run("-gait", "auto", "-travel-speed", "0.3")
	if q := r.Quadruped; q == nil || r.Clip != "walk" || q.Gait != "walk" || q.Speed != 0.3 {
		t.Fatalf("auto at 0.3 m/s = %+v named %q, want a walk at 0.3 m/s", q, r.Clip)
	}
	r = run("-gait", "idle", "-duration", "2")
	if q := r.Quadruped; q == nil || r.Clip != "idle" || q.Duration != 2 || len(q.Events) != 0 {
		t.Fatalf("idle report = %+v", q)
	}
	data, err := os.ReadFile(rig)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for ai, a := range doc.Animations {
		names = append(names, a.Name)
		if a.Name == "trot" {
			c, err := anim3d.ClipFromGLTF(doc, ai)
			if err != nil {
				t.Fatal(err)
			}
			var feet []string
			for _, e := range c.Events {
				feet = append(feet, e.Payload)
			}
			slices.Sort(feet)
			feet = slices.Compact(feet)
			if !slices.Equal(feet, slices.Sorted(slices.Values(animclipedit.QuadrupedFeet[:]))) {
				t.Errorf("trot events name feet %v, want all four", feet)
			}
		}
	}
	if !slices.Contains(names, "trot") || !slices.Contains(names, "walk") || !slices.Contains(names, "idle") {
		t.Errorf("clips = %v, want trot, walk and idle", names)
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-gait", "pace"}, "-gait must be"},
		{[]string{"-gait", "auto"}, "needs one"},
		{[]string{"-arm-swing", "10"}, "does not take -arm-swing"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append(append([]string{"clip", "quadruped"}, c.args...), rig)...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, c.want) {
			t.Errorf("clip quadruped %v: exit %d, stderr %q, want usage error %q", c.args, code, stderr, c.want)
		}
	}
}
