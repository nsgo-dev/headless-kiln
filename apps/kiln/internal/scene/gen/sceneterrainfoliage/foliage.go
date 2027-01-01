package sceneterrainfoliage

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"image"
	"io/fs"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/landscape"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/world3d"
)

// Diagnostic codes of a foliage export.
const (
	CodeDensityEmpty   = "foliage-density-empty"
	CodeOverBudget     = "foliage-over-budget"
	CodeMeshUnresolved = "foliage-mesh-unresolved"
)

// mapFalloff softens a layer's erosion map conditions as kiln splat softens a layer rule with its default falloff.
const mapFalloff = 0.12

// Options configures Export. Rules names the rules in the report and diagnostics, a preset name or, when IsFile, the rules file's path, which diagnostics then point at. Seed is the terrain's seed, which with a layer's name seeds a layer that sets none. Budget is the most instances every layer together takes before a warning; 0 means DefaultBudget.
type Options struct {
	Rules  string
	IsFile bool
	Seed   int64
	Budget int
}

// LayerReport describes one written foliage layer. Generator is the tree:, grass: or rock: preset its mesh was built from. Coverage is its density map's mean, the share of its density the map keeps before the slope and height limits. Instances is how many instances NSGo Game's world3d.Scatter places at full density within those limits, and Placed how many of its hand-placed instances stand on the terrain.
type LayerReport struct {
	Name       string  `json:"name"`
	Mesh       string  `json:"mesh"`
	Generator  string  `json:"generator,omitempty"`
	DensityMap string  `json:"densityMap,omitempty"`
	Coverage   float64 `json:"coverage"`
	Instances  int     `json:"instances"`
	Placed     int     `json:"placed,omitempty"`
	Seed       uint64  `json:"seed"`
	Budget     int     `json:"budget,omitempty"`
}

// Report describes the foliage Export added.
type Report struct {
	Rules     string        `json:"rules"`
	Terrain   string        `json:"terrain"`
	Layers    []LayerReport `json:"layers"`
	Instances int           `json:"instances"`
	Budget    int           `json:"budget"`
}

// Export adds rules' foliage layers to ex, an NSGo export of res whose layers are lw: each layer's density map PNG, the meshes its generators build, and the layers themselves in the terrain file's foliage list, which NSGo Game's scenemodel scatters and draws with the terrain. It counts every layer's instances with NSGo Game's own world3d.Scatter and warns about an empty density map and about instances above a budget.
func Export(res *sceneterraingen.TerrainResult, lw *sceneterraingen.TerrainLayerWeights, ex *sceneterraingen.TerrainExport, rules *Rules, opts Options) (*Report, []diag.Diagnostic, error) {
	if ex.Format != string(sceneterraingen.TerrainExportNSGo) {
		return nil, nil, fmt.Errorf("foliage: needs -engine nsgo, got %s", ex.Format)
	}
	if lw == nil {
		lw = sceneterraingen.DefaultTerrainLayerWeights(res)
	}
	ti := slices.IndexFunc(ex.Files, func(f sceneterraingen.TerrainExportFile) bool { return f.Role == "terrain" })
	if ti < 0 {
		return nil, nil, fmt.Errorf("foliage: the export has no terrain file")
	}
	doc, err := world3d.ParseTerrain(ex.Files[ti].Data)
	if err != nil {
		return nil, nil, fmt.Errorf("foliage: %w", err)
	}
	name := strings.TrimSuffix(ex.Files[ti].Name, ".terrain.yaml")
	st := res.Stats
	budget := opts.Budget
	if budget <= 0 {
		budget = DefaultBudget
	}
	rep := &Report{Rules: opts.Rules, Terrain: ex.Files[ti].Name, Budget: budget}
	var ds []diag.Diagnostic
	at := func(sev, code, field, msg, fix string) {
		d := diag.Diagnostic{Severity: sev, Code: code, Stage: diag.StageExport, Field: field, Message: msg, Fix: fix}
		if opts.IsFile {
			d.File = opts.Rules
		}
		ds = append(ds, d)
	}

	densityImages := map[string]image.Image{}
	generated := map[string]bool{}
	for i, l := range rules.Layers {
		ld := world3d.FoliageLayerDoc{
			Name:            l.Name,
			Mesh:            l.Mesh,
			Material:        l.Material,
			Density:         float32(l.Density),
			Spacing:         float32(l.Spacing),
			AlignToNormal:   float32(l.AlignToNormal),
			BaseMaxDistance: float32(l.DrawDistance),
			Seed:            layerSeed(l, opts.Seed),
		}
		lr := LayerReport{Name: l.Name, Seed: ld.Seed, Budget: l.Budget, Coverage: 1}
		if kind, preset, ok := Generator(l.Mesh); ok {
			ld.Mesh = fmt.Sprintf("%s.%s-%s.glb", name, kind, preset)
			lr.Generator = l.Mesh
			if !generated[ld.Mesh] {
				generated[ld.Mesh] = true
				data, err := generateMesh(kind, preset)
				if err != nil {
					return nil, nil, fmt.Errorf("foliage: layer %q: %w", l.Name, err)
				}
				ex.Files = append(ex.Files, sceneterraingen.TerrainExportFile{Name: ld.Mesh, Role: "foliage-mesh", Data: data})
			}
		}
		lr.Mesh = ld.Mesh
		if len(l.Scale) > 0 {
			ld.MinScale, ld.MaxScale = float32(l.Scale[0]), float32(l.Scale[len(l.Scale)-1])
		}
		if l.Slope != nil {
			lo, hi := float32(l.Slope[0]), float32(l.Slope[1])
			ld.MinSlopeDeg, ld.MaxSlopeDeg = &lo, &hi
		}
		if l.Altitude != nil {
			if l.Altitude[0] > 0 {
				v := float32(l.Altitude[0] * st.Height)
				ld.MinHeight = &v
			}
			if l.Altitude[1] < 1 {
				v := float32(l.Altitude[1] * st.Height)
				ld.MaxHeight = &v
			}
		}
		for _, inst := range l.Instances {
			ld.Instances = append(ld.Instances, world3d.FoliageInstanceDoc{Position: [2]float32{float32(inst.Position[0]), float32(inst.Position[1])}, Yaw: float32(inst.Yaw), Scale: float32(inst.Scale)})
		}
		if len(l.Splat) > 0 || len(l.Maps) > 0 {
			img, err := densityMap(res, lw, l)
			if err != nil {
				return nil, nil, fmt.Errorf("foliage: layer %q: %w", l.Name, err)
			}
			ld.DensityMap = fmt.Sprintf("%s.%s.density.png", name, l.Name)
			data, err := encodePNG(img)
			if err != nil {
				return nil, nil, err
			}
			ex.Files = append(ex.Files, sceneterraingen.TerrainExportFile{Name: ld.DensityMap, Role: "foliage-density", Data: data})
			densityImages[l.Name] = img
			lr.DensityMap = ld.DensityMap
			lr.Coverage = scenescatter.Round6(meanGray(img))
			if lr.Coverage == 0 {
				at(diag.Warning, CodeDensityEmpty, fmt.Sprintf("layers[%d]", i), fmt.Sprintf("foliage layer %q has an empty density map: no texel of the terrain meets its splat %v and maps %v, so NSGo Game places none of it", l.Name, l.Splat, l.Maps), "list splat layers the terrain paints, loosen its maps conditions, or drop the layer")
			}
		}
		doc.Foliage = append(doc.Foliage, ld)
		rep.Layers = append(rep.Layers, lr)
	}

	data, err := world3d.EncodeTerrain(doc)
	if err != nil {
		return nil, nil, fmt.Errorf("foliage: %w", err)
	}
	ex.Files[ti].Data = data

	hm, err := doc.BuildHeightmap(world3d.TerrainImages{Heightmap: res.HeightImage, FoliageDensityMaps: densityImages})
	if err != nil {
		return nil, nil, fmt.Errorf("foliage: %w", err)
	}
	fields, err := doc.ScatterFoliage(hm, math3d.AABB{}, world3d.FoliageBuildOptions{})
	if err != nil {
		return nil, nil, fmt.Errorf("foliage: %w", err)
	}
	for i, f := range fields {
		lr := &rep.Layers[i]
		lr.Instances = f.TotalCount()
		lr.Placed = len(f.Layer.ExplicitInstances(hm))
		rep.Instances += lr.Instances + lr.Placed
		if lr.Budget > 0 && lr.Instances+lr.Placed > lr.Budget {
			at(diag.Warning, CodeOverBudget, fmt.Sprintf("layers[%d].budget", i), fmt.Sprintf("foliage layer %q places %d instances, above its budget of %d", lr.Name, lr.Instances+lr.Placed, lr.Budget), "lower its density or raise its spacing, narrow its slope, altitude or density map, or raise its budget")
		}
	}
	if rep.Instances > budget {
		at(diag.Warning, CodeOverBudget, "", fmt.Sprintf("the foliage places %d instances in all, above the budget of %d", rep.Instances, budget), "lower the densest layers' density, or raise -foliage-budget")
	}
	return rep, ds, nil
}

// CheckMeshes loads every layer's mesh from fsys, the export directory, as NSGo Game's scenemodel does when it builds the terrain, and reports each one that does not load.
func CheckMeshes(fsys fs.FS, rep *Report, opts Options) []diag.Diagnostic {
	assets := scenemodel.NewAssets(fsys).MaxDecodedBytes(modelfile.MaxDecodedBytes)
	var ds []diag.Diagnostic
	for i, l := range rep.Layers {
		if slices.Contains(sceneformat.MeshPrimitives(), l.Mesh) {
			continue
		}
		if _, err := assets.Model(l.Mesh); err != nil {
			d := diag.Diagnostic{Severity: diag.Error, Code: CodeMeshUnresolved, Stage: diag.StageExport, Field: fmt.Sprintf("layers[%d].mesh", i), Message: fmt.Sprintf("foliage layer %q mesh %q does not load from the export directory: %v", l.Name, l.Mesh, err), Fix: "name a model path from the export directory, which is the project root the terrain file's own paths are relative to, or a tree:, grass: or rock: generator"}
			if opts.IsFile {
				d.File = opts.Rules
			}
			ds = append(ds, d)
		}
	}
	return ds
}

// densityMap is l's density at every heightfield vertex, the grid NSGo Game stretches a density map over the terrain on: the summed weight of the export layers l.Splat names (1 without any), times how strongly each of l.Maps holds.
func densityMap(res *sceneterraingen.TerrainResult, lw *sceneterraingen.TerrainLayerWeights, l Layer) (*image.Gray, error) {
	w, h := res.Stats.ResX, res.Stats.ResZ
	var channels []int
	for _, s := range l.Splat {
		if c := slices.Index(lw.Names, s); c >= 0 {
			channels = append(channels, c)
		}
	}
	if len(l.Splat) > 0 && len(channels) == 0 {
		return nil, fmt.Errorf("none of its splat layers %v is a layer of the export (%s)", l.Splat, strings.Join(lw.Names, ", "))
	}
	type cond struct {
		c   mediasprite.SplatMapCondition
		img *image.Gray16
	}
	var conds []cond
	for _, m := range l.Maps {
		c, err := mediasprite.ParseSplatMapCondition(m)
		if err != nil {
			return nil, err
		}
		var img *image.Gray16
		if res.ErosionMaps != nil {
			img = res.ErosionMaps.Map(sceneterraingen.TerrainErosionMap(c.Map)).Image
		}
		if img == nil {
			return nil, fmt.Errorf("maps %q: the terrain did not record its %s map", m, c.Map)
		}
		conds = append(conds, cond{c, img})
	}
	out := image.NewGray(image.Rect(0, 0, w, h))
	for z := range h {
		for x := range w {
			v := 1.0
			if len(channels) > 0 {
				v = 0
				for _, c := range channels {
					m := lw.Maps[c/4]
					v += float64(m.Pix[m.PixOffset(x, z)+c%4]) / 255
				}
				v = min(v, 1)
			}
			for _, cd := range conds {
				p := cd.img.Gray16At(x, z).Y
				v *= cd.c.Match(float64(p)/65535, mapFalloff)
			}
			out.Pix[z*out.Stride+x] = uint8(min(max(v, 0), 1)*255 + 0.5)
		}
	}
	return out, nil
}

// layerSeed is l's own seed, else one from the terrain seed and the layer's name, so layers differ and editing one leaves the others in place.
func layerSeed(l Layer, terrainSeed int64) uint64 {
	if l.Seed != nil {
		return *l.Seed
	}
	h := fnv.New64a()
	h.Write([]byte(l.Name))
	return h.Sum64() ^ uint64(terrainSeed)
}

// plants are the colours of the grass presets.
var plants = map[string]landscape.PlantStyle{
	scenevfx.GrassPresetTuft:   {Kind: "tuft", Color: "#5f8436"},
	scenevfx.GrassPresetWheat:  {Kind: "wheat", Color: "#8c8a48", Bloom: "#cdb873"},
	scenevfx.GrassPresetFern:   {Kind: "fern", Color: "#4c7a30"},
	scenevfx.GrassPresetFlower: {Kind: "flower", Color: "#5a8436", Bloom: "#e8c23a"},
	scenevfx.GrassPresetMoss:   {Kind: "moss", Color: "#5b7f30"},
}

// rocks are the rock presets that lie on the ground as stone does; the others are built as they are.
var rocks = map[string]landscape.RockStyle{
	sceneperf.RockPresetBoulder: {Kind: "boulder", Size: 1.1, Color: "#7f7a6e"},
	sceneperf.RockPresetCliff:   {Kind: "cliff", Size: 1.6, Color: "#777267"},
	sceneperf.RockPresetSlab:    {Kind: "slab", Size: 1.2, Color: "#8a8476"},
	sceneperf.RockPresetPebble:  {Kind: "pebble", Size: 0.35, Color: "#8b867a"},
}

// generateMesh builds a generator preset with its default seed and encodes it as a .glb.
func generateMesh(kind, preset string) ([]byte, error) {
	var sc *sceneclothedit1.Scene
	var err error
	switch kind {
	case GenTree:
		sc, _, err = landscape.Tree(scenevfx.TreeSpec{Preset: preset, Seed: scenevfx.DefaultTreeSeed})
	case GenGrass:
		if style, ok := plants[preset]; ok {
			var o landscape.Object
			o, err = landscape.Clump(preset, style, scenevfx.DefaultGrassSeed)
			sc = o.Scene
			break
		}
		sc, _, err = scenevfx.BuildGrass(scenevfx.GrassSpec{Preset: preset, Seed: scenevfx.DefaultGrassSeed})
	case GenRock:
		if style, ok := rocks[preset]; ok {
			style.Name, style.Seed = preset, sceneperf.DefaultRockSeed
			style.Coats = []scenelook.Coat{{Name: "lichen", Amount: 0.35}, {Name: "moss", Amount: 0.4}}
			var o landscape.Object
			if o, err = landscape.Rock(style); err != nil {
				return nil, err
			}
			sc = o.Scene
			// Its foot lies under the ground, on a slope too.
			down := float32(0.22 * landscape.RockHeight(style.Kind) * style.Size)
			for _, d := range sc.Built.Drawables {
				for _, part := range d.Parts {
					for i := range part.Mesh.Positions {
						part.Mesh.Positions[i].Y -= down
					}
				}
			}
			break
		}
		sc, _, err = sceneperf.BuildRock(sceneperf.RockSpec{Preset: preset, Seed: sceneperf.DefaultRockSeed, Subdiv: sceneperf.DefaultRockSubdiv})
	default:
		return nil, fmt.Errorf("unknown generator %q", kind)
	}
	if err != nil {
		return nil, err
	}
	data, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
	return data, err
}

func meanGray(img *image.Gray) float64 {
	sum := 0
	for _, p := range img.Pix {
		sum += int(p)
	}
	return float64(sum) / float64(len(img.Pix)) / 255
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := mediaexr.EncodePNG(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
