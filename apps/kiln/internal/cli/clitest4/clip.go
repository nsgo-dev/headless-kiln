package clitest4

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func NewGLBPoser(t *testing.T, path string) *clitest3.GlbPoser {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := modelfile.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := anim3d.NewPlayer(doc)
	if err != nil {
		t.Fatal(err)
	}
	p.SetLoop(false)
	return &clitest3.GlbPoser{Doc: doc, Player: p}
}

func FaceClipRig(t *testing.T) (string, int) {
	t.Helper()
	dir := clitest3.ClipRig(t)
	path := filepath.Join(dir, "rig.glb")
	sculpt := filepath.Join(dir, "rig.sculpt.yaml")
	src, err := os.ReadFile(sculpt)
	if err != nil {
		t.Fatal(err)
	}
	clitest1.WriteTestFile(t, sculpt, strings.Replace(string(src), "shape: sphere, pos: [0, 1.6", "name: face, shape: sphere, pos: [0, 1.6", 1)+`
shapes:
  - name: blinkLeft
    primitives:
      face: {move: [0.01, 0, 0]}
  - name: blinkRight
    primitives:
      face: {move: [-0.01, 0, 0]}
  - name: jawOpen
    primitives:
      face: {move: [0, -0.015, 0]}
`)
	if code, _, msg := clitest1.RunCapture(t, "sculpt", sculpt, "-o", path); code != clicore.ExitOK {
		t.Fatal(msg)
	}
	doc := clitest2.LoadGLBDoc(t, path)
	node := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Mesh >= 0 })
	if node < 0 || len(gltf.ResolveWeights(doc, node)) != 3 {
		t.Fatal("missing sculpt shapes")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	face := scenecore4.GLBNodeAnimation{Name: "face", Times: []float32{0, .5, 1}, Channels: []scenecore2.GLBNodeChannel{{Node: node, Path: "weights", Values: []float32{0, 0, 0, 1, 0, .2, 0, .5, 1}}}}
	data, _, err = scenecore6.AppendGLBAnimations(data, []scenecore4.GLBNodeAnimation{face})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		t.Fatal(err)
	}
	return dir, node
}
