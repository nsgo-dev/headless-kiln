package clitests3

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

func TestClipCombatActions(t *testing.T) {
	dir := clitest3.ClipRig(t)
	cases := []struct {
		op     string
		args   []string
		events []string
	}{
		{"crouch", nil, nil},
		{"dodge", nil, []string{"iframe_start", "iframe_end"}},
		{"dodge", []string{"-side", "left", "-in-place", "-name", "dodge_left_ip"}, []string{"iframe_start", "iframe_end"}},
		{"block", nil, []string{"block_start", "block_end"}},
		{"block", []string{"-side", "left", "-name", "block_left"}, []string{"block_start", "block_end"}},
		{"strafe_l", nil, []string{"footstep_l", "footstep_r"}},
		{"strafe_r", []string{"-in-place"}, []string{"footstep_l", "footstep_r"}},
		{"death", nil, []string{"fall_impact"}},
		{"interact", nil, []string{"interact"}},
		{"climb", nil, []string{"hand_l", "hand_r"}},
		{"hit", []string{"-dir", "left", "-name", "hit_left"}, []string{"footstep", "footstep"}},
		{"stagger", nil, []string{"footstep", "footstep", "footstep"}},
		{"stagger", []string{"-dir", "right", "-in-place", "-name", "stagger_right_ip"}, []string{"footstep", "footstep"}},
		{"knockdown", nil, []string{"footstep", "fall_impact"}},
		{"getup", []string{"-dir", "back", "-name", "getup_face"}, []string{"footstep", "footstep"}},
		{"stun", nil, nil},
	}
	for _, tc := range cases {
		args := append([]string{tc.op}, tc.args...)
		r := clitest3.ClipRun(t, dir, args...)
		if r.Gait == nil {
			t.Fatalf("%s: missing gait report", tc.op)
		}
		if r.Gait.Frames < 4 || r.Gait.PlantError > 1e-5 {
			t.Errorf("%s report = %+v, want >= 4 frames and plantError <= 1e-5", tc.op, r.Gait)
		}
		got := clitest1.ClipEvents(t, dir, r.Clip)
		if len(got) != len(tc.events) || len(r.Gait.Events) != len(tc.events) {
			t.Fatalf("%s (%s): events = %+v (report %+v), want %v", tc.op, r.Clip, got, r.Gait.Events, tc.events)
		}
		for i, want := range tc.events {
			if got[i].Name != want || r.Gait.Events[i].Name != want {
				t.Errorf("%s (%s): event %d = %q / %q, want %q", tc.op, r.Clip, i, got[i].Name, r.Gait.Events[i].Name, want)
			}
		}
	}
}

func TestClipCombatFlags(t *testing.T) {
	dir := clitest3.ClipRig(t)
	rig := filepath.Join(dir, "rig.glb")
	for _, tc := range []struct {
		args []string
		code int
		msg  string
	}{
		{[]string{"crouch", "-side", "left", rig}, clicore.ExitUsage, "does not take -side"},
		{[]string{"death", "-in-place", rig}, clicore.ExitUsage, "does not take -in-place"},
		{[]string{"climb", "-distance", "1", rig}, clicore.ExitUsage, "does not take -distance"},
		{[]string{"block", "-side", "center", rig}, clicore.ExitUsage, "-side must be left or right"},
		{[]string{"knockdown", "-dir", "up", rig}, clicore.ExitUsage, "-dir must be front, back, left or right"},
		{[]string{"getup", "-in-place", rig}, clicore.ExitUsage, "does not take -in-place"},
		{[]string{"attack", "-dir", "back", rig}, clicore.ExitUsage, "does not take -dir"},
	} {
		code, st, stderr := clitest1.RunCapture(t, append([]string{"clip"}, tc.args...)...)
		if code != tc.code || !strings.Contains(st+stderr, tc.msg) {
			t.Errorf("clip %v: exit %d\n%s%s\nwant exit %d mentioning %q", tc.args, code, st, stderr, tc.code, tc.msg)
		}
	}
}
