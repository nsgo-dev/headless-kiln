package cli

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderpasses"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
)

// rig.cutscene.yaml moves a body with an animation track, bends its leg with an ik track, turns its head with an aim track and swings its tail with a spring track, the track kinds whose pose could depend on what was posed before.
var (
	rigScene = filepath.Join("testdata", "rig.scene.yaml")
	rigCut   = filepath.Join("testdata", "rig.cutscene.yaml")
)

// smoke.cutscene.yaml slides the source of a smoke domain, whose grids depend on every pose the scene was stepped through, so its sub-frames must stay serial.
var (
	smokeScene = filepath.Join("testdata", "smoke.scene.yaml")
	smokeCut   = filepath.Join("testdata", "smoke.cutscene.yaml")
)

// withSubframeMode sets subframeMode for the rest of the test.
func withSubframeMode(t *testing.T, mode int) {
	t.Helper()
	prev := subframeMode
	subframeMode = mode
	t.Cleanup(func() { subframeMode = prev })
}

// TestSubframePosesIndependentOfHistory checks the premise of parallel sub-frames: a replica posed straight at a sub-frame time is posed exactly as the main scene is after every sub-frame before it, for animation, ik, aim and spring tracks.
func TestSubframePosesIndependentOfHistory(t *testing.T) {
	c := &common{size: size{W: 64, H: 36}, ss: 1, anim: rigCut, fps: 12}
	serial, err := loadRenderInputs(rigScene, c)
	if err != nil {
		t.Fatal(err)
	}
	var times []time.Duration
	for n := 1; n <= serial.clip.Frames; n++ {
		times = append(times, renderanime.SubFrameTimes(serial.clip.Time(n), serial.clip.Length(), serial.clip.FPS, 4, 1, false)...)
	}
	ids := make([]string, 0, len(serial.sc.Built.Objects))
	for id := range serial.sc.Built.Objects {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for k, tk := range times {
		serial.clip.Pose(tk)
		fresh, err := loadRenderInputs(rigScene, c)
		if err != nil {
			t.Fatal(err)
		}
		fresh.clip.Pose(tk)
		for _, id := range ids {
			want := serial.sc.Built.Objects[id].WorldMatrix()
			got := fresh.sc.Built.Objects[id].WorldMatrix()
			if got != want {
				t.Fatalf("sample %d at %v: %q posed fresh has world matrix %v, after the earlier samples %v", k, tk, id, got, want)
			}
		}
	}
}

// TestParallelSubframesMatchSerial renders -motion-blur 4 with every sub-frame on the main scene and with sub-frames spread over replicas, and requires byte-identical files for each output format, including the linear EXR whose accumulator depends on sample order.
func TestParallelSubframesMatchSerial(t *testing.T) {
	cases := []struct {
		name       string
		scene, cut string
		extra      []string
	}{
		{"png", rigScene, rigCut, []string{"-format", "png"}},
		{"png16", rigScene, rigCut, []string{"-format", "png16"}},
		{"exr", rigScene, rigCut, []string{"-format", "exr"}},
		{"stereo", rigScene, rigCut, []string{"-format", "png", "-stereo", "sbs"}},
		{"smoke", smokeScene, smokeCut, []string{"-format", "png"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			renderWith := func(mode int) []byte {
				withSubframeMode(t, mode)
				out := filepath.Join(t.TempDir(), "mb"+renderpasses.FormatExt(tc.extra[1]))
				args := append([]string{"render", tc.scene, "-anim", tc.cut, "-t", "0.25", "-fps", "12", "-size", "64x36", "-motion-blur", "4", "-shutter", "1", "-o", out}, tc.extra...)
				if code, _, stderr := runCapture(t, args...); code != ExitOK {
					t.Fatalf("mode %d: exit %d, stderr=%s", mode, code, stderr)
				}
				data, err := os.ReadFile(out)
				if err != nil {
					t.Fatal(err)
				}
				return data
			}
			serial := renderWith(subframeSerial)
			parallel := renderWith(subframeParallel)
			if !bytes.Equal(serial, parallel) {
				t.Errorf("parallel sub-frames wrote a different %s file than serial ones", tc.name)
			}
		})
	}
}

// TestParallelSubframesMatchSerialFrames does the same for kiln frames, whose replicas are kept and reused across frames.
func TestParallelSubframesMatchSerialFrames(t *testing.T) {
	cases := []struct {
		name, scene, cut, format string
	}{
		{"png", rigScene, rigCut, "png"},
		{"exr", rigScene, rigCut, "exr"},
		{"smoke", smokeScene, smokeCut, "png"},
	}
	for _, tc := range cases {
		format := tc.format
		t.Run(tc.name, func(t *testing.T) {
			framesWith := func(mode int) string {
				withSubframeMode(t, mode)
				dir := t.TempDir()
				if code, _, stderr := runCapture(t, "frames", tc.scene, "-anim", tc.cut, "-fps", "12", "-size", "64x36", "-motion-blur", "5", "-only", "1,3,6", "-format", format, "-o", dir); code != ExitOK {
					t.Fatalf("mode %d: exit %d, stderr=%s", mode, code, stderr)
				}
				return dir
			}
			serial := framesWith(subframeSerial)
			parallel := framesWith(subframeParallel)
			ext := renderpasses.FormatExt(format)
			for _, n := range []int{1, 3, 6} {
				name := strings.TrimSuffix(mediaexr.FrameName(n), ".png") + ext
				want, err := os.ReadFile(filepath.Join(serial, name))
				if err != nil {
					t.Fatal(err)
				}
				got, err := os.ReadFile(filepath.Join(parallel, name))
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, want) {
					t.Errorf("frame %d: parallel sub-frames wrote a different file than serial ones", n)
				}
			}
		})
	}
}

// TestParallelSubframesGate checks when sub-frames go parallel by themselves.
func TestParallelSubframesGate(t *testing.T) {
	withSubframeMode(t, subframeAuto)
	pool := newSubframePool(nil)
	load := func(path string) *sceneclothedit1.Scene {
		in, err := loadRenderInputs(path, &common{size: size{W: 64, H: 36}, ss: 1})
		if err != nil {
			t.Fatal(err)
		}
		return in.sc
	}
	rig, smoke := load(rigScene), load(smokeScene)
	small := &common{size: size{W: 240, H: 135}, ss: 1}
	if got := parallelSubframes(nil, rig, small, &outputFlags{motionBlur: 4}); got != 0 {
		t.Errorf("no pool: %d replicas, want 0", got)
	}
	if got := parallelSubframes(pool, rig, small, &outputFlags{motionBlur: 1}); got != 0 {
		t.Errorf("-motion-blur 1: %d replicas, want 0", got)
	}
	if got := parallelSubframes(pool, rig, small, &outputFlags{motionBlur: 4, renderer: rendererPathtrace}); got != 0 {
		t.Errorf("path tracer: %d replicas, want 0", got)
	}
	if got := parallelSubframes(pool, rig, small, &outputFlags{motionBlur: 4, panorama: renderpasses.PanoramaEquirect}); got != 0 {
		t.Errorf("panorama: %d replicas, want 0", got)
	}
	if got := parallelSubframes(pool, rig, &common{size: size{W: 960, H: 540}, ss: 1}, &outputFlags{motionBlur: 4}); got != 0 {
		t.Errorf("960x540: %d replicas, want 0", got)
	}
	if got := parallelSubframes(pool, rig, &common{size: size{W: 480, H: 270}, ss: 2}, &outputFlags{motionBlur: 4}); got != 0 {
		t.Errorf("480x270 at -ss 2: %d replicas, want 0", got)
	}
	got := parallelSubframes(pool, rig, small, &outputFlags{motionBlur: 8})
	if got > maxSubframeReplicas || got == 1 {
		t.Errorf("240x135 with -motion-blur 8: %d replicas, want 0 or 2-%d", got, maxSubframeReplicas)
	}
	withSubframeMode(t, subframeParallel)
	if got := parallelSubframes(pool, rig, &common{size: size{W: 960, H: 540}, ss: 2}, &outputFlags{motionBlur: 3}); got != 3 {
		t.Errorf("forced parallel, -motion-blur 3: %d replicas, want 3", got)
	}
	if got := parallelSubframes(pool, smoke, small, &outputFlags{motionBlur: 3}); got != 0 {
		t.Errorf("forced parallel with a smoke domain: %d replicas, want 0", got)
	}
	withSubframeMode(t, subframeSerial)
	if got := parallelSubframes(pool, rig, small, &outputFlags{motionBlur: 8}); got != 0 {
		t.Errorf("forced serial: %d replicas, want 0", got)
	}
}

func TestSubframeGPUWork(t *testing.T) {
	a := newSampleAccumulator(1, 1, rendercore.FormatPNG)
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	a.add(img, nil, img, renderlookdev.Stats{GPUReadbacks: 2, GPULightSamples: 4, SamplesTraced: 10}, nil)
	a.add(img, nil, img, renderlookdev.Stats{GPUReadbacks: 3, GPULightSamples: 20, SamplesTraced: 16}, nil)
	if a.last.GPUReadbacks != 5 || a.last.GPULightSamples != 24 || a.last.SamplesTraced != 26 {
		t.Fatalf("lost subframe work: %+v", a.last)
	}
}
