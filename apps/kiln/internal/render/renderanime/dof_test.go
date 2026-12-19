package renderanime

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
)

// dofScene is the basic scene with depth of field on its camera, focused on the ball; env replaces the environment's tonemapping line.
func dofScene(t *testing.T, maxBlur int, env string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "basic.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	s := strings.Replace(string(data), "          current: true\n", fmt.Sprintf("          current: true\n          dof:\n            focusDistance: 6\n            maxBlur: %d\n", maxBlur), 1)
	return []byte(strings.Replace(s, "  tonemapping: aces\n", env, 1))
}

// TestDOFRendersEveryFormat renders a depth-of-field camera through every output path: the 8-bit PNG path used to fail because the scene renderer drew RGBA8 into the post stack's RGBA16Float scene target.
func TestDOFRendersEveryFormat(t *testing.T) {
	envs := map[string]string{
		"aces":     "  tonemapping: aces\n",
		"none":     "",
		"ssr":      "  tonemapping: aces\n  ssr:\n    maxSteps: 16\n",
		"exposure": "  tonemapping: aces\n  autoExposure:\n    minEV: -2\n    maxEV: 2\n",
	}
	for name, env := range envs {
		for _, f := range []string{rendercore.FormatPNG, rendercore.FormatPNG16, rendercore.FormatEXR} {
			t.Run(name+"/"+f, func(t *testing.T) {
				s := newSession(t, buildScene(t, dofScene(t, 8, env), "dof.scene.yaml"), rendercore.Options{W: 64, H: 36, Format: f})
				cam, _ := s.Camera()
				if _, _, err := s.Frame(cam); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
	// SSR without depth of field draws through the same offscreen scene target.
	t.Run("ssr without dof", func(t *testing.T) {
		s := newSession(t, buildScene(t, dofScene(t, 0, envs["ssr"]), "ssr.scene.yaml"), rendercore.Options{W: 32, H: 18})
		frame(t, s)
	})
	for _, blur := range []int{1, 4, 16} {
		t.Run(fmt.Sprintf("maxBlur%d", blur), func(t *testing.T) {
			s := newSession(t, buildScene(t, dofScene(t, blur, "  tonemapping: aces\n"), "dof.scene.yaml"), rendercore.Options{W: 32, H: 18})
			frame(t, s)
		})
	}
}

// TestDOFGolden checks that the 8-bit path blurs what lies off the focus distance, against the in-focus render.
func TestDOFGolden(t *testing.T) {
	b := buildScene(t, dofScene(t, 8, "  tonemapping: aces\n"), "dof.scene.yaml")
	img, _ := frame(t, newSession(t, b, rendercore.Options{W: 64, H: 36}))
	sharp, _ := frame(t, newSession(t, loadBasic(t), rendercore.Options{W: 64, H: 36}))
	if PixelHash(img) == PixelHash(sharp) {
		t.Fatal("the depth-of-field render matches the in-focus render")
	}
	assertGolden(t, "dof", img)
}

func TestDOFGoldenGPU(t *testing.T) {
	requireHardwareGPU(t)
	b := buildScene(t, dofScene(t, 8, "  tonemapping: aces\n"), "dof.scene.yaml")
	img, _ := frame(t, newSession(t, b, rendercore.Options{W: 64, H: 36, Device: rendercore.DeviceGPU}))
	assertGolden(t, "dof", img)
}

// TestFrameDOFFocusObject checks that a -dof-focus object focuses on its view depth at the current pose and follows it when it moves, that unset fields keep the scene camera's dof, and that a free camera reports the dof it drops.
func TestFrameDOFFocusObject(t *testing.T) {
	b := buildScene(t, dofScene(t, 8, "  tonemapping: aces\n"), "dof.scene.yaml")
	cam, ok := b.ActiveCamera(16.0 / 9)
	if !ok {
		t.Fatal("no active camera")
	}
	d := &rendercore.DOF{FocusObject: "ball", FocusRange: 0.5}
	if err := d.Validate(b); err != nil {
		t.Fatal(err)
	}
	ball := b.Objects["ball"]
	depth := func() float32 { return ball.WorldTransform().Pos.Sub(cam.Pos).Dot(cam.Forward()) }
	cfg, ok := rendercore.FrameDOF(b, cam, d, 2)
	if !ok {
		t.Fatal("no depth of field for -dof-focus ball")
	}
	if want := depth(); math.Abs(float64(cfg.FocusDistance-want)) > 1e-5 {
		t.Fatalf("focus distance %v, want the ball's view depth %v", cfg.FocusDistance, want)
	}
	if cfg.FocusRange != 0.5 || cfg.MaxBlurRadius != 16 {
		t.Fatalf("focus range %v and blur %v, want 0.5 and the scene camera's 8 px at scale 2", cfg.FocusRange, cfg.MaxBlurRadius)
	}
	before := cfg.FocusDistance
	p := ball.Local.Pos
	p.Z -= 2
	ball.SetPosition(p)
	cfg, _ = rendercore.FrameDOF(b, cam, d, 1)
	if want := depth(); math.Abs(float64(cfg.FocusDistance-want)) > 1e-5 || math.Abs(float64(cfg.FocusDistance-before)) < 1 {
		t.Fatalf("focus distance %v after moving the ball, want its new view depth %v (was %v)", cfg.FocusDistance, want, before)
	}

	if got := rendercore.DOFDropped(b, cam); got != "" {
		t.Fatalf("the scene camera drops the dof of %q", got)
	}
	free := *cam
	free.Pos.X += 1
	if got := rendercore.DOFDropped(b, &free); got != "cam" {
		t.Fatalf("a free camera drops the dof of %q, want cam", got)
	}
	if err := (&rendercore.DOF{FocusObject: "nope"}).Validate(b); err == nil {
		t.Fatal("an unknown focus object validates")
	}
}
