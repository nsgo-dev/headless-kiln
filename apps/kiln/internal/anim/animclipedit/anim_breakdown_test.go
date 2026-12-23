package animclipedit

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

type abkdTestChannel struct {
	node   int
	path   string
	interp string
	times  []float32
	values []float32
}

type abkdTestClip struct {
	name     string
	channels []abkdTestChannel
}

// abkdWriteTestGLB writes a GLB with one root node per name and the given clips.
func abkdWriteTestGLB(t *testing.T, path string, nodes []string, clips []abkdTestClip) {
	t.Helper()
	var b asmtGLBBuilder
	var anims []map[string]any
	for _, c := range clips {
		var samplers, channels []map[string]any
		for _, ch := range c.channels {
			typ, comps := "VEC3", 3
			switch ch.path {
			case "rotation":
				typ, comps = "VEC4", 4
			case "weights":
				typ, comps = "SCALAR", 1
			}
			tAcc := b.addFloatAcc(ch.times, "SCALAR", 1, true)
			vAcc := b.addFloatAcc(ch.values, typ, comps, false)
			channels = append(channels, map[string]any{"sampler": len(samplers), "target": map[string]any{"node": ch.node, "path": ch.path}})
			samplers = append(samplers, map[string]any{"input": tAcc, "output": vAcc, "interpolation": ch.interp})
		}
		anims = append(anims, map[string]any{"name": c.name, "samplers": samplers, "channels": channels})
	}
	var nodeList []map[string]any
	var roots []int
	for i, n := range nodes {
		nodeList = append(nodeList, map[string]any{"name": n})
		roots = append(roots, i)
	}
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []map[string]any{{"nodes": roots}},
		"nodes":       nodeList,
		"animations":  anims,
		"buffers":     []map[string]any{{"byteLength": len(b.bin)}},
		"bufferViews": b.bufferViews,
		"accessors":   b.accessors,
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	bin := b.bin
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	out := binary.LittleEndian.AppendUint32(nil, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(28+len(jb)+len(bin)))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(jb)))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, jb...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	out = append(out, bin...)
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

var abkdTimes = []float32{0, 0.25, 0.5, 0.75, 1}

func abkdYaws(degs ...float64) []float32 {
	var out []float32
	for i, d := range degs {
		q := asmtYawQuat(d)
		if i == 2 {
			// Store one key in the opposite hemisphere, as exporters often do.
			q = [4]float32{-q[0], -q[1], -q[2], -q[3]}
		}
		out = append(out, q[:]...)
	}
	return out
}

// abkdFixture writes a two-joint walk clip plus an idle clip and returns its path.
func abkdFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "in.glb")
	abkdWriteTestGLB(t, path, []string{"Hips", "Head"}, []abkdTestClip{
		{name: "walk", channels: []abkdTestChannel{
			{0, "translation", "LINEAR", abkdTimes, []float32{0, 0, 0, 1, 2, 0, 2, 3, 0, 3, 1, 0, 4, 0, 0}},
			{0, "rotation", "LINEAR", abkdTimes, abkdYaws(0, 30, 60, 70, 90)},
			{1, "rotation", "LINEAR", abkdTimes, abkdYaws(10, 40, -20, 15, 0)},
			{1, "scale", "LINEAR", abkdTimes, []float32{1, 1, 1, 1.2, 1, 1, 0.9, 1, 1, 1.1, 1, 1, 1, 1, 1}},
		}},
		{name: "idle", channels: []abkdTestChannel{
			{0, "translation", "LINEAR", []float32{0, 1}, []float32{0, 0, 0, 0, 1, 0}},
		}},
	})
	return path
}

func abkdRun(t *testing.T, in string, opts AnimBreakdownOptions) (*gltf.Document, AnimBreakdownReport) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.glb")
	if opts.Clip == "" {
		opts.Clip = "walk"
	}
	rep, err := BreakdownAnimGLB(in, out, opts)
	if err != nil {
		t.Fatalf("BreakdownAnimGLB(%+v): %v", opts, err)
	}
	return asmtLoadGLB(t, out), rep
}

func abkdChannel(t *testing.T, doc *gltf.Document, clip string, node int, path gltf.TargetPath) gltf.AnimationChannel {
	t.Helper()
	a := doc.Animations[animcore.FindAnimationIndex(doc, clip)]
	for _, ch := range a.Channels {
		if ch.TargetNode == node && ch.Path == path {
			return ch
		}
	}
	t.Fatalf("clip %s has no %s channel on node %d", clip, path, node)
	return gltf.AnimationChannel{}
}

func abkdKey(ch gltf.AnimationChannel, k int) []float32 {
	return ch.Values[k*ch.Stride : (k+1)*ch.Stride]
}

func abkdNear(t *testing.T, what string, got, want []float32, tol float64, rot bool) {
	t.Helper()
	sign := float32(1)
	if rot && got[0]*want[0]+got[1]*want[1]+got[2]*want[2]+got[3]*want[3] < 0 {
		sign = -1
	}
	for c := range want {
		if math.Abs(float64(got[c]-sign*want[c])) > tol {
			t.Fatalf("%s = %v, want %v", what, got, want)
		}
	}
}

func abkdCheckRotations(t *testing.T, ch gltf.AnimationChannel, edited ...int) {
	t.Helper()
	for _, k := range edited {
		q := abkdKey(ch, k)
		n := math.Sqrt(float64(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3]))
		if math.Abs(n-1) > 1e-5 {
			t.Fatalf("key %d is not unit length: |q| = %v", k, n)
		}
		for _, nb := range []int{k - 1, k + 1} {
			if nb < 0 || nb >= len(ch.Times) {
				continue
			}
			p := abkdKey(ch, nb)
			if nb == k+1 && k > 0 {
				// Neighbours that disagree with each other cannot both be matched; the key follows the one before it.
				if l := abkdKey(ch, k-1); l[0]*p[0]+l[1]*p[1]+l[2]*p[2]+l[3]*p[3] < 0 {
					continue
				}
			}
			if q[0]*p[0]+q[1]*p[1]+q[2]*p[2]+q[3]*p[3] < 0 {
				t.Fatalf("key %d %v is in the other hemisphere from key %d %v", k, q, nb, p)
			}
		}
	}
}

func TestAnimBreakdownEndsMatchNeighbours(t *testing.T) {
	in := abkdFixture(t)
	src := asmtLoadGLB(t, in)
	for _, f := range []float64{0, 1} {
		doc, rep := abkdRun(t, in, AnimBreakdownOptions{Mode: "breakdown", Factor: f, Start: 0.6, End: 0.6})
		if rep.KeysInserted != 4 || rep.KeysEdited != 0 {
			t.Fatalf("f=%v: inserted %d edited %d, want 4 and 0", f, rep.KeysInserted, rep.KeysEdited)
		}
		neighbour := 2
		if f == 1 {
			neighbour = 3
		}
		for _, c := range []struct {
			node int
			path gltf.TargetPath
		}{{0, gltf.PathTranslation}, {0, gltf.PathRotation}, {1, gltf.PathRotation}, {1, gltf.PathScale}} {
			ch := abkdChannel(t, doc, "walk", c.node, c.path)
			if len(ch.Times) != 6 || math.Abs(float64(ch.Times[3])-0.6) > 1e-6 {
				t.Fatalf("node %d %s times = %v, want a key inserted at 0.6", c.node, c.path, ch.Times)
			}
			rot := c.path == gltf.PathRotation
			abkdNear(t, "inserted key", abkdKey(ch, 3), abkdKey(abkdChannel(t, src, "walk", c.node, c.path), neighbour), 1e-6, rot)
			if rot {
				abkdCheckRotations(t, ch, 3)
			}
		}
	}
}

func TestAnimBreakdownReplacesKeyAtTime(t *testing.T) {
	in := abkdFixture(t)
	doc, rep := abkdRun(t, in, AnimBreakdownOptions{Mode: "breakdown", Factor: 0.5, Start: 0.5, End: 0.5, Channels: "translation"})
	if rep.KeysEdited != 1 || rep.KeysInserted != 0 {
		t.Fatalf("edited %d inserted %d, want 1 and 0", rep.KeysEdited, rep.KeysInserted)
	}
	ch := abkdChannel(t, doc, "walk", 0, gltf.PathTranslation)
	if len(ch.Times) != 5 {
		t.Fatalf("times = %v, want 5 keys", ch.Times)
	}
	abkdNear(t, "key at 0.5", abkdKey(ch, 2), []float32{2, 1.5, 0}, 1e-6, false)
}

func TestAnimBreakdownPushRelaxRoundTrip(t *testing.T) {
	in := abkdFixture(t)
	src := asmtLoadGLB(t, in)
	for _, r := range [][2]float64{{0.5, 0.5}, {0.25, 0.75}} {
		pushed := filepath.Join(t.TempDir(), "pushed.glb")
		if _, err := BreakdownAnimGLB(in, pushed, AnimBreakdownOptions{Clip: "walk", Mode: "push", Factor: 0.4, Start: r[0], End: r[1]}); err != nil {
			t.Fatal(err)
		}
		mid := asmtLoadGLB(t, pushed)
		doc, rep := abkdRun(t, pushed, AnimBreakdownOptions{Mode: "relax", Factor: 0.4, Start: r[0], End: r[1]})
		if rep.ChannelsEdited != 4 {
			t.Fatalf("range %v: edited %d channels, want 4", r, rep.ChannelsEdited)
		}
		for _, c := range []struct {
			node int
			path gltf.TargetPath
		}{{0, gltf.PathTranslation}, {0, gltf.PathRotation}, {1, gltf.PathRotation}, {1, gltf.PathScale}} {
			want := abkdChannel(t, src, "walk", c.node, c.path)
			pch := abkdChannel(t, mid, "walk", c.node, c.path)
			got := abkdChannel(t, doc, "walk", c.node, c.path)
			rot := c.path == gltf.PathRotation
			moved := false
			for k := range want.Times {
				abkdNear(t, "round-trip key", abkdKey(got, k), abkdKey(want, k), 2e-5, rot)
				for c, v := range abkdKey(pch, k) {
					moved = moved || math.Abs(math.Abs(float64(v))-math.Abs(float64(abkdKey(want, k)[c]))) > 1e-3
				}
			}
			if !moved {
				t.Fatalf("range %v: push left node %d %s unchanged", r, c.node, c.path)
			}
			if rot {
				abkdCheckRotations(t, pch, 1, 2, 3)
				abkdCheckRotations(t, got, 1, 2, 3)
			}
		}
	}
}

func TestAnimBreakdownSlideModes(t *testing.T) {
	in := abkdFixture(t)
	cases := []struct {
		mode   string
		factor float64
		want   []float32
	}{
		{"relax", 1, []float32{2, 1.5, 0}},   // halfway between keys 1 and 3
		{"ease", 0, []float32{2, 1.5, 0}},    // linear between the bounds
		{"neighbor", 1, []float32{3, 1, 0}},  // right neighbour
		{"neighbor", -1, []float32{1, 2, 0}}, // left neighbour
		{"push", 0, []float32{2, 3, 0}},      // unchanged
	}
	for _, c := range cases {
		doc, _ := abkdRun(t, in, AnimBreakdownOptions{Mode: c.mode, Factor: c.factor, Start: 0.5, End: 0.5, Channels: "translation"})
		abkdNear(t, c.mode, abkdKey(abkdChannel(t, doc, "walk", 0, gltf.PathTranslation), 2), c.want, 1e-6, false)
	}
	// Ease in keeps the first key of a three-key run nearer the left bound than linear does.
	doc, _ := abkdRun(t, in, AnimBreakdownOptions{Mode: "ease", Factor: 1, Start: 0.25, End: 0.75, Channels: "translation"})
	if x := abkdKey(abkdChannel(t, doc, "walk", 0, gltf.PathTranslation), 1)[0]; x >= 1 || x <= 0 {
		t.Fatalf("ease-in key 1 x = %v, want in (0, 1)", x)
	}
}

func TestAnimBreakdownLeavesOtherJointsIdentical(t *testing.T) {
	in := abkdFixture(t)
	src := asmtLoadGLB(t, in)
	doc, rep := abkdRun(t, in, AnimBreakdownOptions{Mode: "push", Factor: 0.5, Start: 0.25, End: 0.75, Joints: []string{"Hips"}})
	if rep.ChannelsEdited != 2 {
		t.Fatalf("edited %d channels, want the 2 on Hips", rep.ChannelsEdited)
	}
	same := func(a, b gltf.AnimationChannel) bool {
		if a.Interpolation != b.Interpolation || len(a.Times) != len(b.Times) || len(a.Values) != len(b.Values) {
			return false
		}
		for i := range a.Times {
			if math.Float32bits(a.Times[i]) != math.Float32bits(b.Times[i]) {
				return false
			}
		}
		for i := range a.Values {
			if math.Float32bits(a.Values[i]) != math.Float32bits(b.Values[i]) {
				return false
			}
		}
		return true
	}
	for _, p := range []gltf.TargetPath{gltf.PathRotation, gltf.PathScale} {
		if !same(abkdChannel(t, doc, "walk", 1, p), abkdChannel(t, src, "walk", 1, p)) {
			t.Fatalf("Head %s changed", p)
		}
	}
	if !same(abkdChannel(t, doc, "idle", 0, gltf.PathTranslation), abkdChannel(t, src, "idle", 0, gltf.PathTranslation)) {
		t.Fatal("idle clip changed")
	}
	if same(abkdChannel(t, doc, "walk", 0, gltf.PathTranslation), abkdChannel(t, src, "walk", 0, gltf.PathTranslation)) {
		t.Fatal("Hips translation did not change")
	}
}

func TestAnimBreakdownErrors(t *testing.T) {
	in := abkdFixture(t)
	out := filepath.Join(t.TempDir(), "out.glb")
	cases := []struct {
		opts AnimBreakdownOptions
		want string
	}{
		{AnimBreakdownOptions{Mode: "breakdown", Factor: 0.5, Start: 0.6, End: 0.6}, "name one with -clip"},
		{AnimBreakdownOptions{Clip: "walk", Mode: "breakdown", Factor: 0.5, Start: 0.6, End: 0.6, Joints: []string{"Tail"}}, "no node matches Tail"},
		{AnimBreakdownOptions{Clip: "walk", Mode: "breakdown", Factor: 0.5, Start: 2, End: 2}, "keys on both sides"},
		{AnimBreakdownOptions{Clip: "walk", Mode: "relax", Factor: 0.5, Start: 0, End: 1}, "a key on each side"},
		{AnimBreakdownOptions{Clip: "walk", Mode: "push", Factor: 1, Start: 0.5, End: 0.5}, "push factor"},
		{AnimBreakdownOptions{Clip: "walk", Mode: "breakdown", Factor: 0.5, Start: 0.2, End: 0.6}, "start and end must be the same"},
		{AnimBreakdownOptions{Clip: "walk", Mode: "wiggle", Factor: 0.5}, "unknown mode"},
	}
	for _, c := range cases {
		_, err := BreakdownAnimGLB(in, out, c.opts)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%+v: err = %v, want %q", c.opts, err, c.want)
		}
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("failed runs wrote %s", out)
	}
}
