package clitests15

import (
	"bytes"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/impostorshader"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/animimpostor"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// loadImpostorScene builds the scene an animimpostor bake wrote into dir.
func loadImpostorScene(t *testing.T, dir string) *sceneclothedit1.Scene {
	t.Helper()
	s, ds, err := sceneclothedit1.Load(filepath.Join(dir, animimpostor.SceneFile), scenecore2.LoadOptions{})
	if err != nil || s == nil || s.Built == nil {
		t.Fatalf("load scene: %v %v", err, ds)
	}
	return s
}

// renderSceneCamera renders s through its own camera at 64x36 on the CPU.
func renderSceneCamera(t *testing.T, s *sceneclothedit1.Scene) *image.RGBA {
	t.Helper()
	cam, ok := s.Built.ActiveCamera(64.0 / 36)
	if !ok {
		t.Fatal("scene has no camera")
	}
	sess, err := renderanime.NewSession(s.Built, rendercore.Options{W: 64, H: 36, SS: 1, MSAA: 4, Device: rendercore.DeviceCPU})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	img, _, err := sess.Frame(cam)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// checkShaderScene holds the NSGo Game scene of the bake in out to the atlas: each clip's card is drawn by the animated WGSL shader with its clip in its shaderParams, and rendered on the CPU through the camera that baked a cell, from two yaws at two scene times, it shows that cell's silhouette and not the others'.
func checkShaderScene(t *testing.T, out string, m *animimpostor.Metadata) {
	s := loadImpostorScene(t, out)
	if len(s.Built.Sprites3D) != 0 {
		t.Fatalf("the scene draws %d sprite3d flipbooks, want the cards only", len(s.Built.Sprites3D))
	}
	docs := make([]*sceneformat.ObjectDoc, len(m.Clips))
	for ci, c := range m.Clips {
		id := fmt.Sprintf("clip%02d_%s", ci, c.Name)
		node := s.Built.Objects[id]
		if node == nil {
			t.Fatalf("no scene object %s", id)
		}
		docs[ci] = node.UserData.(*sceneformat.ObjectDoc)
		if sp := docs[ci].ShaderParams; sp == nil || sp.Float[impostorshader.ParamClip] != float32(ci) {
			t.Errorf("%s shaderParams %+v, want %s %d", id, sp, impostorshader.ParamClip, ci)
		}
		shaded := 0
		for _, d := range s.Built.Drawables {
			for _, p := range d.Parts {
				if d.Object == id && p.Material.Shader != nil && p.Material.Shader.Path == "shaders/"+impostorshader.AnimWGSLFile {
					shaded++
				}
			}
		}
		if shaded == 0 {
			t.Fatalf("%s is not drawn by %s", id, impostorshader.AnimWGSLFile)
		}
	}

	// The walk's card alone, where the cell cameras look.
	walk := s.Built.Objects["clip00_walk"]
	s.Built.Objects["clip01_idle"].SetVisible(false)
	pos := walk.WorldMatrix().TransformPoint(math3d.Vec3{})
	piv := m.Pivot.World
	shift := math3d.Vec3{X: pos.X - float32(piv[0]), Y: pos.Y - float32(piv[1]), Z: pos.Z - float32(piv[2])}
	sess, err := renderanime.NewSession(s.Built, rendercore.Options{W: m.Cell.Width, H: m.Cell.Height, SS: 1, MSAA: 4, FXAA: rendercore.FXAAOff, Transparent: true, Device: rendercore.DeviceCPU})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	type shot struct{ view, frame int }
	shots := []shot{{0, 1}, {2, 1}, {0, 3}, {2, 3}}
	render := func(sh shot) *image.RGBA {
		s.Built.SeekTime(time.Duration((float64(sh.frame) + 0.5) / m.Clips[0].FPS * float64(time.Second)))
		img, _, err := sess.Frame(cellCamera(m, sh.view, shift))
		if err != nil {
			t.Fatal(err)
		}
		return img
	}
	got := map[shot][]bool{}
	first := render(shots[0])
	for _, sh := range shots {
		img := render(sh)
		if sh == shots[0] && !bytes.Equal(img.Pix, first.Pix) {
			t.Error("two renders of the same view and time differ")
		}
		got[sh], _ = clitest4.OpaqueMask(img)
	}
	for _, sh := range shots {
		own, _ := clitest4.OpaqueMask(impostorCell(t, out, m, sh.view, sh.frame))
		ownIoU := clitest4.MaskIoU(got[sh], own)
		if ownIoU < 0.9 {
			t.Errorf("view %d frame %d: silhouette IoU %.3f against its cell, want at least 0.9", sh.view, sh.frame, ownIoU)
		}
		for _, other := range shots {
			if other == sh {
				continue
			}
			cell, _ := clitest4.OpaqueMask(impostorCell(t, out, m, other.view, other.frame))
			if iou := clitest4.MaskIoU(got[sh], cell); iou >= ownIoU {
				t.Errorf("view %d frame %d: IoU %.3f against view %d frame %d's cell, not below %.3f against its own", sh.view, sh.frame, iou, other.view, other.frame, ownIoU)
			}
		}
	}

	// Raised 15 degrees, the depth ray-march moves the silhouette toward the figure's raised one but keeps it close to the level view's: a ray must not read the empty depth beside the silhouette as a surface and pull in a stray part of the figure. TestAnimimpostorShaderSceneRaised holds raised views to the figure itself.
	for _, sh := range shots {
		s.Built.SeekTime(time.Duration((float64(sh.frame) + 0.5) / m.Clips[0].FPS * float64(time.Second)))
		img, _, err := sess.Frame(tiltedCellCamera(m, sh.view, shift, 15))
		if err != nil {
			t.Fatal(err)
		}
		tilted, _ := clitest4.OpaqueMask(img)
		if iou := clitest4.MaskIoU(tilted, got[sh]); iou < 0.78 {
			t.Errorf("view %d frame %d raised 15 degrees: silhouette IoU %.3f against the level view, want at least 0.78", sh.view, sh.frame, iou)
		}
	}

	// Through the scene's perspective camera at scene time 0, each card offset to its clip's third frame, as a game staggers instances.
	s.Built.Objects["clip01_idle"].SetVisible(true)
	s.Built.SeekTime(0)
	for ci := range docs {
		if err := s.Built.SetShaderParam(docs[ci].ID, impostorshader.ParamTimeOffset, 2.5/m.Clips[ci].FPS); err != nil {
			t.Fatal(err)
		}
	}
	later := renderSceneCamera(t, s)
	for ci := range docs {
		if err := s.Built.SetShaderParam(docs[ci].ID, impostorshader.ParamTimeOffset, nil); err != nil {
			t.Fatal(err)
		}
	}
	if bytes.Equal(renderSceneCamera(t, s).Pix, later.Pix) {
		t.Error("the scene shows the same picture at two playheads")
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests15", "testdata", "animimpostor-shader-scene.png"), later, clitest1.PixelTolerance)
}

// checkSpriteScene holds the -scene-sprites scene in dir: NSGo Game plays each clip's range of the sprite sheet as a sprite3d flipbook with the bake's view directions, and rendered on the CPU through the camera that baked a cell, from three yaws at two scene times, the walk shows that cell's silhouette and not the others'.
func checkSpriteScene(t *testing.T, dir string, m *animimpostor.Metadata) {
	s := loadImpostorScene(t, dir)
	if len(s.Built.Sprites3D) != 2 {
		t.Fatalf("the scene draws %d sprite3d flipbooks, want 2", len(s.Built.Sprites3D))
	}
	if _, err := os.Stat(filepath.Join(dir, animimpostor.SpriteSheetFile)); err != nil {
		t.Fatalf("missing %s: %v", animimpostor.SpriteSheetFile, err)
	}
	// 16 frames from each of the 8 yaw views: 8 bands of 2 rows of 8, the walk the first 8 cells of each band and the idle the next 8.
	walk, idle := s.Built.Sprites3D[0].Doc, s.Built.Sprites3D[1].Doc
	if walk.Frames != [2]int{8, 16} || walk.Directions != 8 || walk.Range == nil || *walk.Range != [2]int{0, 8} {
		t.Fatalf("walk sprite grid %v directions %d range %v, want 8x16, 8 and [0 8]", walk.Frames, walk.Directions, walk.Range)
	}
	if idle.Range == nil || *idle.Range != [2]int{8, 8} || idle.Directions != 8 {
		t.Fatalf("idle sprite directions %d range %v, want 8 and [8 8]", idle.Directions, idle.Range)
	}
	s.Built.SeekTime(0)
	first := renderSceneCamera(t, s)
	s.Built.SeekTime(time.Duration(float64(time.Second) * 2.5 / m.Clips[0].FPS))
	later := renderSceneCamera(t, s)
	if bytes.Equal(first.Pix, later.Pix) {
		t.Error("the scene shows the same picture at two times: the sprites do not play")
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests15", "testdata", "animimpostor-scene.png"), later, clitest1.PixelTolerance)

	// The walk alone, through each cell's camera moved onto the sprite, which centres the cell on its object.
	s.Built.Objects["clip01_idle"].SetVisible(false)
	pos := s.Built.Objects["clip00_walk"].WorldMatrix().TransformPoint(math3d.Vec3{})
	sess, err := renderanime.NewSession(s.Built, rendercore.Options{W: m.Cell.Width, H: m.Cell.Height, SS: 1, MSAA: 4, FXAA: rendercore.FXAAOff, Transparent: true, Device: rendercore.DeviceCPU})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	type shot struct{ view, frame int }
	shots := []shot{{0, 1}, {2, 1}, {5, 1}, {0, 3}, {2, 3}, {5, 3}}
	got := map[shot][]bool{}
	for _, sh := range shots {
		v, c := m.Views[sh.view], m.Cell
		right := math3d.Vec3{X: float32(v.Right[0]), Y: float32(v.Right[1]), Z: float32(v.Right[2])}
		up := math3d.Vec3{X: float32(v.Up[0]), Y: float32(v.Up[1]), Z: float32(v.Up[2])}
		piv := math3d.Vec3{X: float32(m.Pivot.World[0]), Y: float32(m.Pivot.World[1]), Z: float32(m.Pivot.World[2])}
		shift := pos.Sub(piv).Add(right.Scale(float32((c.Pivot[0] - 0.5) * c.WorldWidth))).Add(up.Scale(float32((0.5 - c.Pivot[1]) * c.WorldHeight)))
		s.Built.SeekTime(time.Duration((float64(sh.frame) + 0.5) / m.Clips[0].FPS * float64(time.Second)))
		img, _, err := sess.Frame(cellCamera(m, sh.view, shift))
		if err != nil {
			t.Fatal(err)
		}
		got[sh], _ = clitest4.OpaqueMask(img)
	}
	for _, sh := range shots {
		own, _ := clitest4.OpaqueMask(impostorCell(t, dir, m, sh.view, sh.frame))
		ownIoU := clitest4.MaskIoU(got[sh], own)
		if ownIoU < 0.85 {
			t.Errorf("view %d frame %d: silhouette IoU %.3f against its cell, want at least 0.85", sh.view, sh.frame, ownIoU)
		}
		for _, other := range shots {
			if other == sh {
				continue
			}
			cell, _ := clitest4.OpaqueMask(impostorCell(t, dir, m, other.view, other.frame))
			if iou := clitest4.MaskIoU(got[sh], cell); iou >= ownIoU {
				t.Errorf("view %d frame %d: IoU %.3f against view %d frame %d's cell, not below %.3f against its own", sh.view, sh.frame, iou, other.view, other.frame, ownIoU)
			}
		}
	}
}

// checkAnimShaders runs -shader end to end: every target's files, the same bytes from a second run elsewhere with the targets reordered, the scene sharing -shader wgsl's file, and the flags' usage errors.
func checkAnimShaders(t *testing.T, rig, dir string) {
	args := []string{"-clips", "idle", "-views", "4", "-frames", "2", "-size", "24x32"}
	a := runAnimimpostor(t, rig, filepath.Join(dir, "shaded"), append(args, "-scene=false", "-mesh", "none", "-shader", "wgsl,godot,unreal-hlsl,unity-hlsl")...)
	b := runAnimimpostor(t, rig, filepath.Join(dir, "shaded2"), append(args, "-scene=false", "-mesh", "none", "-shader", "unity-hlsl,unreal-hlsl,godot,wgsl", "-shader-out", filepath.Join(dir, "elsewhere"))...)
	want := []string{"KilnAnimImpostor.hlsl", "KilnAnimImpostorVertex.hlsl", "KilnAnimImpostorPixel.hlsl", "KilnAnimImpostorUnreal.md", "kiln_anim_impostor.gdshader", "kiln_anim_impostor.wgsl"}
	if len(a.Shaders) != len(want) || len(b.Shaders) != len(want) {
		t.Fatalf("shaders %v and %v, want %v", a.Shaders, b.Shaders, want)
	}
	for i, name := range want {
		if a.Shaders[i] != filepath.Join(dir, "shaded", "shaders", name) || b.Shaders[i] != filepath.Join(dir, "elsewhere", name) {
			t.Fatalf("shader %d = %s and %s, want %s", i, a.Shaders[i], b.Shaders[i], name)
		}
		if !slices.Contains(a.Files, a.Shaders[i]) {
			t.Errorf("files lack %s", a.Shaders[i])
		}
		da, errA := os.ReadFile(a.Shaders[i])
		db, errB := os.ReadFile(b.Shaders[i])
		if errA != nil || errB != nil || !bytes.Equal(da, db) {
			t.Fatalf("%s differs between runs (%v, %v)", name, errA, errB)
		}
		if !strings.HasSuffix(name, ".md") && !strings.Contains(string(da), "4.0") {
			t.Errorf("%s lacks the 4 yaw views", name)
		}
	}
	if a.Files[len(a.Files)-1] != a.Metadata {
		t.Errorf("files end with %s, want impostor.json", a.Files[len(a.Files)-1])
	}

	// The scene draws with the -shader wgsl file when both land in shaders/, listed once.
	c := runAnimimpostor(t, rig, filepath.Join(dir, "scened"), append(args, "-shader", "wgsl")...)
	path := filepath.Join(dir, "scened", "shaders", impostorshader.AnimWGSLFile)
	n := 0
	for _, f := range c.Files {
		if f == path {
			n++
		}
	}
	if n != 1 || len(c.Shaders) != 1 || c.Shaders[0] != path {
		t.Errorf("the WGSL file is listed %d times in files, shaders %v", n, c.Shaders)
	}

	for _, bad := range [][]string{{"-scene-sprites", "-scene=false"}, {"-mesh", "none"}, {"-shader-out", filepath.Join(dir, "x")}, {"-shader", "hlsl"}} {
		code, _, _ := clitest1.RunCapture(t, append(append([]string{"animimpostor", rig, "-o", filepath.Join(dir, "bad")}, args...), bad...)...)
		if code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want the usage code", bad, code)
		}
	}
}
