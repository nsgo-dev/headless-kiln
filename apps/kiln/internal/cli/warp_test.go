package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

func runWarp(t *testing.T, args ...string) warpResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"warp"}, append(args, "-json")...), nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("warp %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var res warpResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	return res
}

func TestWarpCLI(t *testing.T) {
	dir := t.TempDir()
	in := hookFixture(t, dir)
	read := func(p string) []byte {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	// A no-op warp writes the same bytes whether strength is 0 or every vertex is outside the radius.
	zero, far := filepath.Join(dir, "zero.glb"), filepath.Join(dir, "far.glb")
	runWarp(t, in, "-from", "0,0,0", "-to", "0,1,0", "-strength", "0", "-o", zero)
	runWarp(t, in, "-from", "9,0,0", "-to", "9,1,0", "-falloff", "smooth", "-radius", "1", "-o", far)
	if !bytes.Equal(read(zero), read(far)) {
		t.Fatal("strength 0 and an out-of-range warp wrote different files")
	}

	a, b := filepath.Join(dir, "a.glb"), filepath.Join(dir, "b.glb")
	res := runWarp(t, in, "-from", "Empty", "-to", "1,0.5,0", "-falloff", "smooth", "-radius", "1", "-o", a)
	runWarp(t, in, "-from", "Empty", "-to", "1,0.5,0", "-falloff", "smooth", "-radius", "1", "-o", b)
	if !bytes.Equal(read(a), read(b)) {
		t.Fatal("two identical warps wrote different files")
	}
	if res.Moved == 0 || res.Moved == res.Vertices || math.Abs(res.MaxDisplacement-0.5) > 1e-6 {
		t.Fatalf("report %+v, want the vertices near +x lifted up to 0.5 m", res.WarpReport)
	}
	rest := sdefSphere(1, 8, 12, sdefIdentity)
	got := sdefLoadParts(t, a)[0].Parts[0].Mesh
	for v, p := range got.Positions {
		d := sdefDist(rest.Positions[v], math3d.Vec3{X: 1})
		want := 0.5 * scene.HookFalloffWeight(scene.HookFalloffSmooth, d, 1)
		if lift := float64(p.Y - rest.Positions[v].Y); math.Abs(lift-want) > 1e-5 {
			t.Fatalf("vertex %d at %.3f m lifted %v, want %v", v, d, lift, want)
		}
	}
}

func TestWarpCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := hookFixture(t, dir)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{in, "-to", "0,1,0"}, "-from and -to"},
		{[]string{"-from", "0,0,0", "-to", "0,1,0"}, "one model"},
		{[]string{in, "-from", "0,0", "-to", "0,1,0"}, "-from"},
		{[]string{in, "-from", "0,0,0", "-to", "0,1,0", "-falloff", "wobbly"}, "falloff"},
		{[]string{in, "-from", "0,0,0", "-to", "0,1,0", "-falloff", "linear"}, "radius > 0"},
		{[]string{in, "-from", "0,0,0", "-to", "0,1,0", "-mode", "bend"}, "mode"},
		{[]string{in, "-from", "0,0,0", "-to", "0,1,0", "-scale", "1,0,1"}, "scale"},
		{[]string{in, "-from", "0,0,0", "-to", "0,1,0", "-rotate", "1,2"}, "-rotate"},
		{[]string{in, "-from", "0,0,0", "-to", "0,1,0", "-group", "bone:x"}, "-group"},
		{[]string{in, "-from", "0,0,0", "-to", "0,1,0", "-group", "group:tip"}, "-groups"},
		{[]string{in, "-from", "0,0,0", "-to", "0,1,0", "-o", "x.obj"}, ".glb"},
	} {
		var stdout, stderr bytes.Buffer
		code := Run(append([]string{"warp"}, tc.args...), nil, &stdout, &stderr)
		if code != ExitUsage || !strings.Contains(stderr.String(), tc.want) {
			t.Fatalf("warp %v: exit %d stderr %q, want usage error containing %q", tc.args, code, stderr.String(), tc.want)
		}
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{"warp", in, "-from", "Nope", "-to", "0,1,0", "-o", filepath.Join(dir, "x.glb"), "-json"}, nil, &stdout, &stderr)
	if code == ExitOK || !strings.Contains(stdout.String(), "no node named") {
		t.Fatalf("missing from node: exit %d stdout %s", code, stdout.String())
	}
}
