package clitest4

import (
	"image"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// litFrame renders the scene a .glb sculpt is placed in through NSGo Game's lit renderer in the given render shading ("" for lit), after edit changes the loaded scene.
func LitFrame(t *testing.T, dir, glb, shading string, w, h int, edit func(*sceneclothedit1.Scene)) *image.RGBA {
	t.Helper()
	path := filepath.Join(dir, strings.TrimSuffix(glb, ".glb")+".scene.yaml")
	clitest2.WriteFile(t, path, `version: 4
name: Lit
layers:
  - name: stage
    objects:
      - id: view
        "y": 0.3
        posZ: 1.3
        camera:
          fov: 40
          current: true
      - id: key
        "y": 5
        rotX: -0.5
        rotY: 0.4
        light:
          kind: directional
      - id: hero
        model: `+glb+"\n")
	sc, ds, err := sceneclothedit1.Load(path, scenecore2.LoadOptions{})
	if err != nil || sc == nil || diag.HasErrors(ds) {
		t.Fatalf("load %s: %v %v", path, err, ds)
	}
	if edit != nil {
		edit(sc)
	}
	sess, err := renderanime.NewSession(sc.Built, rendercore.Options{W: w, H: h, Shading: shading})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	cam, ok := sc.Built.ActiveCamera(float32(w) / float32(h))
	if !ok {
		t.Fatal("no camera")
	}
	img, _, err := sess.Frame(cam)
	if err != nil {
		t.Fatal(err)
	}
	return img
}
