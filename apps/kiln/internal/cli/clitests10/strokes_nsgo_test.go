package clitests10

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// TestStrokesNSGo writes a preset's last frame as an NSGo Game scene, which NSGo Game builds and draws, a scene layer per strokes layer at the file's size.
func TestStrokesNSGo(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "fx", "slash.scene.yaml")
	code, stdout, stderr := clitest1.RunApp(t, nil, "strokes", "-preset", "slash", "-seed", "2", "-nsgo", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stderr, stdout)
	}
	var doc clitintmask.StrokesResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.NSGo != out || doc.NSGoFrame != doc.Start+doc.Frames-1 {
		t.Fatalf("result %+v", doc)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	scene, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: filepath.Base(out)})
	if err != nil {
		t.Fatal(err)
	}
	built, err := sceneformat.Build(scene, nil)
	if err != nil {
		t.Fatal(err)
	}
	objects := 0
	for _, l := range built.Layers {
		objects += len(l.Lines) + len(l.Polygons)
	}
	if len(built.Layers) != doc.Layers || objects == 0 || scene.VirtualWidth != float32(doc.CellWidth) || scene.VirtualHeight != float32(doc.CellHeight) {
		t.Fatalf("scene %vx%v of %d layers and %d objects; result %+v", scene.VirtualWidth, scene.VirtualHeight, len(built.Layers), objects, doc)
	}
	img, bg := rendercore.Frame2D(built, rendercore.Options2D{W: 64, H: 32, SS: 2})
	if rendercore.Blank2D(img, bg) {
		t.Error("the scene draws nothing")
	}
	if code, _, _ := clitest1.RunApp(t, nil, "strokes", "-preset", "slash", "-nsgo", filepath.Join(dir, "slash.yaml")); code != clicore.ExitUsage {
		t.Errorf("-nsgo without .scene.yaml exits %d, want a usage error", code)
	}
}
