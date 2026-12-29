package animrootmotion

import (
	"bytes"
	"math"
	"path/filepath"
	"strings"
	"testing"
)

func TestFCurveStackGeneratorPolynomial(t *testing.T) {
	glb := afcvRampGLB(t, 24, 0, 1)
	// Additive on X only: x = t + 0.5 + 0.01*f + 0.001*f^2 at frame f; Y and Z stay 0.
	doc, _, _ := afcvRun(t, glb, FCurveStackOptions{Clip: "walk", Paths: "translation", Node: "Hips", Modifiers: afcvMods(t, "generator:c0=0.5,c1=0.01,c2=0.001,additive=true,index=0")})
	ch := doc.Animations[0].Channels[0]
	for _, f := range []float64{0, 5, 12, 24} {
		v := afcvKey(t, ch, f/24)
		want := f/24 + 0.5 + 0.01*f + 0.001*f*f
		if math.Abs(float64(v[0])-want) > 1e-4 || v[1] != 0 || v[2] != 0 {
			t.Fatalf("frame %g: %v, want x=%g and y=z=0", f, v, want)
		}
	}

	// Blender's default replaces every component with y = frame.
	doc, rep, _ := afcvRun(t, glb, FCurveStackOptions{Clip: "walk", Paths: "translation", Node: "Hips", Modifiers: afcvMods(t, "generator")})
	if got := rep.Modifiers[0].Coefficients; len(got) != 2 || got[0] != 0 || got[1] != 1 {
		t.Fatalf("default coefficients = %v, want [0 1]", got)
	}
	if v := afcvKey(t, doc.Animations[0].Channels[0], 0.5); math.Abs(float64(v[0])-12) > 1e-4 || math.Abs(float64(v[2])-12) > 1e-4 {
		t.Fatalf("default generator at frame 12: %v, want 12 on every axis", v)
	}
}

func TestFCurveStackGeneratorRotation(t *testing.T) {
	glb := afcvRampGLB(t, 24, 0, 1, addpTestChannel{node: 0, path: "rotation", times: []float32{0, 1}, vals: []float32{0, 0, 0, 1, 0, 0, 0, 1}})
	// A local turn about Y of 0.05 rad per frame, from identity.
	doc, _, _ := afcvRun(t, glb, FCurveStackOptions{Clip: "walk", Paths: "rotation", Modifiers: afcvMods(t, "generator:c1=0.05,index=1")})
	ch := doc.Animations[0].Channels[1]
	for _, f := range []float64{0, 6, 24} {
		q := afcvKey(t, ch, f/24)
		half := 0.05 * f / 2
		if math.Abs(float64(q[1])-math.Sin(half)) > 1e-4 || math.Abs(float64(q[3])-math.Cos(half)) > 1e-4 || q[0] != 0 || q[2] != 0 {
			t.Fatalf("frame %g: q = %v, want %g rad about Y", f, q, 0.05*f)
		}
	}

	dir := t.TempDir()
	in := addpWriteTemp(t, dir, "in.glb", glb)
	_, err := ApplyFCurveStackGLB(in, filepath.Join(dir, "out.glb"), FCurveStackOptions{Paths: "rotation", Modifiers: afcvMods(t, "generator:index=3")})
	if err == nil || !strings.Contains(err.Error(), "index 3") {
		t.Fatalf("rotation index 3: err = %v, want a range error", err)
	}
}

func TestFCurveStackInfluenceAndRange(t *testing.T) {
	glb := afcvRampGLB(t, 24, 0, 1)
	// +1 on Y over frames 6-18 at half influence, ramping in over 4 frames and out over 2.
	doc, _, _ := afcvRun(t, glb, FCurveStackOptions{Clip: "walk", Paths: "translation", Node: "Hips", Modifiers: afcvMods(t, "generator:c0=1,c1=0,additive=true,index=1,influence=0.5,start=6,end=18,blendin=4,blendout=2")})
	ch := doc.Animations[0].Channels[0]
	for f, want := range map[float64]float64{0: 0, 5: 0, 6: 0, 8: 0.25, 10: 0.5, 12: 0.5, 16: 0.5, 17: 0.25, 18: 0, 20: 0} {
		if v := afcvKey(t, ch, f/24); math.Abs(float64(v[1])-want) > 1e-4 || math.Abs(float64(v[0])-f/24) > 1e-4 {
			t.Fatalf("frame %g: %v, want y=%g with x untouched", f, v, want)
		}
	}

	// Stepped inside frames 8-16 only: holds there, follows the ramp elsewhere.
	doc, _, _ = afcvRun(t, glb, FCurveStackOptions{Clip: "walk", Paths: "translation", Node: "Hips", Modifiers: afcvMods(t, "stepped:step=4,start=8,end=16")})
	ch = doc.Animations[0].Channels[0]
	for f, held := range map[float64]float64{3: 3, 9: 8, 11: 8, 13: 12, 15: 12, 17: 17} {
		if v := afcvKey(t, ch, f/24); math.Abs(float64(v[0])-held/24) > 1e-4 {
			t.Fatalf("frame %g: x = %g, want the key of frame %g", f, v[0], held)
		}
	}

	// Rotations slerp: half influence of a 0.4 rad turn is 0.2 rad.
	rot := afcvRampGLB(t, 24, 0, 1, addpTestChannel{node: 0, path: "rotation", times: []float32{0, 1}, vals: []float32{0, 0, 0, 1, 0, 0, 0, 1}})
	doc, _, _ = afcvRun(t, rot, FCurveStackOptions{Clip: "walk", Paths: "rotation", Modifiers: afcvMods(t, "generator:c0=0.4,c1=0,index=2,influence=0.5")})
	if q := afcvKey(t, doc.Animations[0].Channels[1], 0.5); math.Abs(float64(q[2])-math.Sin(0.1)) > 1e-4 || math.Abs(float64(q[3])-math.Cos(0.1)) > 1e-4 {
		t.Fatalf("half-influence turn: q = %v, want 0.2 rad about Z", q)
	}
}

func TestFCurveStackGeneratorDeterministic(t *testing.T) {
	glb := afcvRampGLB(t, 30, 0, 2)
	opts := FCurveStackOptions{Modifiers: afcvMods(t, "noise:strength=0.2,start=10,end=40,blendin=5,blendout=5", "generator:c1=0.002,additive=true,influence=0.7")}
	_, _, a := afcvRun(t, glb, opts)
	_, _, b := afcvRun(t, glb, opts)
	if !bytes.Equal(a, b) {
		t.Fatal("same input and options wrote different GLBs")
	}
}

func TestParseFCurveModifierSharedErrors(t *testing.T) {
	for _, spec := range []string{"generator:c10=1", "generator:index=-1", "generator:additive=maybe", "noise:influence=2", "stepped:start=10,end=5", "noise:blendin=2", "noise:start=0,end=4,blendin=3,blendout=2", "cycles:blendout=-1", "stepped:additive=true"} {
		if _, err := ParseFCurveModifier(spec); err == nil {
			t.Errorf("ParseFCurveModifier(%q) succeeded, want error", spec)
		}
	}
	m, err := ParseFCurveModifier("generator:c2=3")
	if err != nil || len(m.Coefficients) != 3 || m.Coefficients[0] != 0 || m.Coefficients[1] != 0 || m.Coefficients[2] != 3 {
		t.Fatalf("generator:c2=3 = %+v, %v; want coefficients [0 0 3]", m, err)
	}
}

func TestFCurveModifierWeightMatchesBlender(t *testing.T) {
	worst := 0.0
	for i, c := range loadDriverFmodGolden(t).FmodWeight {
		m := FCurveModifier{Kind: FCurveGenerator, Influence: c.Influence, Start: c.Start, End: c.End, BlendIn: c.BlendIn, BlendOut: c.BlendOut}
		for _, f := range c.Frames {
			got := m.afcvWeight(f[0])
			worst = max(worst, math.Abs(got-f[1]))
			if math.Abs(got-f[1]) > 1e-6 {
				t.Errorf("case %d frame %g: weight %g, Blender gives %g", i, f[0], got, f[1])
			}
		}
	}
	t.Logf("max error %.3g", worst)
}

// TestFCurveSteppedHoldsWholeBlocks steps a curve every 7 frames at key times rounded to float32, whose frames land just before the whole ones: each frame that starts a block takes its own value and not the block's before.
func TestFCurveSteppedHoldsWholeBlocks(t *testing.T) {
	line := func(t float64) []float64 { return []float64{t * 30} }
	m := FCurveModifier{Kind: FCurveStepped, Step: 7}
	half := m
	w := 0.999999
	half.Influence = &w
	for name, curve := range map[string]afcvCurve{"full": afcvStepped(line, m, 30), "weighted": afcvSteppedWeighted(line, half, 30)} {
		for f := 0; f <= 14000; f += 7 {
			if got := curve(float64(float32(float64(f) / 30)))[0]; math.Abs(got-float64(f)) > 0.01 {
				t.Fatalf("%s: frame %d holds frame %.3f", name, f, got)
			}
		}
	}
}
