package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

func writeVRMTestHeadGLB(t *testing.T, path string) {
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
	vrmNames := []string{"aa", "ih", "ou", "ee", "oh", "blink"}
	targets := make([]scenemodel.MorphTarget, len(vrmNames))
	for i, name := range vrmNames {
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
	data, _, err := scene.ExportGLB(b, nil)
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
	var tl author.LipSyncTimeline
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
