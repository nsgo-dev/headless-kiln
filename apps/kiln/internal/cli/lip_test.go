package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/game/pkg/sound"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authormorph"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

func writeVRMTestHeadGLB(t *testing.T, path string) {
	t.Helper()
	writeShapeTestHeadGLB(t, path, []string{"aa", "ih", "ou", "ee", "oh", "blink"})
}

// writeShapeTestHeadGLB writes a sphere head carrying one small morph target per name.
func writeShapeTestHeadGLB(t *testing.T, path string, names []string) {
	t.Helper()
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("head")
	_ = root.AddChild(n)

	const rings, segs = 12, 16
	const radius, cy = 0.5, 1.0
	var pos, nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		y := math.Cos(phi)
		sinP := math.Sin(phi)
		for s := 0; s < segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			x := sinP * math.Sin(theta)
			z := sinP * math.Cos(theta)
			pos = append(pos, math3d.Vec3{X: float32(x * radius), Y: float32(cy + y*radius), Z: float32(z * radius)})
			nrm = append(nrm, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}.Norm())
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			sNext := (s + 1) % segs
			a := uint32(r*segs + s)
			b := uint32((r+1)*segs + s)
			c := uint32((r+1)*segs + sNext)
			d := uint32(r*segs + sNext)
			idx = append(idx, a, b, c, a, c, d)
		}
	}

	d := &scenemodel.Drawable{
		Node:   n,
		Object: "head",
		Parts: []scenemodel.Part{{
			Mesh:       render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx},
			MeshID:     1,
			Material:   scenemodel.Material{BaseColor: math3d.Vec4{X: 0.85, Y: 0.72, Z: 0.62, W: 1}, Roughness: 0.5},
			MaterialID: 1,
		}},
	}
	targets := make([]scenemodel.MorphTarget, len(names))
	for i, name := range names {
		deltas := make([]math3d.Vec3, len(pos))
		deltas[0] = math3d.Vec3{Y: -0.02 * float32(i+1)}
		targets[i] = scenemodel.MorphTarget{Name: name, Positions: deltas}
	}
	if err := d.SetMorphTargets(0, targets); err != nil {
		t.Fatal(err)
	}

	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"head": n},
		Drawables: []*scenemodel.Drawable{d},
		Meshes:    1,
		Materials: 1,
	}
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLipCLITextAutoMorphTimelineAndReload(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "bare-head.glb")
	out := filepath.Join(dir, "bare-head-lip.glb")
	tlPath := filepath.Join(dir, "lipsync.json")
	writeMorphTestHeadGLB(t, src, false)

	// Without -auto-morph, a bare head fails cleanly.
	code, _, stderr := runCapture(t, "lip", "-text", "Hello adventurer!", "-o", out, src)
	if code != ExitFailed {
		t.Fatalf("expected ExitFailed on bare mesh without -auto-morph, got %d (stderr=%s)", code, stderr)
	}

	// With -auto-morph and -timeline, generates facial pack and bakes lip-sync clip + timeline JSON.
	code, stdout, stderr := runCapture(t,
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
	if code != ExitOK {
		t.Fatalf("lip -auto-morph failed (%d): %s", code, stderr)
	}

	var res lipResult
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
	writeVRMTestHeadGLB(t, src)

	cues := "0.0:SIL,0.2:AA,0.4:OH,0.6:PP,0.8:SIL"
	code, stdout, stderr := runCapture(t,
		"lip",
		"-cues", cues,
		"-clip-name", "greeting",
		"-no-blinks",
		"-o", out1,
		src,
	)
	if code != ExitOK {
		t.Fatalf("lip -cues run 1 failed (%d): %s", code, stderr)
	}
	if !strings.Contains(stdout, `clip "greeting"`) || !strings.Contains(stdout, "scheme=vrm") || !strings.Contains(stdout, "0 blinks") {
		t.Fatalf("unexpected text output:\n%s", stdout)
	}

	code, _, stderr = runCapture(t,
		"lip",
		"-cues", cues,
		"-clip-name", "greeting",
		"-no-blinks",
		"-o", out2,
		src,
	)
	if code != ExitOK {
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
	if code, _, _ := runCapture(t, "lip", src); code != ExitUsage {
		t.Fatalf("expected ExitUsage when neither -text nor -cues given, got %d", code)
	}
	if code, _, _ := runCapture(t, "lip", "-text", "Hi", "-cues", cues, src); code != ExitUsage {
		t.Fatalf("expected ExitUsage when both -text and -cues given, got %d", code)
	}
	if code, _, _ := runCapture(t, "lip", "-text", "Hi", "-o", filepath.Join(dir, "bad.obj"), src); code != ExitUsage {
		t.Fatalf("expected ExitUsage for non-.glb -o, got %d", code)
	}
}

// writeVoiceTestWAV writes 0.3 s of silence, an "ah"-like 120 Hz harmonic tone until 0.6 s and silence until 0.9 s.
func writeVoiceTestWAV(t *testing.T, path string) {
	t.Helper()
	const rate = 16000
	samples := make([]float64, int(0.9*rate))
	for i := int(0.3 * rate); i < int(0.6*rate); i++ {
		tt := float64(i) / rate
		var v float64
		for h := 1; h*120 < 4000; h++ {
			f := float64(h * 120)
			a := 1/(1+math.Pow((f-750)/70, 2)) + 0.6/(1+math.Pow((f-1200)/70, 2)) + 0.01
			v += a * math.Sin(2*math.Pi*f*tt)
		}
		samples[i] = 0.2 * v
	}
	data, err := sound.EncodeWAV(samples, rate, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLipCLIAudioExportCuesRoundTripAndSet(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "face.glb")
	wav := filepath.Join(dir, "line.wav")
	cuesPath := filepath.Join(dir, "cues.json")
	fromAudio := filepath.Join(dir, "audio.glb")
	fromCues := filepath.Join(dir, "cues.glb")
	writeShapeTestHeadGLB(t, src, append(slices.Clone(scenecore1.VisemeShapeNames), scenecore1.ARKitShapeNames...))
	writeVoiceTestWAV(t, wav)

	code, stdout, stderr := runCapture(t, "lip", "-audio", wav, "-text", "Ah.", "-export-cues", cuesPath, "-o", fromAudio, "-json", src)
	if code != ExitOK {
		t.Fatalf("lip -audio failed (%d): %s", code, stderr)
	}
	var res lipResult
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

	if code, _, stderr := runCapture(t, "lip", "-cues", cuesPath, "-o", fromCues, src); code != ExitOK {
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

	code, stdout, stderr = runCapture(t, "lip", "-audio", wav, "-set", "arkit", "-o", filepath.Join(dir, "arkit.glb"), "-json", src)
	if code != ExitOK {
		t.Fatalf("lip -set arkit failed (%d): %s", code, stderr)
	}
	res = lipResult{}
	if err := json.Unmarshal([]byte(stdout), &res); err != nil || res.Scheme != "arkit" || res.AudioReport.Aligned {
		t.Fatalf("lip -set arkit: %+v, %v", res, err)
	}

	for _, args := range [][]string{
		{"-audio", wav, "-cues", cuesPath},
		{"-audio", wav, "-smooth", "-1"},
		{"-audio", wav, "-set", "vrm"},
		{"-audio", wav, "-export-cues", filepath.Join(dir, "cues.txt")},
	} {
		if code, _, _ := runCapture(t, append(append([]string{"lip"}, args...), "-o", filepath.Join(dir, "bad.glb"), src)...); code != ExitUsage {
			t.Errorf("lip %v: exit %d, want usage error", args, code)
		}
	}
}
