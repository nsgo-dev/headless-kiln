package animclipedit

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// apropHoldFixture writes a clip whose key at 0.25 was edited to x=5 while the keys at 0.5 and 0.75 still hold the old x=1.
func apropHoldFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hold.glb")
	abkdWriteTestGLB(t, path, []string{"Hips", "Head"}, []abkdTestClip{
		{name: "walk", channels: []abkdTestChannel{
			{0, "translation", "LINEAR", abkdTimes, []float32{0, 0, 0, 5, 0, 0, 1, 0, 0, 1, 0, 0, 2, 0, 0}},
			{1, "rotation", "LINEAR", abkdTimes, abkdYaws(10, 40, -20, 15, 0)},
		}},
	})
	return path
}

// apropSetRest rewrites the JSON chunk of the GLB at path to give node its rest transform.
func apropSetRest(t *testing.T, path string, node int, trs map[string]any) {
	t.Helper()
	glb, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	jl := binary.LittleEndian.Uint32(glb[12:16])
	var doc map[string]any
	if err := json.Unmarshal(glb[20:20+jl], &doc); err != nil {
		t.Fatal(err)
	}
	n := doc["nodes"].([]any)[node].(map[string]any)
	for k, v := range trs {
		n[k] = v
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	bin := glb[20+jl:]
	out := binary.LittleEndian.AppendUint32(nil, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(20+len(jb)+len(bin)))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(jb)))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, jb...)
	out = append(out, bin...)
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

func apropRun(t *testing.T, in string, opts AnimPropagateOptions) (*gltf.Document, AnimPropagateReport, string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.glb")
	if opts.Clip == "" {
		opts.Clip = "walk"
	}
	rep, err := PropagatePoseGLB(in, out, opts)
	if err != nil {
		t.Fatalf("PropagatePoseGLB(%+v): %v", opts, err)
	}
	return asmtLoadGLB(t, out), rep, out
}

func TestAnimPropagateModesSelectKeys(t *testing.T) {
	in := apropHoldFixture(t)
	orig := asmtLoadGLB(t, in)
	src := abkdChannel(t, orig, "walk", 0, gltf.PathTranslation)
	five := []float32{5, 0, 0}
	for _, tc := range []struct {
		name   string
		opts   AnimPropagateOptions
		edited []int
	}{
		{"held", AnimPropagateOptions{Mode: AnimPropagateModeHeld}, []int{2, 3}},
		{"next", AnimPropagateOptions{Mode: AnimPropagateModeNext}, []int{2}},
		{"last", AnimPropagateOptions{Mode: AnimPropagateModeLast}, []int{4}},
		{"before-end", AnimPropagateOptions{Mode: AnimPropagateModeBeforeEnd}, []int{2, 3}},
		{"to", AnimPropagateOptions{Mode: AnimPropagateModeTo, To: 1}, []int{2, 3, 4}},
		{"keys", AnimPropagateOptions{Mode: AnimPropagateModeKeys, At: []float64{0, 0.75}}, []int{0, 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.opts.Time, tc.opts.HasTime = 0.25, true
			tc.opts.Joints = []string{"Hips"}
			doc, rep, _ := apropRun(t, in, tc.opts)
			ch := abkdChannel(t, doc, "walk", 0, gltf.PathTranslation)
			if len(ch.Times) != 5 || rep.KeysInserted != 0 || rep.KeysEdited != len(tc.edited) || rep.ChannelsEdited != 1 {
				t.Fatalf("keys=%d report=%+v, want %d edits and no insert", len(ch.Times), rep, len(tc.edited))
			}
			for k := range 5 {
				want := abkdKey(src, k)
				for _, e := range tc.edited {
					if e == k {
						want = five
					}
				}
				abkdNear(t, tc.name+" key", abkdKey(ch, k), want, 1e-6, false)
			}
		})
	}
}

func TestAnimPropagateRotationKeepsHemisphere(t *testing.T) {
	doc, rep, _ := apropRun(t, abkdFixture(t), AnimPropagateOptions{Mode: AnimPropagateModeBeforeEnd, Time: 0.25, HasTime: true, Joints: []string{"Hips"}, Channels: "rotation"})
	ch := abkdChannel(t, doc, "walk", 0, gltf.PathRotation)
	want := asmtYawQuat(30)
	for _, k := range []int{2, 3} {
		abkdNear(t, "propagated rotation", abkdKey(ch, k), want[:], 1e-4, true)
	}
	abkdCheckRotations(t, ch, 1, 2, 3)
	if rep.KeysEdited != 2 || rep.MaxRotationDegDelta < 39.9 || rep.MaxRotationDegDelta > 40.1 {
		t.Fatalf("report = %+v, want 2 keys and a 40 degree largest change", rep)
	}
}

func TestAnimPropagateInsertsSourceKey(t *testing.T) {
	in := abkdFixture(t)
	doc, rep, _ := apropRun(t, in, AnimPropagateOptions{Mode: AnimPropagateModeNext, Time: 0.125, HasTime: true, Joints: []string{"Hips"}, Channels: "translation"})
	ch := abkdChannel(t, doc, "walk", 0, gltf.PathTranslation)
	if rep.KeysInserted != 1 || rep.KeysEdited != 1 || len(ch.Times) != 6 || ch.Times[1] != 0.125 {
		t.Fatalf("times=%v report=%+v, want a key inserted at 0.125", ch.Times, rep)
	}
	pose := []float32{0.5, 1, 0}
	abkdNear(t, "inserted key", abkdKey(ch, 1), pose, 1e-6, false)
	abkdNear(t, "propagated key", abkdKey(ch, 2), pose, 1e-6, false)
	abkdNear(t, "untouched key", abkdKey(ch, 3), []float32{2, 3, 0}, 0, false)
	for _, at := range []float32{0.125, 0.2, 0.25} {
		abkdNear(t, "held pose", animcore.EvalFlatChannel("translation", "LINEAR", ch.Times, ch.Values, 3, at), pose, 1e-4, false)
	}
}

func TestAnimPropagateRestClearsKeys(t *testing.T) {
	in := abkdFixture(t)
	restQ := asmtYawQuat(45)
	apropSetRest(t, in, 1, map[string]any{"rotation": restQ[:], "scale": []float32{2, 2, 2}})
	orig := asmtLoadGLB(t, in)

	doc, rep, _ := apropRun(t, in, AnimPropagateOptions{Mode: AnimPropagateModeKeys, At: []float64{0.5, 0.75}, Rest: true, Joints: []string{"Head"}})
	if rep.Source != "rest" || rep.KeysEdited != 4 || rep.ChannelsEdited != 2 || rep.Time != nil {
		t.Fatalf("report = %+v, want 2 keys on each of 2 channels", rep)
	}
	rot := abkdChannel(t, doc, "walk", 1, gltf.PathRotation)
	scl := abkdChannel(t, doc, "walk", 1, gltf.PathScale)
	origRot := abkdChannel(t, orig, "walk", 1, gltf.PathRotation)
	for _, k := range []int{2, 3} {
		abkdNear(t, "cleared rotation", abkdKey(rot, k), restQ[:], 1e-4, true)
		abkdNear(t, "cleared scale", abkdKey(scl, k), []float32{2, 2, 2}, 0, false)
	}
	for _, k := range []int{0, 1, 4} {
		abkdNear(t, "kept rotation", abkdKey(rot, k), abkdKey(origRot, k), 0, false)
	}
	abkdCheckRotations(t, rot, 2, 3)
	// The hips channels, outside -joints, are copied bit for bit.
	for _, path := range []gltf.TargetPath{gltf.PathTranslation, gltf.PathRotation} {
		a, b := abkdChannel(t, doc, "walk", 0, path), abkdChannel(t, orig, "walk", 0, path)
		for i := range b.Values {
			if a.Values[i] != b.Values[i] {
				t.Fatalf("%s value %d changed: %v -> %v", path, i, b.Values[i], a.Values[i])
			}
		}
	}

	// From a time, rest also clears the key at that time.
	doc, rep, _ = apropRun(t, in, AnimPropagateOptions{Mode: AnimPropagateModeTo, Time: 0.25, HasTime: true, To: 0.5, Rest: true, Joints: []string{"Hips"}, Channels: "translation"})
	ch := abkdChannel(t, doc, "walk", 0, gltf.PathTranslation)
	if rep.KeysEdited != 2 || rep.KeysInserted != 0 {
		t.Fatalf("report = %+v, want the keys at 0.25 and 0.5 cleared", rep)
	}
	for k, want := range [][]float32{{0, 0, 0}, {0, 0, 0}, {0, 0, 0}, {3, 1, 0}} {
		abkdNear(t, "translation", abkdKey(ch, k), want, 0, false)
	}
}

func TestAnimPropagateDeterministic(t *testing.T) {
	in := abkdFixture(t)
	opts := AnimPropagateOptions{Mode: AnimPropagateModeHeld, Time: 0.4, HasTime: true}
	_, _, a := apropRun(t, in, opts)
	_, _, b := apropRun(t, in, opts)
	ab, _ := os.ReadFile(a)
	bb, _ := os.ReadFile(b)
	if !bytes.Equal(ab, bb) {
		t.Fatal("two runs wrote different bytes")
	}
}

func TestAnimPropagateErrors(t *testing.T) {
	in := abkdFixture(t)
	out := filepath.Join(t.TempDir(), "out.glb")
	for _, tc := range []struct {
		opts AnimPropagateOptions
		want string
	}{
		{AnimPropagateOptions{Mode: "sideways", Time: 0, HasTime: true}, "unknown mode"},
		{AnimPropagateOptions{Mode: AnimPropagateModeNext}, "source time is required"},
		{AnimPropagateOptions{Mode: AnimPropagateModeTo, Time: 0.5, HasTime: true, To: 0.25}, "end time"},
		{AnimPropagateOptions{Mode: AnimPropagateModeKeys, Time: 0.5, HasTime: true}, "go together"},
		{AnimPropagateOptions{Mode: AnimPropagateModeNext, Time: 1, HasTime: true}, "selects no key"},
		{AnimPropagateOptions{Mode: AnimPropagateModeNext, Time: 0, HasTime: true, Joints: []string{"Tail"}}, "no node matches Tail"},
		{AnimPropagateOptions{Clip: "", Mode: AnimPropagateModeNext, Time: 0, HasTime: true}, "name one with -clip"},
	} {
		opts := tc.opts
		if opts.Clip == "" && !strings.Contains(tc.want, "-clip") {
			opts.Clip = "walk"
		}
		if _, err := PropagatePoseGLB(in, out, opts); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("PropagatePoseGLB(%+v) error = %v, want %q", opts, err, tc.want)
		}
	}
}
