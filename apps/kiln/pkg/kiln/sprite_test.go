package kiln_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

// TestBakeSprite bakes a named, looping clip mirrored with a point, and two scene files as subjects, through BakeSprite, and loads both atlases with NSGo Game's sprite.LoadAtlas.
func TestBakeSprite(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{
		"anim.scene.yaml":      testAnimatedSceneYAML,
		"anim.cutscene.yaml":   testCutsceneYAML,
		"slide.animation.yaml": testAnimationYAML,
		"ball.scene.yaml":      testSphereSceneYAML,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	load := func(r *kiln.SpriteResult) *sprite.Atlas {
		t.Helper()
		png, err := os.ReadFile(r.Image)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(r.Atlas)
		if err != nil {
			t.Fatal(err)
		}
		a, err := sprite.LoadAtlas(core.ImageSource{Data: png}, data)
		if err != nil {
			t.Fatalf("sprite.LoadAtlas: %v", err)
		}
		return a
	}

	r, ds, err := kiln.BakeSprite(kiln.SpriteOptions{
		Scene:      filepath.Join(dir, "anim.scene.yaml"),
		Clips:      []kiln.SpriteClip{{Name: "slide", Cutscene: filepath.Join(dir, "anim.cutscene.yaml"), Loop: true}},
		FPS:        4,
		Directions: 4,
		Width:      16,
		Height:     16,
		Elevation:  30,
		Mirror:     true,
		Points:     []string{"mover"},
		Device:     kiln.DeviceCPU,
		Output:     filepath.Join(dir, "out", "slide.png"),
	})
	if err != nil || r == nil || kiln.HasErrors(ds) {
		t.Fatalf("BakeSprite: %v %v", err, ds)
	}
	a := load(r)
	if r.Frames != 16 || len(a.Frames) != 16 || len(a.Animations) != 4 || !a.Animations["slide_E"].Loop {
		t.Fatalf("%d frames, animations %v", len(a.Frames), a.Animations)
	}
	e, w := a.Frames["slide_E_0001"], a.Frames["slide_W_0001"]
	if e.X != w.X || e.Y != w.Y {
		t.Errorf("slide_E_0001 at %v,%v does not reuse slide_W_0001 at %v,%v", e.X, e.Y, w.X, w.Y)
	}
	if _, ok := a.Frames["slide_S_0003"].Point("mover"); !ok {
		t.Error("slide_S_0003 has no point mover")
	}
	if r.ImportSidecar == "" {
		t.Error("no import sidecar")
	}

	r, _, err = kiln.BakeSprite(kiln.SpriteOptions{
		Subjects:   []kiln.SpriteSubject{{Scene: filepath.Join(dir, "ball.scene.yaml")}, {Scene: filepath.Join(dir, "anim.scene.yaml"), Object: "mover"}},
		Directions: 1,
		Width:      16,
		Height:     16,
		Device:     kiln.DeviceCPU,
		Output:     filepath.Join(dir, "out", "props.png"),
	})
	if err != nil {
		t.Fatal(err)
	}
	a = load(r)
	if _, ok := a.Frames["ball"]; !ok || len(a.Frames) != 2 {
		t.Errorf("frames %v, want ball and mover", a.Frames)
	}
	if _, ok := a.Frames["mover"]; !ok {
		t.Errorf("frames %v, want ball and mover", a.Frames)
	}

	if _, _, err := kiln.BakeSprite(kiln.SpriteOptions{Scene: filepath.Join(dir, "ball.scene.yaml"), Directions: 3, Output: filepath.Join(dir, "x.png")}); err == nil {
		t.Error("Directions 3 baked")
	}
}
