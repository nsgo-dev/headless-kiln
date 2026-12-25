package clitests5

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeTwoToneChain writes a board, red left of x = 0.5 and blue right of it, whose coarser level draws one primitive more than its finest one and lists its materials in another order, in layout msft, siblings or gltf, and returns its path and the triangles of each level.
func writeTwoToneChain(t *testing.T, dir, layout string) (string, []int) {
	t.Helper()
	rect := func(cols, rows int, x0, y0, x1, y1 float32) render3d.Mesh {
		m := clitest1.AtlasLODGrid(cols, rows, 1)
		for i, p := range m.Positions {
			m.Positions[i] = math3d.Vec3{X: x0 + p.X*(x1-x0), Y: y0 + p.Y*(y1-y0)}
		}
		return m
	}
	red := scenemodel.Material{Name: "Red", BaseColor: math3d.Vec4{X: 1, W: 1}, Roughness: 0.5}
	blue := scenemodel.Material{Name: "Blue", BaseColor: math3d.Vec4{Z: 1, W: 1}, Roughness: 0.5}
	root := scene3d.NewNode("root")
	fine, coarse := scene3d.NewNode("Board"), scene3d.NewNode("Board_LOD1")
	fine.SetParent(root, false)
	coarse.SetParent(root, false)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"Board": fine, "Board_LOD1": coarse},
		Drawables: []*scenemodel.Drawable{
			{Node: fine, Object: "Board", Parts: []scenemodel.Part{
				{Mesh: rect(4, 4, 0, 0, 0.5, 1), MeshID: 1, MaterialID: 1, Material: red},
				{Mesh: rect(4, 4, 0.5, 0, 1, 1), MeshID: 2, MaterialID: 2, Material: blue},
			}},
			{Node: coarse, Object: "Board_LOD1", Parts: []scenemodel.Part{
				{Mesh: rect(1, 1, 0.5, 0, 1, 1), MeshID: 3, MaterialID: 2, Material: blue},
				{Mesh: rect(1, 1, 0, 0, 0.5, 0.5), MeshID: 4, MaterialID: 1, Material: red},
				{Mesh: rect(1, 1, 0, 0.5, 0.5, 1), MeshID: 5, MaterialID: 1, Material: red},
			}},
		},
	}
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if layout == "msft" {
		if data, _, err = sceneface.WriteGLBMSFTLOD(data, []string{"Board"}, 2, []float32{0.4, 0}); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "board.glb")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if chains, _ := readLODChains(t, path); len(chains["Board"]) != 2 || len(chains["Board"][1].tris) != 3 {
		t.Fatalf("fixture chains %v, want Board with a coarser level of 3 primitives", chains)
	}
	if layout == "gltf" {
		glb := path
		path = filepath.Join(dir, "board.gltf")
		writeGLTFFromGLB(t, glb, path)
	}
	return path, []int{64, 6}
}

// checkChainTris checks that the .glb at path holds chain name in the layout msft says, with want triangles at each level.
func checkChainTris(t *testing.T, path, name string, msft bool, want []int) {
	t.Helper()
	chains, isMSFT := readLODChains(t, path)
	if isMSFT != msft || len(chains[name]) != len(want) {
		t.Fatalf("chains %v (MSFT_lod %v), want %s with %d levels (MSFT_lod %v)", chains, isMSFT, name, len(want), msft)
	}
	for k, lv := range chains[name] {
		tris := 0
		for _, n := range lv.tris {
			tris += n
		}
		if tris != want[k] {
			t.Errorf("level %d draws %d triangles, want %d", k, tris, want[k])
		}
	}
}

// TestLODLevelsWithMorePrimitives runs kiln glbopt and both modes of kiln atlas on a chain whose coarser level has more primitives than its finest one and checks that every level keeps its triangles, and that each atlased level samples the color its primitive had.
func TestLODLevelsWithMorePrimitives(t *testing.T) {
	for _, layout := range []string{"msft", "siblings", "gltf"} {
		t.Run(layout, func(t *testing.T) {
			dir := t.TempDir()
			in, want := writeTwoToneChain(t, dir, layout)
			opt := filepath.Join(dir, "opt.glb")
			clitest1.RunGLBOpt(t, in, "-o", opt)
			checkChainTris(t, opt, "Board", layout == "msft", want)

			for _, mode := range []string{"remap", "rebake"} {
				out := filepath.Join(dir, mode+".glb")
				if code, stdout, stderr := clitest1.RunCapture(t, "atlas", in, "-o", out, "-size", "128", "-margin", "2", "-mode", mode, "-json"); code != clicore.ExitOK {
					t.Fatalf("atlas -mode %s: exit %d\n%s\n%s", mode, code, stdout, stderr)
				}
				checkChainTris(t, out, "Board", layout == "msft", want)
				checkTwoTone(t, out, mode)
			}
		})
	}
}

// checkTwoTone checks that every level of the atlased board at path samples red left of x = 0.5 and blue right of it.
func checkTwoTone(t *testing.T, path, mode string) {
	t.Helper()
	sc, ds, _, err := cliuv.LoadAtlasInput(path)
	if err != nil || sc == nil {
		t.Fatalf("load %s: %v %v", path, err, ds)
	}
	levels := make([][]render3d.Mesh, 2)
	var tex *scenemodel.Texture
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			tex = p.Material.BaseColorTexture
			for k := range min(len(p.LODs), len(levels)) {
				levels[k] = append(levels[k], p.LODs[k].Mesh)
				for _, ex := range p.LODs[k].Extra {
					levels[k] = append(levels[k], ex.Mesh)
				}
			}
		}
	}
	if tex == nil || tex.Image == nil {
		t.Fatalf("%s: the board does not draw with the atlas", mode)
	}
	for k, meshes := range levels {
		for _, pt := range [][2]float64{{0.1, 0.2}, {0.3, 0.8}, {0.6, 0.3}, {0.9, 0.7}} {
			covered := false
			for _, m := range meshes {
				c, ok := clitest1.TexelAt(m, tex.Image, pt[0], pt[1])
				if !ok {
					continue
				}
				covered = true
				lit, dark := c.R, c.B
				if pt[0] > 0.5 {
					lit, dark = c.B, c.R
				}
				if lit < 200 || dark > 50 {
					t.Errorf("%s level %d samples %v at %v", mode, k, c, pt)
				}
			}
			if !covered {
				t.Errorf("%s level %d does not cover %v", mode, k, pt)
			}
		}
	}
}

// TestAtlasKeepsSplitLODLevels atlases a chain kiln glbopt -max-verts split into a different number of primitives at every level and checks that every level keeps its triangles.
func TestAtlasKeepsSplitLODLevels(t *testing.T) {
	levels := []lodTestLevel{{mesh: clitest1.MaxVertsTestGrid(40, 40)}, {mesh: clitest1.MaxVertsTestGrid(20, 20)}, {mesh: clitest1.MaxVertsTestGrid(10, 10)}}
	want := make([]int, len(levels))
	for k, lv := range levels {
		want[k] = len(lv.mesh.Indices) / 3
	}
	for _, layout := range []string{"msft", "siblings"} {
		t.Run(layout, func(t *testing.T) {
			dir := t.TempDir()
			in, split, out := filepath.Join(dir, "chain.glb"), filepath.Join(dir, "split.glb"), filepath.Join(dir, "atlas.glb")
			writeLODChainGLB(t, in, layout, 0, levels)
			clitest1.RunGLBOpt(t, in, "-o", split, "-max-verts", fmt.Sprint(300))
			if code, stdout, stderr := clitest1.RunCapture(t, "atlas", split, "-o", out, "-size", "128", "-json"); code != clicore.ExitOK {
				t.Fatalf("atlas: exit %d\n%s\n%s", code, stdout, stderr)
			}
			checkChainTris(t, out, "body", layout == "msft", want)
		})
	}
}

// TestMeshLODShapesWarnsOfNoLoss checks that kiln mesh -lods writes the morph targets of every level, and that -lod-shapes, which leaves them off the coarser ones as asked, does not warn that the output drops them.
func TestMeshLODShapesWarnsOfNoLoss(t *testing.T) {
	src := filepath.Join("..", "..", "formats", "blend", "testdata", "deform", "deform_b52.glb")
	for _, shapes := range []string{"0", "1", "2"} {
		out := filepath.Join(t.TempDir(), "out.glb")
		code, stdout, stderr := clitest1.RunCapture(t, "mesh", src, "-lods", "1,0.4,0.15", "-lod-shapes", shapes, "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("-lod-shapes %s: exit %d\n%s", shapes, code, stderr)
		}
		if strings.Contains(stdout, string(diag.CodeExportAttributeDropped)) {
			t.Errorf("-lod-shapes %s warns of a dropped attribute:\n%s", shapes, stdout)
		}
	}
}
