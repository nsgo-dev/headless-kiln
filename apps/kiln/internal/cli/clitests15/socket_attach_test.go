package clitests15

import (
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func runAttach(t *testing.T, args ...string) cliuv.SocketResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"socket", "-json"}, args...)...)
	var r cliuv.SocketResult
	clitest1.DecodeOne(t, stdout, &r)
	if code != clicore.ExitOK || !r.OK {
		t.Fatalf("socket %v: exit %d %s\n%s", args, code, r.Error, stderr)
	}
	return r
}

// bluePixels counts the pixels of a .png far bluer than red and returns the middle of them.
func bluePixels(t *testing.T, path string) (n int, middle image.Point) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, _, bl, _ := img.At(x, y).RGBA()
			// The studio's softboxes put a sheen on the blue.
			if 2*bl > 3*r+0x2000 {
				n++
				middle = middle.Add(image.Pt(x, y))
			}
		}
	}
	if n > 0 {
		middle = middle.Div(n)
	}
	return n, middle
}

// TestSocketAttachSwordFollowsAttack gives an autorigged humanoid with an attack and an idle clip a sword: its skin and clips stay byte for byte, NSGo Game's player moves the sword with the hand through the attack, and the rendered frames show the blade, which moves from frame to frame.
func TestSocketAttachSwordFollowsAttack(t *testing.T) {
	dir := t.TempDir()
	rigged, _ := clitest4.RigModel(t, dir, clitest2.RigHuman)
	hero := filepath.Join(dir, "hero.glb")
	sword := filepath.Join(dir, "sword.glb")
	armed := filepath.Join(dir, "armed.glb")
	for _, args := range [][]string{
		{"clip", "attack", rigged, "-o", hero},
		{"clip", "idle", hero, "-o", hero},
		{"gen", "mesh", "sword", "-blade-color", "#0010ff", "-guard-color", "#0010ff", "-blade-width", "0.12", "-o", sword},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s", args, code, stderr)
		}
	}
	r := runAttach(t, hero, "-attach", sword+":RightHand", "-o", armed)
	if len(r.Attached) != 1 || r.Attached[0].Node != "sword_mount" || r.Attached[0].Parent != "RightHand" || r.Attached[0].Triangles == 0 || len(r.Diagnostics) > 0 {
		t.Fatalf("attached %+v, diagnostics %+v", r.Attached, r.Diagnostics)
	}

	before, after := glbSections(t, hero), glbSections(t, armed)
	for _, key := range []string{"skins", "animations"} {
		if len(before[key]) == 0 || string(before[key]) != string(after[key]) {
			t.Errorf("%s changed", key)
		}
	}

	raw, err := os.ReadFile(armed)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	player, err := anim3d.NewPlayer(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := player.PlayByName("attack"); err != nil {
		t.Fatal(err)
	}
	node := map[string]int{}
	for i, n := range doc.Nodes {
		node[n.Name] = i
	}
	inv, ok := doc.Nodes[node["RightHand"]].WorldMatrix.Inverse()
	if !ok {
		t.Fatal("the hand's matrix is singular")
	}
	// The blade's tip in the hand's frame at rest.
	held := inv.Mul(doc.Nodes[node[r.Attached[0].Node]].WorldMatrix).TransformPoint(math3d.Vec3{Y: 0.8})
	var last math3d.Vec3
	moved := float32(0)
	for i, at := range []time.Duration{0, 100 * time.Millisecond, 200 * time.Millisecond, 300 * time.Millisecond, 400 * time.Millisecond} {
		player.Seek(at)
		tip := player.WorldTransform(node[r.Attached[0].Node]).TransformPoint(math3d.Vec3{Y: 0.8})
		if want := player.WorldTransform(node["RightHand"]).TransformPoint(held); tip.Sub(want).Len() > 1e-3 {
			t.Errorf("%v: the tip is at %v, want %v in the hand", at, tip, want)
		}
		if i > 0 {
			moved += tip.Sub(last).Len()
		}
		last = tip
	}
	if moved < 0.5 {
		t.Errorf("the tip moves %.2f m over the attack", moved)
	}

	var middles []image.Point
	for _, c := range []struct {
		model string
		blade bool
	}{{hero, false}, {armed, true}} {
		out := filepath.Join(dir, strings.TrimSuffix(filepath.Base(c.model), ".glb"))
		if code, _, stderr := clitest1.RunCapture(t, "frames", c.model, "-clip", "attack", "-fps", "8", "-size", "96x96", "-studio", "-device", "cpu", "-o", out); code != clicore.ExitOK {
			t.Fatalf("frames: exit %d\n%s", code, stderr)
		}
		frames, err := filepath.Glob(filepath.Join(out, "frame-*.png"))
		if err != nil || len(frames) < 3 {
			t.Fatalf("%d frames, %v", len(frames), err)
		}
		for _, f := range frames {
			n, middle := bluePixels(t, f)
			// A blade that swings through the line of sight shows only its edge, a few pixels at this size.
			if c.blade != (n > 3) {
				t.Errorf("%s of %s has %d pixels of the blade", filepath.Base(f), filepath.Base(c.model), n)
			}
			if c.blade {
				middles = append(middles, middle)
			}
		}
	}
	far := 0
	for _, m := range middles[1:] {
		d := m.Sub(middles[0])
		far = max(far, d.X*d.X+d.Y*d.Y)
	}
	if far < 25 {
		t.Errorf("the blade stays in one place in the frames: %v", middles)
	}
}

func glbSections(t *testing.T, path string) map[string]json.RawMessage {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]json.RawMessage
	if err := json.NewDecoder(strings.NewReader(string(raw[20:]))).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// TestSocketAttachCommand hangs a model on a socket the same run adds, says what it did, and rejects a target that is not there and a model that is no .glb.
func TestSocketAttachCommand(t *testing.T) {
	dir := t.TempDir()
	hero, sword := filepath.Join(dir, "chest.glb"), filepath.Join(dir, "sword.glb")
	for _, args := range [][]string{{"gen", "mesh", "crate", "-o", hero}, {"gen", "mesh", "sword", "-o", sword}} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s", args, code, stderr)
		}
	}
	out := filepath.Join(dir, "armed.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "socket", hero, "-add", "socket_float::0,2,0", "-attach", sword+":socket_float", "-attach", sword+":socket_float", "-o", out)
	if code != clicore.ExitOK || !strings.Contains(stdout, "sword_mount, ") || !strings.Contains(stdout, "its socket_grip at the socket socket_float, under the scene") || !strings.Contains(stdout, "begin with sword_2") {
		t.Fatalf("exit %d\n%s%s", code, stdout, stderr)
	}
	// NSGo Game would not draw a mesh that sits on a socket of the attached model.
	raw, err := os.ReadFile(sword)
	if err != nil {
		t.Fatal(err)
	}
	g, err := authorcrowd.DecodeGLBSocketDoc(raw)
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range g.RawNodes {
		g.RawNodes[i] = json.RawMessage(strings.Replace(string(n), `"name":"sword"`, `"name":"sword-socket"`, 1))
	}
	if raw, err = g.Encode(); err != nil {
		t.Fatal(err)
	}
	hidden := filepath.Join(dir, "hidden.glb")
	if err := os.WriteFile(hidden, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, stderr = clitest1.RunCapture(t, "socket", hero, "-add", "socket_float::0,2,0", "-attach", hidden+":socket_float", "-o", filepath.Join(dir, "hidden_armed.glb"))
	if code != clicore.ExitOK || !strings.Contains(stderr, `at or below the socket "sword-socket", where NSGo Game draws nothing`) {
		t.Errorf("attaching a mesh on a socket: exit %d\n%s", code, stderr)
	}
	for _, c := range []struct {
		attach, want string
		code         int
	}{
		{sword + ":socket_nowhere", `no node "socket_nowhere"`, clicore.ExitFailed},
		{"sword.obj:socket_float", "want model.glb:node", clicore.ExitUsage},
		{filepath.Join(dir, "none.glb") + ":socket_float", "none.glb", clicore.ExitFailed},
	} {
		code, _, stderr := clitest1.RunCapture(t, "socket", out, "-attach", c.attach, "-o", filepath.Join(dir, "bad.glb"))
		if code != c.code || !strings.Contains(stderr, c.want) {
			t.Errorf("-attach %s: exit %d, want %d and %q:\n%s", c.attach, code, c.code, c.want, stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "bad.glb")); err == nil {
		t.Error("a failed run wrote its output")
	}
}

// TestSocketAttachClosesFingers gives a rig with finger bones and two clips a sword: in both clips the fingers and thumb of that hand hold the pose kiln grip finds round its handle, nothing else of the clips changes, and -fingers keep leaves them alone.
func TestSocketAttachClosesFingers(t *testing.T) {
	dir := t.TempDir()
	hero, _ := clitest4.RigModel(t, dir, clitest2.RigHuman, "-fingers")
	sword, armed, kept := filepath.Join(dir, "sword.glb"), filepath.Join(dir, "armed.glb"), filepath.Join(dir, "kept.glb")
	for _, args := range [][]string{
		{"clip", "walk", hero, "-o", hero},
		{"clip", "cheer", hero, "-o", hero},
		{"gen", "mesh", "sword", "-o", sword},
	} {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d\n%s", args, code, stderr)
		}
	}
	r := runAttach(t, hero, "-attach", sword+":RightHand", "-o", armed)
	if len(r.Attached) != 1 || r.Attached[0].Place != authorcrowd.AttachPalm || !slices.Equal(r.Attached[0].Closed, []string{"walk", "cheer"}) {
		t.Fatalf("attached %+v, want the fingers closed in walk and cheer", r.Attached)
	}
	before, after := loadGLB(t, hero), loadGLB(t, armed)
	held := slices.IndexFunc(after.Nodes, func(n gltf.Node) bool { return n.Name == r.Attached[0].Node })
	tris, _ := animbvh.PropTriangles(after, held)
	pose, ok := animbvh.HeldFingers(after, 1, tris)
	if !ok || len(pose.Bones) != 15 {
		t.Fatalf("the hand does not reach the handle, or has not 15 joints: %v", pose)
	}
	for i, a := range before.Animations {
		b := after.Animations[i]
		if a.Name != b.Name || a.Duration != b.Duration {
			t.Errorf("clip %d is %s of %g s, was %s of %g s", i, b.Name, b.Duration, a.Name, a.Duration)
		}
		fingers := 0
		for _, ch := range b.Channels {
			name := after.Nodes[ch.TargetNode].Name
			if want, ok := pose.Bones[name]; ok && ch.Path == gltf.PathRotation {
				fingers++
				for k := range ch.Values {
					if math.Abs(float64(ch.Values[k])-want.Quaternion[k%4]) > 1e-5 {
						t.Errorf("%s: %s is not held at the grip", b.Name, name)
						break
					}
				}
				continue
			}
			if !slices.ContainsFunc(a.Channels, func(c gltf.AnimationChannel) bool {
				return c.TargetNode == ch.TargetNode && c.Path == ch.Path && slices.Equal(c.Values, ch.Values) && slices.Equal(c.Times, ch.Times)
			}) {
				t.Errorf("%s: the %s of %s changed", b.Name, ch.Path, name)
			}
		}
		if fingers != 15 {
			t.Errorf("%s holds %d finger joints, want 15", b.Name, fingers)
		}
	}

	if r := runAttach(t, hero, "-attach", sword+":RightHand", "-fingers", "keep", "-o", kept); len(r.Attached[0].Closed) > 0 {
		t.Errorf("-fingers keep closed them in %v", r.Attached[0].Closed)
	}
	if string(glbSections(t, hero)["animations"]) != string(glbSections(t, kept)["animations"]) {
		t.Error("-fingers keep changed the clips")
	}
	if code, _, stderr := clitest1.RunCapture(t, "socket", hero, "-attach", sword+":RightHand", "-fingers", "open", "-o", kept); code != clicore.ExitUsage || !strings.Contains(stderr, "close or keep") {
		t.Errorf("-fingers open: exit %d %s", code, stderr)
	}
}
