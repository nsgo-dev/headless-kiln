package clitest3

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

func WriteLevelScene(t *testing.T) (string, *sceneclothedit1.Scene) {
	t.Helper()
	dir := t.TempDir()
	clitest2.WriteTestInstancerPropGLB(t, filepath.Join(dir, "models", "crate.glb"))
	if err := os.MkdirAll(filepath.Join(dir, "materials"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "materials", "red.material.yaml"), []byte("type: material\nversion: 1\nname: Red\nbaseColor: '#ff3030'\nroughness: 0.6\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "yard.scene.yaml")
	if err := os.WriteFile(path, []byte(clitest1.LevelSceneYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, ds, err := sceneclothedit1.Load(path, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("load: %v %v", err, ds)
	}
	return path, sc
}

// sceneWorld is n's world transform composed in float64 from the local transforms of it and its ancestors.
func SceneWorld(n *scene3d.Node) [16]float64 {
	f := func(v float32) float64 {
		d, _ := strconv.ParseFloat(strconv.FormatFloat(float64(v), 'g', -1, 32), 64)
		return d
	}
	m := clitest1.M16Identity()
	for cur := n; cur != nil; cur = cur.Parent() {
		l := cur.Local
		m = clitest1.M16Mul(clitest1.M16TRS([3]float64{f(l.Pos.X), f(l.Pos.Y), f(l.Pos.Z)}, [4]float64{f(l.Rot.X), f(l.Rot.Y), f(l.Rot.Z), f(l.Rot.W)}, [3]float64{f(l.Scale.X), f(l.Scale.Y), f(l.Scale.Z)}), m)
	}
	return m
}

func HasNote(rep clibakemaps.ExportLevelResult, engine, prefix string) bool {
	for _, n := range clitest1.EngineNotes(rep, engine) {
		if strings.HasPrefix(n, prefix) {
			return true
		}
	}
	return false
}
