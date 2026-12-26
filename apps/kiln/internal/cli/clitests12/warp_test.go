package clitests12

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func runWarp(t *testing.T, args ...string) clitexpack.WarpResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"warp"}, append(args, "-json")...), nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("warp %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var res clitexpack.WarpResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	return res
}

func TestWarpCLI(t *testing.T) {
	dir := t.TempDir()
	in := clitest4.HookFixture(t, dir)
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
	rest := clitest3.SdefSphere(1, 8, 12, clitest3.SdefIdentity)
	got := clitest3.SdefLoadParts(t, a)[0].Parts[0].Mesh
	for v, p := range got.Positions {
		d := clitest3.SdefDist(rest.Positions[v], math3d.Vec3{X: 1})
		want := 0.5 * sceneclothproxy.HookFalloffWeight(sceneclothproxy.HookFalloffSmooth, d, 1)
		if lift := float64(p.Y - rest.Positions[v].Y); math.Abs(lift-want) > 1e-5 {
			t.Fatalf("vertex %d at %.3f m lifted %v, want %v", v, d, lift, want)
		}
	}
}

func TestWarpCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := clitest4.HookFixture(t, dir)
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
		{[]string{in, "-from", "0,0,0", "-to", "0,1,0", "-vgroup", "bone:x"}, "-vgroup"},
		{[]string{in, "-from", "0,0,0", "-to", "0,1,0", "-vgroup", "group:tip"}, "-groups"},
		{[]string{in, "-from", "0,0,0", "-to", "0,1,0", "-o", "x.obj"}, ".glb"},
	} {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(append([]string{"warp"}, tc.args...), nil, &stdout, &stderr)
		if code != clicore.ExitUsage || !strings.Contains(stderr.String(), tc.want) {
			t.Fatalf("warp %v: exit %d stderr %q, want usage error containing %q", tc.args, code, stderr.String(), tc.want)
		}
	}
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"warp", in, "-from", "Nope", "-to", "0,1,0", "-o", filepath.Join(dir, "x.glb"), "-json"}, nil, &stdout, &stderr)
	if code == clicore.ExitOK || !strings.Contains(stdout.String(), "no node named") {
		t.Fatalf("missing from node: exit %d stdout %s", code, stdout.String())
	}
}

// warpClipFrames returns, per key of clip name in the baked file, its time and the positions its morph weights give the first part.
func warpClipFrames(t *testing.T, path, name string) ([]float32, [][]math3d.Vec3) {
	t.Helper()
	sc, _, err := climesh.LoadMeshInput(path)
	if err != nil {
		t.Fatal(err)
	}
	d := sc.Built.Drawables[0]
	base, targets := d.Parts[0].Mesh.Positions, d.MorphTargets(0)
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		if mc.Animation.Name != name {
			continue
		}
		for _, ch := range mc.Animation.Channels {
			if ch.Path != scenemodel.GLBPathWeights || ch.Node != d.Node {
				continue
			}
			out := make([][]math3d.Vec3, len(ch.Weights))
			for k, w := range ch.Weights {
				out[k] = slices.Clone(base)
				for i, wi := range w {
					for v := range out[k] {
						out[k][v] = out[k][v].Add(targets[i].Positions[v].Scale(wi))
					}
				}
			}
			return mc.Animation.Times, out
		}
	}
	t.Fatalf("%s: clip %q has no weights channel", path, name)
	return nil, nil
}

func TestWarpCLIClipBake(t *testing.T) {
	dir := t.TempDir()
	in := clitest4.HookFixture(t, dir)
	for _, tc := range []struct {
		name string
		spec sceneclothproxy.WarpSpec
		args []string
	}{
		// The clip lifts the to node 1 m.
		{"to", sceneclothproxy.WarpSpec{From: &[3]float64{1, 0, 0}, ToNode: "Empty", Falloff: sceneclothproxy.HookFalloffSmooth, Radius: 1.5}, []string{"-from", "1,0,0", "-to", "Empty", "-falloff", "smooth", "-radius", "1.5"}},
		// The clip lifts the from node, and the falloff origin with it, past the to point.
		{"from", sceneclothproxy.WarpSpec{FromNode: "Empty", To: &[3]float64{1, 0.5, 0}, Falloff: sceneclothproxy.HookFalloffLinear, Radius: 1, Mode: sceneclothproxy.WarpTransform}, []string{"-from", "Empty", "-to", "1,0.5,0", "-falloff", "linear", "-radius", "1", "-mode", "transform"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := filepath.Join(dir, tc.name+".glb")
			res := runWarp(t, append([]string{in, "-clip", "lift", "-fps", "10", "-o", out}, tc.args...)...)
			if res.Clip != "lift" || res.Frames != 11 || res.Morphs != 11 || res.Moved == 0 || res.Weighted == 0 {
				t.Fatalf("report %+v, want 11 baked frames moving vertices", res.WarpReport)
			}
			times, got := warpClipFrames(t, out, "lift")
			if len(times) != 11 {
				t.Fatalf("clip has %d keys, want 11", len(times))
			}
			for k, tm := range times {
				sc, _, err := climesh.LoadMeshInput(in)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := scenecore5.PoseGLTFClip(sc.Built, "lift", float64(tm)); err != nil {
					t.Fatal(err)
				}
				if _, err := sceneclothproxy.Warp(sc.Built, sceneclothproxy.WarpOptions{Warp: tc.spec}); err != nil {
					t.Fatal(err)
				}
				want := sc.Built.Drawables[0].Parts[0].Mesh.Positions
				for v := range want {
					if d := clitest3.SdefDist(got[k][v], want[v]); d > 1e-5 {
						t.Fatalf("t=%v vertex %d: morphs give %v, warp gives %v (off %g)", tm, v, got[k][v], want[v], d)
					}
				}
			}
			again := filepath.Join(dir, tc.name+"-again.glb")
			runWarp(t, append([]string{in, "-clip", "lift", "-fps", "10", "-o", again}, tc.args...)...)
			a, _ := os.ReadFile(out)
			b, _ := os.ReadFile(again)
			if !bytes.Equal(a, b) {
				t.Fatal("two bakes differ")
			}
		})
	}
}

func TestWarpCLIClipUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := clitest4.HookFixture(t, dir)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{in, "-from", "0,0,0", "-to", "0,1,0", "-clip", "lift"}, "-clip needs -from or -to to name a node"},
		{[]string{in, "-from", "0,0,0", "-to", "Empty", "-fps", "10"}, "-fps applies only to -clip"},
		{[]string{in, "-from", "0,0,0", "-to", "Empty", "-clip", "lift", "-fps", "0"}, "-fps must be positive"},
	} {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(append([]string{"warp"}, tc.args...), nil, &stdout, &stderr)
		if code != clicore.ExitUsage || !strings.Contains(stderr.String(), tc.want) {
			t.Fatalf("warp %v: exit %d stderr %q, want usage error containing %q", tc.args, code, stderr.String(), tc.want)
		}
	}
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"warp", in, "-from", "0,0,0", "-to", "Empty", "-clip", "nope", "-o", filepath.Join(dir, "x.glb"), "-json"}, nil, &stdout, &stderr)
	if code == clicore.ExitOK || !strings.Contains(stdout.String(), `no embedded clip \"nope\"`) {
		t.Fatalf("missing clip: exit %d stdout %s", code, stdout.String())
	}
}
