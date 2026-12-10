package cli

import (
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/importsettings"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// TestMeshLODChainEngineLoads writes a textured two-object LOD chain with kiln mesh -lods and builds it with NSGo Game's own scenemodel.Build through scenemodel.Assets: each object's levels are attached to it with the sidecar's thresholds, the coarser nodes are not drawn on their own, and the texture is stored once.
func TestMeshLODChainEngineLoads(t *testing.T) {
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
	game := filepath.Join(dir, "game")
	glbPath := filepath.Join(game, "props.glb")
	code, stdout, stderr := runCapture(t, "mesh", scenePath, "-lods", "1,0.5,0.25", "-o", glbPath, "-json")
	if code != ExitOK {
		t.Fatalf("mesh -lods: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var mr meshResult
	decodeOne(t, stdout, &mr)
	if mr.File != glbPath || mr.ImportSidecar != glbPath+importsettings.Suffix || mr.LODManifest != "" || len(mr.LODs) != 3 {
		t.Fatalf("mesh -lods = file %q, sidecar %q, manifest %q, %d levels; want one .glb, its sidecar, no lods.json and 3 levels", mr.File, mr.ImportSidecar, mr.LODManifest, len(mr.LODs))
	}
	for i := 1; i < 3; i++ {
		if mr.LODs[i].Triangles >= mr.LODs[i-1].Triangles {
			t.Errorf("lod%d has %d triangles, lod%d %d: want fewer each level", i, mr.LODs[i].Triangles, i-1, mr.LODs[i-1].Triangles)
		}
	}
	if _, err := os.Stat(filepath.Join(game, "lods.json")); err == nil {
		t.Error("a .glb chain wrote lods.json")
	}

	data, err := os.ReadFile(glbPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Images) != 1 {
		t.Errorf("the chain embeds %d images, want the texture once", len(doc.Images))
	}
	names := map[string]bool{}
	for _, n := range doc.Nodes {
		names[n.Name] = true
	}
	for _, want := range []string{"rock", "rock_LOD1", "rock_LOD2", "pebble", "pebble_LOD1", "pebble_LOD2"} {
		if !names[want] {
			t.Errorf("no node %q in the chain; nodes %v", want, names)
		}
	}

	side, err := os.ReadFile(mr.ImportSidecar)
	if err != nil {
		t.Fatal(err)
	}
	f, err := importsettings.Parse(side)
	if err != nil {
		t.Fatalf("the sidecar does not parse: %v\n%s", err, side)
	}
	if f.Model == nil || len(f.Model.LODs) != 3 {
		t.Fatalf("sidecar model = %+v, want 3 lods", f.Model)
	}

	writeFile(t, filepath.Join(game, "level.scene.yaml"), `version: 4
name: Level
layers:
  - name: main
    objects:
      - id: props
        model: props.glb
`)
	sdata, err := os.ReadFile(filepath.Join(game, "level.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	sdoc, err := sceneformat.Parse(sdata)
	if err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(sdoc, scene3d.NewNode("level"), scenemodel.NewAssets(os.DirFS(game)))
	if err != nil {
		t.Fatalf("scenemodel.Build: %v", err)
	}
	drawn := 0
	for _, d := range built.Drawables {
		if d == nil || len(d.Parts) == 0 {
			continue
		}
		drawn++
		for pi, p := range d.Parts {
			if len(p.LODs) != 3 {
				t.Fatalf("node %q part %d has %d levels, want 3", d.Node.Name, pi, len(p.LODs))
			}
			for i, lv := range p.LODs {
				if lv.MinScreenRatio != f.Model.LODs[i].MinScreenRatio {
					t.Errorf("node %q level %d draws from %v, the sidecar says %v", d.Node.Name, i, lv.MinScreenRatio, f.Model.LODs[i].MinScreenRatio)
				}
				if i > 0 && lv.Triangles >= p.LODs[i-1].Triangles {
					t.Errorf("node %q level %d has %d triangles, level %d %d", d.Node.Name, i, lv.Triangles, i-1, p.LODs[i-1].Triangles)
				}
			}
		}
	}
	if drawn != 2 {
		t.Errorf("the engine draws %d nodes, want the 2 finest with their levels attached", drawn)
	}

	// A threshold tuned in the sidecar survives the next run with as many levels.
	f.Model.LODs[0].MinScreenRatio = 0.4
	tuned, err := importsettings.Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, mr.ImportSidecar, string(tuned))
	if code, stdout, stderr := runCapture(t, "mesh", scenePath, "-lods", "1,0.5,0.25", "-o", glbPath, "-json"); code != ExitOK {
		t.Fatalf("second mesh -lods: exit %d\n%s\n%s", code, stdout, stderr)
	}
	again, err := os.ReadFile(mr.ImportSidecar)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(tuned) {
		t.Errorf("a second run rewrote the tuned sidecar:\n%s\nwant\n%s", again, tuned)
	}
}

// TestLODRatiosDecrease refuses -lods ratios that do not name ever coarser levels.
func TestLODRatiosDecrease(t *testing.T) {
	for _, s := range []string{"0.5,0.5", "0.25,0.5", "1,0"} {
		if _, err := parseLODRatios(s); err == nil {
			t.Errorf("parseLODRatios(%q) accepted", s)
		}
	}
	if got, err := parseLODRatios("1, 0.5,0.1"); err != nil || len(got) != 3 {
		t.Errorf("parseLODRatios(1, 0.5,0.1) = %v, %v", got, err)
	}
}

// TestSpritePixelArtSidecar checks the import sidecar of a -pixel-art sheet as NSGo Game reads it: nearest filtering, a slice that cuts the sheet into the atlas's frames, and each cell's pivot equal to the frame's ground anchor. A trimmed sheet gets the filter only.
func TestSpritePixelArtSidecar(t *testing.T) {
	dir := t.TempDir()
	charDir := filepath.Join(dir, "char")
	if code, _, stderr := runCapture(t, "init", "-template", "character", charDir); code != ExitOK {
		t.Fatalf("init: exit %d, stderr %s", code, stderr)
	}
	out := filepath.Join(dir, "walk.png")
	code, stdout, stderr := runCapture(t, "sprite", filepath.Join(charDir, "character.scene.yaml"), "-anim", filepath.Join(charDir, "walk.cutscene.yaml"), "-fps", "2", "-dirs", "2", "-size", "24x24", "-pixel-art", "-atlas-format", "kiln", "-o", out, "-json")
	if code != ExitOK {
		t.Fatalf("sprite: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var doc spriteResult
	decodeOne(t, stdout, &doc)
	var atlas spriteAtlas
	adata, err := os.ReadFile(doc.Atlas)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(adata, &atlas); err != nil {
		t.Fatal(err)
	}
	f := readSidecar(t, doc.ImportSidecar)
	if f.Image == nil || f.Image.Filter != "nearest" || f.Image.Slice == nil {
		t.Fatalf("sidecar image %+v, want filter nearest and a slice", f.Image)
	}
	img := readPNG(t, out)
	cells, _, _, err := f.Image.Slice.Cells(img.Rect)
	if err != nil || len(cells) != len(atlas.Frames) {
		t.Fatalf("slice cuts %d cells (%v), the atlas has %d frames", len(cells), err, len(atlas.Frames))
	}
	for i, fr := range atlas.Frames {
		if cells[i].Min.X != fr.X || cells[i].Min.Y != fr.Y || cells[i].Dx() != fr.W || cells[i].Dy() != fr.H {
			t.Errorf("cell %d is %v, frame %s is at %d,%d %dx%d", i, cells[i], fr.Name, fr.X, fr.Y, fr.W, fr.H)
		}
		if p, ok := f.Image.Pivot.ForCell(i); !ok || p != (importsettings.PivotPoint{fr.PivotX, fr.PivotY}) {
			t.Errorf("cell %d pivot %v, frame %s pivot (%v, %v)", i, p, fr.Name, fr.PivotX, fr.PivotY)
		}
	}

	code, stdout, stderr = runCapture(t, "sprite", filepath.Join(charDir, "character.scene.yaml"), "-dirs", "2", "-size", "24x24", "-pixel-art", "-trim", "-atlas-format", "kiln", "-o", out, "-json")
	if code != ExitOK {
		t.Fatalf("sprite -trim: exit %d\n%s\n%s", code, stdout, stderr)
	}
	decodeOne(t, stdout, &doc)
	if f := readSidecar(t, doc.ImportSidecar); f.Image == nil || f.Image.Filter != "nearest" || f.Image.Slice != nil || f.Image.Pivot != nil {
		t.Errorf("trimmed sheet sidecar image %+v, want filter nearest only", f.Image)
	}
}

// readSidecar parses the import sidecar at path with importsettings.Parse, as the engine does.
func readSidecar(t *testing.T, path string) *importsettings.File {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	f, err := importsettings.Parse(data)
	if err != nil {
		t.Fatalf("%s: %v\n%s", path, err, data)
	}
	return f
}
