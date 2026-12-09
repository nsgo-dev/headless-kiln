package render

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
		for _, f := range []string{FormatPNG, FormatPNG16, FormatEXR} {
			t.Run(name+"/"+f, func(t *testing.T) {
				s := newSession(t, buildScene(t, dofScene(t, 8, env), "dof.scene.yaml"), Options{W: 64, H: 36, Format: f})
				cam, _ := s.Camera()
				if _, _, err := s.Frame(cam); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
	// SSR without depth of field draws through the same offscreen scene target.
	t.Run("ssr without dof", func(t *testing.T) {
		s := newSession(t, buildScene(t, dofScene(t, 0, envs["ssr"]), "ssr.scene.yaml"), Options{W: 32, H: 18})
		frame(t, s)
	})
	for _, blur := range []int{1, 4, 16} {
		t.Run(fmt.Sprintf("maxBlur%d", blur), func(t *testing.T) {
			s := newSession(t, buildScene(t, dofScene(t, blur, "  tonemapping: aces\n"), "dof.scene.yaml"), Options{W: 32, H: 18})
			frame(t, s)
		})
	}
}

// TestDOFGolden checks that the 8-bit path blurs what lies off the focus distance, against the in-focus render.
func TestDOFGolden(t *testing.T) {
	b := buildScene(t, dofScene(t, 8, "  tonemapping: aces\n"), "dof.scene.yaml")
	img, _ := frame(t, newSession(t, b, Options{W: 64, H: 36}))
	sharp, _ := frame(t, newSession(t, loadBasic(t), Options{W: 64, H: 36}))
	if PixelHash(img) == PixelHash(sharp) {
		t.Fatal("the depth-of-field render matches the in-focus render")
	}
	assertGolden(t, "dof", img)
}

func TestDOFGoldenGPU(t *testing.T) {
	requireHardwareGPU(t)
	b := buildScene(t, dofScene(t, 8, "  tonemapping: aces\n"), "dof.scene.yaml")
	img, _ := frame(t, newSession(t, b, Options{W: 64, H: 36, Device: DeviceGPU}))
	assertGolden(t, "dof", img)
}
