package sceneterraingen

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/world3d"
)

// TerrainExportFormat names an engine terrain system that ExportTerrain targets.
type TerrainExportFormat string

const (
	TerrainExportNSGo   TerrainExportFormat = "nsgo"
	TerrainExportUnity  TerrainExportFormat = "unity"
	TerrainExportUnreal TerrainExportFormat = "unreal"
)

// TerrainExportFormats lists the supported engine terrain targets in stable order.
func TerrainExportFormats() []string {
	return []string{string(TerrainExportNSGo), string(TerrainExportUnity), string(TerrainExportUnreal)}
}

// Unity heightmaps must be square with a power of two plus one samples per side.
const (
	minUnityHeightmapRes = 33
	maxUnityHeightmapRes = 4097
)

// unrealLandscapeSizes is the "Recommended Landscape Sizes" table of Unreal Engine's Landscape Technical Guide (overall size in vertices per side); each fills whole components with no wasted quads.
var unrealLandscapeSizes = []int{127, 253, 505, 1009, 2017, 4033, 8129}

// unrealZScalePerCm converts a height range in centimetres into a Landscape Z scale: at Z scale 100 the 16-bit range spans 512 m (-256 m to +256 m), so the ratio is 1/512.
const unrealZScalePerCm = 1.0 / 512.0

// TerrainLayerWeights holds per-texel terrain layer weights at the heightfield's vertex grid: layer c lives in channel c%4 of Maps[c/4], and the layers of a texel sum to 255.
type TerrainLayerWeights struct {
	Names []string
	Maps  []*image.NRGBA
}

// TerrainExportOptions configures ExportTerrain.
type TerrainExportOptions struct {
	Format TerrainExportFormat
	// Name prefixes every exported file.
	Name string
	// Layers defaults to the terrain's own splatmap (grass, rock, sand, snow).
	Layers *TerrainLayerWeights
	// LayerWeightMaps writes one grayscale weight map per layer instead of RGBA splat maps (nsgo only; unreal always writes per-layer maps).
	LayerWeightMaps bool
	// Collider adds an NSGo Game scene whose terrain object carries a heightfield collider3d (nsgo only).
	Collider bool
	// Scene adds an NSGo Game scene that places the terrain, as Collider does without the collider (nsgo only).
	Scene bool
}

// TerrainExportFile is one file of an engine export, named relative to the export directory.
type TerrainExportFile struct {
	Name string `json:"name"`
	Role string `json:"role"`
	Data []byte `json:"-"`
}

// TerrainExport is the result of ExportTerrain: the files to write and what the target engine needs to import them.
type TerrainExport struct {
	Format string `json:"format"`
	// SourceResolution is the terrain heightfield's [cols, rows].
	SourceResolution [2]int `json:"sourceResolution"`
	// Resolution is the exported heightmap's [cols, rows].
	Resolution [2]int `json:"resolution"`
	// Resampled reports that Resolution differs from SourceResolution because the engine requires specific sizes.
	Resampled bool `json:"resampled"`
	// WeightResolution is the exported splat or weight maps' [cols, rows].
	WeightResolution [2]int              `json:"weightResolution"`
	Layers           []string            `json:"layers"`
	Files            []TerrainExportFile `json:"files"`
	// LayerArray describes the layer texture arrays, when the export has them.
	LayerArray *TerrainLayerArray `json:"layerArray,omitempty"`
}

// TerrainLayerArray names the sliced sheets that hold the layers' materials as 2D texture arrays: slice i of each sheet is the material of Layers[i], the layer whose weight is channel i%4 of weight map i/4.
type TerrainLayerArray struct {
	Columns   int      `json:"columns"`
	Rows      int      `json:"rows"`
	LayerSize int      `json:"layerSize"`
	Layers    []string `json:"layers"`
	Albedo    string   `json:"albedo"`
	Normal    string   `json:"normal"`
	ORM       string   `json:"orm"`
}

// unityTerrainImport is the import sidecar of a Unity export.
type unityTerrainImport struct {
	Engine              string     `json:"engine"`
	Heightmap           string     `json:"heightmap"`
	HeightmapResolution int        `json:"heightmapResolution"`
	Depth               int        `json:"depth"`
	ByteOrder           string     `json:"byteOrder"`
	FlipVertically      bool       `json:"flipVertically"`
	TerrainSize         [3]float64 `json:"terrainSize"`
	Position            [3]float64 `json:"position"`
	AlphamapResolution  int        `json:"alphamapResolution"`
	Alphamaps           []string   `json:"alphamaps"`
	AlphamapOrigin      string     `json:"alphamapOrigin"`
	Layers              []string   `json:"layers"`
	Axes                string     `json:"axes"`
	SourceResolution    [2]int     `json:"sourceResolution"`
	Resampled           bool       `json:"resampled"`
}

// unrealTerrainImport is the import sidecar of an Unreal export.
type unrealTerrainImport struct {
	Engine           string            `json:"engine"`
	Heightmap        string            `json:"heightmap"`
	Resolution       int               `json:"resolution"`
	Depth            int               `json:"depth"`
	ByteOrder        string            `json:"byteOrder"`
	Scale            [3]float64        `json:"scale"`
	Location         [3]float64        `json:"location"`
	HeightRangeM     float64           `json:"heightRangeM"`
	ZScaleFormula    string            `json:"zScaleFormula"`
	Weightmaps       []unrealLayerFile `json:"weightmaps"`
	Axes             string            `json:"axes"`
	SourceResolution [2]int            `json:"sourceResolution"`
	Resampled        bool              `json:"resampled"`
}

type unrealLayerFile struct {
	Layer string `json:"layer"`
	File  string `json:"file"`
}

// DefaultTerrainLayerWeights returns res's own 4-layer splatmap as export layers.
func DefaultTerrainLayerWeights(res *TerrainResult) *TerrainLayerWeights {
	return &TerrainLayerWeights{Names: []string{"grass", "rock", "sand", "snow"}, Maps: []*image.NRGBA{res.Splatmap}}
}

// ExportTerrain converts a built terrain into the heightmap, layer weights and descriptor files an engine terrain system imports.
func ExportTerrain(res *TerrainResult, opts TerrainExportOptions) (*TerrainExport, error) {
	if res == nil || len(res.Heightfield) == 0 {
		return nil, fmt.Errorf("terrain export: no heightfield")
	}
	name := opts.Name
	if name == "" {
		name = "terrain"
	}
	layers := opts.Layers
	if layers == nil {
		layers = DefaultTerrainLayerWeights(res)
	}
	if n := len(layers.Names); n < 1 || n > mediasprite.MaxSplatLayers || len(layers.Maps) != (n+3)/4 {
		return nil, fmt.Errorf("terrain export: %d layers in %d maps, want 1-%d layers in one map per 4", n, len(layers.Maps), mediasprite.MaxSplatLayers)
	}
	resX, resZ := res.Stats.ResX, res.Stats.ResZ
	for i, m := range layers.Maps {
		if b := m.Bounds(); b.Dx() != resX || b.Dy() != resZ {
			return nil, fmt.Errorf("terrain export: layer map %d is %dx%d, want the heightfield's %dx%d", i, b.Dx(), b.Dy(), resX, resZ)
		}
	}
	if opts.Format != TerrainExportNSGo && (opts.Collider || opts.Scene || opts.LayerWeightMaps) {
		return nil, fmt.Errorf("terrain export: scenes, heightfield colliders and per-layer weight maps are NSGo options")
	}
	out := &TerrainExport{
		Format:           string(opts.Format),
		SourceResolution: [2]int{resX, resZ},
		Layers:           append([]string(nil), layers.Names...),
	}
	switch opts.Format {
	case TerrainExportNSGo:
		return out, exportTerrainNSGo(out, res, layers, name, opts)
	case TerrainExportUnity:
		return out, exportTerrainUnity(out, res, layers, name)
	case TerrainExportUnreal:
		return out, exportTerrainUnreal(out, res, layers, name)
	}
	return nil, fmt.Errorf("terrain export: unknown format %q (want %s)", opts.Format, strings.Join(TerrainExportFormats(), ", "))
}

func exportTerrainNSGo(out *TerrainExport, res *TerrainResult, layers *TerrainLayerWeights, name string, opts TerrainExportOptions) error {
	st := res.Stats
	cellX := st.SizeX / float64(st.ResX-1)
	cellZ := st.SizeZ / float64(st.ResZ-1)
	if math.Abs(cellX-cellZ) > 1e-9*math.Max(cellX, cellZ) {
		return fmt.Errorf("terrain export: NSGo terrains use square cells, but -size and -resolution give %g x %g m; make sizeX/(resX-1) equal sizeZ/(resZ-1)", cellX, cellZ)
	}
	out.Resolution = out.SourceResolution
	out.WeightResolution = out.SourceResolution

	heightFile := name + ".height.png"
	heightPNG, err := encodePNGBytes(res.HeightImage)
	if err != nil {
		return err
	}
	files := []TerrainExportFile{{Name: heightFile, Role: "heightmap", Data: heightPNG}}

	doc := &world3d.TerrainDoc{
		Version:     world3d.TerrainFormatVersion,
		Name:        name,
		Heightmap:   heightFile,
		CellSize:    float32(cellX),
		HeightScale: float32(st.Height),
		Origin:      &[3]float32{float32(-st.SizeX / 2), 0, float32(-st.SizeZ / 2)},
	}
	for _, l := range layers.Names {
		doc.Layers = append(doc.Layers, world3d.TerrainLayerDoc{Name: l})
	}
	if opts.LayerWeightMaps {
		for i, l := range layers.Names {
			file := fmt.Sprintf("%s.%s.weight.png", name, fileSafe(l, i))
			data, err := encodePNGBytes(layerGray(layers, i))
			if err != nil {
				return err
			}
			doc.Layers[i].WeightMap = file
			files = append(files, TerrainExportFile{Name: file, Role: "weightmap", Data: data})
		}
	} else {
		for i, m := range layers.Maps {
			file := fmt.Sprintf("%s.splat%d.png", name, i)
			data, err := encodePNGBytes(m)
			if err != nil {
				return err
			}
			doc.SplatMaps = append(doc.SplatMaps, file)
			files = append(files, TerrainExportFile{Name: file, Role: "splatmap", Data: data})
		}
	}
	yamlData, err := world3d.EncodeTerrain(doc)
	if err != nil {
		return fmt.Errorf("terrain export: %w", err)
	}
	terrainFile := name + ".terrain.yaml"
	files = append(files, TerrainExportFile{Name: terrainFile, Role: "terrain", Data: yamlData})
	if opts.Collider || opts.Scene {
		scene := fmt.Sprintf("version: 4\nlayers:\n  - name: world\n    objects:\n      - id: terrain\n        terrain: %s\n", terrainFile)
		if opts.Collider {
			scene += "        components:\n          collider3d:\n            version: 1\n            shape: heightfield\n"
		}
		files = append(files, TerrainExportFile{Name: name + ".scene.yaml", Role: "scene", Data: []byte(scene)})
	}
	out.Files = files
	return nil
}

func exportTerrainUnity(out *TerrainExport, res *TerrainResult, layers *TerrainLayerWeights, name string) error {
	st := res.Stats
	n := minUnityHeightmapRes
	for n < max(st.ResX, st.ResZ) && n < maxUnityHeightmapRes {
		n = (n-1)*2 + 1
	}
	if max(st.ResX, st.ResZ) > n {
		return fmt.Errorf("terrain export: %dx%d exceeds Unity's largest heightmap, %d", st.ResX, st.ResZ, n)
	}
	out.Resolution = [2]int{n, n}
	out.Resampled = st.ResX != n || st.ResZ != n
	// Unity is left-handed: mirror X as glTF importers do, so the terrain lines up with the exported GLB.
	heights := resampleHeights(res.Heightfield, st.ResX, st.ResZ, n, n, true)
	raw := make([]byte, 2*n*n)
	for i, h := range heights {
		binary.LittleEndian.PutUint16(raw[2*i:], quantizeHeight16(h))
	}
	rawFile := name + ".raw"
	files := []TerrainExportFile{{Name: rawFile, Role: "heightmap", Data: raw}}

	m := n - 1
	out.WeightResolution = [2]int{m, m}
	weights := resampleLayers(layers, st.ResX, st.ResZ, m, m, true, true)
	var alphamaps []string
	for i, img := range packLayerMaps(weights, len(layers.Names), m, m) {
		file := fmt.Sprintf("%s.splat%d.png", name, i)
		data, err := encodePNGBytes(img)
		if err != nil {
			return err
		}
		alphamaps = append(alphamaps, file)
		files = append(files, TerrainExportFile{Name: file, Role: "splatmap", Data: data})
	}
	meta := unityTerrainImport{
		Engine:              "unity",
		Heightmap:           rawFile,
		HeightmapResolution: n,
		Depth:               16,
		ByteOrder:           "little-endian (Windows)",
		TerrainSize:         [3]float64{st.SizeX, st.Height, st.SizeZ},
		Position:            [3]float64{-st.SizeX / 2, 0, -st.SizeZ / 2},
		AlphamapResolution:  m,
		Alphamaps:           alphamaps,
		AlphamapOrigin:      "bottom-left, as Texture2D.GetPixel(x, z) reads alphamap [z, x]",
		Layers:              out.Layers,
		Axes:                "unity x = -kiln x, unity z = kiln z (as glTF importers mirror X)",
		SourceResolution:    out.SourceResolution,
		Resampled:           out.Resampled,
	}
	return finishSidecar(out, files, name+".unity.json", meta)
}

func exportTerrainUnreal(out *TerrainExport, res *TerrainResult, layers *TerrainLayerWeights, name string) error {
	st := res.Stats
	n := 0
	for _, s := range unrealLandscapeSizes {
		if s >= max(st.ResX, st.ResZ) {
			n = s
			break
		}
	}
	if n == 0 {
		return fmt.Errorf("terrain export: %dx%d exceeds Unreal's largest recommended Landscape, %d", st.ResX, st.ResZ, unrealLandscapeSizes[len(unrealLandscapeSizes)-1])
	}
	out.Resolution = [2]int{n, n}
	out.WeightResolution = out.Resolution
	out.Resampled = st.ResX != n || st.ResZ != n
	heights := resampleHeights(res.Heightfield, st.ResX, st.ResZ, n, n, false)
	raw := make([]byte, 2*n*n)
	for i, h := range heights {
		binary.LittleEndian.PutUint16(raw[2*i:], quantizeHeight16(h))
	}
	rawFile := name + ".r16"
	files := []TerrainExportFile{{Name: rawFile, Role: "heightmap", Data: raw}}

	weights := resampleLayers(layers, st.ResX, st.ResZ, n, n, false, false)
	var wm []unrealLayerFile
	for i, l := range layers.Names {
		gray := image.NewGray(image.Rect(0, 0, n, n))
		for p := range n * n {
			gray.Pix[p] = weights[p*len(layers.Names)+i]
		}
		file := fmt.Sprintf("%s_%s.png", name, fileSafe(l, i))
		data, err := encodePNGBytes(gray)
		if err != nil {
			return err
		}
		wm = append(wm, unrealLayerFile{Layer: l, File: file})
		files = append(files, TerrainExportFile{Name: file, Role: "weightmap", Data: data})
	}
	const cm = 100.0
	zScale := st.Height * cm * unrealZScalePerCm
	meta := unrealTerrainImport{
		Engine:     "unreal",
		Heightmap:  rawFile,
		Resolution: n,
		Depth:      16,
		ByteOrder:  "little-endian",
		Scale:      [3]float64{scenescatter.Round6(st.SizeX * cm / float64(n-1)), scenescatter.Round6(st.SizeZ * cm / float64(n-1)), scenescatter.Round6(zScale)},
		// Raw value 32768 sits at the actor's Z, so raising it by half the range puts raw 0 at Z 0.
		Location:         [3]float64{scenescatter.Round6(-st.SizeX / 2 * cm), scenescatter.Round6(-st.SizeZ / 2 * cm), scenescatter.Round6(st.Height / 2 * cm)},
		HeightRangeM:     st.Height,
		ZScaleFormula:    "zScale = heightRangeM * 100 / 512 (Z scale 100 spans 512 m, -256 m to +256 m)",
		Weightmaps:       wm,
		Axes:             "unreal x = kiln x, unreal y = kiln z, unreal z = kiln y; scale and location in cm",
		SourceResolution: out.SourceResolution,
		Resampled:        out.Resampled,
	}
	return finishSidecar(out, files, name+".unreal.json", meta)
}

func finishSidecar(out *TerrainExport, files []TerrainExportFile, file string, meta any) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(meta); err != nil {
		return fmt.Errorf("terrain export: encode %s: %w", file, err)
	}
	out.Files = append(files, TerrainExportFile{Name: file, Role: "import", Data: buf.Bytes()})
	return nil
}

func quantizeHeight16(h float64) uint16 {
	return uint16(math.Round(scenesculpt.ClampF64(h, 0, 1) * 65535.0))
}

// resampleHeights bilinearly resamples a vertex-aligned heightfield to dstX x dstZ vertices, mirroring columns when mirrorX is set. Equal sizes copy exactly.
func resampleHeights(hf []float64, srcX, srcZ, dstX, dstZ int, mirrorX bool) []float64 {
	out := make([]float64, dstX*dstZ)
	for z := range dstZ {
		sz := float64(z) * float64(srcZ-1) / float64(dstZ-1)
		for x := range dstX {
			sx := float64(x) * float64(srcX-1) / float64(dstX-1)
			if mirrorX {
				sx = float64(srcX-1) - sx
			}
			out[z*dstX+x] = bilinear(srcX, srcZ, sx, sz, func(ix, iz int) float64 { return hf[iz*srcX+ix] })
		}
	}
	return out
}

// resampleLayers resamples layer weights to dstX x dstZ and requantizes each texel to sum to 255, returning texel-major bytes (texel*layers + layer). texelCenters samples at cell centers (alphamaps) instead of vertices; mirrorX flips columns and also flips rows, so row 0 is the image's bottom.
func resampleLayers(lw *TerrainLayerWeights, srcX, srcZ, dstX, dstZ int, texelCenters, mirrorX bool) []uint8 {
	nl := len(lw.Names)
	at := func(c int) func(ix, iz int) float64 {
		m := lw.Maps[c/4]
		return func(ix, iz int) float64 { return float64(m.Pix[m.PixOffset(ix, iz)+c%4]) / 255.0 }
	}
	sample := make([]float64, nl)
	out := make([]uint8, dstX*dstZ*nl)
	for z := range dstZ {
		for x := range dstX {
			var u, v float64
			if texelCenters {
				u = (float64(x) + 0.5) / float64(dstX)
				v = (float64(z) + 0.5) / float64(dstZ)
			} else {
				u = float64(x) / float64(dstX-1)
				v = float64(z) / float64(dstZ-1)
			}
			if mirrorX {
				u = 1 - u
			}
			for c := range nl {
				sample[c] = bilinear(srcX, srcZ, u*float64(srcX-1), v*float64(srcZ-1), at(c))
			}
			row := z
			if mirrorX {
				row = dstZ - 1 - z
			}
			copy(out[(row*dstX+x)*nl:], mediasprite.QuantizeSplatWeights(sample))
		}
	}
	return out
}

// packLayerMaps packs texel-major layer bytes into one RGBA image per 4 layers.
func packLayerMaps(weights []uint8, layers, w, h int) []*image.NRGBA {
	maps := make([]*image.NRGBA, (layers+3)/4)
	for i := range maps {
		maps[i] = image.NewNRGBA(image.Rect(0, 0, w, h))
	}
	for p := range w * h {
		for c := range layers {
			maps[c/4].Pix[p*4+c%4] = weights[p*layers+c]
		}
	}
	return maps
}

func layerGray(lw *TerrainLayerWeights, c int) *image.Gray {
	m := lw.Maps[c/4]
	b := m.Bounds()
	g := image.NewGray(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			g.SetGray(x, y, color.Gray{Y: m.Pix[m.PixOffset(x, y)+c%4]})
		}
	}
	return g
}

func bilinear(w, h int, x, y float64, at func(ix, iz int) float64) float64 {
	x0 := sceneproctex.ClampInt(int(math.Floor(x)), 0, w-1)
	y0 := sceneproctex.ClampInt(int(math.Floor(y)), 0, h-1)
	x1 := min(x0+1, w-1)
	y1 := min(y0+1, h-1)
	fx := scenesculpt.ClampF64(x-float64(x0), 0, 1)
	fy := scenesculpt.ClampF64(y-float64(y0), 0, 1)
	top := at(x0, y0)*(1-fx) + at(x1, y0)*fx
	bot := at(x0, y1)*(1-fx) + at(x1, y1)*fx
	return top*(1-fy) + bot*fy
}

// fileSafe turns a layer name into a file name part, falling back to layerN.
func fileSafe(s string, i int) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return fmt.Sprintf("layer%d", i)
	}
	return b.String()
}

func encodePNGBytes(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := mediaexr.EncodePNG(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
