package clitests3

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

func TestClipAmbientActions(t *testing.T) {
	dir := clitest3.ClipRig(t)
	cases := []struct {
		op     string
		args   []string
		events []string
	}{
		{"sit", nil, nil},
		{"wave", nil, []string{"wave_peak"}},
		{"wave", []string{"-side", "left", "-name", "wave_left"}, []string{"wave_peak"}},
		{"cheer", nil, []string{"cheer_peak"}},
		{"talk", nil, nil},
		{"sleep", nil, nil},
		{"patrol_look", nil, nil},
		{"guard_salute", nil, []string{"salute_hold"}},
		{"guard_salute", []string{"-side", "left", "-name", "salute_left"}, []string{"salute_hold"}},
		{"pickup_ground", nil, []string{"pickup_grab"}},
		{"pickup_ground", []string{"-side", "left", "-name", "pickup_left"}, []string{"pickup_grab"}},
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

func TestClipAmbientFlags(t *testing.T) {
	dir := clitest3.ClipRig(t)
	rig := filepath.Join(dir, "rig.glb")
	for _, tc := range []struct {
		args []string
		code int
		msg  string
	}{
		{[]string{"sit", "-side", "left", rig}, clicore.ExitUsage, "does not take -side"},
		{[]string{"cheer", "-side", "right", rig}, clicore.ExitUsage, "does not take -side"},
		{[]string{"sleep", "-in-place", rig}, clicore.ExitUsage, "does not take -in-place"},
		{[]string{"patrol_look", "-distance", "1", rig}, clicore.ExitUsage, "does not take -distance"},
		{[]string{"wave", "-side", "up", rig}, clicore.ExitUsage, "-side must be left or right"},
		{[]string{"pickup_ground", "-side", "both", rig}, clicore.ExitUsage, "-side must be left or right"},
	} {
		code, st, stderr := clitest1.RunCapture(t, append([]string{"clip"}, tc.args...)...)
		if code != tc.code || !strings.Contains(st+stderr, tc.msg) {
			t.Errorf("clip %v: exit %d\n%s%s\nwant exit %d mentioning %q", tc.args, code, st, stderr, tc.code, tc.msg)
		}
	}
}
