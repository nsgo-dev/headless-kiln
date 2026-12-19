package animimport

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func asplMake3sGLB(t *testing.T, extraAnims ...testAnimSpec) []byte {
	t.Helper()
	times := []float32{0, 1, 2, 3}
	trans := []float32{
		0, 0, 0,
		1, 0, 0,
		2, 0, 0,
		3, 0, 0,
	}
	scale := []float32{
		1, 1, 1,
		2, 2, 2,
		3, 3, 3,
		4, 4, 4,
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
			name: "Take 001",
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
				{
					node:          0,
					path:          "scale",
					interpolation: "LINEAR",
					times:         times,
					values:        scale,
				},
			},
		},
	}
	anims = append(anims, extraAnims...)
	return buildTestAnimatedGLB(t, anims)
}

func asplWriteTempGLB(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatalf("write temp glb %s: %v", p, err)
	}
	return p
}

func asplAssertNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Fatalf("%s = %.6f, want %.6f (tol %.6f)", label, got, want, tol)
	}
}

func asplAssertQuatDegY(t *testing.T, label string, got []float32, wantDegY, tolDeg float64) {
	t.Helper()
	if len(got) < 4 {
		t.Fatalf("%s: short quat %v", label, got)
	}
	half := wantDegY * math.Pi / 360.0
	want := animcore.Quat64{X: 0, Y: math.Sin(half), Z: 0, W: math.Cos(half)}.Norm()
	g := animcore.Quat64{X: float64(got[0]), Y: float64(got[1]), Z: float64(got[2]), W: float64(got[3])}.Norm()
	errDeg := animcore.QuatAngleDeg64(g, want)
	if errDeg > tolDeg {
		t.Fatalf("%s quat error = %.4f deg (got %v, want rotY %.2f deg)", label, errDeg, got[:4], wantDegY)
	}
}

func TestAnimSplitThreeClipsAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := asplWriteTempGLB(t, dir, "monolith.glb", asplMake3sGLB(t))
	outPath := filepath.Join(dir, "split.glb")

	ranges, err := ParseAnimSplitRanges("idle:0-1.2,walk:1.2-2.0,attack:2.0-2.8")
	if err != nil {
		t.Fatalf("ParseAnimSplitRanges: %v", err)
	}

	opts := DefaultAnimSplitOptions()
	opts.Ranges = ranges
	rep, err := SplitAnimGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("SplitAnimGLB: %v", err)
	}

	if rep.SourceClip != "Take 001" {
		t.Fatalf("SourceClip = %q, want %q", rep.SourceClip, "Take 001")
	}
	if rep.ClipsCreated != 3 || rep.TotalAnimations != 3 || len(rep.Clips) != 3 {
		t.Fatalf("unexpected report counts: %+v", rep)
	}

	wantNames := []string{"idle", "walk", "attack"}
	wantDurs := []float64{1.2, 0.8, 0.8}
	for i := range wantNames {
		c := rep.Clips[i]
		if c.Name != wantNames[i] {
			t.Fatalf("Clips[%d].Name = %q, want %q", i, c.Name, wantNames[i])
		}
		asplAssertNear(t, "report duration", c.Duration, wantDurs[i], 1e-5)
		if c.Channels != 3 {
			t.Fatalf("Clips[%d].Channels = %d, want 3", i, c.Channels)
		}
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(doc.Animations) != 3 {
		t.Fatalf("len(doc.Animations) = %d, want 3", len(doc.Animations))
	}
	for i, a := range doc.Animations {
		if a.Name != wantNames[i] {
			t.Fatalf("doc.Animations[%d].Name = %q, want %q", i, a.Name, wantNames[i])
		}
		if len(a.Channels) != 3 {
			t.Fatalf("doc.Animations[%d] channels = %d, want 3", i, len(a.Channels))
		}
		for _, ch := range a.Channels {
			asplAssertNear(t, a.Name+" start time", float64(ch.Times[0]), 0.0, 1e-5)
			asplAssertNear(t, a.Name+" end time", float64(ch.Times[len(ch.Times)-1]), wantDurs[i], 1e-5)
		}
	}
}

func TestAnimSplitExactMidFrameInterpolation(t *testing.T) {
	dir := t.TempDir()
	inPath := asplWriteTempGLB(t, dir, "monolith.glb", asplMake3sGLB(t))
	outPath := filepath.Join(dir, "mid.glb")

	// 0.25s..2.75s falls strictly between keyframes 0, 1, 2, 3s.
	// Expected at t=0.25: trans=(0.25,0,0), scale=(1.25,1.25,1.25), rotY=15 deg.
	// Expected at t=2.75: trans=(2.75,0,0), scale=(3.75,3.75,3.75), rotY=165 deg.
	opts := DefaultAnimSplitOptions()
	opts.Ranges = []AnimSplitRange{{Name: "mid", Start: 0.25, End: 2.75}}

	rep, err := SplitAnimGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("SplitAnimGLB: %v", err)
	}
	if rep.Clips[0].Keyframes != 4 {
		// Boundary start (0.25->0), interior t=1 (->0.75), interior t=2 (->1.75), boundary end (2.75->2.5).
		t.Fatalf("Keyframes = %d, want 4", rep.Clips[0].Keyframes)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	anim0 := doc.Animations[0]
	for _, ch := range anim0.Channels {
		last := len(ch.Times) - 1
		switch ch.Path {
		case gltf.PathTranslation:
			asplAssertNear(t, "trans start X", float64(ch.Values[0]), 0.25, 1e-5)
			asplAssertNear(t, "trans end X", float64(ch.Values[last*3]), 2.75, 1e-5)
		case gltf.PathScale:
			asplAssertNear(t, "scale start X", float64(ch.Values[0]), 1.25, 1e-5)
			asplAssertNear(t, "scale end X", float64(ch.Values[last*3]), 3.75, 1e-5)
		case gltf.PathRotation:
			asplAssertQuatDegY(t, "rot start", ch.Values[0:4], 15.0, 0.05)
			asplAssertQuatDegY(t, "rot end", ch.Values[last*4:last*4+4], 165.0, 0.05)
		}
	}
}

func TestAnimSplitFramesAndFPS(t *testing.T) {
	ranges, err := ParseAnimSplitFrames("idle:0-36,walk:36-60,attack:60-84", 30)
	if err != nil {
		t.Fatalf("ParseAnimSplitFrames: %v", err)
	}
	if len(ranges) != 3 {
		t.Fatalf("len(ranges) = %d, want 3", len(ranges))
	}
	asplAssertNear(t, "idle start", ranges[0].Start, 0.0, 1e-9)
	asplAssertNear(t, "idle end", ranges[0].End, 1.2, 1e-9)
	asplAssertNear(t, "walk start", ranges[1].Start, 1.2, 1e-9)
	asplAssertNear(t, "walk end", ranges[1].End, 2.0, 1e-9)
	asplAssertNear(t, "attack start", ranges[2].Start, 2.0, 1e-9)
	asplAssertNear(t, "attack end", ranges[2].End, 2.8, 1e-9)

	dir := t.TempDir()
	inPath := asplWriteTempGLB(t, dir, "frames.glb", asplMake3sGLB(t))
	outPath := filepath.Join(dir, "frames_out.glb")

	opts := DefaultAnimSplitOptions()
	opts.Ranges = ranges
	rep, err := SplitAnimGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("SplitAnimGLB: %v", err)
	}
	if rep.ClipsCreated != 3 {
		t.Fatalf("ClipsCreated = %d, want 3", rep.ClipsCreated)
	}
	asplAssertNear(t, "idle duration", rep.Clips[0].Duration, 1.2, 1e-5)
	asplAssertNear(t, "walk duration", rep.Clips[1].Duration, 0.8, 1e-5)
	asplAssertNear(t, "attack duration", rep.Clips[2].Duration, 0.8, 1e-5)
}

func TestAnimSplitKeepSourceAndUntouchedClips(t *testing.T) {
	extra := testAnimSpec{
		name: "blink",
		channels: []testChannelSpec{
			{
				node:          0,
				path:          "translation",
				interpolation: "LINEAR",
				times:         []float32{0, 0.5},
				values:        []float32{0, 0, 0, 0, 2, 0},
			},
		},
	}
	dir := t.TempDir()
	inPath := asplWriteTempGLB(t, dir, "multi.glb", asplMake3sGLB(t, extra))
	outPath := filepath.Join(dir, "keep.glb")

	opts := DefaultAnimSplitOptions()
	opts.SourceClip = "Take 001"
	opts.KeepSource = true
	opts.Ranges = []AnimSplitRange{
		{Name: "idle", Start: 0, End: 1.0},
		{Name: "walk", Start: 1.0, End: 2.0},
	}

	rep, err := SplitAnimGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("SplitAnimGLB: %v", err)
	}
	// Original Take 001 + idle + walk + untouched blink = 4 animations.
	if rep.ClipsCreated != 2 || rep.TotalAnimations != 4 {
		t.Fatalf("unexpected counts: %+v", rep)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	wantNames := []string{"Take 001", "idle", "walk", "blink"}
	if len(doc.Animations) != len(wantNames) {
		t.Fatalf("len(doc.Animations) = %d, want %d", len(doc.Animations), len(wantNames))
	}
	for i, want := range wantNames {
		if doc.Animations[i].Name != want {
			t.Fatalf("Animations[%d].Name = %q, want %q", i, doc.Animations[i].Name, want)
		}
	}
}

func TestAnimSplitZeroStartFalse(t *testing.T) {
	dir := t.TempDir()
	inPath := asplWriteTempGLB(t, dir, "monolith.glb", asplMake3sGLB(t))
	outPath := filepath.Join(dir, "nonzero.glb")

	rep, err := SplitAnimGLB(inPath, outPath, AnimSplitOptions{
		Ranges:    []AnimSplitRange{{Name: "walk", Start: 1.2, End: 2.0}},
		ZeroStart: false,
	})
	if err != nil {
		t.Fatalf("SplitAnimGLB: %v", err)
	}
	asplAssertNear(t, "duration", rep.Clips[0].Duration, 0.8, 1e-5)

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	ch := doc.Animations[0].Channels[0]
	asplAssertNear(t, "preserved start time", float64(ch.Times[0]), 1.2, 1e-5)
	asplAssertNear(t, "preserved end time", float64(ch.Times[len(ch.Times)-1]), 2.0, 1e-5)
}

func TestAnimSplitDeterministicBytes(t *testing.T) {
	dir := t.TempDir()
	inPath := asplWriteTempGLB(t, dir, "monolith.glb", asplMake3sGLB(t))
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	ranges, err := ParseAnimSplitRanges("idle:0-1.2,walk:1.2-2.0,attack:2.0-2.8")
	if err != nil {
		t.Fatalf("ParseAnimSplitRanges: %v", err)
	}
	opts := DefaultAnimSplitOptions()
	opts.Ranges = ranges

	if _, err := SplitAnimGLB(inPath, out1, opts); err != nil {
		t.Fatalf("first SplitAnimGLB: %v", err)
	}
	if _, err := SplitAnimGLB(inPath, out2, opts); err != nil {
		t.Fatalf("second SplitAnimGLB: %v", err)
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("output GLB is not byte-deterministic (len %d vs %d)", len(b1), len(b2))
	}
}

func TestAnimSplitInvalidSpecsAndErrors(t *testing.T) {
	badRanges := []string{
		"",
		"idle",
		"idle:0",
		":0-1",
		"idle:0-",
		"idle:-1-2",
		"idle:2-1",
		"idle:1-1",
		"idle:a-b",
		"idle:0-1,",
		"idle:0-1, ,walk:1-2",
	}
	for _, spec := range badRanges {
		if _, err := ParseAnimSplitRanges(spec); err == nil {
			t.Errorf("ParseAnimSplitRanges(%q) unexpectedly succeeded", spec)
		}
	}

	if _, err := ParseAnimSplitFrames("idle:0-30", 0); err == nil {
		t.Error("ParseAnimSplitFrames with fps=0 unexpectedly succeeded")
	}
	if _, err := ParseAnimSplitFrames("idle:0-30", -24); err == nil {
		t.Error("ParseAnimSplitFrames with fps=-24 unexpectedly succeeded")
	}
	if _, err := ParseAnimSplitFrames("idle:30-10", 30); err == nil {
		t.Error("ParseAnimSplitFrames with end < start unexpectedly succeeded")
	}

	dir := t.TempDir()
	inPath := asplWriteTempGLB(t, dir, "monolith.glb", asplMake3sGLB(t))
	outPath := filepath.Join(dir, "err.glb")

	// Empty ranges.
	if _, err := SplitAnimGLB(inPath, outPath, AnimSplitOptions{}); err == nil {
		t.Error("SplitAnimGLB with empty ranges unexpectedly succeeded")
	}
	// Missing source clip.
	if _, err := SplitAnimGLB(inPath, outPath, AnimSplitOptions{
		SourceClip: "nonexistent",
		Ranges:     []AnimSplitRange{{Name: "idle", Start: 0, End: 1}},
	}); err == nil {
		t.Error("SplitAnimGLB with nonexistent clip unexpectedly succeeded")
	}
	// Range end exceeds clip duration (3.0s).
	if _, err := SplitAnimGLB(inPath, outPath, AnimSplitOptions{
		Ranges: []AnimSplitRange{{Name: "over", Start: 2.0, End: 5.0}},
	}); err == nil {
		t.Error("SplitAnimGLB with end > duration unexpectedly succeeded")
	}
}
