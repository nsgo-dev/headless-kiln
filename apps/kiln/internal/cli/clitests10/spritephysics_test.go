package clitests10

import (
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/pathfind/navbake"
	"github.com/nsgo-dev/nsgo-game/pkg/physics"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

// TestSpritephysicsAtlas traces the frames of a kiln spriteslice atlas and writes every engine's file and the overlay.
func TestSpritephysicsAtlas(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "gen.png")
	clitest4.SpritesliceSheet(t, in)
	atlas := filepath.Join(dir, "out", "hero.json")
	if code, stdout, stderr := clitest1.RunCapture(t, "spriteslice", "-in", in, "-o", atlas); code != clicore.ExitOK {
		t.Fatalf("spriteslice exit %d: %s %s", code, stdout, stderr)
	}
	sheet := filepath.Join(dir, "out", "hero.png")
	out := filepath.Join(dir, "phys", "hero.json")
	overlay := filepath.Join(dir, "phys", "check.png")
	code, stdout, stderr := clitest1.RunCapture(t, "spritephysics", "-in", sheet, "-atlas", atlas, "-o", out, "-engine", "godot,unity,phaser,box2d", "-overlay", overlay, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	var doc clidraw.SpritephysicsResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Frames) != 5 || len(doc.Engine) != 5 || doc.Overlay != overlay {
		t.Fatalf("result %+v", doc)
	}
	for _, f := range doc.Frames {
		// Every frame is one opaque rectangle.
		if f.Islands != 1 || f.Holes != 0 || f.Pieces != 1 {
			t.Fatalf("frame %+v", f)
		}
	}
	for _, p := range append(doc.Engine, out, overlay) {
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "phys", "KilnSpritePhysics.cs")); err != nil {
		t.Fatal(err)
	}
}

// TestSpritephysicsNavmesh bakes a top-down level image, open but for a pillar, into a navmesh NSGo Game parses, with one island and no diagnostics.
func TestSpritephysicsNavmesh(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "level.png")
	img := image.NewNRGBA(image.Rect(0, 0, 48, 32))
	for y := 12; y < 20; y++ {
		for x := 20; x < 28; x++ {
			img.SetNRGBA(x, y, color.NRGBA{90, 90, 90, 255})
		}
	}
	clitest3.WriteTestNRGBA(t, in, img)
	nav := filepath.Join(dir, "nav", "level.navmesh.yaml")
	code, stdout, stderr := clitest1.RunCapture(t, "spritephysics", "-in", in, "-o", filepath.Join(dir, "level.json"), "-navmesh", nav, "-nav-radius", "2", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	var doc clidraw.SpritephysicsResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Navmesh == nil || doc.Navmesh.File != nav || doc.Navmesh.Islands != 1 || doc.Navmesh.Polygons < 4 || len(doc.Diagnostics) != 0 {
		t.Fatalf("result %s", stdout)
	}
	data, err := os.ReadFile(nav)
	if err != nil {
		t.Fatal(err)
	}
	mesh, err := navbake.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if mesh.NavMesh().Contains(core.Point{X: 24, Y: 16}) || !mesh.NavMesh().Contains(core.Point{X: 8, Y: 8}) {
		t.Error("the pillar is walkable or the open floor is not")
	}
}

// TestSpritephysicsNSGo writes the NSGo Game atlas and scene of a sprite in another folder, which NSGo Game's project resolver loads from the folder above both: the atlas names the sprite by its path from the atlas, and the scene's static body gets the crate's one piece.
func TestSpritephysicsNSGo(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "art", "crate.png")
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 4; y < 12; y++ {
		for x := 2; x < 14; x++ {
			img.SetNRGBA(x, y, color.NRGBA{120, 80, 40, 255})
		}
	}
	if err := os.MkdirAll(filepath.Dir(in), 0o755); err != nil {
		t.Fatal(err)
	}
	clitest3.WriteTestNRGBA(t, in, img)
	out := filepath.Join(dir, "phys", "crate.json")
	code, stdout, stderr := clitest1.RunCapture(t, "spritephysics", "-in", in, "-o", out, "-engine", "nsgo", "-body", "static", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout, stderr)
	}
	var doc clidraw.SpritephysicsResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	atlas, scene := filepath.Join(dir, "phys", "crate.nsgo.json"), filepath.Join(dir, "phys", "crate.scene.yaml")
	if len(doc.Engine) != 2 || doc.Engine[0] != atlas || doc.Engine[1] != scene {
		t.Fatalf("engine files %v", doc.Engine)
	}
	data, err := os.ReadFile(scene)
	if err != nil {
		t.Fatal(err)
	}
	sd, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	res := project.NewResolver(os.DirFS(dir)).ForScene("phys/crate.scene.yaml")
	built, err := sceneformat.Build(sd, res)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := sceneformat.BuildPhysics(built, nil, res)
	if err != nil {
		t.Fatal(err)
	}
	b, ok := ps.Bodies2D["crate"]
	if !ok || b.Shape.Kind != physics.ShapePolygon {
		t.Fatalf("crate body %+v", b)
	}
	// The crate's frame is centred on its origin at (8, 8), so its opaque rows 4 to 11 put the collider's bottom at y 12, not the frame's 16.
	if bounds := b.Shape.Bounds(); math.Abs(float64(bounds.Y+bounds.H)-12) > 1e-3 {
		t.Fatalf("crate collider bounds %+v", bounds)
	}
}

func TestSpritephysicsUsage(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "s.png")
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	img.SetNRGBA(3, 3, color.NRGBA{0, 0, 0, 255})
	clitest3.WriteTestNRGBA(t, in, img)
	for _, args := range [][]string{
		{},
		{"-in", in, "-engine", "unreal"},
		{"-in", in, "-piece-verts", "9"},
		{"-in", in, "-pivot", "1.5,0"},
		{"-in", in, "-body", "ghost"},
		{"-in", in, "-ppu", "0"},
		{"-in", in, "-nav-radius", "2"},
		{"-in", in, "-navmesh", "nav.json"},
		{"-in", in, "-navmesh", "nav.yaml", "-atlas", "a.json"},
		{"-in", in, "-navmesh", "nav.yaml", "-nav-radius", "-1"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"spritephysics"}, args...)...); code != clicore.ExitUsage {
			t.Fatalf("%v: exit %d, want usage", args, code)
		}
	}
}
