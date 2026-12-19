package clitests5

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func runHook(t *testing.T, args ...string) clirestored.HookResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run(append([]string{"hook"}, append(args, "-json")...), nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("hook %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var res clirestored.HookResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	return res
}

func TestHookCLIStaticFalloff(t *testing.T) {
	dir := t.TempDir()
	in := clitest4.HookFixture(t, dir)
	out := filepath.Join(dir, "out.glb")
	res := runHook(t, in, "-hook", "Empty", "-falloff", "smooth", "-radius", "1", "-move", "0,0.5,0", "-o", out)
	if res.Moved == 0 || res.Moved == res.Vertices || math.Abs(res.MaxDisplacement-0.5) > 1e-6 {
		t.Fatalf("report %+v, want the vertices near +x lifted up to 0.5 m", res.HookReport)
	}
	rest := clitest3.SdefSphere(1, 8, 12, clitest3.SdefIdentity)
	got := clitest3.SdefLoadParts(t, out)[0].Parts[0].Mesh
	if len(got.UVs) != len(rest.UVs) || len(got.Normals) != len(rest.Positions) {
		t.Fatalf("UVs %d normals %d, want %d", len(got.UVs), len(got.Normals), len(rest.Positions))
	}
	for v, p := range got.Positions {
		d := clitest3.SdefDist(rest.Positions[v], math3d.Vec3{X: 1})
		lift := float64(p.Y - rest.Positions[v].Y)
		want := sceneclothproxy.HookFalloffWeight(sceneclothproxy.HookFalloffSmooth, d, 1) * 0.5
		if math.Abs(lift-want) > 1e-5 {
			t.Fatalf("vertex %d at %.3f m lifted %v, want %v", v, d, lift, want)
		}
	}
}

func TestHookCLIClipBake(t *testing.T) {
	dir := t.TempDir()
	in := clitest4.HookFixture(t, dir)
	out := filepath.Join(dir, "out.glb")
	res := runHook(t, in, "-hook", "Empty", "-clip", "lift", "-fps", "10", "-o", out)
	if res.Frames != 11 || res.Morphs != 11 {
		t.Fatalf("frames %d morphs %d, want 11", res.Frames, res.Morphs)
	}
	if math.Abs(res.MaxDisplacement-1) > 1e-5 {
		t.Fatalf("max displacement %v, want 1", res.MaxDisplacement)
	}
	sc, _, err := climesh.LoadMeshInput(out)
	if err != nil {
		t.Fatal(err)
	}
	d := sc.Built.Drawables[0]
	names := d.MorphTargetNames()
	if len(names) != 11 || names[10] != "lift_hook_010" {
		t.Fatalf("morph targets %v", names)
	}
	last := d.MorphTargets(0)[10]
	for v, dl := range last.Positions {
		if dl.Sub(math3d.Vec3{Y: 1}).Len() > 1e-5 {
			t.Fatalf("last frame delta %d = %v, want +1 Y", v, dl)
		}
	}
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	var weights, translation bool
	for _, mc := range clips {
		if mc.Animation.Name != "lift" {
			continue
		}
		for _, ch := range mc.Animation.Channels {
			weights = weights || ch.Path == scenemodel.GLBPathWeights
			translation = translation || ch.Path == scenemodel.GLBPathTranslation
		}
	}
	if !weights || !translation {
		t.Fatalf("clip lift: weights %v translation %v, want both", weights, translation)
	}

	again := filepath.Join(dir, "again.glb")
	runHook(t, in, "-hook", "Empty", "-clip", "lift", "-fps", "10", "-o", again)
	a, _ := os.ReadFile(out)
	b, _ := os.ReadFile(again)
	if !bytes.Equal(a, b) {
		t.Fatal("two bakes differ")
	}
}

func TestHookCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := clitest4.HookFixture(t, dir)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{in}, "at least one -hook"},
		{[]string{"-hook", "Empty"}, "one model"},
		{[]string{in, "-hook", "Empty", "-falloff", "wobbly"}, "falloff"},
		{[]string{in, "-hook", "Empty", "-falloff", "linear"}, "radius > 0"},
		{[]string{in, "-hook", "Empty", "-strength", "2"}, "strength"},
		{[]string{in, "-hook", "Empty:bone:x"}, "channel"},
		{[]string{in, "-hook", "Empty:group:tip"}, "-groups"},
		{[]string{in, "-hook", "Empty", "-clip", "lift", "-move", "0,1,0"}, "-move applies without -clip"},
		{[]string{in, "-hook", "Empty", "-fps", "10"}, "-fps applies only"},
		{[]string{in, "-hook", "Empty", "-move", "0,1"}, "-move"},
		{[]string{in, "-hook", "Empty", "-o", "x.obj"}, ".glb"},
	} {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(append([]string{"hook"}, tc.args...), nil, &stdout, &stderr)
		if code != clicore.ExitUsage || !strings.Contains(stderr.String(), tc.want) {
			t.Fatalf("hook %v: exit %d stderr %q, want usage error containing %q", tc.args, code, stderr.String(), tc.want)
		}
	}
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"hook", in, "-hook", "Nope", "-move", "0,1,0", "-o", filepath.Join(dir, "x.glb"), "-json"}, nil, &stdout, &stderr)
	if code == clicore.ExitOK || !strings.Contains(stdout.String(), "no node named") {
		t.Fatalf("missing controller: exit %d stdout %s", code, stdout.String())
	}
}

// TestHookCLIClipBakeGolden pins the morph targets and weights of a baked hook clip bit for bit, as the hook bake wrote them before it moved onto the clip bake warp shares; amd64 and arm64 agree on them.
func TestHookCLIClipBakeGolden(t *testing.T) {
	const want = "c44453dee5f8149ddedc69471f26a77cc018490a6de4bafc0a13a9cc0b30c89d"
	dir := t.TempDir()
	in := clitest4.HookFixture(t, dir)
	out := filepath.Join(dir, "out.glb")
	runHook(t, in, "-hook", "Empty", "-clip", "lift", "-fps", "24", "-falloff", "smooth", "-radius", "1", "-o", out)
	sc, _, err := climesh.LoadMeshInput(out)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	put := func(fs ...float32) {
		for _, f := range fs {
			_ = binary.Write(h, binary.LittleEndian, math.Float32bits(f))
		}
	}
	d := sc.Built.Drawables[0]
	for i, mt := range d.MorphTargets(0) {
		h.Write([]byte(d.MorphTargetNames()[i]))
		for _, p := range mt.Positions {
			put(p.X, p.Y, p.Z)
		}
		for _, n := range mt.Normals {
			put(n.X, n.Y, n.Z)
		}
	}
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		put(mc.Animation.Times...)
		for _, ch := range mc.Animation.Channels {
			for _, w := range ch.Weights {
				put(w...)
			}
		}
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		t.Fatalf("baked hook clip digest %s, want %s", got, want)
	}
}
