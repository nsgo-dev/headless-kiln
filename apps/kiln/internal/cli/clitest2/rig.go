package clitest2

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenetemple"
)

// rigHuman is autorig's plain T-pose humanoid: an unskinned 1.77 m OBJ facing +Z, its left forearm running along +X from the elbow at x = 0.45 to the wrist at 0.71, 1.44 m up.
var RigHuman = filepath.Join("..", "character", "autorig", "testdata", "human.obj")

// loadModelScene loads the model at path as the one object m of a scene, with no animation playing.
func LoadRestScene(t *testing.T, path string) *sceneclothedit1.Scene {
	t.Helper()
	dir := filepath.Dir(path)
	yaml := fmt.Sprintf("version: 4\nname: rest\nlayers:\n  - name: main\n    objects:\n      - id: m\n        model: %q\n", filepath.Base(path))
	sc, ds, err := sceneclothedit1.LoadBytes(filepath.Join(dir, "_rest.scene.yaml"), []byte(yaml), scenecore2.LoadOptions{FS: os.DirFS(dir)})
	if err != nil || diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v %+v", path, err, ds)
	}
	return sc
}

// onlySkin returns the one skin pose of sc with its one skinned surface.
func OnlySkin(t *testing.T, sc *sceneclothedit1.Scene) (*scenetemple.SkinPose, *scenetemple.SkinSurface) {
	t.Helper()
	ps := scenetemple.SkinPoses(sc)
	if len(ps) != 1 || len(ps[0].Surfaces) != 1 {
		t.Fatalf("%d skins, want one with one surface", len(ps))
	}
	return ps[0], ps[0].Surfaces[0]
}

func JointIndex(t *testing.T, p *scenetemple.SkinPose, name string) int {
	t.Helper()
	for i, j := range p.Joints {
		if j.ID == name || strings.HasSuffix(j.ID, "/"+name) {
			return i
		}
	}
	t.Fatalf("no joint %s", name)
	return -1
}

func SqDist3(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}
