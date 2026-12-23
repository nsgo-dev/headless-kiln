package clitests11

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/world3d"
)

const eightLayerRules = ",,,,e=0-0.3:0-1,f=0.3-0.6:0-1,g=0.6-1:0-0.5,h=0-1:0.5-1"

func runTerrainExport(t *testing.T, args ...string) clitexpack.TerrainResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"terrain", "-seed", "7", "-erode", "200", "-json"}, args...), nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln terrain %v exited %d; stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var doc clitexpack.TerrainResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout.String())
	}
	return doc
}

// referenceHeights16 returns the terrain's own 16-bit heightmap, written with -height-out.
func referenceHeights16(t *testing.T, res string) *image.Gray16 {
	t.Helper()
	path := filepath.Join(t.TempDir(), "h.png")
	runTerrainExport(t, "-resolution", res, "-height-out", path, "-o", filepath.Join(filepath.Dir(path), "t.glb"))
	g, ok := clitest4.DecodeExportPNG(t, path).(*image.Gray16)
	if !ok {
		t.Fatalf("-height-out is not 16-bit gray")
	}
	return g
}

func TestTerrainExportNSGoLoadsWithEightLayersAndCollider(t *testing.T) {
	dir := t.TempDir()
	doc := runTerrainExport(t, "-resolution", "65", "-export", "nsgo", "-out-dir", dir, "-layer-rules", eightLayerRules, "-collider", "heightfield")
	if doc.Export == nil || len(doc.Export.Layers) != 8 || doc.File != "" {
		t.Fatalf("unexpected export report: %+v file=%q", doc.Export, doc.File)
	}

	hm, td, err := world3d.LoadTerrainFS(os.DirFS(dir), "terrain.terrain.yaml")
	if err != nil {
		t.Fatalf("NSGo Game LoadTerrainFS: %v", err)
	}
	if hm.Splat.LayerCount() != 8 || len(td.SplatMaps) != 2 {
		t.Fatalf("layers = %d, splatMaps = %v; want 8 layers in 2 maps", hm.Splat.LayerCount(), td.SplatMaps)
	}
	if hm.Cols != 65 || hm.Rows != 65 || hm.CellSize != 1 || hm.HeightScale != 16 || hm.Origin.X != -32 || hm.Origin.Z != -32 {
		t.Fatalf("heightmap %dx%d cell=%v scale=%v origin=%v", hm.Cols, hm.Rows, hm.CellSize, hm.HeightScale, hm.Origin)
	}
	for y := range hm.Splat.Height() {
		for x := range hm.Splat.Width() {
			sum := float32(0)
			for l := range 8 {
				sum += hm.Splat.TexelWeight(l, x, y)
			}
			if math.Abs(float64(sum)-1) > 1e-5 {
				t.Fatalf("texel (%d,%d) weights sum to %v", x, y, sum)
			}
		}
	}
	ref := referenceHeights16(t, "65")
	for i, h := range hm.Heights {
		want := float64(ref.Gray16At(i%65, i/65).Y) / 65535
		if math.Abs(float64(h)-want) > 1.0/65535 {
			t.Fatalf("height %d = %v, want %v within one 16-bit step", i, h, want)
		}
	}

	sceneDoc, err := sceneformat.Parse(clitest3.ReadFile(t, filepath.Join(dir, "terrain.scene.yaml")))
	if err != nil {
		t.Fatalf("parse scene: %v", err)
	}
	built, err := scenemodel.Build(sceneDoc, scene3d.NewScene().Root(), scenemodel.NewAssets(os.DirFS(dir)))
	if err != nil {
		t.Fatalf("scenemodel.Build: %v", err)
	}
	phys, err := scenemodel.BuildPhysics(built, nil, nil)
	if err != nil {
		t.Fatalf("BuildPhysics: %v", err)
	}
	if phys.Heightfields["terrain"] == nil {
		t.Fatalf("scene has no heightfield collider")
	}
}

func TestTerrainExportNSGoWeightMaps(t *testing.T) {
	dir := t.TempDir()
	runTerrainExport(t, "-resolution", "33", "-export", "nsgo", "-out-dir", dir, "-weightmaps")
	hm, td, err := world3d.LoadTerrainFS(os.DirFS(dir), "terrain.terrain.yaml")
	if err != nil {
		t.Fatalf("LoadTerrainFS: %v", err)
	}
	if hm.Splat.LayerCount() != 4 || len(td.SplatMaps) != 0 || td.Layers[0].WeightMap != "terrain.grass.weight.png" {
		t.Fatalf("unexpected weightmap terrain: %d layers, %+v", hm.Splat.LayerCount(), td)
	}
}

func TestTerrainExportNSGoNeedsSquareCells(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"terrain", "-resolution", "33", "-size", "64x32", "-export", "nsgo", "-out-dir", t.TempDir()}, nil, &stdout, &stderr); code == clicore.ExitOK {
		t.Fatalf("non-square cells should fail")
	}
}

func TestTerrainExportUnity(t *testing.T) {
	// A native 2^n+1 resolution copies heights exactly, mirrored in X.
	dir := t.TempDir()
	doc := runTerrainExport(t, "-resolution", "129", "-export", "unity", "-out-dir", dir)
	if doc.Export.Resampled || doc.Export.Resolution != [2]int{129, 129} {
		t.Fatalf("unexpected export: %+v", doc.Export)
	}
	raw := clitest3.ReadFile(t, filepath.Join(dir, "terrain.raw"))
	if len(raw) != 2*129*129 {
		t.Fatalf("raw is %d bytes, want %d", len(raw), 2*129*129)
	}
	ref := referenceHeights16(t, "129")
	for z := range 129 {
		for x := range 129 {
			got := binary.LittleEndian.Uint16(raw[2*(z*129+x):])
			if want := ref.Gray16At(128-x, z).Y; got != want {
				t.Fatalf("raw (%d,%d) = %d, want %d (little-endian, X mirrored)", x, z, got, want)
			}
		}
	}
	splat := clitest4.DecodeExportPNG(t, filepath.Join(dir, "terrain.splat0.png")).(*image.NRGBA)
	if b := splat.Bounds(); b.Dx() != 128 || b.Dy() != 128 {
		t.Fatalf("alphamap is %v, want 128x128", b)
	}
	assertSplatSums(t, splat.Pix, 4)

	var meta unityTerrainImportTest
	if err := json.Unmarshal(clitest3.ReadFile(t, filepath.Join(dir, "terrain.unity.json")), &meta); err != nil {
		t.Fatal(err)
	}
	if meta.HeightmapResolution != 129 || meta.AlphamapResolution != 128 || meta.TerrainSize != [3]float64{64, 16, 64} {
		t.Fatalf("unexpected unity.json: %+v", meta)
	}

	// Other resolutions resample to the next power of two plus one.
	doc = runTerrainExport(t, "-resolution", "100", "-size", "64x32", "-export", "unity", "-out-dir", t.TempDir())
	if !doc.Export.Resampled || doc.Export.Resolution != [2]int{129, 129} || doc.Export.SourceResolution != [2]int{100, 100} {
		t.Fatalf("unexpected resampled export: %+v", doc.Export)
	}
}

type unityTerrainImportTest struct {
	HeightmapResolution int        `json:"heightmapResolution"`
	AlphamapResolution  int        `json:"alphamapResolution"`
	TerrainSize         [3]float64 `json:"terrainSize"`
}

func TestTerrainExportUnreal(t *testing.T) {
	dir := t.TempDir()
	doc := runTerrainExport(t, "-resolution", "127", "-export", "unreal", "-out-dir", dir, "-layer-rules", eightLayerRules)
	if doc.Export.Resampled || doc.Export.Resolution != [2]int{127, 127} || len(doc.Export.Layers) != 8 {
		t.Fatalf("unexpected export: %+v", doc.Export)
	}
	raw := clitest3.ReadFile(t, filepath.Join(dir, "terrain.r16"))
	if len(raw) != 2*127*127 {
		t.Fatalf("r16 is %d bytes", len(raw))
	}
	ref := referenceHeights16(t, "127")
	for i := range 127 * 127 {
		if got, want := binary.LittleEndian.Uint16(raw[2*i:]), ref.Gray16At(i%127, i/127).Y; got != want {
			t.Fatalf("r16 sample %d = %d, want %d", i, got, want)
		}
	}
	sums := make([]int, 127*127)
	for _, l := range doc.Export.Layers {
		g, ok := clitest4.DecodeExportPNG(t, filepath.Join(dir, "terrain_"+l+".png")).(*image.Gray)
		if !ok || g.Bounds().Dx() != 127 || g.Bounds().Dy() != 127 {
			t.Fatalf("weightmap %s is not 127x127 gray", l)
		}
		for i, v := range g.Pix {
			sums[i] += int(v)
		}
	}
	for i, s := range sums {
		if s != 255 {
			t.Fatalf("texel %d weights sum to %d, want 255", i, s)
		}
	}
	var meta struct {
		Scale    [3]float64 `json:"scale"`
		Location [3]float64 `json:"location"`
	}
	if err := json.Unmarshal(clitest3.ReadFile(t, filepath.Join(dir, "terrain.unreal.json")), &meta); err != nil {
		t.Fatal(err)
	}
	// 16 m of height: 1600 cm / 512 = Z scale 3.125, raised by half the range.
	if meta.Scale[2] != 3.125 || meta.Location[2] != 800 || math.Abs(meta.Scale[0]-6400.0/126) > 1e-5 {
		t.Fatalf("unexpected scale %v location %v", meta.Scale, meta.Location)
	}

	doc = runTerrainExport(t, "-resolution", "200", "-export", "unreal", "-out-dir", t.TempDir())
	if !doc.Export.Resampled || doc.Export.Resolution != [2]int{253, 253} {
		t.Fatalf("200 should resample to the 253 Landscape size: %+v", doc.Export)
	}
}

func assertSplatSums(t *testing.T, pix []byte, channels int) {
	t.Helper()
	for i := 0; i < len(pix); i += 4 {
		s := 0
		for c := range channels {
			s += int(pix[i+c])
		}
		if s != 255 {
			t.Fatalf("texel %d weights sum to %d", i/4, s)
		}
	}
}

func TestTerrainExportKeepsOtherOutputsAndIsDeterministic(t *testing.T) {
	outputs := func(export bool) map[string][]byte {
		dir := t.TempDir()
		args := []string{"-resolution", "33", "-o", filepath.Join(dir, "t.glb"), "-splatmap", filepath.Join(dir, "s.png"), "-height-out", filepath.Join(dir, "h.png")}
		if export {
			args = append(args, "-export", "nsgo", "-out-dir", filepath.Join(dir, "ex"), "-layer-rules", eightLayerRules)
		}
		runTerrainExport(t, args...)
		files := map[string][]byte{}
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				rel, _ := filepath.Rel(dir, p)
				files[rel] = clitest3.ReadFile(t, p)
			}
			return nil
		})
		return files
	}
	plain, a, b := outputs(false), outputs(true), outputs(true)
	for name, data := range plain {
		if !bytes.Equal(data, a[name]) {
			t.Fatalf("-export changed %s", name)
		}
	}
	if len(a) != len(plain)+4 {
		t.Fatalf("export wrote %d files, want %d", len(a)-len(plain), 4)
	}
	for name, data := range a {
		if !bytes.Equal(data, b[name]) {
			t.Fatalf("%s differs between runs", name)
		}
	}
}

func TestTerrainExportLayerArrayMatchesWeightOrder(t *testing.T) {
	dir := t.TempDir()
	doc := runTerrainExport(t, "-resolution", "33", "-export", "unity", "-out-dir", dir, "-layer-biome", "desert", "-layer-array")
	la := doc.Export.LayerArray
	if la == nil || la.Columns != 4 || la.Rows != 1 || la.LayerSize != mediasprite.DefaultSplatLayerSize {
		t.Fatalf("layer array report: %+v", la)
	}
	if !slices.Equal(la.Layers, doc.Export.Layers) || !slices.Equal(la.Layers, []string{"sand", "sandstone", "dry_clay", "gravel"}) {
		t.Fatalf("array layers %v, weight layers %v", la.Layers, doc.Export.Layers)
	}
	mats, err := mediasprite.GenerateBiomeLayers(mediasprite.SplatBiomeDesert, mediasprite.DefaultSplatLayerSize, mediasprite.DefaultSplatSeed)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []struct {
		file string
		pick func(mediasprite.SplatMaterialLayer) *image.NRGBA
	}{
		{la.Albedo, func(l mediasprite.SplatMaterialLayer) *image.NRGBA { return l.Albedo }},
		{la.Normal, func(l mediasprite.SplatMaterialLayer) *image.NRGBA { return l.Normal }},
		{la.ORM, func(l mediasprite.SplatMaterialLayer) *image.NRGBA { return l.ORM }},
	} {
		sheet := clitest4.DecodeExportPNG(t, filepath.Join(dir, s.file))
		for i := range la.Layers {
			got, err := mediatexdelight.TexArrayLayer(sheet, la.Columns, la.Rows, i)
			if err != nil {
				t.Fatal(err)
			}
			want := s.pick(mats[i])
			b := got.Bounds()
			for y := 0; y < b.Dy(); y++ {
				for x := 0; x < b.Dx(); x++ {
					if !clitest3.SameRGBA(got.At(b.Min.X+x, b.Min.Y+y), want.At(x, y)) {
						t.Fatalf("%s slice %d (%s) differs from the biome layer at (%d,%d)", s.file, i, la.Layers[i], x, y)
					}
				}
			}
		}
	}
	// Without -layer-array the export is unchanged.
	plain := t.TempDir()
	base := runTerrainExport(t, "-resolution", "33", "-export", "unity", "-out-dir", plain, "-layer-biome", "desert")
	if base.Export.LayerArray != nil || len(doc.Export.Files) != len(base.Export.Files)+3 {
		t.Fatalf("files with arrays %d, without %d", len(doc.Export.Files), len(base.Export.Files))
	}
	for _, f := range base.Export.Files {
		if !bytes.Equal(clitest3.ReadFile(t, filepath.Join(plain, f.Name)), clitest3.ReadFile(t, filepath.Join(dir, f.Name))) {
			t.Errorf("%s changed with -layer-array", f.Name)
		}
	}
}

func TestTerrainExportLayerArrayNeedsBiomeTextures(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"-export", "nsgo", "-out-dir", dir, "-layer-array"},
		{"-export", "nsgo", "-out-dir", dir, "-layer-rules", eightLayerRules, "-layer-array"},
		{"-o", filepath.Join(dir, "t.glb"), "-layer-array"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"terrain", "-resolution", "33"}, args...), nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage: %s", args, code, stderr.String())
		}
	}
}
