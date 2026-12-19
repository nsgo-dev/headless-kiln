package clitests2

import (
	"bytes"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestAtlasCLIKeepsMSFTLODs runs kiln atlas on a board whose coarser level is an MSFT_lod alternate, which NSGo Game does not load, and checks that both modes keep the level as an alternate with its screen coverage, that every level samples the atlas where the finest one does, that the same input writes the same bytes, and that kiln glbopt keeps the chain of the atlased file.
func TestAtlasCLIKeepsMSFTLODs(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		mode   string
		repeat float32
	}{{"remap", 1}, {"rebake", 2}} {
		siblings, err := os.ReadFile(clitest3.WriteAtlasLODFixture(t, dir, tc.repeat))
		if err != nil {
			t.Fatal(err)
		}
		msft, _, err := sceneface.WriteGLBMSFTLOD(siblings, []string{"Board"}, 2, []float32{0.4, 0})
		if err != nil {
			t.Fatal(err)
		}
		in := filepath.Join(dir, tc.mode, "board.glb")
		if err := os.MkdirAll(filepath.Dir(in), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(in, msft, 0o644); err != nil {
			t.Fatal(err)
		}
		wantTris, _, wantMSFT := clitest1.GlbLODLevels(t, in)
		if !wantMSFT || len(wantTris["Board"]) != 2 {
			t.Fatalf("fixture chains %v (MSFT_lod %v), want Board with 2 levels", wantTris, wantMSFT)
		}
		t.Run(tc.mode, func(t *testing.T) {
			var outs [][]byte
			for run := range 2 {
				out := filepath.Join(dir, tc.mode, []string{"a", "b"}[run], "board-atlas.glb")
				code, stdout, stderr := clitest1.RunCapture(t, "atlas", in, "-o", out, "-size", "128", "-margin", "2", "-mode", tc.mode, "-json")
				if code != clicore.ExitOK {
					t.Fatalf("exit %d\n%s\n%s", code, stdout, stderr)
				}
				var res cliuv.AtlasResult
				clitest1.DecodeOne(t, stdout, &res)
				if res.ImportSidecar == "" {
					t.Error("no import sidecar written for the LOD chain")
				}
				for _, d := range res.Diagnostics {
					if strings.Contains(d.Message, "detail level") {
						t.Errorf("unexpected diagnostic %q", d.Message)
					}
				}
				outs = append(outs, clitest1.MustRead(t, out))
			}
			if !bytes.Equal(outs[0], outs[1]) {
				t.Error("atlas wrote different bytes for the same MSFT_lod input")
			}
			out := filepath.Join(dir, tc.mode, "a", "board-atlas.glb")
			tris, cov, isMSFT := clitest1.GlbLODLevels(t, out)
			if !isMSFT || len(tris) != 1 || len(tris["Board"]) != 2 || !slices.Equal(cov["Board"], []float64{0.4, 0}) {
				t.Fatalf("atlas wrote chains %v coverage %v (MSFT_lod %v), want Board's 2 levels as MSFT_lod at [0.4 0]", tris, cov, isMSFT)
			}

			sc, ds, _, err := cliuv.LoadAtlasInput(out)
			if err != nil || sc == nil {
				t.Fatalf("load %s: %v %v", out, err, ds)
			}
			var board *scenemodel.Part
			for _, d := range sc.Built.Drawables {
				for pi := range d.Parts {
					if len(d.Parts[pi].LODs) > 0 {
						board = &d.Parts[pi]
					}
				}
			}
			if board == nil || len(board.LODs) != 2 {
				t.Fatal("the written model does not load with the board's two detail levels")
			}
			atlas := board.Material.BaseColorTexture
			if atlas == nil || atlas.Image == nil {
				t.Fatal("the board does not draw with the atlas")
			}
			fine, coarse := board.LODs[0].Mesh, board.LODs[1].Mesh
			for _, pt := range [][2]float64{{0.1, 0.3}, {0.4, 0.8}, {0.6, 0.2}, {0.9, 0.7}} {
				want, ok1 := clitest1.TexelAt(fine, atlas.Image, pt[0], pt[1])
				got, ok2 := clitest1.TexelAt(coarse, atlas.Image, pt[0], pt[1])
				if !ok1 || !ok2 {
					t.Fatalf("a level does not cover %v", pt)
				}
				if d := max(clitest2.AbsDiff(uint32(want.R), uint32(got.R)), clitest2.AbsDiff(uint32(want.G), uint32(got.G)), clitest2.AbsDiff(uint32(want.B), uint32(got.B))); d > 3 {
					t.Errorf("at %v the finest level samples %v but the coarser one %v", pt, want, got)
				}
			}

			opt := filepath.Join(dir, tc.mode, "board-opt.glb")
			if code, stdout, stderr := clitest1.RunCapture(t, "glbopt", out, "-o", opt, "-json"); code != clicore.ExitOK {
				t.Fatalf("glbopt: exit %d\n%s\n%s", code, stdout, stderr)
			}
			gotTris, gotCov, gotMSFT := clitest1.GlbLODLevels(t, opt)
			if !gotMSFT || len(gotTris["Board"]) != 2 || !slices.Equal(gotCov["Board"], cov["Board"]) {
				t.Errorf("glbopt of the atlased file kept chains %v coverage %v (MSFT_lod %v), want %v at %v", gotTris, gotCov, gotMSFT, tris, cov)
			}
		})
	}
}

// TestAtlasCLIWithoutLODsUnchanged checks that a .glb without LOD chains comes out of kiln atlas as BuildMaterialAtlas and ExportGLB write what loadMeshInput loads.
func TestAtlasCLIWithoutLODsUnchanged(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "props.scene.yaml")
	clitest2.WriteFile(t, scenePath, `version: 4
name: Props
layers:
  - name: main
    objects:
      - id: rock
        csg:
          shape: sphere
          radius: 0.5
      - id: pebble
        x: 2
        csg:
          shape: box
          size: [0.5, 0.5, 0.5]
`)
	in := filepath.Join(dir, "props.glb")
	if code, stdout, stderr := clitest1.RunCapture(t, "mesh", scenePath, "-o", in); code != clicore.ExitOK {
		t.Fatalf("mesh: exit %d\n%s\n%s", code, stdout, stderr)
	}
	for _, mode := range []string{"remap", "rebake"} {
		t.Run(mode, func(t *testing.T) {
			out := filepath.Join(dir, mode, "out.glb")
			if code, stdout, stderr := clitest1.RunCapture(t, "atlas", in, "-o", out, "-size", "128", "-mode", mode, "-json"); code != clicore.ExitOK {
				t.Fatalf("atlas: exit %d\n%s\n%s", code, stdout, stderr)
			}
			sc, _, err := climesh.LoadMeshInput(in)
			if err != nil {
				t.Fatal(err)
			}
			m, err := scenelod.ParseMaterialAtlasMode(mode)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := sceneperf.BuildMaterialAtlas(sc.Built, scenelod.MaterialAtlasOptions{Size: 128, Margin: scenelod.DefaultMaterialAtlasMargin, JoinParts: true, Mode: m}); err != nil {
				t.Fatal(err)
			}
			want, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(clitest1.MustRead(t, out), want) {
				t.Error("atlas of a .glb without LODs differs from BuildMaterialAtlas and ExportGLB")
			}
			if _, err := os.Stat(out + importsettings.Suffix); !os.IsNotExist(err) {
				t.Errorf("atlas wrote an import sidecar for a file without LODs (%v)", err)
			}
		})
	}
}

// TestAtlasCLIKeepsMSFTLODChainsApart runs kiln atlas on the MSFT_lod chains kiln mesh -lods writes for two objects that share a material, so joining the parts would merge one chain's levels into the other's, and checks that every node keeps its levels and their screen coverage.
func TestAtlasCLIKeepsMSFTLODChainsApart(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "textures"), 0o755); err != nil {
		t.Fatal(err)
	}
	clitest3.WriteSolidPNG(t, filepath.Join(dir, "textures", "albedo.png"), color.RGBA{R: 180, G: 110, B: 85, A: 255})
	clitest2.WriteFile(t, filepath.Join(dir, "albedo.material.yaml"), "type: material\nversion: 1\nname: Albedo\ntexture: textures/albedo.png\n")
	scenePath := filepath.Join(dir, "props.scene.yaml")
	clitest2.WriteFile(t, scenePath, `version: 4
name: Props
layers:
  - name: main
    objects:
      - id: rock
        csg:
          shape: sphere
          radius: 0.5
        material: albedo.material.yaml
      - id: pebble
        x: 2
        csg:
          shape: sphere
          radius: 0.25
        material: albedo.material.yaml
`)
	in := filepath.Join(dir, "props.glb")
	if code, stdout, stderr := clitest1.RunCapture(t, "mesh", scenePath, "-lods", "1,0.5,0.25", "-lod-layout", "msft", "-o", in, "-json"); code != clicore.ExitOK {
		t.Fatalf("mesh -lods: exit %d\n%s\n%s", code, stdout, stderr)
	}
	wantTris, wantCov, wantMSFT := clitest1.GlbLODLevels(t, in)
	if len(wantTris) != 2 || !wantMSFT {
		t.Fatalf("mesh -lods wrote chains %v (MSFT_lod %v), want rock and pebble", wantTris, wantMSFT)
	}
	for _, mode := range []string{"remap", "rebake"} {
		t.Run(mode, func(t *testing.T) {
			out := filepath.Join(dir, mode, "props-atlas.glb")
			if code, stdout, stderr := clitest1.RunCapture(t, "atlas", in, "-o", out, "-size", "128", "-mode", mode, "-json"); code != clicore.ExitOK {
				t.Fatalf("atlas: exit %d\n%s\n%s", code, stdout, stderr)
			}
			gotTris, gotCov, gotMSFT := clitest1.GlbLODLevels(t, out)
			if !gotMSFT || len(gotTris) != len(wantTris) {
				t.Fatalf("atlas kept chains %v (MSFT_lod %v), want %v", gotTris, gotMSFT, wantTris)
			}
			for node, want := range wantTris {
				if got := gotTris[node]; !slices.Equal(got, want) {
					t.Errorf("%s: levels draw %v triangles after atlas, want %v", node, got, want)
				}
				if !slices.Equal(gotCov[node], wantCov[node]) {
					t.Errorf("%s: MSFT_screencoverage %v after atlas, want %v", node, gotCov[node], wantCov[node])
				}
			}
		})
	}
}
