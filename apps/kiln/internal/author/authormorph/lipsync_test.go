package authormorph

import (
	"bytes"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestTextToVisemesRulesAndPauses(t *testing.T) {
	cues, err := TextToVisemes("Hello adventurer, welcome to the tavern! Think, sheep, phone, moon, rain?", 150)
	if err != nil {
		t.Fatalf("TextToVisemes: %v", err)
	}
	if len(cues) < 15 {
		t.Fatalf("expected many viseme cues, got %d", len(cues))
	}
	if cues[0].Time != 0 || cues[0].Viseme != VisemeSIL {
		t.Fatalf("first cue = %+v, want 0:SIL", cues[0])
	}
	if cues[len(cues)-1].Viseme != VisemeSIL {
		t.Fatalf("last cue = %+v, want trailing SIL", cues[len(cues)-1])
	}

	// Verify timestamps are strictly non-decreasing and digraph visemes appear.
	seen := map[Viseme]bool{}
	silCount := 0
	for i, c := range cues {
		seen[c.Viseme] = true
		if c.Viseme == VisemeSIL {
			silCount++
		}
		if i > 0 && c.Time < cues[i-1].Time {
			t.Fatalf("cue %d time %g < prev %g", i, c.Time, cues[i-1].Time)
		}
	}
	// Check digraphs: "think" -> TH, "sheep" -> CH + IH + PP, "phone" -> FF, "moon" -> OU, "rain" -> E.
	for _, want := range []Viseme{VisemeTH, VisemeCH, VisemeFF, VisemeOU, VisemeIH, VisemeE, VisemePP} {
		if !seen[want] {
			t.Errorf("expected viseme %s in generated cues, got %v", want, seen)
		}
	}
	// Start SIL + punctuation pauses + trailing SIL.
	if silCount < 4 {
		t.Errorf("expected punctuation SIL pauses, got only %d SIL cues", silCount)
	}

	// Higher WPM produces shorter duration.
	fastCues, err := TextToVisemes("Hello adventurer, welcome to the tavern!", 220)
	if err != nil {
		t.Fatalf("TextToVisemes fast: %v", err)
	}
	slowCues, err := TextToVisemes("Hello adventurer, welcome to the tavern!", 100)
	if err != nil {
		t.Fatalf("TextToVisemes slow: %v", err)
	}
	if !(fastCues[len(fastCues)-1].Time < slowCues[len(slowCues)-1].Time) {
		t.Fatalf("expected 220 wpm (%gs) < 100 wpm (%gs)", fastCues[len(fastCues)-1].Time, slowCues[len(slowCues)-1].Time)
	}

	// Deterministic across calls.
	cues2, err := TextToVisemes("Hello adventurer, welcome to the tavern! Think, sheep, phone, moon, rain?", 150)
	if err != nil {
		t.Fatalf("TextToVisemes repeat: %v", err)
	}
	if !slices.Equal(cues, cues2) {
		t.Fatal("TextToVisemes is not deterministic")
	}
}

func TestParseVisemeCues(t *testing.T) {
	cues, err := ParseVisemeCues("0.0:SIL, 0.2:AA, 0.4:viseme_O, 0.6:pp, 0.8:sil")
	if err != nil {
		t.Fatalf("ParseVisemeCues: %v", err)
	}
	want := []VisemeCue{
		{Time: 0.0, Viseme: VisemeSIL},
		{Time: 0.2, Viseme: VisemeAA},
		{Time: 0.4, Viseme: VisemeOH},
		{Time: 0.6, Viseme: VisemePP},
		{Time: 0.8, Viseme: VisemeSIL},
	}
	if !slices.Equal(cues, want) {
		t.Fatalf("got %+v, want %+v", cues, want)
	}

	badSpecs := []string{
		"",
		"0.0",
		"-0.1:AA",
		"0.5:AA,0.2:OH",
		"0.0:UNKNOWN",
	}
	for _, spec := range badSpecs {
		if _, err := ParseVisemeCues(spec); err == nil {
			t.Errorf("ParseVisemeCues(%q) succeeded, want error", spec)
		}
	}
}

func TestMapVisemeTargetsAllSchemes(t *testing.T) {
	// 1. kiln morph -pack facial.
	facial := MapVisemeTargets(FacialMorphNames)
	if facial.Scheme != "facial" || !facial.HasSpeechTargets() {
		t.Fatalf("facial map = %+v, want scheme=facial with speech targets", facial)
	}
	if len(facial.BlinkTargets) != 2 {
		t.Fatalf("facial blink targets = %+v, want 2 (blink_l, blink_r)", facial.BlinkTargets)
	}
	if len(facial.Visemes[VisemeAA]) == 0 || len(facial.Visemes[VisemeOH]) == 0 {
		t.Fatalf("facial map missing AA or OH: %+v", facial.Visemes)
	}

	// 2. VRM target names.
	vrm := MapVisemeTargets([]string{"aa", "ih", "ou", "ee", "oh", "blink"})
	if vrm.Scheme != "vrm" || !vrm.HasSpeechTargets() {
		t.Fatalf("vrm map = %+v, want scheme=vrm with speech targets", vrm)
	}
	if len(vrm.BlinkTargets) != 1 || vrm.BlinkTargets[0].Name != "blink" {
		t.Fatalf("vrm blink targets = %+v, want [blink]", vrm.BlinkTargets)
	}

	// 3. ARKit target names.
	arkit := MapVisemeTargets([]string{
		"jawOpen", "mouthFunnel", "mouthPucker", "mouthSmileLeft", "mouthSmileRight",
		"mouthClose", "eyeBlinkLeft", "eyeBlinkRight",
	})
	if arkit.Scheme != "arkit" || !arkit.HasSpeechTargets() {
		t.Fatalf("arkit map = %+v, want scheme=arkit with speech targets", arkit)
	}
	if len(arkit.BlinkTargets) != 2 {
		t.Fatalf("arkit blink targets = %+v, want 2", arkit.BlinkTargets)
	}

	// 4. Oculus viseme_* names.
	oculus := MapVisemeTargets(scenecore1.VisemeShapeNames)
	if oculus.Scheme != "visemes" || !oculus.HasSpeechTargets() {
		t.Fatalf("oculus map = %+v, want scheme=visemes with speech targets", oculus)
	}

	// 5. Unrelated damage morph targets -> no speech targets.
	damage := MapVisemeTargets(DamageMorphNames)
	if damage.HasSpeechTargets() {
		t.Fatalf("expected damage targets not to match speech visemes, got %+v", damage)
	}
}

func TestSampleLipSyncCurvesSmoothBoundedAndBlinks(t *testing.T) {
	cues, err := ParseVisemeCues("0.0:SIL,0.3:AA,0.7:OH,1.1:IH,1.5:PP,2.0:SIL")
	if err != nil {
		t.Fatal(err)
	}
	tmap := MapVisemeTargets(FacialMorphNames)

	times, curves, blinks, dur := SampleLipSyncCurves(cues, tmap, 30, 1.5, 1.0, false)
	if dur != 2.0 {
		t.Fatalf("duration = %g, want 2.0", dur)
	}
	if len(times) < 60 {
		t.Fatalf("frame count = %d, want >= 60", len(times))
	}
	if len(blinks) == 0 {
		t.Fatal("expected periodic blinks with blinkInterval=1.0 on 2.0s clip")
	}

	// All weights must be finite and strictly within [0, 1] even with intensity=1.5.
	maxJaw := 0.0
	maxBlink := 0.0
	for name, vals := range curves {
		if len(vals) != len(times) {
			t.Fatalf("curve %q len=%d != times len=%d", name, len(vals), len(times))
		}
		for fi, v := range vals {
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
				t.Fatalf("curve %q frame %d out of [0,1]: %v", name, fi, v)
			}
			if name == "jaw_open" && v > maxJaw {
				maxJaw = v
			}
			if name == "blink_l" && v > maxBlink {
				maxBlink = v
			}
		}
	}
	if maxJaw < 0.5 {
		t.Fatalf("expected strong jaw_open weight on AA cue, got max %g", maxJaw)
	}
	if maxBlink < 0.8 {
		t.Fatalf("expected periodic blink peak near 1.0, got max %g", maxBlink)
	}

	// With noBlinks=true, blink curves remain 0 and blinks slice is empty.
	_, curvesNoBlink, noBlinksList, _ := SampleLipSyncCurves(cues, tmap, 30, 1.0, 1.0, true)
	if len(noBlinksList) != 0 {
		t.Fatalf("expected 0 blinks with noBlinks=true, got %v", noBlinksList)
	}
	for _, v := range curvesNoBlink["blink_l"] {
		if v != 0 {
			t.Fatalf("expected blink_l=0 with noBlinks=true, got %v", v)
		}
	}
}

func TestBakeLipSyncGLBRoundTripPreservesExistingAndDeterministic(t *testing.T) {
	b := makeSymmetricSphereBuilt(12, 16)
	d := b.Drawables[0]
	nVerts := len(d.Parts[0].Mesh.Positions)

	// Attach a simple skin so we verify skinning is preserved.
	joint := scene3d.NewNode("head_joint")
	_ = b.Layers["main"].AddChild(joint)
	d.Skin = &scenemodel.Skin{
		Joints:      []*scene3d.Node{joint},
		InverseBind: []math3d.Mat4{math3d.Mat4Identity()},
	}
	joints := make([][4]uint16, nVerts)
	weights := make([]math3d.Vec4, nVerts)
	for i := range nVerts {
		weights[i] = math3d.Vec4{X: 1}
	}
	d.Parts[0].Skin = &scenemodel.PartSkin{Joints: joints, Weights: weights}

	if _, err := GenerateMorphTargets(b, MorphGenOptions{
		Pack:     MorphPackFacial,
		Strength: 1.0,
		Normals:  true,
	}); err != nil {
		t.Fatalf("GenerateMorphTargets: %v", err)
	}

	baseGLB, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}

	// Append a pre-existing "idle" animation so we verify it is preserved.
	baseGLB, _, err = scenecore6.AppendGLBAnimations(baseGLB, []scenecore4.GLBNodeAnimation{{
		Name:  "idle",
		Times: []float32{0, 1},
		Channels: []scenecore2.GLBNodeChannel{{
			Node:          0,
			Path:          "translation",
			Values:        []float32{0, 0, 0, 0, 0.01, 0},
			Interpolation: "LINEAR",
		}},
	}})
	if err != nil {
		t.Fatalf("AppendGLBAnimations idle: %v", err)
	}

	opts := LipSyncOptions{
		Text:          "Hello adventurer, welcome to the tavern!",
		WPM:           150,
		FPS:           30,
		Intensity:     1.0,
		ClipName:      "lipsync",
		BlinkInterval: 1.5,
	}

	res1, err := BakeLipSyncGLB(baseGLB, opts)
	if err != nil {
		t.Fatalf("BakeLipSyncGLB run 1: %v", err)
	}
	res2, err := BakeLipSyncGLB(baseGLB, opts)
	if err != nil {
		t.Fatalf("BakeLipSyncGLB run 2: %v", err)
	}
	if !bytes.Equal(res1.GLB, res2.GLB) {
		t.Fatal("BakeLipSyncGLB output is not deterministic across identical runs")
	}

	// Reload GLB via gltf.Load and verify both animations, weights channel, and skin.
	doc, err := gltf.Load(res1.GLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load baked GLB: %v", err)
	}
	if len(doc.Skins) != 1 {
		t.Fatalf("skins count = %d, want 1", len(doc.Skins))
	}
	if len(doc.Animations) != 2 {
		t.Fatalf("animations count = %d, want 2 (idle + lipsync)", len(doc.Animations))
	}

	var foundIdle, foundLip bool
	for _, an := range doc.Animations {
		switch an.Name {
		case "idle":
			foundIdle = true
		case "lipsync":
			foundLip = true
			if len(an.Channels) != 1 {
				t.Fatalf("lipsync channel count = %d, want 1", len(an.Channels))
			}
			ch := an.Channels[0]
			if ch.Path != gltf.PathWeights {
				t.Fatalf("lipsync channel path = %v, want weights", ch.Path)
			}
			if ch.Stride != len(FacialMorphNames) {
				t.Fatalf("lipsync stride = %d, want %d", ch.Stride, len(FacialMorphNames))
			}
			if len(ch.Times) != res1.Timeline.FrameCount {
				t.Fatalf("lipsync keyframe count = %d, want %d", len(ch.Times), res1.Timeline.FrameCount)
			}
			nonZero := 0
			for _, v := range ch.Values {
				if v < 0 || v > 1 || math.IsNaN(float64(v)) {
					t.Fatalf("out-of-range weight %v in baked glTF channel", v)
				}
				if v > 0.05 {
					nonZero++
				}
			}
			if nonZero == 0 {
				t.Fatal("expected non-zero morph weights in baked lipsync channel")
			}
		}
	}
	if !foundIdle || !foundLip {
		t.Fatalf("expected both idle and lipsync clips, foundIdle=%v foundLip=%v", foundIdle, foundLip)
	}
}

func TestBakeLipSyncGLBVRMAndAutoMorph(t *testing.T) {
	// 1. Bare mesh without morph targets returns ErrNoFacialMorphTargets.
	bare := makeSymmetricSphereBuilt(10, 12)
	bareGLB, _, err := sceneexportglb.ExportGLB(bare, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = BakeLipSyncGLB(bareGLB, LipSyncOptions{Text: "Hello!", FPS: 30})
	if !errors.Is(err, ErrNoFacialMorphTargets) {
		t.Fatalf("expected ErrNoFacialMorphTargets, got %v", err)
	}

	// EnsureFacialMorphTargetsGLB adds facial targets automatically.
	morphedGLB, autoMorphed, err := EnsureFacialMorphTargetsGLB(bare)
	if err != nil {
		t.Fatalf("EnsureFacialMorphTargetsGLB: %v", err)
	}
	if !autoMorphed {
		t.Fatal("expected autoMorphed=true on bare mesh")
	}
	res, err := BakeLipSyncGLB(morphedGLB, LipSyncOptions{Text: "Hello!", FPS: 30})
	if err != nil {
		t.Fatalf("BakeLipSyncGLB after auto-morph: %v", err)
	}
	if res.Timeline.Scheme != "facial" {
		t.Fatalf("scheme = %q, want facial", res.Timeline.Scheme)
	}

	// 2. VRM-named mesh auto-maps aa/ih/ou/ee/oh/blink.
	vrmHead := makeSymmetricSphereBuilt(10, 12)
	d := vrmHead.Drawables[0]
	nVerts := len(d.Parts[0].Mesh.Positions)
	vrmNames := []string{"aa", "ih", "ou", "ee", "oh", "blink"}
	targets := make([]scenemodel.MorphTarget, len(vrmNames))
	for i, name := range vrmNames {
		pos := make([]math3d.Vec3, nVerts)
		pos[0] = math3d.Vec3{Y: -0.02 * float32(i+1)}
		targets[i] = scenemodel.MorphTarget{Name: name, Positions: pos}
	}
	if err := d.SetMorphTargets(0, targets); err != nil {
		t.Fatal(err)
	}
	vrmGLB, _, err := sceneexportglb.ExportGLB(vrmHead, nil)
	if err != nil {
		t.Fatal(err)
	}
	vrmRes, err := BakeLipSyncGLB(vrmGLB, LipSyncOptions{
		Cues: []VisemeCue{
			{Time: 0.0, Viseme: VisemeSIL},
			{Time: 0.2, Viseme: VisemeAA},
			{Time: 0.4, Viseme: VisemeOH},
			{Time: 0.6, Viseme: VisemeSIL},
		},
		FPS:           30,
		BlinkInterval: 0.5,
	})
	if err != nil {
		t.Fatalf("BakeLipSyncGLB VRM: %v", err)
	}
	if vrmRes.Timeline.Scheme != "vrm" {
		t.Fatalf("vrm scheme = %q, want vrm", vrmRes.Timeline.Scheme)
	}
	if !slices.Contains(vrmRes.Timeline.MappedTargets, "aa") || !slices.Contains(vrmRes.Timeline.MappedTargets, "oh") {
		t.Fatalf("unexpected VRM mapped targets: %v", vrmRes.Timeline.MappedTargets)
	}
}
