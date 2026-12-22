package clitests3

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

func TestClipLayerCombineInfluence(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "run")
	clitest3.ClipRun(t, dir, "hit")

	rep := clitest3.ClipRun(t, dir, "layer", "-clip", "run", "-overlay", "hit", "-mode", "combine", "-mask", "upper_body", "-influence", "0:0;0.2:1;0.6:1;0.8:0", "-name", "run_hit_combine")
	if rep.NLA == nil || rep.NLA.Mode != animcore.NLAModeCombine || rep.NLA.AddRef != animcore.NLAAddRefRest {
		t.Fatalf("combine should default to the rest reference: %+v", rep.NLA)
	}
	if len(rep.NLA.Influence) != 4 || rep.NLA.Weight != 1 {
		t.Fatalf("report should carry the influence keys and their peak: %+v", rep.NLA)
	}

	repSub := clitest3.ClipRun(t, dir, "layer", "-clip", "run", "-overlay", "hit", "-mode", "subtract", "-add-ref", "rest", "-weight", "0.5", "-name", "run_hit_sub")
	if repSub.NLA.Mode != animcore.NLAModeSubtract || repSub.NLA.AddRef != animcore.NLAAddRefRest {
		t.Fatalf("unexpected subtract report: %+v", repSub.NLA)
	}

	rig := filepath.Join(dir, "rig.glb")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"clip", "layer", "-clip", "run", "-overlay", "hit", "-influence", "0:1", "-weight", "0.5", rig}, "-influence replaces -weight"},
		{[]string{"clip", "layer", "-clip", "run", "-overlay", "hit", "-influence", "0:1", "-ease-in", "0.1", rig}, "-influence replaces -ease-in"},
		{[]string{"clip", "layer", "-clip", "run", "-overlay", "hit", "-influence", "0:2", rig}, "[0, 1]"},
		{[]string{"clip", "layer", "-clip", "run", "-overlay", "hit", "-mode", "overlay", rig}, "combine"},
		{[]string{"clip", "mix", "-clip", "run", "-overlay", "hit", rig}, "clip mix was merged into clip layer"},
	} {
		code, _, stderr := clitest1.RunCapture(t, tc.args...)
		if code != clicore.ExitUsage || !strings.Contains(stderr, tc.want) {
			t.Errorf("%v: exit %d, stderr %q, want usage error with %q", tc.args, code, stderr, tc.want)
		}
	}
}
