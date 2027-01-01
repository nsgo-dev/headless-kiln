package clitests15

import (
	"math"
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
)

// TestExportKeepsSceneLights exports a scene lit by a lantern and a spot light, and a model built from a CAD file, which only kiln's own studio lights. The scene's .glb carries its lights in the units of KHR_lights_punctual, which a scene's intensities are in: the renderer's diffuse reflection is the colour over pi, and its falloff the extension's. So the scene and its .glb, read back with its lights, give one picture.
func TestExportKeepsSceneLights(t *testing.T) {
	t.Chdir(t.TempDir())
	const head = "version: 4\nlayers:\n  - name: world\n    space: world\n    objects:\n"
	const cam = "      - {id: cam, y: 1, posZ: 5, camera: {fov: 40, current: true}}\n"
	const solids = head + "      - {id: crate, mesh: box}\n      - {id: floor, mesh: plane, scaleX: 8, scaleZ: 8, y: -0.5}\n"
	lights := "      - {id: lantern, x: 1.5, y: 1, posZ: 1, light: {kind: point, color: '#ffaa33', intensity: 9, range: 5}}\n" +
		"      - {id: beam, x: -1, y: 3, rotX: -1.5708, light: {kind: spot, intensity: 30, range: 9, innerCone: 12, outerCone: 25}}\n" +
		"      - {id: sun, rotX: -0.8, light: {kind: directional, intensity: 0.4}}\n"
	for name, src := range map[string]string{
		"night.scene.yaml": solids + cam + lights,
		"panel.scene.yaml": solids + cam + "      - {id: panel, y: 3, light: {kind: area, size: [1, 1]}}\n",
		"back.scene.yaml":  head + "      - {id: all, model: night.glb, modelLights: true}\n" + cam,
		"bare.scene.yaml":  head + "      - {id: all, model: night.glb}\n" + cam,
		"crate.cad.yaml":   "version: 1\nparts:\n  - {name: crate, primitive: box, size: [1, 1, 1]}\n",
	} {
		if err := os.WriteFile(name, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) string {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s", strings.Join(args, " "), code, stderr)
		}
		return stdout + stderr
	}
	for in, want := range map[string]int{"night.scene.yaml": 3, "panel.scene.yaml": 0, "crate.cad.yaml": 0} {
		out := strings.SplitN(in, ".", 2)[0] + ".glb"
		from := in
		if in == "crate.cad.yaml" {
			from = "built.glb"
			run("cad", in, "-o", from)
		}
		said := run("export", from, "-o", out, "-full")
		if got := strings.Contains(said, "no light: panel"); got != (in == "panel.scene.yaml") || strings.Contains(said, "lantern") {
			t.Errorf("export %s said\n%s", in, said)
		}
		data, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := modelfile.Load(data, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(doc.Lights) != want {
			t.Fatalf("%s: %d lights in the .glb, want %d", in, len(doc.Lights), want)
		}
		near := func(a float32, b float64) bool { return math.Abs(float64(a)-b) < 1e-4 }
		for _, l := range doc.Lights {
			ok := true
			switch l.Name {
			case "lantern":
				ok = near(l.Intensity, 9) && near(l.Range, 5)
			case "beam":
				ok = near(l.Intensity, 30) && near(l.Range, 9) && near(l.InnerCone, 12*math.Pi/180) && near(l.OuterCone, 25*math.Pi/180)
			case "sun":
				ok = near(l.Intensity, 0.4)
			default:
				ok = false
			}
			if !ok {
				t.Errorf("light %+v", l)
			}
		}
	}
	pix := map[string][]uint8{}
	for _, name := range []string{"night", "back", "bare"} {
		run("render", name+".scene.yaml", "-o", name+".png", "-size", "64x36", "-device", "cpu")
		pix[name] = clitest1.ReadPNG(t, name+".png").Pix
	}
	if a, b := meanDiff(pix["night"], pix["back"]), meanDiff(pix["night"], pix["bare"]); a > 1 || b < 5 {
		t.Errorf("the .glb with its lights differs from the scene by %.2f levels of 255, and without them by %.2f", a, b)
	}
}

func meanDiff(a, b []uint8) float64 {
	sum := 0.0
	for i := range a {
		sum += math.Abs(float64(a[i]) - float64(b[i]))
	}
	return sum / float64(len(a))
}
