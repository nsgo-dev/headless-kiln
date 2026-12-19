package animimport

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animslice"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// asliceMake3sGLB builds a 3.0s animated GLB with linear translation along X (0 -> 3.0m)
// and Y-axis quaternion rotation (0 -> 180 deg) across 4 keyframes at t = 0, 1, 2, 3s.
func asliceMake3sGLB(t *testing.T, extraAnims ...testAnimSpec) []byte {
	t.Helper()
	times := []float32{0, 1, 2, 3}
	trans := []float32{
		0, 0, 0,
		1, 0, 0,
		2, 0, 0,
		3, 0, 0,
	}
	rotY := func(deg float64) (float32, float32, float32, float32) {
		half := deg * math.Pi / 360.0
		return 0, float32(math.Sin(half)), 0, float32(math.Cos(half))
	}
	var rots []float32
	for _, deg := range []float64{0, 60, 120, 180} {
		x, y, z, w := rotY(deg)
		rots = append(rots, x, y, z, w)
	}

	anims := []testAnimSpec{
		{
			name: "mocap_full",
			channels: []testChannelSpec{
				{
					node:          0,
					path:          "translation",
					interpolation: "LINEAR",
					times:         times,
					values:        trans,
				},
				{
					node:          1,
					path:          "rotation",
					interpolation: "LINEAR",
					times:         times,
					values:        rots,
				},
			},
		},
	}
	anims = append(anims, extraAnims...)
	return buildTestAnimatedGLB(t, anims)
}

func asliceAssertNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %.6f, want %.6f (tol %.6f)", label, got, want, tol)
	}
}

func asliceAssertQuatNear(t *testing.T, label string, got []float32, wantDegY float64, tolDeg float64) {
	t.Helper()
	half := wantDegY * math.Pi / 360.0
	want := animcore.Quat64{X: 0, Y: math.Sin(half), Z: 0, W: math.Cos(half)}.Norm()
	g := animcore.Quat64{X: float64(got[0]), Y: float64(got[1]), Z: float64(got[2]), W: float64(got[3])}.Norm()
	errDeg := animcore.QuatAngleDeg64(g, want)
	if errDeg > tolDeg {
		t.Fatalf("%s quaternion error = %.4f deg (got %v, want rotY %.2f deg)", label, errDeg, got, wantDegY)
	}
}

func TestAnimSliceList(t *testing.T) {
	glb := asliceMake3sGLB(t, testAnimSpec{
		name: "bonus",
		channels: []testChannelSpec{
			{
				node:          0,
				path:          "translation",
				interpolation: "LINEAR",
				times:         []float32{0, 0.5},
				values:        []float32{0, 0, 0, 0, 1, 0},
			},
		},
	})

	rep, err := animslice.ListGLBAnimClips(glb)
	if err != nil {
		t.Fatalf("ListGLBAnimClips: %v", err)
	}
	if rep.InputClips != 2 || rep.OutputClips != 2 || len(rep.Clips) != 2 {
		t.Fatalf("unexpected clip counts: %+v", rep)
	}
	c0 := rep.Clips[0]
	if c0.Index != 0 || c0.Name != "mocap_full" || c0.Channels != 2 || c0.Keyframes != 4 {
		t.Fatalf("unexpected clip[0]: %+v", c0)
	}
	asliceAssertNear(t, "clip[0].duration", c0.Duration, 3.0, 1e-5)

	c1 := rep.Clips[1]
	if c1.Index != 1 || c1.Name != "bonus" || c1.Channels != 1 || c1.Keyframes != 2 {
		t.Fatalf("unexpected clip[1]: %+v", c1)
	}
	asliceAssertNear(t, "clip[1].duration", c1.Duration, 0.5, 1e-5)
}

func TestAnimSliceSplitAndKeepSource(t *testing.T) {
	glb := asliceMake3sGLB(t)
	specs, err := animslice.ParseAnimSplitSpecs("idle:0-1.0,walk:1.0-2.5,jump:2.5-3.0")
	if err != nil {
		t.Fatalf("ParseAnimSplitSpecs: %v", err)
	}

	outGLB, rep, err := animslice.ProcessGLBAnimClips(glb, animslice.AnimClipOptions{
		Split: specs,
	})
	if err != nil {
		t.Fatalf("ProcessGLBAnimClips split: %v", err)
	}
	if rep.InputClips != 1 || rep.OutputClips != 3 || len(rep.Clips) != 3 {
		t.Fatalf("unexpected report counts: %+v", rep)
	}

	wantNames := []string{"idle", "walk", "jump"}
	wantDurs := []float64{1.0, 1.5, 0.5}
	wantStartX := []float64{0.0, 1.0, 2.5}
	wantEndX := []float64{1.0, 2.5, 3.0}
	wantStartDeg := []float64{0.0, 60.0, 150.0}
	wantEndDeg := []float64{60.0, 150.0, 180.0}

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(doc.Animations) != 3 {
		t.Fatalf("expected 3 animations, got %d", len(doc.Animations))
	}
	if len(doc.Meshes) != 1 || len(doc.Skins) != 1 || len(doc.Materials) != 1 {
		t.Fatalf("non-animation data not preserved: meshes=%d skins=%d mats=%d", len(doc.Meshes), len(doc.Skins), len(doc.Materials))
	}

	for i, a := range doc.Animations {
		if a.Name != wantNames[i] {
			t.Fatalf("clip[%d] name = %q, want %q", i, a.Name, wantNames[i])
		}
		asliceAssertNear(t, wantNames[i]+" report dur", rep.Clips[i].Duration, wantDurs[i], 1e-5)
		if len(a.Channels) != 2 {
			t.Fatalf("clip[%d] channels = %d, want 2", i, len(a.Channels))
		}
		for _, ch := range a.Channels {
			asliceAssertNear(t, wantNames[i]+" start time", float64(ch.Times[0]), 0.0, 1e-6)
			asliceAssertNear(t, wantNames[i]+" end time", float64(ch.Times[len(ch.Times)-1]), wantDurs[i], 1e-5)
			switch ch.Path {
			case gltf.PathTranslation:
				asliceAssertNear(t, wantNames[i]+" start X", float64(ch.Values[0]), wantStartX[i], 1e-5)
				asliceAssertNear(t, wantNames[i]+" end X", float64(ch.Values[(len(ch.Times)-1)*3]), wantEndX[i], 1e-5)
			case gltf.PathRotation:
				asliceAssertQuatNear(t, wantNames[i]+" start rot", ch.Values[0:4], wantStartDeg[i], 0.05)
				last := (len(ch.Times) - 1) * 4
				asliceAssertQuatNear(t, wantNames[i]+" end rot", ch.Values[last:last+4], wantEndDeg[i], 0.05)
			}
		}
	}

	// Byte determinism check.
	outGLB2, _, err := animslice.ProcessGLBAnimClips(glb, animslice.AnimClipOptions{Split: specs})
	if err != nil {
		t.Fatalf("second split run: %v", err)
	}
	if !bytes.Equal(outGLB, outGLB2) {
		t.Fatal("ProcessGLBAnimClips output is not byte-deterministic")
	}

	// KeepSource retains original clip alongside the 3 sliced clips.
	outKeep, repKeep, err := animslice.ProcessGLBAnimClips(glb, animslice.AnimClipOptions{
		Split:      specs,
		KeepSource: true,
	})
	if err != nil {
		t.Fatalf("ProcessGLBAnimClips keep-source: %v", err)
	}
	if repKeep.OutputClips != 4 || repKeep.Clips[0].Name != "mocap_full" || repKeep.Clips[1].Name != "idle" {
		t.Fatalf("unexpected keep-source report: %+v", repKeep)
	}
	docKeep, err := gltf.Load(outKeep, nil)
	if err != nil {
		t.Fatalf("gltf.Load keep-source: %v", err)
	}
	if len(docKeep.Animations) != 4 {
		t.Fatalf("expected 4 animations with keep-source, got %d", len(docKeep.Animations))
	}
}

func TestAnimSliceTrim(t *testing.T) {
	glb := asliceMake3sGLB(t)
	outGLB, rep, err := animslice.ProcessGLBAnimClips(glb, animslice.AnimClipOptions{
		Start:    0.5,
		HasStart: true,
		End:      2.0,
		HasEnd:   true,
	})
	if err != nil {
		t.Fatalf("ProcessGLBAnimClips trim: %v", err)
	}
	if rep.OutputClips != 1 {
		t.Fatalf("expected 1 clip, got %d", rep.OutputClips)
	}
	asliceAssertNear(t, "trimmed duration", rep.Clips[0].Duration, 1.5, 1e-5)

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load trimmed: %v", err)
	}
	for _, ch := range doc.Animations[0].Channels {
		asliceAssertNear(t, "trim start t", float64(ch.Times[0]), 0.0, 1e-6)
		asliceAssertNear(t, "trim end t", float64(ch.Times[len(ch.Times)-1]), 1.5, 1e-5)
		switch ch.Path {
		case gltf.PathTranslation:
			asliceAssertNear(t, "trim start X", float64(ch.Values[0]), 0.5, 1e-5)
			asliceAssertNear(t, "trim end X", float64(ch.Values[(len(ch.Times)-1)*3]), 2.0, 1e-5)
		case gltf.PathRotation:
			asliceAssertQuatNear(t, "trim start rot", ch.Values[0:4], 30.0, 0.05)
			last := (len(ch.Times) - 1) * 4
			asliceAssertQuatNear(t, "trim end rot", ch.Values[last:last+4], 120.0, 0.05)
		}
	}
}

func TestAnimSliceSpeed(t *testing.T) {
	glb := asliceMake3sGLB(t)

	// 2x speed halves duration: 3.0s -> 1.5s.
	outFast, repFast, err := animslice.ProcessGLBAnimClips(glb, animslice.AnimClipOptions{Speed: 2.0})
	if err != nil {
		t.Fatalf("speed 2.0: %v", err)
	}
	asliceAssertNear(t, "speed 2.0 duration", repFast.Clips[0].Duration, 1.5, 1e-5)
	if _, err := gltf.Load(outFast, nil); err != nil {
		t.Fatalf("gltf.Load speed 2.0: %v", err)
	}

	// 0.5x speed doubles duration: 3.0s -> 6.0s.
	outSlow, repSlow, err := animslice.ProcessGLBAnimClips(glb, animslice.AnimClipOptions{Speed: 0.5})
	if err != nil {
		t.Fatalf("speed 0.5: %v", err)
	}
	asliceAssertNear(t, "speed 0.5 duration", repSlow.Clips[0].Duration, 6.0, 1e-5)
	if _, err := gltf.Load(outSlow, nil); err != nil {
		t.Fatalf("gltf.Load speed 0.5: %v", err)
	}
}

func TestAnimSliceReverse(t *testing.T) {
	glb := asliceMake3sGLB(t)
	outGLB, rep, err := animslice.ProcessGLBAnimClips(glb, animslice.AnimClipOptions{Reverse: true})
	if err != nil {
		t.Fatalf("reverse: %v", err)
	}
	asliceAssertNear(t, "reversed duration", rep.Clips[0].Duration, 3.0, 1e-5)

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load reversed: %v", err)
	}
	for _, ch := range doc.Animations[0].Channels {
		asliceAssertNear(t, "rev start t", float64(ch.Times[0]), 0.0, 1e-6)
		asliceAssertNear(t, "rev end t", float64(ch.Times[len(ch.Times)-1]), 3.0, 1e-5)
		switch ch.Path {
		case gltf.PathTranslation:
			asliceAssertNear(t, "rev start X", float64(ch.Values[0]), 3.0, 1e-5)
			asliceAssertNear(t, "rev end X", float64(ch.Values[(len(ch.Times)-1)*3]), 0.0, 1e-5)
		case gltf.PathRotation:
			asliceAssertQuatNear(t, "rev start rot", ch.Values[0:4], 180.0, 0.05)
			last := (len(ch.Times) - 1) * 4
			asliceAssertQuatNear(t, "rev end rot", ch.Values[last:last+4], 0.0, 0.05)
		}
	}
}

func TestAnimSliceRenameAndPreserveOtherClips(t *testing.T) {
	glb := asliceMake3sGLB(t, testAnimSpec{
		name: "keep_me",
		channels: []testChannelSpec{
			{
				node:          0,
				path:          "translation",
				interpolation: "LINEAR",
				times:         []float32{0, 1},
				values:        []float32{0, 0, 0, 0, 2, 0},
			},
		},
	})

	outGLB, rep, err := animslice.ProcessGLBAnimClips(glb, animslice.AnimClipOptions{
		Clip:   "mocap_full",
		Rename: "run_fast",
	})
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if rep.InputClips != 2 || rep.OutputClips != 2 {
		t.Fatalf("unexpected clip counts: %+v", rep)
	}
	if rep.Clips[0].Name != "run_fast" || rep.Clips[1].Name != "keep_me" {
		t.Fatalf("unexpected clip names: %+v", rep.Clips)
	}

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load renamed: %v", err)
	}
	if doc.Animations[0].Name != "run_fast" || doc.Animations[1].Name != "keep_me" {
		t.Fatalf("unexpected glTF clip names: %q, %q", doc.Animations[0].Name, doc.Animations[1].Name)
	}
	asliceAssertNear(t, "untouched clip end Y", float64(doc.Animations[1].Channels[0].Values[4]), 2.0, 1e-5)
}
