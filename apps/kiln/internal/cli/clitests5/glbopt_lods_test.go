package clitests5

import (
	"bytes"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestGLBOptKeepsLODChains optimizes the LOD chains kiln mesh -lods writes in both layouts and checks that kiln glbopt keeps every node's levels, their screen coverage and the layout, draws no level with more triangles than before, and writes the same bytes twice. The two objects share a material, so joining them would merge one chain's levels into another's.
func TestGLBOptKeepsLODChains(t *testing.T) {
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
	for _, layout := range []string{"msft", "siblings"} {
		t.Run(layout, func(t *testing.T) {
			in := filepath.Join(dir, layout, "props.glb")
			if code, stdout, stderr := clitest1.RunCapture(t, "mesh", scenePath, "-lods", "1,0.5,0.25", "-lod-layout", layout, "-o", in, "-json"); code != clicore.ExitOK {
				t.Fatalf("mesh -lods: exit %d\n%s\n%s", code, stdout, stderr)
			}
			wantTris, wantCov, wantMSFT := clitest1.GlbLODLevels(t, in)
			if len(wantTris) != 2 || wantMSFT != (layout == "msft") {
				t.Fatalf("mesh -lods -lod-layout %s wrote chains %v (MSFT_lod %v), want rock and pebble", layout, wantTris, wantMSFT)
			}
			var outs [][]byte
			for run := range 2 {
				out := filepath.Join(dir, layout, "out", []string{"a.glb", "b.glb"}[run])
				code, stdout, stderr := clitest1.RunCapture(t, "glbopt", in, "-o", out, "-json")
				if code != clicore.ExitOK {
					t.Fatalf("glbopt: exit %d\n%s\n%s", code, stdout, stderr)
				}
				var res climesh.GlboptResult
				clitest1.DecodeOne(t, stdout, &res)
				if res.ImportSidecar != out+importsettings.Suffix {
					t.Errorf("glbopt importSidecar = %q, want %q", res.ImportSidecar, out+importsettings.Suffix)
				}
				gotTris, gotCov, gotMSFT := clitest1.GlbLODLevels(t, out)
				if gotMSFT != wantMSFT || len(gotTris) != len(wantTris) {
					t.Fatalf("glbopt kept chains %v (MSFT_lod %v), want %v (MSFT_lod %v)", gotTris, gotMSFT, wantTris, wantMSFT)
				}
				for node, want := range wantTris {
					got := gotTris[node]
					if len(got) != len(want) {
						t.Errorf("%s: %d levels after glbopt, want %d", node, len(got), len(want))
						continue
					}
					for k := range want {
						if got[k] == 0 || got[k] > want[k] {
							t.Errorf("%s level %d: %d triangles after glbopt, want 1..%d", node, k, got[k], want[k])
						}
					}
					if !slices.Equal(gotCov[node], wantCov[node]) {
						t.Errorf("%s: MSFT_screencoverage %v after glbopt, want %v", node, gotCov[node], wantCov[node])
					}
				}
				f, err := importsettings.Parse(clitest1.MustRead(t, res.ImportSidecar))
				if err != nil || f.Model == nil || len(f.Model.LODs) != 3 {
					t.Fatalf("sidecar %v (%v): want 3 lods", f, err)
				}
				data := clitest1.MustRead(t, out)
				outs = append(outs, data)
			}
			if !bytes.Equal(outs[0], outs[1]) {
				t.Error("glbopt wrote different bytes for the same LOD chain")
			}
		})
	}
}

// TestGLBOptWithoutLODsUnchanged checks that a .glb without a LOD chain comes out of kiln glbopt as OptimizeBuiltGLB and ExportGLB write it.
func TestGLBOptWithoutLODsUnchanged(t *testing.T) {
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
	out := filepath.Join(dir, "out.glb")
	if code, stdout, stderr := clitest1.RunCapture(t, "glbopt", in, "-o", out, "-json"); code != clicore.ExitOK {
		t.Fatalf("glbopt: exit %d\n%s\n%s", code, stdout, stderr)
	}
	sc, _, err := climesh.LoadMeshInput(in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := authorglb.OptimizeBuiltGLB(sc.Built, authorglb.DefaultGLBOptOptions()); err != nil {
		t.Fatal(err)
	}
	var anims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		anims = append(anims, mc.Animation)
	}
	want, _, err := sceneexportglb.ExportGLB(sc.Built, anims)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(clitest1.MustRead(t, out), want) {
		t.Error("glbopt of a .glb without LODs differs from OptimizeBuiltGLB and ExportGLB")
	}
	if _, err := os.Stat(out + importsettings.Suffix); !os.IsNotExist(err) {
		t.Errorf("glbopt wrote an import sidecar for a file without LODs (%v)", err)
	}
}
