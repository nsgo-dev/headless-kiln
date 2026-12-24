package clitests12

import (
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

const spriteshapeSpec = `version: 1
pixelsPerUnit: 16
fill: {texture: tex/dirt.png, scale: 2}
edges:
  - {name: top, angles: [45, 135], sprites: [tex/grass.png]}
  - {name: side, angles: [135, 405], sprites: [tex/rock.png], pivot: 0.25}
corners: {outer: tex/corner.png}
collider: {offset: -0.1}
splines:
  - name: island
    closed: true
    points:
      - {pos: [0, 0]}
      - {pos: [0, 2]}
      - {pos: [4, 3], mode: continuous}
      - {pos: [8, 2]}
      - {pos: [8, 0]}
  - name: bridge
    points: [{pos: [9, 2]}, {pos: [12, 2.5], mode: broken, in: [-1, 0]}, {pos: [15, 2]}]
`

// writeSpriteshape writes the spec and its solid procedural sprites into dir and returns the spec's path.
func writeSpriteshape(t *testing.T, dir string) string {
	t.Helper()
	for name, c := range map[string]color.NRGBA{"dirt": {120, 80, 50, 255}, "grass": {80, 180, 60, 255}, "rock": {130, 130, 140, 255}, "corner": {230, 200, 60, 255}} {
		w := 16
		if name == "dirt" || name == "corner" {
			w = 8
		}
		p := filepath.Join(dir, "tex", name+".png")
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := mediaexr.WritePNG(p, clitest3.SolidNRGBA(w, 8, c)); err != nil {
			t.Fatal(err)
		}
	}
	spec := filepath.Join(dir, "level.spriteshape.yaml")
	if err := os.WriteFile(spec, []byte(spriteshapeSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	return spec
}

// TestSpriteshapeCLI builds a closed island and an open bridge into every engine's files and checks the JSON result, the copied sprites and each file's main parts.
func TestSpriteshapeCLI(t *testing.T) {
	dir := t.TempDir()
	spec := writeSpriteshape(t, dir)
	out := filepath.Join(dir, "out")
	stdout := runUnity(t, "spriteshape", spec, "-o", out, "-engine", "nsgo,godot,unity", "-scale", "2", "-background", "#88bbee", "-show-collider", "-json")
	var doc clidraw.SpriteshapeResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	if !doc.OK || len(doc.Splines) != 2 || doc.Preview != filepath.Join(out, "level.preview.png") {
		t.Fatalf("result %s", stdout)
	}
	island, bridge := doc.Splines[0], doc.Splines[1]
	if !island.Closed || island.Fill == 0 || island.Corners != 4 || bridge.Closed || bridge.Fill != 0 || bridge.Collider < 2 {
		t.Errorf("splines %+v", doc.Splines)
	}
	edges := map[string]bool{}
	for _, sg := range island.Segments {
		edges[sg.Edge] = true
		if sg.Edge != "" && sg.Tiles == 0 {
			t.Errorf("segment %+v has no tiles", sg)
		}
	}
	if !edges["top"] || !edges["side"] {
		t.Errorf("island segments %+v", island.Segments)
	}
	for _, f := range []string{"dirt.png", "grass.png", "rock.png", "corner.png", "level.scene.yaml", "level.tscn", "level.spriteshape.json", "KilnSpriteShape.cs"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Error(err)
		}
	}
	scene, _ := os.ReadFile(filepath.Join(out, "level.scene.yaml"))
	tscn, _ := os.ReadFile(filepath.Join(out, "level.tscn"))
	script, _ := os.ReadFile(filepath.Join(out, "KilnSpriteShape.cs"))
	for _, want := range []string{"polygon2d:", "texture: dirt.png", "textureScale: 2", "shape: chain", "loop: true"} {
		if !strings.Contains(string(scene), want) {
			t.Errorf("scene lacks %q", want)
		}
	}
	for _, want := range []string{`path="grass.png"`, `type="CollisionPolygon2D" parent="island/StaticBody2D"`, `type="ConcavePolygonShape2D"`} {
		if !strings.Contains(string(tscn), want) {
			t.Errorf("Godot scene lacks %q", want)
		}
	}
	clitest4.CheckUnityEditorGuard(t, "KilnSpriteShape.cs", script)
	img := clitest2.DecodePNGFile(t, doc.Preview)
	if c := img.RGBAAt(1, 1); c != (color.RGBA{0x88, 0xbb, 0xee, 255}) {
		t.Errorf("preview corner %v, want the background", c)
	}
	// The same file twice writes the same preview.
	again := filepath.Join(dir, "again.png")
	runUnity(t, "spriteshape", spec, "-o", out, "-scale", "2", "-background", "#88bbee", "-show-collider", "-preview", again)
	a, _ := os.ReadFile(doc.Preview)
	b, _ := os.ReadFile(again)
	if string(a) != string(b) {
		t.Error("two runs drew different previews")
	}
}

func TestSpriteshapeUnityPackage(t *testing.T) {
	clitest4.UnityPackageRuns(t, "Assets/Kiln/level", func(t *testing.T, dir, pkg string, extra ...string) map[string]string {
		spec := writeSpriteshape(t, dir)
		out := filepath.Join(dir, "out")
		runUnity(t, append([]string{"spriteshape", spec, "-o", out, "-engine", "unity", "-unitypackage", pkg}, extra...)...)
		loose := map[string]string{}
		for _, f := range []string{"dirt.png", "grass.png", "rock.png", "corner.png", "level.spriteshape.json", "KilnSpriteShape.cs"} {
			loose[f] = filepath.Join(out, f)
		}
		return loose
	})
}

func TestSpriteshapeUsage(t *testing.T) {
	dir := t.TempDir()
	spec := writeSpriteshape(t, dir)
	bad := filepath.Join(dir, "bad.spriteshape.yaml")
	if err := os.WriteFile(bad, []byte("version: 1\nsplines: [{name: a, points: [{pos: [0, 0]}]}]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(dir, "x.unitypackage")
	clitest4.UnityPackageUsage(t, pkg,
		[]string{"spriteshape"},
		[]string{"spriteshape", bad, "-o", filepath.Join(dir, "o1")},
		[]string{"spriteshape", spec, "-engine", "unreal"},
		[]string{"spriteshape", spec, "-scale", "0"},
		[]string{"spriteshape", spec, "-background", "blue"},
		[]string{"spriteshape", spec, "-engine", "godot", "-unitypackage", pkg},
	)
}
