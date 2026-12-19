package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/importsettings"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
)

// glbLODLevels reads the LOD chains of the .glb at path: for every finest-level node, the triangles each of its levels draws, finest first, and under MSFT_lod its MSFT_screencoverage.
func glbLODLevels(t *testing.T, path string) (tris map[string][]int, coverage map[string][]float64, msft bool) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	jLen := binary.LittleEndian.Uint32(data[12:16])
	var doc struct {
		ExtensionsUsed []string `json:"extensionsUsed"`
		Nodes          []struct {
			Name       string `json:"name"`
			Mesh       *int   `json:"mesh"`
			Children   []int  `json:"children"`
			Extensions struct {
				MSFTLOD *struct {
					IDs []int `json:"ids"`
				} `json:"MSFT_lod"`
			} `json:"extensions"`
			Extras struct {
				Coverage []float64 `json:"MSFT_screencoverage"`
			} `json:"extras"`
		} `json:"nodes"`
		Meshes []struct {
			Primitives []struct {
				Indices int `json:"indices"`
			} `json:"primitives"`
		} `json:"meshes"`
		Accessors []struct {
			Count int `json:"count"`
		} `json:"accessors"`
	}
	if err := json.Unmarshal(data[20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	meshTris := func(ni int) int {
		n := 0
		if m := doc.Nodes[ni].Mesh; m != nil {
			for _, p := range doc.Meshes[*m].Primitives {
				n += doc.Accessors[p.Indices].Count / 3
			}
		}
		return n
	}
	tris, coverage = map[string][]int{}, map[string][]float64{}
	msft = slices.Contains(doc.ExtensionsUsed, "MSFT_lod")
	if msft {
		for i, n := range doc.Nodes {
			if n.Extensions.MSFTLOD == nil {
				continue
			}
			levels := []int{meshTris(i)}
			for _, id := range n.Extensions.MSFTLOD.IDs {
				levels = append(levels, meshTris(id))
			}
			tris[n.Name], coverage[n.Name] = levels, n.Extras.Coverage
		}
		return tris, coverage, msft
	}
	byBase := map[string]map[int]int{}
	for i, n := range doc.Nodes {
		base, lv, ok := gltf.ParseLODNodeName(n.Name)
		if !ok || n.Mesh == nil {
			continue
		}
		if byBase[base] == nil {
			byBase[base] = map[int]int{}
		}
		byBase[base][lv] = meshTris(i)
	}
	for i, n := range doc.Nodes {
		if lv := byBase[n.Name]; lv != nil && n.Mesh != nil {
			lv[0] = meshTris(i)
		}
	}
	for base, lv := range byBase {
		levels := make([]int, len(lv))
		for k, n := range lv {
			if k < len(levels) {
				levels[k] = n
			}
		}
		tris[base] = levels
	}
	return tris, coverage, msft
}

// TestGLBOptKeepsLODChains optimizes the LOD chains kiln mesh -lods writes in both layouts and checks that kiln glbopt keeps every node's levels, their screen coverage and the layout, draws no level with more triangles than before, and writes the same bytes twice. The two objects share a material, so joining them would merge one chain's levels into another's.
func TestGLBOptKeepsLODChains(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "textures"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeSolidPNG(t, filepath.Join(dir, "textures", "albedo.png"), color.RGBA{R: 180, G: 110, B: 85, A: 255})
	writeFile(t, filepath.Join(dir, "albedo.material.yaml"), "type: material\nversion: 1\nname: Albedo\ntexture: textures/albedo.png\n")
	scenePath := filepath.Join(dir, "props.scene.yaml")
	writeFile(t, scenePath, `version: 4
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
			if code, stdout, stderr := runCapture(t, "mesh", scenePath, "-lods", "1,0.5,0.25", "-lod-layout", layout, "-o", in, "-json"); code != ExitOK {
				t.Fatalf("mesh -lods: exit %d\n%s\n%s", code, stdout, stderr)
			}
			wantTris, wantCov, wantMSFT := glbLODLevels(t, in)
			if len(wantTris) != 2 || wantMSFT != (layout == "msft") {
				t.Fatalf("mesh -lods -lod-layout %s wrote chains %v (MSFT_lod %v), want rock and pebble", layout, wantTris, wantMSFT)
			}
			var outs [][]byte
			for run := range 2 {
				out := filepath.Join(dir, layout, "out", []string{"a.glb", "b.glb"}[run])
				code, stdout, stderr := runCapture(t, "glbopt", in, "-o", out, "-json")
				if code != ExitOK {
					t.Fatalf("glbopt: exit %d\n%s\n%s", code, stdout, stderr)
				}
				var res glboptResult
				decodeOne(t, stdout, &res)
				if res.ImportSidecar != out+importsettings.Suffix {
					t.Errorf("glbopt importSidecar = %q, want %q", res.ImportSidecar, out+importsettings.Suffix)
				}
				gotTris, gotCov, gotMSFT := glbLODLevels(t, out)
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
				f, err := importsettings.Parse(mustRead(t, res.ImportSidecar))
				if err != nil || f.Model == nil || len(f.Model.LODs) != 3 {
					t.Fatalf("sidecar %v (%v): want 3 lods", f, err)
				}
				data := mustRead(t, out)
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
	writeFile(t, scenePath, `version: 4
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
	if code, stdout, stderr := runCapture(t, "mesh", scenePath, "-o", in); code != ExitOK {
		t.Fatalf("mesh: exit %d\n%s\n%s", code, stdout, stderr)
	}
	out := filepath.Join(dir, "out.glb")
	if code, stdout, stderr := runCapture(t, "glbopt", in, "-o", out, "-json"); code != ExitOK {
		t.Fatalf("glbopt: exit %d\n%s\n%s", code, stdout, stderr)
	}
	sc, _, err := loadMeshInput(in)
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
	if !bytes.Equal(mustRead(t, out), want) {
		t.Error("glbopt of a .glb without LODs differs from OptimizeBuiltGLB and ExportGLB")
	}
	if _, err := os.Stat(out + importsettings.Suffix); !os.IsNotExist(err) {
		t.Errorf("glbopt wrote an import sidecar for a file without LODs (%v)", err)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
