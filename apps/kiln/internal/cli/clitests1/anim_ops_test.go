package clitests1

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// writeLoopGLB writes a rig with the clips idle, walk and drift, whose end is gap metres from its start.
func writeLoopGLB(t *testing.T, path string, gap float32) {
	t.Helper()
	ablnWriteTestGLB(t, path)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err = scenecore6.AppendGLBAnimations(raw, []scenecore4.GLBNodeAnimation{{Name: "drift", Times: []float32{0, 0.5, 1}, Channels: []scenecore2.GLBNodeChannel{{Node: 0, Path: "translation", Values: []float32{0, 0, 0, 0.5, 0, 0, gap, 0, 0}}}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
}

func clipNamesOf(t *testing.T, path string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, a := range doc.Animations {
		names = append(names, a.Name)
	}
	return names
}

// TestLoopVerdictShared holds animstat -require-loop and animaudit -check-loop to one verdict on a clip whose seam is within or past their tolerance, by default and with -loop-pos-tol.
func TestLoopVerdictShared(t *testing.T) {
	for _, tc := range []struct {
		gap   float32
		tol   []string
		loops bool
	}{
		{0.0005, nil, true}, {0.005, nil, false}, {0.005, []string{"-loop-pos-tol", "0.01"}, true},
	} {
		path := filepath.Join(t.TempDir(), "rig.glb")
		writeLoopGLB(t, path, tc.gap)
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"animstat", path, "-clip", "2", "-require-loop"}, tc.tol...)...)
		if (code == clicore.ExitOK) != tc.loops {
			t.Errorf("animstat, gap %g, %v: exit %d, want a loop to be %t\n%s%s", tc.gap, tc.tol, code, tc.loops, stdout, stderr)
		}
		_, stdout, stderr = clitest1.RunCapture(t, append([]string{"animaudit", path, "-clip", "2", "-check-loop", "-json"}, tc.tol...)...)
		if !strings.Contains(stdout, `"drift"`) {
			t.Fatalf("animaudit: %s%s", stdout, stderr)
		}
		if seam := strings.Contains(stdout, `"loop_seam_error"`); seam == tc.loops {
			t.Errorf("animaudit, gap %g, %v: seam reported %t, want a loop to be %t\n%s", tc.gap, tc.tol, seam, tc.loops, stdout)
		}
	}
	if code, _, stderr := clitest1.RunCapture(t, "animaudit", "x.glb", "-loop-pos-tol", "0.01"); code != clicore.ExitUsage || !strings.Contains(stderr, "-check-loop") {
		t.Errorf("animaudit -loop-pos-tol without -check-loop: exit %d, %s", code, stderr)
	}
}

// TestClipIndexSelectors runs the commands that take one clip or a list of clips with 0-based indexes in place of names.
func TestClipIndexSelectors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rig.glb")
	out := filepath.Join(filepath.Dir(path), "out.glb")
	writeLoopGLB(t, path, 0)
	for _, tc := range []struct {
		args []string
		want []string // the clips of -o
	}{
		{[]string{"animsmooth", path, "-clip", "0"}, []string{"idle", "walk", "drift"}},
		{[]string{"animsmooth", path, "-clip", "2"}, []string{"idle", "walk", "drift"}},
		{[]string{"animshift", path, "-clip", "2", "-tx", "0.1"}, []string{"idle", "walk", "drift"}},
		{[]string{"animscale", path, "-clip", "2", "-pos-scale", "2"}, []string{"idle", "walk", "drift"}},
		{[]string{"animreverse", path, "-clip", "2", "-append"}, []string{"idle", "walk", "drift", "drift_reverse"}},
		{[]string{"animspeed", path, "-clip", "2", "-speed", "2", "-append"}, []string{"idle", "walk", "drift", "drift_retimed"}},
		{[]string{"animconcat", path, "-clips", "0,2", "-name", "both"}, []string{"idle", "walk", "drift", "both"}},
		{[]string{"animblend", path, "-clip-a", "0", "-clip-b", "2", "-weight", "0.5", "-name", "both"}, []string{"idle", "walk", "drift", "both"}},
		{[]string{"animstrip", path, "-keep-clips", "0,drift"}, []string{"idle", "drift"}},
		{[]string{"animstrip", path, "-drop-clips", "1"}, []string{"idle", "drift"}},
	} {
		if code, stdout, stderr := clitest1.RunCapture(t, append(tc.args, "-o", out)...); code != clicore.ExitOK {
			t.Errorf("kiln %v: exit %d %s%s", tc.args, code, stdout, stderr)
			continue
		}
		if got := clipNamesOf(t, out); !slices.Equal(got, tc.want) {
			t.Errorf("kiln %v: clips %q, want %q", tc.args, got, tc.want)
		}
	}
	for _, args := range [][]string{{"animsmooth", path, "-clip", "3"}, {"animstrip", path, "-drop-clips", "drift,nope"}, {"animstrip", path, "-keep-clips", "7"}} {
		if code, _, stderr := clitest1.RunCapture(t, append(args, "-o", out)...); code == clicore.ExitOK || !strings.Contains(stderr, "drift") {
			t.Errorf("kiln %v: exit %d, %q; want a failure listing the clips", args, code, stderr)
		}
	}
}
