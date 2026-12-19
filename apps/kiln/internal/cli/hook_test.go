package cli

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

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

// hookFixture writes a sphere "body" and an empty "Empty" at x = 1 that the clip "lift" raises 1 m over 1 s; the export keeps an empty only when something animates it.
func hookFixture(t *testing.T, dir string) string {
	t.Helper()
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	body := scene3d.NewNode("body")
	_ = root.AddChild(body)
	empty := scene3d.NewNode("Empty")
	empty.SetPosition(math3d.Vec3{X: 1})
	_ = root.AddChild(empty)
	b.Objects["body"] = body
	b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: body, Object: "body", Parts: []scenemodel.Part{{
		Mesh: sdefSphere(1, 8, 12, sdefIdentity), MeshID: 1, MaterialID: 1,
		Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
	}}})
	b.Meshes, b.Materials = 1, 1
	anims := []scenemodel.GLBAnimation{{Name: "lift", Times: []float32{0, 1}, Channels: []scenemodel.GLBChannel{{
		Node: empty, NodeName: "Empty", Path: scenemodel.GLBPathTranslation,
		Translations: []math3d.Vec3{{X: 1}, {X: 1, Y: 1}},
	}}}}
	data, _, err := sceneexportglb.ExportGLB(b, anims)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "body.glb")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func runHook(t *testing.T, args ...string) hookResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"hook"}, append(args, "-json")...), nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("hook %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var res hookResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	return res
}

func TestHookCLIStaticFalloff(t *testing.T) {
	dir := t.TempDir()
	in := hookFixture(t, dir)
	out := filepath.Join(dir, "out.glb")
	res := runHook(t, in, "-hook", "Empty", "-falloff", "smooth", "-radius", "1", "-move", "0,0.5,0", "-o", out)
	if res.Moved == 0 || res.Moved == res.Vertices || math.Abs(res.MaxDisplacement-0.5) > 1e-6 {
		t.Fatalf("report %+v, want the vertices near +x lifted up to 0.5 m", res.HookReport)
	}
	rest := sdefSphere(1, 8, 12, sdefIdentity)
	got := sdefLoadParts(t, out)[0].Parts[0].Mesh
	if len(got.UVs) != len(rest.UVs) || len(got.Normals) != len(rest.Positions) {
		t.Fatalf("UVs %d normals %d, want %d", len(got.UVs), len(got.Normals), len(rest.Positions))
	}
	for v, p := range got.Positions {
		d := sdefDist(rest.Positions[v], math3d.Vec3{X: 1})
		lift := float64(p.Y - rest.Positions[v].Y)
		want := sceneclothproxy.HookFalloffWeight(sceneclothproxy.HookFalloffSmooth, d, 1) * 0.5
		if math.Abs(lift-want) > 1e-5 {
			t.Fatalf("vertex %d at %.3f m lifted %v, want %v", v, d, lift, want)
		}
	}
}

func TestHookCLIClipBake(t *testing.T) {
	dir := t.TempDir()
	in := hookFixture(t, dir)
	out := filepath.Join(dir, "out.glb")
	res := runHook(t, in, "-hook", "Empty", "-clip", "lift", "-fps", "10", "-o", out)
	if res.Frames != 11 || res.Morphs != 11 {
		t.Fatalf("frames %d morphs %d, want 11", res.Frames, res.Morphs)
	}
	if math.Abs(res.MaxDisplacement-1) > 1e-5 {
		t.Fatalf("max displacement %v, want 1", res.MaxDisplacement)
	}
	sc, _, err := loadMeshInput(out)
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
	in := hookFixture(t, dir)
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
		code := Run(append([]string{"hook"}, tc.args...), nil, &stdout, &stderr)
		if code != ExitUsage || !strings.Contains(stderr.String(), tc.want) {
			t.Fatalf("hook %v: exit %d stderr %q, want usage error containing %q", tc.args, code, stderr.String(), tc.want)
		}
	}
	var stdout, stderr bytes.Buffer
	code := Run([]string{"hook", in, "-hook", "Nope", "-move", "0,1,0", "-o", filepath.Join(dir, "x.glb"), "-json"}, nil, &stdout, &stderr)
	if code == ExitOK || !strings.Contains(stdout.String(), "no node named") {
		t.Fatalf("missing controller: exit %d stdout %s", code, stdout.String())
	}
}

// TestHookCLIClipBakeGolden pins the morph targets and weights of a baked hook clip bit for bit, as the hook bake wrote them before it moved onto the clip bake warp shares; amd64 and arm64 agree on them.
func TestHookCLIClipBakeGolden(t *testing.T) {
	const want = "c44453dee5f8149ddedc69471f26a77cc018490a6de4bafc0a13a9cc0b30c89d"
	dir := t.TempDir()
	in := hookFixture(t, dir)
	out := filepath.Join(dir, "out.glb")
	runHook(t, in, "-hook", "Empty", "-clip", "lift", "-fps", "24", "-falloff", "smooth", "-radius", "1", "-o", out)
	sc, _, err := loadMeshInput(out)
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
