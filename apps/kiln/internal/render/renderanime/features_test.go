package renderanime

import (
	"errors"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TestFXAAFromScene checks that FXAAAuto follows environment.antialiasing and FXAAOn/FXAAOff override it.
func TestFXAAFromScene(t *testing.T) {
	base, err := os.ReadFile(filepath.Join("testdata", "basic.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		aa   string
		mode rendercore.FXAAMode
		want rendercore.FXAAMode
	}{
		{"", rendercore.FXAAAuto, rendercore.FXAAOff},
		{"none", rendercore.FXAAAuto, rendercore.FXAAOff},
		{"fxaa", rendercore.FXAAAuto, rendercore.FXAAOn},
		{"msaa2x", rendercore.FXAAAuto, rendercore.FXAAOff},
		{"msaa4x", rendercore.FXAAAuto, rendercore.FXAAOff},
		{"fxaa", rendercore.FXAAOff, rendercore.FXAAOff},
		{"none", rendercore.FXAAOn, rendercore.FXAAOn},
	} {
		t.Run(tc.aa, func(t *testing.T) {
			src := string(base)
			if tc.aa != "" {
				src = strings.Replace(src, "environment:\n", "environment:\n  antialiasing: "+tc.aa+"\n", 1)
			}
			s := newSession(t, buildScene(t, []byte(src), "basic.scene.yaml"), rendercore.Options{W: 16, H: 9, FXAA: tc.mode})
			if got := s.Options().FXAA; got != tc.want {
				t.Errorf("aa=%q mode=%v: resolved FXAA=%v, want %v", tc.aa, tc.mode, got, tc.want)
			}
			_, st := frame(t, s)
			if st.FXAA != (tc.want == rendercore.FXAAOn) {
				t.Errorf("Stats.FXAA = %v, want %v", st.FXAA, tc.want == rendercore.FXAAOn)
			}
		})
	}
}

// TestFXAAGoldenAndEdges checks #22: golden fxaa.png, intermediate colours increasing on silhouette edges, flat regions unchanged, stacking with MSAA+SS, and ErrEmptyRender unchanged.
func TestFXAAGoldenAndEdges(t *testing.T) {
	b := loadBasic(t)
	sOff := newSession(t, b, rendercore.Options{W: 64, H: 36, FXAA: rendercore.FXAAOff})
	sOn := newSession(t, b, rendercore.Options{W: 64, H: 36, FXAA: rendercore.FXAAOn})
	imgOff, _ := frame(t, sOff)
	imgOn, stOn := frame(t, sOn)
	if !stOn.FXAA {
		t.Fatal("Stats.FXAA = false, want true")
	}
	// Parity with render3d.ApplyFXAA directly.
	direct := render3d.ApplyFXAA(imgOff, render3d.DefaultFXAAOptions())
	if PixelHash(imgOn) != PixelHash(direct) {
		t.Errorf("Session FXAA hash %s != direct ApplyFXAA %s", PixelHash(imgOn), PixelHash(direct))
	}
	assertGolden(t, "fxaa", imgOn)

	// Count pixels that changed (edges) vs unchanged (flat regions).
	changed, unchanged := 0, 0
	distinctOff := map[color.RGBA]bool{}
	distinctOn := map[color.RGBA]bool{}
	for y := range 36 {
		for x := range 64 {
			a, c := imgOff.RGBAAt(x, y), imgOn.RGBAAt(x, y)
			distinctOff[a] = true
			distinctOn[c] = true
			if a != c {
				changed++
			} else {
				unchanged++
			}
		}
	}
	if changed == 0 {
		t.Error("FXAA changed 0 pixels")
	}
	if unchanged == 0 {
		t.Error("FXAA changed every pixel; flat regions should stay unchanged")
	}
	if len(distinctOn) <= len(distinctOff) {
		t.Errorf("distinct colours with FXAA (%d) did not exceed without FXAA (%d)", len(distinctOn), len(distinctOff))
	}

	// Stacking FXAA with MSAA 4 and SS 2 must succeed cleanly.
	sStack := newSession(t, b, rendercore.Options{W: 32, H: 18, MSAA: 4, SS: 2, FXAA: rendercore.FXAAOn})
	_, stStack := frame(t, sStack)
	if !stStack.FXAA || stStack.MSAA != 4 || stStack.SS != 2 {
		t.Errorf("stacked stats = %+v", stStack)
	}

	// ErrEmptyRender still triggers with FXAA on.
	sEmpty := newSession(t, buildScene(t, []byte(awayScene), "away.scene.yaml"), rendercore.Options{W: 16, H: 9, FXAA: rendercore.FXAAOn})
	cam, _ := sEmpty.Camera()
	if _, _, err := sEmpty.Frame(cam); !errors.Is(err, rendercore.ErrEmptyRender) {
		t.Errorf("empty frame with FXAA: err = %v, want ErrEmptyRender", err)
	}
}

const fogShaftsScene = `version: 4
name: shafts
environment:
  ambientColor: '#a8b8d0'
  ambientIntensity: 0.3
  tonemapping: aces
layers:
  - name: world
    objects:
      - id: cam
        y: 2.3
        posZ: 7.5
        rotX: -0.14
        camera:
          fov: 52
          near: 0.1
          far: 80
          current: true
      - id: sun
        rotX: -0.65
        rotY: -0.55
        light:
          kind: directional
          color: '#fff0d8'
          intensity: 2.1
          shadows: true
      - id: floor
        y: -0.1
        posZ: -3
        scaleX: 24
        scaleY: 0.2
        scaleZ: 24
        mesh: box
      - id: pillar
        x: 0.2
        y: 1.8
        posZ: -4.2
        scaleY: 3.6
        mesh: cylinder
      - id: mist
        y: 1.05
        posZ: -2.6
        scaleX: 11.5
        scaleY: 2.1
        scaleZ: 8.5
        fogVolume:
          shape: box
          density: 0.36
          color: '#88b4c8'
          heightFalloff: 0.75
          edgeFade: 0.22
          anisotropy: 0.35
`

// TestFogVolumeLightShafts covers #18: FogShadowSamples validation, golden render at 4 samples, darker shadowed mist than 0 samples, and determinism.
func TestFogVolumeLightShafts(t *testing.T) {
	b := buildScene(t, []byte(fogShaftsScene), "shafts.scene.yaml")
	for _, bad := range []int{-1, render3d.MaxFogVolumeShadowSamples + 1} {
		if s, err := NewSession(b, rendercore.Options{W: 16, H: 9, FogShadowSamples: bad}); err == nil {
			s.Close()
			t.Errorf("FogShadowSamples=%d succeeded, want error", bad)
		} else if !strings.Contains(err.Error(), "0..8") {
			t.Errorf("FogShadowSamples=%d error %q does not name 0..8", bad, err)
		}
	}

	s0 := newSession(t, b, rendercore.Options{W: 64, H: 36, FogShadowSamples: 0})
	s4 := newSession(t, b, rendercore.Options{W: 64, H: 36, FogShadowSamples: 4})
	img0, st0 := frame(t, s0)
	img4, st4 := frame(t, s4)
	if st0.FogShadowSamples != 0 || st4.FogShadowSamples != 4 {
		t.Fatalf("stats fogShadowSamples = %d / %d, want 0 / 4", st0.FogShadowSamples, st4.FogShadowSamples)
	}
	if PixelHash(img0) == PixelHash(img4) {
		t.Fatal("FogShadowSamples 4 produced identical pixels to 0; expected directional light shafts")
	}
	// Shadowed fog pixels should be darker overall with shafts on.
	darker := 0
	for y := range 36 {
		for x := range 64 {
			a, c := img0.RGBAAt(x, y), img4.RGBAAt(x, y)
			lumA := int(a.R) + int(a.G) + int(a.B)
			lumC := int(c.R) + int(c.G) + int(c.B)
			if lumC+6 < lumA {
				darker++
			}
		}
	}
	if darker < 10 {
		t.Errorf("only %d pixels darkened with light shafts on, want at least 10", darker)
	}
	// Determinism.
	img4b, _ := frame(t, s4)
	if PixelHash(img4) != PixelHash(img4b) {
		t.Error("fog shafts render is not deterministic across repeated frames")
	}
	assertGolden(t, "fog-shafts", img4)
}
