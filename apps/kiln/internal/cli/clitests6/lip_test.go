package clitests6

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestLipCLITextAutoMorphTimelineAndReload(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "bare-head.glb")
	out := filepath.Join(dir, "bare-head-lip.glb")
	tlPath := filepath.Join(dir, "lipsync.json")
	clitest2.WriteMorphTestHeadGLB(t, src, false)

	// Without -auto-morph, a bare head fails cleanly.
	code, _, stderr := clitest1.RunCapture(t, "lip", "-text", "Hello adventurer!", "-o", out, src)
	if code != clicore.ExitFailed {
		t.Fatalf("expected ExitFailed on bare mesh without -auto-morph, got %d (stderr=%s)", code, stderr)
	}

	// With -auto-morph and -timeline, generates facial pack and bakes lip-sync clip + timeline JSON.
	code, stdout, stderr := clitest1.RunCapture(t,
		"lip",
		"-text", "Hello adventurer, welcome to the tavern!",
		"-wpm", "150",
		"-fps", "30",
		"-blink-interval", "1.5",
		"-auto-morph",
		"-o", out,
		"-timeline", tlPath,
		"-json",
		src,
	)
	if code != clicore.ExitOK {
		t.Fatalf("lip -auto-morph failed (%d): %s", code, stderr)
	}

	var res cliassemble3.LipResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal lip json: %v\n%s", err, stdout)
	}
	if !res.OK || res.File != out || res.Bytes <= 0 || !res.AutoMorphed {
		t.Fatalf("unexpected lipResult: %+v", res)
	}
	if res.ClipName != "lipsync" || res.FPS != 30 || res.Scheme != "facial" {
		t.Fatalf("unexpected clip metadata: %+v", res)
	}
	if res.TimelineFile != tlPath || res.CueCount < 10 || res.BlinkCount == 0 {
		t.Fatalf("unexpected timeline/cue/blink counts: %+v", res)
	}

	// Verify timeline JSON file.
	tlRaw, err := os.ReadFile(tlPath)
	if err != nil {
		t.Fatalf("read timeline json: %v", err)
	}
	var tl authormorph.LipSyncTimeline
	if err := json.Unmarshal(tlRaw, &tl); err != nil {
		t.Fatalf("unmarshal timeline json: %v", err)
	}
	if tl.FrameCount != len(tl.Times) || tl.FrameCount == 0 {
		t.Fatalf("invalid timeline frame count: %+v", tl)
	}
	if len(tl.Curves["jaw_open"]) != tl.FrameCount {
		t.Fatalf("missing or wrong-length jaw_open curve in timeline")
	}

	// Reload baked GLB via gltf.Load and verify weights channel.
	outBytes, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load baked GLB: %v", err)
	}
	if len(doc.Animations) != 1 || doc.Animations[0].Name != "lipsync" {
		t.Fatalf("unexpected animations in baked GLB: %+v", doc.Animations)
	}
	if len(doc.Animations[0].Channels) != 1 || doc.Animations[0].Channels[0].Path != gltf.PathWeights {
		t.Fatalf("expected 1 weights channel, got %+v", doc.Animations[0].Channels)
	}
}

func TestLipCLICuesVRMNoBlinksAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "vrm-head.glb")
	out1 := filepath.Join(dir, "vrm-lip-1.glb")
	out2 := filepath.Join(dir, "vrm-lip-2.glb")
	clitest4.WriteVRMTestHeadGLB(t, src)

	cues := "0.0:SIL,0.2:AA,0.4:OH,0.6:PP,0.8:SIL"
	code, stdout, stderr := clitest1.RunCapture(t,
		"lip",
		"-cues", cues,
		"-clip-name", "greeting",
		"-no-blinks",
		"-o", out1,
		src,
	)
	if code != clicore.ExitOK {
		t.Fatalf("lip -cues run 1 failed (%d): %s", code, stderr)
	}
	if !strings.Contains(stdout, `clip "greeting"`) || !strings.Contains(stdout, "scheme=vrm") || !strings.Contains(stdout, "0 blinks") {
		t.Fatalf("unexpected text output:\n%s", stdout)
	}

	code, _, stderr = clitest1.RunCapture(t,
		"lip",
		"-cues", cues,
		"-clip-name", "greeting",
		"-no-blinks",
		"-o", out2,
		src,
	)
	if code != clicore.ExitOK {
		t.Fatalf("lip -cues run 2 failed (%d): %s", code, stderr)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatal("lip -cues output GLB is not deterministic across identical runs")
	}

	// Usage error checks.
	if code, _, _ := clitest1.RunCapture(t, "lip", src); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage when neither -text nor -cues given, got %d", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "lip", "-text", "Hi", "-cues", cues, src); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage when both -text and -cues given, got %d", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "lip", "-text", "Hi", "-o", filepath.Join(dir, "bad.obj"), src); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for non-.glb -o, got %d", code)
	}
}

func TestLipCLIAudioExportCuesRoundTripAndSet(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "face.glb")
	wav := filepath.Join(dir, "line.wav")
	cuesPath := filepath.Join(dir, "cues.json")
	fromAudio := filepath.Join(dir, "audio.glb")
	fromCues := filepath.Join(dir, "cues.glb")
	clitest2.WriteShapeTestHeadGLB(t, src, append(slices.Clone(scenecore1.VisemeShapeNames), scenecore1.ARKitShapeNames...))
	clitest2.WriteVoiceTestWAV(t, wav)

	code, stdout, stderr := clitest1.RunCapture(t, "lip", "-audio", wav, "-text", "Ah.", "-export-cues", cuesPath, "-o", fromAudio, "-json", src)
	if code != clicore.ExitOK {
		t.Fatalf("lip -audio failed (%d): %s", code, stderr)
	}
	var res cliassemble3.LipResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout)
	}
	if res.Audio != wav || res.AudioReport == nil || !res.AudioReport.Aligned || res.CuesFile != cuesPath || res.Scheme != "visemes" {
		t.Fatalf("unexpected result: %+v", res)
	}
	raw, err := os.ReadFile(cuesPath)
	if err != nil {
		t.Fatal(err)
	}
	cues, err := authormorph.ParseVisemeCuesJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	var order []authormorph.Viseme
	for _, c := range cues {
		if len(order) == 0 || order[len(order)-1] != c.Viseme {
			order = append(order, c.Viseme)
		}
	}
	if want := []authormorph.Viseme{authormorph.VisemeSIL, authormorph.VisemeAA, authormorph.VisemeSIL}; !slices.Equal(order, want) {
		t.Fatalf("cue order %v, want %v", order, want)
	}

	if code, _, stderr := clitest1.RunCapture(t, "lip", "-cues", cuesPath, "-o", fromCues, src); code != clicore.ExitOK {
		t.Fatalf("lip -cues %s failed (%d): %s", cuesPath, code, stderr)
	}
	a, err := os.ReadFile(fromAudio)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(fromCues)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("-export-cues read back through -cues bakes a different GLB")
	}

	code, stdout, stderr = clitest1.RunCapture(t, "lip", "-audio", wav, "-set", "arkit", "-o", filepath.Join(dir, "arkit.glb"), "-json", src)
	if code != clicore.ExitOK {
		t.Fatalf("lip -set arkit failed (%d): %s", code, stderr)
	}
	res = cliassemble3.LipResult{}
	if err := json.Unmarshal([]byte(stdout), &res); err != nil || res.Scheme != "arkit" || res.AudioReport.Aligned {
		t.Fatalf("lip -set arkit: %+v, %v", res, err)
	}

	for _, args := range [][]string{
		{"-audio", wav, "-cues", cuesPath},
		{"-audio", wav, "-smooth", "-1"},
		{"-audio", wav, "-set", "vrm"},
		{"-audio", wav, "-export-cues", filepath.Join(dir, "cues.txt")},
	} {
		if code, _, _ := clitest1.RunCapture(t, append(append([]string{"lip"}, args...), "-o", filepath.Join(dir, "bad.glb"), src)...); code != clicore.ExitUsage {
			t.Errorf("lip %v: exit %d, want usage error", args, code)
		}
	}
}
