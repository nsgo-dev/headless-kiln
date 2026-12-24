package clitests11

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/lightcookie"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestTexCookieCLI(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "window.png")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"gen", "tex", "cookie", "-preset", "window", "-size", "48", "-count", "3", "-rows", "2", "-o", out, "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc clitintmask.TexcookieResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if !doc.OK || doc.Kind != "spot" || doc.Width != 48 || doc.Count != 3 || doc.Rows != 2 || len(doc.Files) != 1 {
		t.Fatalf("doc %+v", doc)
	}
	if img := clitest3.ReadTestNRGBA(t, out); img.Bounds().Dx() != 48 || img.NRGBAAt(0, 0).R != 0 {
		t.Fatalf("cookie %v corner %v", img.Bounds(), img.NRGBAAt(0, 0))
	}

	stdout.Reset()
	faces := filepath.Join(dir, "faces")
	if code := cliassetgraph.Run([]string{"gen", "tex", "cookie", "-preset", "foliage", "-kind", "point", "-size", "16", "-layout", "faces", "-out-dir", faces, "-prefix", "leaf", "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("faces exit %d: %s", code, stdout.String())
	}
	if _, err := os.Stat(filepath.Join(faces, "leaf_nz.png")); err != nil {
		t.Fatal(err)
	}

	for _, bad := range [][]string{
		{"gen", "tex", "cookie", "-o", out, "-kind", "area"},
		{"gen", "tex", "cookie", "-o", out, "-softness", "3"},
		{"gen", "tex", "cookie", "-kind", "point", "-layout", "faces", "-o", out},
		{"gen", "tex", "cookie", "-kind", "point", "-layout", "sphere", "-o", out},
		{"gen", "tex", "cookie"},
	} {
		stdout.Reset()
		if code := cliassetgraph.Run(bad, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", bad, code)
		}
	}
}

func TestTexIESCLI(t *testing.T) {
	dir := t.TempDir()
	ies := filepath.Join(dir, "down.ies")
	src := "IESNA:LM-63-2002\n[TEST] kiln\nTILT=NONE\n1 1000 1 5 1 1 2 0.1 0.1 0\n1 1 20\n0 22.5 45 67.5 90\n0\n1000 800 400 100 0\n"
	if err := os.WriteFile(ies, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"texies", ies, "-out-dir", dir, "-outputs", "profile,spot,cube", "-spot-size", "32", "-cube-size", "16", "-layout", "strip", "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc cliuv.TexiesResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if !doc.OK || doc.PeakCandela != 1000 || doc.Symmetry != "rotational" || len(doc.Outputs) != 3 || doc.Outputs[2].Width != 96 {
		t.Fatalf("doc %+v", doc)
	}
	if _, err := os.Stat(filepath.Join(dir, "down_profile.png")); err != nil {
		t.Fatal(err)
	}

	bad := filepath.Join(dir, "bad.ies")
	if err := os.WriteFile(bad, []byte(strings.Replace(src, "TILT=NONE", "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if code := cliassetgraph.Run([]string{"texies", bad, "-out-dir", dir, "-json"}, nil, &stdout, &stderr); code != clicore.ExitFailed || !strings.Contains(stdout.String(), "TILT") {
		t.Fatalf("malformed file: exit %d, %s", code, stdout.String())
	}
	for _, args := range [][]string{
		{"texies", ies},
		{"texies", ies, "-out-dir", dir, "-outputs", "hologram"},
		{"texies", ies, "-out-dir", dir, "-latlong", "256"},
		{"texies", ies, "-out-dir", dir, "-spot-angle", "89"},
	} {
		stdout.Reset()
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}

// batwingIES is a rotationally symmetric profile brightest 30 degrees off its axis, so a floor it lights from above is brightest on a ring around the light rather than under it.
const batwingIES = "IESNA:LM-63-2002\n[TEST] kiln\nTILT=NONE\n1 1000 1 7 1 1 2 0.1 0.1 0\n1 1 20\n0 15 30 45 60 75 90\n0\n300 600 1000 500 50 0 0\n"

// projectorRoomScene hangs a spot light 2 m above a floor, seen from straight above by an orthographic camera 8 m across, so a pixel is 1/6 m of floor with +X to the right; there is no ambient light or tone mapping, so the floor's linear brightness is the light's alone.
const projectorRoomScene = `version: 4
name: Downlight
environment:
  ambientIntensity: 0
  tonemapping: none
layers:
  - name: world
    objects:
      - id: floor
        scaleX: 20
        scaleZ: 20
        mesh: plane
      - id: lamp
        light:
          kind: point
          intensity: 0
      - id: downlight
        "y": 2
        rotX: -1.5707964
        light:
          kind: spot
          intensity: 5
          range: 20
      - id: top
        "y": 10
        rotX: -1.5707964
        camera:
          projection: orthographic
          orthoHeight: 8
          current: true
`

func srgbToLinear(c uint8) float64 {
	v := float64(c) / 255
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

// TestTexIESSceneProjector attaches an IES spot cookie to a scene's spot light and holds the rendered floor to the profile: the scene round-trips with the projector, and on -device cpu the floor lit through the cookie, divided by the same floor lit without it, is the profile's candela over its peak at each sampled pixel, in repeatable pixels.
func TestTexIESSceneProjector(t *testing.T) {
	dir := t.TempDir()
	ies := filepath.Join(dir, "batwing.ies")
	scene := filepath.Join(dir, "room.scene.yaml")
	if err := os.WriteFile(ies, []byte(batwingIES), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(scene, []byte(projectorRoomScene), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := clitest1.RunCapture(t, "texies", ies, "-out-dir", filepath.Join(dir, "lights"), "-outputs", "spot", "-spot-size", "128", "-spot-angle", "60", "-scene", scene, "-light", "downlight", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("texies exit %d: %s %s", code, stderr, stdout)
	}
	var doc cliuv.TexiesResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	att := doc.Attached
	if att == nil || att.Light != "downlight" || att.Projector != "lights/batwing_spot.png" || att.OuterCone == nil || *att.OuterCone != 60 || att.InnerCone == nil || *att.InnerCone != 59 {
		t.Fatalf("attached %+v", att)
	}

	// The scene keeps the projector through a parse and encode round trip.
	data, err := os.ReadFile(scene)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	enc, err := sceneformat.Encode(parsed)
	if err != nil {
		t.Fatal(err)
	}
	again, err := sceneformat.Parse(enc)
	if err != nil {
		t.Fatal(err)
	}
	spot := again.Layers[0].Objects[2].Light
	if spot.Projector != "lights/batwing_spot.png" || spot.OuterCone == nil || *spot.OuterCone != 60 || spot.InnerCone != 59 {
		t.Fatalf("round-tripped light %+v", spot)
	}
	if code, stdout, _ := clitest1.RunCapture(t, "check", scene, "-json"); code != clicore.ExitOK {
		t.Fatalf("check exit %d: %s", code, stdout)
	}

	// The same scene without the projector, its cone still fitted to the cookie, is the reference the cookie divides.
	parsed.Layers[0].Objects[2].Light.Projector = ""
	plainData, err := sceneformat.Encode(parsed)
	if err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(dir, "plain.scene.yaml")
	if err := os.WriteFile(plain, plainData, 0o644); err != nil {
		t.Fatal(err)
	}
	render := func(src, out string) *image.NRGBA {
		t.Helper()
		if code, stdout, stderr := clitest1.RunCapture(t, "render", src, "-device", "cpu", "-size", "48x48", "-o", out); code != clicore.ExitOK {
			t.Fatalf("render %s exit %d: %s %s", src, code, stderr, stdout)
		}
		return clitest3.ReadTestNRGBA(t, out)
	}
	lit := render(scene, filepath.Join(dir, "lit.png"))
	ref := render(plain, filepath.Join(dir, "plain.png"))
	litAgain := filepath.Join(dir, "lit2.png")
	render(scene, litAgain)
	a, _ := os.ReadFile(filepath.Join(dir, "lit.png"))
	b, _ := os.ReadFile(litAgain)
	if !bytes.Equal(a, b) {
		t.Error("rendering the scene twice gave different pixels")
	}

	f, err := os.Open(ies)
	if err != nil {
		t.Fatal(err)
	}
	profile, err := lightcookie.ParseIES(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	const h, metresPerPixel = 2.0, 1.0 / 6
	for k := 0; k <= 18; k += 3 {
		x := 24 + k
		r := math.Hypot((float64(k)+0.5)*metresPerPixel, 0.5*metresPerPixel)
		theta := math.Atan(r/h) * 180 / math.Pi
		want := profile.Intensity(theta, 0) / 1000
		base := srgbToLinear(ref.NRGBAAt(x, 24).G)
		if base < 0.02 {
			t.Fatalf("reference floor at %.1f degrees is too dark to divide: %v", theta, base)
		}
		got := srgbToLinear(lit.NRGBAAt(x, 24).G) / base
		if math.Abs(got-want) > 0.08 {
			t.Errorf("floor at %.1f degrees off the axis is lit %.3f of the unshaped light, want the profile's %.3f", theta, got, want)
		}
	}
	if centre, ring := lit.NRGBAAt(24, 24).G, lit.NRGBAAt(30, 24).G; ring <= centre {
		t.Errorf("batwing ring %d is not brighter than the centre %d", ring, centre)
	}
	if centre, ring := ref.NRGBAAt(24, 24).G, ref.NRGBAAt(30, 24).G; ring >= centre {
		t.Errorf("without the cookie the ring %d is not darker than the centre %d", ring, centre)
	}
}

// TestTexCookieSceneProjector attaches a window cookie to a spot light without touching its cone, and refuses lights and settings NSGo Game cannot project from, leaving the scene as it was.
func TestTexCookieSceneProjector(t *testing.T) {
	dir := t.TempDir()
	scene := filepath.Join(dir, "room.scene.yaml")
	if err := os.WriteFile(scene, []byte(projectorRoomScene), 0o644); err != nil {
		t.Fatal(err)
	}
	cookie := filepath.Join(dir, "cookies", "window.png")
	code, stdout, stderr := clitest1.RunCapture(t, "gen", "tex", "cookie", "-preset", "window", "-size", "32", "-o", cookie, "-scene", scene, "-light", "downlight", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("texcookie exit %d: %s %s", code, stderr, stdout)
	}
	var doc clitintmask.TexcookieResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if att := doc.Attached; att == nil || att.Projector != "cookies/window.png" || att.OuterCone != nil || att.InnerCone != nil {
		t.Fatalf("attached %+v", doc.Attached)
	}
	data, err := os.ReadFile(scene)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if l := parsed.Layers[0].Objects[2].Light; l.Projector != "cookies/window.png" || l.OuterCone != nil || l.InnerCone != 0 {
		t.Fatalf("light %+v", l)
	}

	for _, tc := range []struct {
		args []string
		code int
		msg  string
	}{
		{[]string{"-o", cookie, "-scene", scene}, clicore.ExitUsage, "-scene and -light go together"},
		{[]string{"-o", cookie, "-light", "downlight"}, clicore.ExitUsage, "-scene and -light go together"},
		{[]string{"-o", cookie, "-asset-root", dir}, clicore.ExitUsage, "-asset-root needs -scene"},
		{[]string{"-o", cookie, "-scene", scene, "-light", "downlight", "-linear"}, clicore.ExitUsage, "sRGB"},
		{[]string{"-kind", "point", "-o", cookie, "-scene", scene, "-light", "downlight"}, clicore.ExitFailed, "goes on a point light"},
		{[]string{"-kind", "point", "-layout", "faces", "-out-dir", filepath.Join(dir, "faces"), "-scene", scene, "-light", "lamp"}, clicore.ExitUsage, "-layout hcross, vcross or strip"},
		{[]string{"-o", cookie, "-scene", scene, "-light", "lamp"}, clicore.ExitFailed, "point light"},
		{[]string{"-o", cookie, "-scene", scene, "-light", "floor"}, clicore.ExitFailed, "not a light"},
		{[]string{"-o", cookie, "-scene", scene, "-light", "missing"}, clicore.ExitFailed, `no object "missing"`},
		{[]string{"-o", filepath.Join(t.TempDir(), "outside.png"), "-scene", scene, "-light", "downlight"}, clicore.ExitFailed, "asset root"},
	} {
		args := append([]string{"gen", "tex", "cookie", "-size", "16"}, tc.args...)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != tc.code || !strings.Contains(stdout+stderr, tc.msg) {
			t.Errorf("%v: exit %d (want %d), output %q lacks %q", tc.args, code, tc.code, stdout+stderr, tc.msg)
		}
		if after, _ := os.ReadFile(scene); !bytes.Equal(after, data) {
			t.Fatalf("%v changed the scene", tc.args)
		}
	}
	ies := filepath.Join(dir, "batwing.ies")
	if err := os.WriteFile(ies, []byte(batwingIES), 0o644); err != nil {
		t.Fatal(err)
	}

	// A refused attach writes no texture: the light and the asset root are checked first.
	outside := filepath.Join(t.TempDir(), "lights")
	for _, tc := range []struct {
		args []string
		file string
	}{
		{[]string{"gen", "tex", "cookie", "-size", "16", "-o", filepath.Join(dir, "cookies", "refused.png"), "-scene", scene, "-light", "missing"}, filepath.Join(dir, "cookies", "refused.png")},
		{[]string{"gen", "tex", "cookie", "-size", "16", "-o", filepath.Join(outside, "window.png"), "-scene", scene, "-light", "downlight"}, filepath.Join(outside, "window.png")},
		{[]string{"texies", ies, "-out-dir", filepath.Join(outside, "cube"), "-outputs", "cube", "-scene", scene, "-light", "lamp"}, lightcookie.IESFile(filepath.Join(outside, "cube"), "batwing", lightcookie.OutCube)},
		{[]string{"texies", ies, "-out-dir", outside, "-outputs", "spot", "-scene", scene, "-light", "downlight"}, lightcookie.IESFile(outside, "batwing", lightcookie.OutSpot)},
	} {
		if code, stdout, stderr := clitest1.RunCapture(t, tc.args...); code != clicore.ExitFailed {
			t.Errorf("%v: exit %d, want failure: %s %s", tc.args, code, stdout, stderr)
		}
		if _, err := os.Stat(tc.file); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%v wrote %s before refusing the attach (%v)", tc.args, tc.file, err)
		}
	}
	for _, args := range [][]string{
		{"texies", ies, "-out-dir", dir, "-outputs", "profile", "-scene", scene, "-light", "downlight"},
		{"texies", ies, "-out-dir", dir, "-outputs", "spot", "-linear", "-scene", scene, "-light", "downlight"},
		{"texies", ies, "-out-dir", dir, "-scene", scene},
		{"texies", ies, "-out-dir", dir, "-outputs", "spot", "-scene", scene, "-light", "lamp"},
		{"texies", ies, "-out-dir", dir, "-outputs", "cube", "-layout", "faces", "-scene", scene, "-light", "lamp"},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage", args, code)
		}
	}
}

// asymmetricIES is a full type C profile throwing most light toward horizontal angle 0, half as much toward 90 and almost none toward 180 and 270, as a wall washer or streetlight does.
const asymmetricIES = "IESNA:LM-63-2002\n[TEST] kiln\nTILT=NONE\n1 1000 1 7 5 1 2 0.1 0.1 0\n1 1 20\n0 15 30 45 60 75 90\n0 90 180 270 360\n" +
	"100 400 1000 1000 100 0 0\n100 250 500 500 50 0 0\n100 50 20 20 0 0 0\n100 50 20 20 0 0 0\n100 400 1000 1000 100 0 0\n"

// TestTexIESSceneProjectorOrientation throws an asymmetric profile from a downlight and checks which side of the floor it lights: horizontal angle 0 along the light's local +X and 90 along its local +Y, which for a light pitched straight down are world +X (image right) and -Z (image top), as texies' preview and cube cookie draw them, and turn with the light when it is rotated about its own axis.
func TestTexIESSceneProjectorOrientation(t *testing.T) {
	for _, tc := range []struct {
		name string
		// rotY turns the pitched-down light about its own axis, putting horizontal angle 0 on -Z and 90 on -X.
		rotY       string
		roll       float64
		c0, c90    [2]int
		c180, c270 [2]int
	}{
		{"pitched down", "", 0, [2]int{32, 24}, [2]int{24, 15}, [2]int{15, 24}, [2]int{24, 32}},
		{"turned a quarter", "1.5707964", 0, [2]int{24, 15}, [2]int{15, 24}, [2]int{24, 32}, [2]int{32, 24}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			ies := filepath.Join(dir, "washer.ies")
			scene := filepath.Join(dir, "room.scene.yaml")
			src := projectorRoomScene
			if tc.rotY != "" {
				src = strings.Replace(src, "        rotX: -1.5707964\n        light:\n          kind: spot", "        rotX: -1.5707964\n        rotY: "+tc.rotY+"\n        light:\n          kind: spot", 1)
			}
			if err := os.WriteFile(ies, []byte(asymmetricIES), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(scene, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			code, stdout, stderr := clitest1.RunCapture(t, "texies", ies, "-out-dir", dir, "-outputs", "spot", "-spot-size", "128", "-spot-angle", "60", "-scene", scene, "-light", "downlight", "-json")
			if code != clicore.ExitOK {
				t.Fatalf("texies exit %d: %s %s", code, stderr, stdout)
			}
			var doc cliuv.TexiesResult
			if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
				t.Fatal(err)
			}
			if doc.SpotRoll != tc.roll {
				t.Errorf("spot roll %g, want %g", doc.SpotRoll, tc.roll)
			}
			out := filepath.Join(dir, "lit.png")
			if code, stdout, stderr := clitest1.RunCapture(t, "render", scene, "-device", "cpu", "-size", "48x48", "-o", out); code != clicore.ExitOK {
				t.Fatalf("render exit %d: %s %s", code, stderr, stdout)
			}
			img := clitest3.ReadTestNRGBA(t, out)
			at := func(p [2]int) float64 { return srgbToLinear(img.NRGBAAt(p[0], p[1]).G) }
			c0, c90, c180, c270 := at(tc.c0), at(tc.c90), at(tc.c180), at(tc.c270)
			if c0 <= c90 || c90 <= 2*c180 || c90 <= 2*c270 {
				t.Errorf("floor 35 degrees off the axis toward horizontal angles 0, 90, 180 and 270 is lit %.3f, %.3f, %.3f, %.3f; want 0 brightest, then 90, then 180 and 270 far darker", c0, c90, c180, c270)
			}
		})
	}
}

// TestTexIESScenePointProjector throws the asymmetric profile from a point light 2 m above the floor through texies' cube cookie, in each single-image layout, and checks which side of the floor it lights: nadir along the light's local -Y, horizontal angle 0 along its local +X and 90 along its local -Z, turning with the light.
func TestTexIESScenePointProjector(t *testing.T) {
	lamp := "      - id: lamp\n        light:\n          kind: point\n          intensity: 0\n"
	for _, tc := range []struct {
		name, layout, rotY string
		c0, c90            [2]int
		c180, c270         [2]int
	}{
		{"hcross", "hcross", "", [2]int{32, 24}, [2]int{24, 15}, [2]int{15, 24}, [2]int{24, 32}},
		{"vcross", "vcross", "", [2]int{32, 24}, [2]int{24, 15}, [2]int{15, 24}, [2]int{24, 32}},
		{"strip turned a quarter", "strip", "1.5707964", [2]int{24, 15}, [2]int{15, 24}, [2]int{24, 32}, [2]int{32, 24}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			ies := filepath.Join(dir, "washer.ies")
			scene := filepath.Join(dir, "room.scene.yaml")
			light := "      - id: lamp\n        \"y\": 2\n"
			if tc.rotY != "" {
				light += "        rotY: " + tc.rotY + "\n"
			}
			light += "        light:\n          kind: point\n          intensity: 5\n          range: 20\n"
			src := strings.Replace(strings.Replace(projectorRoomScene, lamp, light, 1), "          kind: spot\n          intensity: 5", "          kind: spot\n          intensity: 0", 1)
			if src == projectorRoomScene {
				t.Fatal("the scene did not change")
			}
			if err := os.WriteFile(ies, []byte(asymmetricIES), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(scene, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			code, stdout, stderr := clitest1.RunCapture(t, "texies", ies, "-out-dir", dir, "-outputs", "cube", "-cube-size", "64", "-layout", tc.layout, "-scene", scene, "-light", "lamp", "-json")
			if code != clicore.ExitOK {
				t.Fatalf("texies exit %d: %s %s", code, stderr, stdout)
			}
			var doc cliuv.TexiesResult
			if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
				t.Fatal(err)
			}
			if att := doc.Attached; att == nil || att.Projector != "washer_cube.png" || att.OuterCone != nil {
				t.Fatalf("attached %+v", doc.Attached)
			}
			out := filepath.Join(dir, "lit.png")
			if code, stdout, stderr := clitest1.RunCapture(t, "render", scene, "-device", "cpu", "-size", "48x48", "-o", out); code != clicore.ExitOK {
				t.Fatalf("render exit %d: %s %s", code, stderr, stdout)
			}
			img := clitest3.ReadTestNRGBA(t, out)
			at := func(p [2]int) float64 { return srgbToLinear(img.NRGBAAt(p[0], p[1]).G) }
			c0, c90, c180, c270 := at(tc.c0), at(tc.c90), at(tc.c180), at(tc.c270)
			if c0 <= c90 || c90 <= 2*c180 || c90 <= 2*c270 {
				t.Errorf("floor toward horizontal angles 0, 90, 180 and 270 is lit %.3f, %.3f, %.3f, %.3f; want 0 brightest, then 90, then 180 and 270 far darker", c0, c90, c180, c270)
			}
		})
	}
}
