package cli

import (
	"errors"
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/project/sceneprojectbake"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/sceneclinic"
)

var bakemapsCommand = &command{
	name:    "bakemaps",
	args:    "[high-poly-file]",
	summary: "Bake high-poly geometry and materials (or a -low mesh's own surface, with bevelled edges) onto a low-poly mesh as tangent-space/object/world/bent normal, AO, cavity, curvature, thickness, height, position, material-id, basecolor, packed ORM, emissive, opacity, combined, diffuse-light and shadow PBR maps embedded in .glb",
	define:  defineBakemaps,
}

type bakemapsResult struct {
	result
	Input     string `json:"input"`
	LowInput  string `json:"lowInput,omitempty"`
	CageInput string `json:"cageInput,omitempty"`
	// Protected are the spheres -protect weighted the auto low-poly decimation toward, presets resolved.
	Protected      []scenemesh.ProtectRegion `json:"protected,omitempty"`
	File           string                    `json:"file,omitempty"`
	Bytes          int                       `json:"bytes,omitempty"`
	HighTriangles  int                       `json:"highTriangles"`
	LowTriangles   int                       `json:"lowTriangles"`
	Size           int                       `json:"size"`
	Maps           []string                  `json:"maps"`
	UVCoverage     float64                   `json:"uvCoverage"`
	RayHitRate     float64                   `json:"rayHitRate"`
	Misses         int                       `json:"misses"`
	CageOffset     float64                   `json:"cageOffset"`
	MaxRayDist     float64                   `json:"maxRayDist"`
	CustomCage     bool                      `json:"customCage,omitempty"`
	BakeToVColor   string                    `json:"bakeToVColor,omitempty"`
	MeanAO         float64                   `json:"meanAO,omitempty"`
	BevelRadius    float64                   `json:"bevelRadius,omitempty"`
	Margin         int                       `json:"margin,omitempty"`
	MarginType     string                    `json:"marginType,omitempty"`
	BitDepth       int                       `json:"bitDepth,omitempty"`
	MaterialPreset string                    `json:"materialPreset,omitempty"`
	IDMode         string                    `json:"idMode,omitempty"`
	// DirectXMaps are the -maps-dir PNGs written with -normal-format directx's inverted green channel.
	DirectXMaps []string          `json:"directxMaps,omitempty"`
	MapFiles    map[string]string `json:"mapFiles,omitempty"`
	LODs        []lodLevelResult  `json:"lods,omitempty"`
	Preview     string            `json:"preview,omitempty"`
	Fast        bool              `json:"fast,omitempty"`
	// ImportSidecar is the NSGo Game import sidecar written beside a -lods chain.
	ImportSidecar string `json:"importSidecar,omitempty"`
	// Tile names the texture axes a -tile bake wraps.
	Tile string `json:"tile,omitempty"`
	// SetMode and Sets are the -sets texture sets, each with its own maps and low-poly material.
	SetMode string              `json:"setMode,omitempty"`
	Sets    []bakemapsSetResult `json:"sets,omitempty"`
}

type bakemapsSetResult struct {
	sceneassembly.BakeSetResult
	MapFiles map[string]string `json:"mapFiles,omitempty"`
}

func isSculptFile(path string) bool {
	l := strings.ToLower(path)
	return strings.HasSuffix(l, ".sculpt.yaml") || strings.HasSuffix(l, ".sculpt.yml")
}

// loadBakeInput loads any supported 3D input (.glb, .gltf, .obj, .stl, .fbx, *.scene.yaml, *.cad.yaml, *.sculpt.yaml) into a *scene.Scene.
func loadBakeInput(inPath string) (*sceneclothedit1.Scene, []diag.Diagnostic, string, error) {
	switch {
	case isCADFile(inPath):
		sc, _, ds, err := compileCADFile(inPath, cadOverrides{})
		return sc, ds, cadStem(inPath), err

	case isSculptFile(inPath):
		cs, ds, err := compileSculptFile(inPath, scenecore3.Vars{})
		if cs == nil {
			return nil, ds, sculptStem(inPath), err
		}
		_, _ = sceneclinic.PaintSculpt(cs.sc, cs.field, math3d.Mat4Identity(), true)
		return cs.sc, ds, sculptStem(inPath), err

	case isMeshModel(inPath):
		absModel, err := filepath.Abs(inPath)
		if err != nil {
			return nil, nil, "", err
		}
		if _, err := os.Stat(absModel); err != nil {
			return nil, nil, "", err
		}
		mDir := filepath.Dir(absModel)
		stem := strings.TrimSuffix(filepath.Base(absModel), filepath.Ext(absModel))
		mStem := sanitizeFilePart(stem)
		fsys, name, err := modelDirFS(absModel)
		if err != nil {
			return nil, nil, stem, err
		}
		wrapper := filepath.Join(mDir, "_kiln_bakemaps_wrapper.scene.yaml")
		sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(mStem, mStem, name), scenecore2.LoadOptions{FS: fsys})
		return sc, scenecore4.WrappedModelDiagnostics(wrapper, inPath, ds), stem, err

	default:
		stem := sceneBase(inPath)
		sc, ds, err := sceneclothedit1.Load(inPath, scenecore2.LoadOptions{})
		return sc, ds, stem, err
	}
}

func defineBakemaps(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		out           string
		lowPath       string
		cagePath      string
		bakeToVColor  string
		protectStr    string
		targetTris    int
		decimate      float64
		unwrapUV      bool
		texSize       int
		mapsSpec      string
		mapsDir       string
		idModeStr     string
		normalFormat  string
		cageOffset    float64
		maxRayDist    float64
		aa            int
		aoSamples     int
		aoDistance    float64
		thicknessDist float64
		matchByName   bool
		margin        int
		marginType    string
		bitDepth      int
		lodsStr       string
		lodLayout     string
		matPreset     string
		matSeed       int64
		matScale      float64
		matColor      string
		edgeWear      float64
		creviceGrime  float64
		preview       string
		fast          bool
		tileSpec      string
		tileBounds    string
		bevelRadius   float64
		bevelSamples  int
		bevelSharp    float64
		setsMode      string
		setSizeSpec   string
		asJSON        bool
	)
	fs.StringVar(&out, "o", "", "output baked .glb `file` (default out/<name>-baked.glb, or out/<name>-baked-lods/<name>.glb with -lods); with -lods also a directory for <name>.glb")
	fs.StringVar(&lowPath, "low", "", "explicit low-poly target mesh `file` (.glb, .gltf, .obj, .stl, *.scene.yaml, *.cad.yaml or *.sculpt.yaml); omitted auto-decimates and unwraps the high-poly input")
	fs.StringVar(&cagePath, "cage", "", "optional custom cage mesh `file` (.glb, .gltf, .obj, .stl, *.scene.yaml, *.cad.yaml or *.sculpt.yaml) with matching -low topology for skew-free ray projection")
	fs.StringVar(&bakeToVColor, "bake-to-vcolor", "", "optional baked `map` (ao, curvature, thickness, or combined) to sample onto the low-poly mesh's COLOR_0 vertex colors")
	fs.IntVar(&targetTris, "target-tris", 0, "QEM decimation target triangle count `N` when auto-generating the low-poly mesh (default 4000 when high-poly exceeds 4000 tris; excludes -decimate and -low)")
	fs.Float64Var(&decimate, "decimate", 0, "QEM decimation target triangle `ratio` in (0, 1) when auto-generating the low-poly mesh (excludes -target-tris and -low)")
	fs.BoolVar(&unwrapUV, "unwrap-uv", false, "generate non-overlapping packed UV charts on an explicit -low mesh")
	fs.IntVar(&texSize, "size", 1024, "baked texture atlas size `N` in texels (power of two in 64..4096)")
	fs.StringVar(&mapsSpec, "maps", "normal,ao,orm,basecolor", "comma-separated PBR `maps` to bake: normal, object-normal, world-normal, bent-normal, ao, cavity, curvature, thickness, height, position, material-id (id), basecolor, orm, emissive, opacity, combined, diffuse-light, shadow, or all (the default adds emissive and opacity when a high-poly material gives off light or draws alpha)")
	fs.StringVar(&idModeStr, "id-mode", string(sceneassembly.BakeIDMaterial), "what each flat colour of the material-id map stands for: `mode` material, part (high-poly object) or island (high-poly UV island)")
	fs.StringVar(&normalFormat, "normal-format", normalFormatOpenGL, "green-channel `convention` of the tangent-space normal and bent-normal PNGs in -maps-dir: opengl (+Y, Blender, Unity, Godot) or directx (-Y, Unreal, CryEngine); the .glb keeps the OpenGL map glTF requires")
	fs.StringVar(&mapsDir, "maps-dir", "", "optional `directory` to also write standalone PNG files for every baked map")
	fs.Float64Var(&cageOffset, "cage-offset", 0, "outward ray origin offset along smoothed low-poly normals in `metres` (0 auto-computes 2% of high-poly bounding-box diagonal)")
	fs.Float64Var(&maxRayDist, "max-ray-dist", 0, "maximum inward ray distance beyond the low-poly surface in `metres` (0 auto-computes from cage offset and diagonal)")
	fs.IntVar(&aa, "aa", 1, "anti-aliasing samples per texel `N` (1, 2 or 4)")
	fs.IntVar(&aoSamples, "ao-samples", 32, "deterministic hemisphere ray samples per texel `N` for ambient occlusion (1..256)")
	fs.Float64Var(&aoDistance, "ao-distance", 0, "maximum ambient occlusion ray length in `metres` (0 auto-computes 15% of diagonal)")
	fs.Float64Var(&thicknessDist, "thickness-distance", 0, "maximum inward ray length in `metres` for thickness maps (0 auto-computes 50% of diagonal)")
	fs.BoolVar(&matchByName, "match-by-name", false, "match low-poly parts to high-poly parts by base name (stripping _low/_high/_lp/_hp suffixes) to prevent cross-part ray bleeding")
	fs.IntVar(&margin, "margin", 4, "UV island dilation bleed radius in `pixels` (0..64)")
	fs.StringVar(&marginType, "margin-type", string(sceneassembly.BakeMarginExtend), "how margin texels are filled: `type` extend (grow each island from its border) or adjacent (sample the face across a UV seam in 3D, like Blender's Adjacent Faces)")
	fs.IntVar(&bitDepth, "bit-depth", 8, "standalone map PNG bit depth `N` (8 or 16; 16 writes 16-bit PNGs to -maps-dir)")
	fs.StringVar(&protectStr, "protect", "", "with the auto low-poly mesh, "+protectUsage)
	fs.StringVar(&lodsStr, "lods", "", "comma-separated, decreasing triangle `ratios` in (0, 1] (e.g. 1.0,0.5,0.25) of a LOD chain: one .glb holding every level as <node>_LOD<n> nodes (see -lod-layout) that share the baked atlas, with a <file>.import.yaml giving NSGo Game the screen-ratio thresholds")
	fs.StringVar(&lodLayout, "lod-layout", lodLayoutAuto, lodLayoutUsage)
	fs.StringVar(&matPreset, "material-preset", "", "optional procedural PBR `preset` to synthesize onto the baked AO, curvature and normal maps ("+strings.Join(sceneproctex.ProcTexPresets(), ", ")+")")
	fs.Int64Var(&matSeed, "material-seed", 0, "procedural material random `seed` (needs -material-preset)")
	fs.Float64Var(&matScale, "material-scale", 1.0, "procedural pattern frequency `multiplier` (> 0; needs -material-preset)")
	fs.StringVar(&matColor, "material-color", "", "optional hex base color override `#rrggbb` (needs -material-preset)")
	fs.Float64Var(&edgeWear, "edge-wear", -1, "optional curvature-driven edge wear intensity in [0, 1] (needs -material-preset)")
	fs.Float64Var(&creviceGrime, "crevice-grime", -1, "optional AO/cavity crevice grime intensity in [0, 1] (needs -material-preset)")
	fs.StringVar(&preview, "preview", "", "optional studio PBR preview PNG `file` rendered from the baked low-poly mesh")
	fs.BoolVar(&fast, "fast", false, "use the multi-core CPU fast preview rasterizer for -preview")
	fs.StringVar(&tileSpec, "tile", "", "bake a tileable texture wrapping texture `axes` x (U), y (V) or xy: the high-poly geometry repeats across the wrapped edges onto a flat plane, -low or one facing +Y over -tile-bounds")
	fs.StringVar(&tileBounds, "tile-bounds", "", "with -tile and no -low, the tile rectangle `minX,minZ,maxX,maxZ` in metres (default the high-poly X/Z bounds); the plane sits halfway up the high-poly")
	fs.Float64Var(&bevelRadius, "bevel-radius", 0, "round the hard edges of the baked surface in the normal maps within this many `metres`, like Blender's Bevel shader node (0 off); with -low and no high-poly input, the low-poly mesh bakes against itself")
	fs.IntVar(&bevelSamples, "bevel-samples", 64, "fixed-pattern bevel rays per texel `N` (8..256; needs -bevel-radius)")
	fs.Float64Var(&bevelSharp, "bevel-sharp-angle", 0, "bevel only edges whose faces meet at more than this many `degrees` (0 rounds every edge; needs -bevel-radius)")
	fs.StringVar(&setsMode, "sets", "", "bake one texture set per low-poly `mode`: material (one per material) or udim (one per UDIM tile, its UVs moved into 0..1), each with its own <set>_<map> maps and a low-poly material keeping the alpha mode and sidedness of the high-poly materials it samples")
	fs.StringVar(&setSizeSpec, "set-size", "", "comma-separated `name=size` texel sizes of texture sets (material names or UDIM tiles, e.g. body=2048,hair=1024 or 1001=2048) overriding -size; needs -sets")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if len(args) > 1 || (len(args) == 0 && lowPath == "") {
			return usagef("bakemaps takes one high-poly input file, or none with -low to bake the low-poly mesh against itself, got %d arguments", len(args))
		}
		var procOpts *sceneassembly.ProcTexOptions
		if matPreset != "" {
			preset, perr := sceneproctex.ParseProcTexPreset(matPreset)
			if perr != nil {
				return usagef("-material-preset: %v", perr)
			}
			if math.IsNaN(matScale) || math.IsInf(matScale, 0) || matScale <= 0 {
				return usagef("-material-scale must be positive, got %v", matScale)
			}
			po := sceneassembly.ProcTexOptions{
				Preset: preset,
				Size:   texSize,
				Seed:   matSeed,
				Scale:  matScale,
			}
			if matColor != "" {
				c, cerr := sceneproctex.ParseHexColorRGB(matColor)
				if cerr != nil {
					return usagef("-material-color: %v", cerr)
				}
				po.BaseColor = &c
			}
			if set["edge-wear"] {
				if math.IsNaN(edgeWear) || math.IsInf(edgeWear, 0) || edgeWear < 0 || edgeWear > 1 {
					return usagef("-edge-wear must be in [0, 1], got %v", edgeWear)
				}
				po.EdgeWear = &edgeWear
			}
			if set["crevice-grime"] {
				if math.IsNaN(creviceGrime) || math.IsInf(creviceGrime, 0) || creviceGrime < 0 || creviceGrime > 1 {
					return usagef("-crevice-grime must be in [0, 1], got %v", creviceGrime)
				}
				po.CreviceGrime = &creviceGrime
			}
			procOpts = &po
		} else {
			for _, f := range []string{"material-seed", "material-scale", "material-color", "edge-wear", "crevice-grime"} {
				if set[f] {
					return usagef("-%s needs -material-preset", f)
				}
			}
		}
		if !scenecore5.IsValidBakeSize(texSize) {
			return usagef("-size must be a power of two between 64 and %d, got %d", scenecore3.MaxTextureSize, texSize)
		}
		mapSet, err := sceneassembly.ParseBakeMaps(mapsSpec)
		if err != nil {
			return usagef("%v", err)
		}
		idMode, err := sceneassembly.ParseBakeIDMode(idModeStr)
		if err != nil {
			return usagef("-id-mode: %v", err)
		}
		if set["id-mode"] && !mapSet.MaterialID {
			return usagef("-id-mode needs material-id in -maps")
		}
		if normalFormat != normalFormatOpenGL && normalFormat != normalFormatDirectX {
			return usagef("-normal-format must be opengl or directx, got %q", normalFormat)
		}
		if normalFormat == normalFormatDirectX && mapsDir == "" {
			return usagef("-normal-format directx needs -maps-dir, since the .glb keeps the OpenGL normal map glTF requires")
		}
		mType, err := sceneassembly.ParseBakeMarginType(marginType)
		if err != nil {
			return usagef("-margin-type: %v", err)
		}
		vcolMap, err := sceneassembly.ParseBakeVColorMap(bakeToVColor)
		if err != nil {
			return usagef("%v", err)
		}
		if cagePath != "" && lowPath == "" {
			return usagef("-cage requires an explicit -low mesh with matching topology")
		}
		if math.IsNaN(bevelRadius) || math.IsInf(bevelRadius, 0) || bevelRadius < 0 {
			return usagef("-bevel-radius must be non-negative, got %v", bevelRadius)
		}
		if bevelRadius == 0 {
			for _, f := range []string{"bevel-samples", "bevel-sharp-angle"} {
				if set[f] {
					return usagef("-%s needs -bevel-radius", f)
				}
			}
		} else if !mapSet.Normal && !mapSet.ObjectNormal && !mapSet.WorldNormal && matPreset == "" {
			return usagef("-bevel-radius needs normal, object-normal or world-normal in -maps")
		}
		if bevelSamples < 8 || bevelSamples > 256 {
			return usagef("-bevel-samples must be between 8 and 256, got %d", bevelSamples)
		}
		if math.IsNaN(bevelSharp) || bevelSharp < 0 || bevelSharp >= 180 {
			return usagef("-bevel-sharp-angle must be in [0, 180), got %v", bevelSharp)
		}
		if aa != 1 && aa != 2 && aa != 4 {
			return usagef("-aa must be 1, 2 or 4, got %d", aa)
		}
		if aoSamples < 1 || aoSamples > 256 {
			return usagef("-ao-samples must be between 1 and 256, got %d", aoSamples)
		}
		if math.IsNaN(cageOffset) || math.IsInf(cageOffset, 0) || cageOffset < 0 {
			return usagef("-cage-offset must be non-negative, got %v", cageOffset)
		}
		if math.IsNaN(maxRayDist) || math.IsInf(maxRayDist, 0) || maxRayDist < 0 {
			return usagef("-max-ray-dist must be non-negative, got %v", maxRayDist)
		}
		if math.IsNaN(aoDistance) || math.IsInf(aoDistance, 0) || aoDistance < 0 {
			return usagef("-ao-distance must be non-negative, got %v", aoDistance)
		}
		if math.IsNaN(thicknessDist) || math.IsInf(thicknessDist, 0) || thicknessDist < 0 {
			return usagef("-thickness-distance must be non-negative, got %v", thicknessDist)
		}
		if margin < 0 || margin > 64 {
			return usagef("-margin must be between 0 and 64, got %d", margin)
		}
		if bitDepth != 8 && bitDepth != 16 {
			return usagef("-bit-depth must be 8 or 16, got %d", bitDepth)
		}
		if targetTris < 0 {
			return usagef("-target-tris must be non-negative, got %d", targetTris)
		}
		if decimate != 0 && (math.IsNaN(decimate) || math.IsInf(decimate, 0) || decimate <= 0 || decimate >= 1) {
			return usagef("-decimate must be in (0, 1), got %v", decimate)
		}
		if targetTris != 0 && decimate != 0 {
			return usagef("-target-tris and -decimate cannot be used together")
		}
		if lowPath != "" && (targetTris != 0 || decimate != 0) {
			return usagef("-target-tris and -decimate cannot be used with explicit -low")
		}
		protect, err := parseProtectFlag(protectStr)
		if err != nil {
			return err
		}
		if len(protect) > 0 && lowPath != "" {
			return usagef("-protect weights the auto low-poly decimation, which an explicit -low replaces")
		}
		tileU, tileV, err := sceneassembly.ParseBakeTile(tileSpec)
		if err != nil {
			return usagef("-tile: %v", err)
		}
		tiled := tileU || tileV
		var tileRect []float64
		if tileBounds != "" {
			if !tiled {
				return usagef("-tile-bounds needs -tile")
			}
			if lowPath != "" {
				return usagef("-tile-bounds sizes the implicit plane, which an explicit -low replaces")
			}
			if tileRect, err = parseFloatList(tileBounds); err != nil || len(tileRect) != 4 {
				return usagef("-tile-bounds must be minX,minZ,maxX,maxZ, got %q", tileBounds)
			}
			for _, v := range tileRect {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					return usagef("-tile-bounds must be finite, got %q", tileBounds)
				}
			}
			if !(tileRect[2] > tileRect[0]) || !(tileRect[3] > tileRect[1]) {
				return usagef("-tile-bounds max must exceed min, got %q", tileBounds)
			}
		}
		if tiled {
			for _, f := range []string{"target-tris", "decimate", "protect", "unwrap-uv", "lods", "lod-layout"} {
				if set[f] {
					return usagef("-%s cannot be used with -tile, which bakes onto a flat plane", f)
				}
			}
		}
		setMode, err := sceneassembly.ParseBakeSetMode(setsMode)
		if err != nil {
			return usagef("-sets: %v", err)
		}
		var setSizes map[string]int
		if setSizeSpec != "" {
			if setMode == "" {
				return usagef("-set-size needs -sets")
			}
			if setSizes, err = sceneassembly.ParseBakeSetSizes(setSizeSpec); err != nil {
				return usagef("-set-size: %v", err)
			}
		}
		if setMode != "" {
			for _, f := range []string{"tile", "cage", "material-preset"} {
				if set[f] {
					return usagef("-%s cannot be used with -sets, which bakes one map set per texture set", f)
				}
			}
		}

		var lodRatios []float64
		if strings.TrimSpace(lodsStr) != "" {
			var perr error
			if lodRatios, perr = parseLODRatios(lodsStr); perr != nil {
				return perr
			}
		}
		if err := parseLODLayout(lodLayout); err != nil {
			return err
		}
		if lodLayout != lodLayoutAuto && len(lodRatios) == 0 {
			return usagef("-lod-layout needs -lods")
		}

		// Without a high-poly input the -low mesh is both the surface the bake samples and the target it bakes onto.
		inPath := lowPath
		if len(args) == 1 {
			inPath = args[0]
		}
		highSc, ds, stem, err := loadBakeInput(inPath)
		if err != nil && highSc == nil {
			return err
		}
		selfBake := len(args) == 0

		doc := bakemapsResult{
			result:    result{Version: jsonVersion, Command: "bakemaps", Diagnostics: ds},
			Input:     inPath,
			LowInput:  lowPath,
			CageInput: cagePath,
		}
		if diag.HasErrors(ds) || highSc == nil || highSc.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		var lodDir, lodStem string
		if len(lodRatios) > 0 {
			if out == "" {
				lodDir = filepath.Join("out", stem+"-baked-lods")
				lodStem = stem
			} else {
				ext := strings.ToLower(filepath.Ext(out))
				switch ext {
				case ".glb":
					lodDir = filepath.Dir(out)
					lodStem = strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))
				case "":
					lodDir = out
					lodStem = stem
				default:
					return usagef("-o %q with -lods must be a directory or end with .glb", out)
				}
			}
		} else {
			if out == "" {
				out = filepath.Join("out", stem+"-baked.glb")
			}
			if strings.ToLower(filepath.Ext(out)) != ".glb" {
				return usagef("-o %q must end with .glb", out)
			}
		}

		var lowSc *sceneclothedit1.Scene
		var packedSize int // the atlas size an auto-unwrap packed the charts for
		if tiled && lowPath == "" {
			hb, ok, _ := scenecore8.TargetBounds(highSc.Built, "")
			if !ok {
				return errors.New("bakemaps: high-poly scene has no visible geometry")
			}
			if tileRect == nil {
				tileRect = []float64{float64(hb.Min.X), float64(hb.Min.Z), float64(hb.Max.X), float64(hb.Max.Z)}
			}
			y := 0.5 * float64(hb.Min.Y+hb.Max.Y)
			if lowSc, err = sceneprojectbake.BuildBakeTilePlane(sanitizeFilePart(stem), tileRect[0], tileRect[1], tileRect[2], tileRect[3], y); err != nil {
				return usagef("-tile: %v", err)
			}
		} else if selfBake {
			lowSc = highSc
			if unwrapUV {
				if _, err := scenemeshops.ApplyMeshModifiers(lowSc.Built, scenemesh.MeshProcessOptions{
					UnwrapUV:        true,
					UnwrapAtlasSize: texSize,
					UnwrapAtlasMax:  max(texSize, 2048),
				}); err != nil {
					return err
				}
			}
		} else if lowPath != "" {
			var lowDS []diag.Diagnostic
			lowSc, lowDS, _, err = loadBakeInput(lowPath)
			if err != nil && lowSc == nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, lowDS...)
			if diag.HasErrors(lowDS) || lowSc == nil || lowSc.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
			if unwrapUV {
				if _, err := scenemeshops.ApplyMeshModifiers(lowSc.Built, scenemesh.MeshProcessOptions{
					UnwrapUV:        true,
					UnwrapAtlasSize: texSize,
					UnwrapAtlasMax:  max(texSize, 2048),
				}); err != nil {
					return err
				}
			}
		} else {
			highTris := sceneassembly.CountVisibleTriangles(highSc.Built)
			effTarget := targetTris
			if effTarget == 0 && decimate == 0 && highTris > 4000 {
				effTarget = 4000
			}
			if protect, err = scenemesh.ResolveProtectRegions(highSc.Built, protect); err != nil {
				return usagef("%v", err)
			}
			doc.Protected = protect
			var rep scenemesh.MeshProcessReport
			lowSc, rep, err = sceneassembly.BuildAutoLowPoly(highSc.Built, sanitizeFilePart(stem), effTarget, float32(decimate), texSize, protect)
			if err != nil {
				return err
			}
			packedSize = rep.UVAtlasSize
		}

		var cageBuilt *scenemodel.Built
		if cagePath != "" {
			cageSc, cageDS, _, cerr := loadBakeInput(cagePath)
			if cerr != nil && cageSc == nil {
				return cerr
			}
			doc.Diagnostics = append(doc.Diagnostics, cageDS...)
			if diag.HasErrors(cageDS) || cageSc == nil || cageSc.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
			cageBuilt = cageSc.Built
		}

		if procOpts != nil {
			// Ensure AO, curvature, and tangent-space normal maps are baked to drive procedural weathering and RNM normal blending.
			mapSet.AO = true
			mapSet.Curvature = true
			mapSet.Normal = true
			mapSet.ORM = true
			mapSet.BaseColor = true
		}

		var tiling *sceneassembly.BakeTiling
		if tiled {
			tl, terr := sceneassembly.BakeTilePlane(lowSc.Built, tileU, tileV)
			if terr != nil {
				return usagef("-tile: %v", terr)
			}
			tiling = &tl
			doc.Tile = strings.ToLower(strings.TrimSpace(tileSpec))
		}

		bakeRes, err := sceneassembly.BakeMaps(highSc.Built, lowSc.Built, sceneassembly.BakeMapsOptions{
			Size:              texSize,
			Maps:              mapSet,
			AutoMaps:          !set["maps"],
			AA:                aa,
			CageOffset:        cageOffset,
			MaxRayDist:        maxRayDist,
			AOSamples:         aoSamples,
			AODistance:        aoDistance,
			ThicknessDistance: thicknessDist,
			MatchByName:       matchByName,
			Margin:            margin,
			MarginSet:         set["margin"],
			MarginType:        mType,
			BitDepth:          bitDepth,
			Cage:              cageBuilt,
			BakeToVColor:      vcolMap,
			IDMode:            idMode,
			Name:              sanitizeFilePart(stem),
			Tiling:            tiling,
			BevelRadius:       bevelRadius,
			BevelSamples:      bevelSamples,
			BevelSharpAngle:   bevelSharp,
			Sets:              setMode,
			SetSizes:          setSizes,
		})
		if err != nil {
			return err
		}

		if procOpts != nil {
			procOpts.AOMap = bakeRes.Images["ao"]
			procOpts.CurvatureMap = bakeRes.Images["curvature"]
			procOpts.BaseNormalMap = bakeRes.Images["normal"]
			procRes, perr := sceneterraingen.SynthesizeProcTex(*procOpts)
			if perr != nil {
				return perr
			}
			// The procedural base color replaces the baked one, so it takes over the baked alpha the low-poly material's alpha mode reads.
			if op := bakeRes.Images["opacity"]; op != nil && procRes.BaseColor != nil && procRes.BaseColor.Bounds() == op.Bounds() {
				for o := 0; o < len(op.Pix); o += 4 {
					procRes.BaseColor.Pix[o+3] = op.Pix[o]
				}
			}
			if err := sceneproctex.ApplyProcTexToBuilt(lowSc.Built, procRes, sanitizeFilePart(stem), false); err != nil {
				return err
			}
			bakeRes.Images["basecolor"] = procRes.BaseColor
			bakeRes.Images["normal"] = procRes.Normal
			bakeRes.Images["orm"] = procRes.ORM
			if bakeRes.Images16 != nil {
				delete(bakeRes.Images16, "basecolor")
				delete(bakeRes.Images16, "normal")
				delete(bakeRes.Images16, "orm")
			}
			doc.MaterialPreset = string(procRes.Preset)
		}
		doc.Diagnostics = append(doc.Diagnostics, bakeRes.Diagnostics...)

		// The merged low-poly mesh deforms with the high-poly skin, so the output keeps the skeleton and its clips.
		highSkinned := builtSkinned(highSc.Built)
		if lowPath == "" && !tiled && highSkinned {
			skinned, serr := sceneassembly.TransferBakeSkin(highSc.Built, lowSc.Built)
			if serr != nil {
				doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
					Severity: diag.Error,
					Code:     diag.CodeBakeSkinTransferFail,
					Stage:    diag.StageBake,
					File:     inPath,
					Message:  "the baked low-poly mesh cannot take over the high-poly skin: " + serr.Error(),
					Fix:      "pass a skinned -low mesh, or export the high-poly model with one skin",
				})
				return a.finish(asJSON, &doc, &doc.result)
			}
			if skinned != nil {
				lowSc = &sceneclothedit1.Scene{Path: lowSc.Path, Built: skinned}
			}
		} else if lowPath != "" && highSkinned && !builtSkinned(lowSc.Built) {
			doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
				Severity: diag.Warning,
				Code:     diag.CodeBakeInputIgnored,
				Stage:    diag.StageBake,
				File:     lowPath,
				Message:  "the high-poly input is skinned but -low is not, so the baked .glb has no skin",
				Fix:      "pass a skinned -low mesh, or leave out -low so the bake transfers the high-poly skin onto the decimated mesh",
			})
		}
		var anims []scenemodel.GLBAnimation
		clips, drops := scenefbx.ModelClips(lowSc.Built, 30)
		for _, dr := range drops {
			doc.Diagnostics = append(doc.Diagnostics, animDropped(inPath, dr.Object, dr.Clip, dr.What))
		}
		for _, mc := range clips {
			anims = append(anims, mc.Animation)
		}
		if lowPath == "" && !builtSkinned(lowSc.Built) {
			highClips, _ := scenefbx.ModelClips(highSc.Built, 30)
			for _, mc := range highClips {
				doc.Diagnostics = append(doc.Diagnostics, animDropped(inPath, mc.Object, mc.Animation.Name, "every channel, since the merged low-poly mesh has none of the nodes it moves"))
			}
		}
		// skipped records each export-attribute-dropped warning once, however many LOD files repeat it.
		skipped := map[string]bool{}
		encode := func(file string) ([]byte, error) {
			outBytes, report, eerr := sceneexportglb.ExportGLB(lowSc.Built, anims)
			if eerr != nil {
				return nil, eerr
			}
			for _, d := range glbSkipDiagnostics(file, report.Skipped, func(string) bool { return false }) {
				if !skipped[d.Message] {
					skipped[d.Message] = true
					doc.Diagnostics = append(doc.Diagnostics, d)
				}
			}
			return outBytes, nil
		}

		doc.HighTriangles = bakeRes.HighTriangles
		doc.LowTriangles = bakeRes.LowTriangles
		doc.Size = bakeRes.Size
		doc.Maps = bakeRes.Maps
		doc.UVCoverage = bakeRes.UVCoverage
		doc.RayHitRate = bakeRes.RayHitRate
		doc.Misses = bakeRes.Misses
		doc.CageOffset = bakeRes.CageOffset
		doc.MaxRayDist = bakeRes.MaxRayDist
		doc.CustomCage = bakeRes.CustomCage
		doc.BakeToVColor = bakeRes.BakeToVColor
		doc.MeanAO = bakeRes.MeanAO
		doc.BevelRadius = bakeRes.BevelRadius
		doc.Margin = bakeRes.Margin
		doc.MarginType = string(bakeRes.MarginType)
		doc.BitDepth = bakeRes.BitDepth
		if mapSet.MaterialID {
			doc.IDMode = string(idMode)
		}
		if len(bakeRes.Sets) == 0 && bakeRes.Covered > 0 && doc.UVCoverage < minBakeUVCoverage {
			doc.Diagnostics = append(doc.Diagnostics, lowUVCoverage(doc.UVCoverage, lowPath, texSize, packedSize))
		}

		// writeMaps writes one map set's PNGs to -maps-dir as <prefix>_<map>.png.
		writeMaps := func(prefix string, images map[string]*image.NRGBA, images16 map[string]*image.NRGBA64) (map[string]string, error) {
			files := make(map[string]string, len(bakeRes.Maps))
			for _, name := range bakeRes.Maps {
				var img image.Image
				if bitDepth == 16 && images16 != nil && images16[name] != nil {
					img = images16[name]
				} else if im := images[name]; im != nil {
					img = im
				}
				if img == nil {
					continue
				}
				if normalFormat == normalFormatDirectX && (name == "normal" || name == "bent-normal") {
					img = flipNormalGreen(img)
					if !slices.Contains(doc.DirectXMaps, name) {
						doc.DirectXMaps = append(doc.DirectXMaps, name)
					}
				}
				p := filepath.Join(mapsDir, fmt.Sprintf("%s_%s.png", prefix, name))
				if err := writePNGFile(p, img); err != nil {
					return nil, err
				}
				files[name] = p
			}
			return files, nil
		}
		if mapsDir != "" {
			if err := os.MkdirAll(mapsDir, 0o755); err != nil {
				return err
			}
		}
		if len(bakeRes.Sets) > 0 {
			doc.SetMode = string(setMode)
			for _, s := range bakeRes.Sets {
				if s.Covered > 0 && s.UVCoverage < minBakeUVCoverage {
					d := lowUVCoverage(s.UVCoverage, lowPath, s.Size, 0)
					d.Message = "texture set " + s.Name + ": " + d.Message
					doc.Diagnostics = append(doc.Diagnostics, d)
				}
				entry := bakemapsSetResult{BakeSetResult: s}
				if mapsDir != "" {
					if entry.MapFiles, err = writeMaps(sanitizeFilePart(s.Name), s.Images, s.Images16); err != nil {
						return err
					}
				}
				doc.Sets = append(doc.Sets, entry)
			}
		} else if mapsDir != "" {
			if doc.MapFiles, err = writeMaps(sanitizeFilePart(stem), bakeRes.Images, bakeRes.Images16); err != nil {
				return err
			}
		}

		if len(lodRatios) > 0 {
			if err := os.MkdirAll(lodDir, 0o755); err != nil {
				return err
			}
			coarse, stats, restoreBase, err := decimateLODLevels(lowSc.Built, lodRatios, 0, 0, false, false, nil, false, bakeRes.LowTriangles, countVisibleVertices(lowSc.Built), nil)
			if err != nil {
				restoreBase()
				return err
			}
			lodPath := filepath.Join(lodDir, lodStem+".glb")
			n := len(lowSc.Built.Drawables)
			sib, removeSiblings := scenelod.AddLODSiblings(lowSc.Built, coarse, false)
			sceneface.DropBlankLODSiblings(lowSc.Built, n)
			outBytes, err := encode(lodPath)
			removeSiblings()
			restoreBase()
			if err != nil {
				return err
			}
			outBytes, thresholds, _, err := layoutLODChain(lodPath, outBytes, sib.Nodes, len(lodRatios), lodLayout)
			if err != nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, lodSiblingDiagnostics(lodPath, sib)...)
			if err := mediaexr.WriteFile(lodPath, outBytes); err != nil {
				return err
			}
			if err := finishLODChain(a, lodPath, len(outBytes), stats, thresholds, &doc.File, &doc.Bytes, &doc.ImportSidecar, &doc.LODs, asJSON); err != nil {
				return err
			}
		} else {
			outBytes, err := encode(out)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, outBytes); err != nil {
				return err
			}
			doc.File = out
			doc.Bytes = len(outBytes)
		}

		if preview != "" {
			if wb, ok, _ := scenecore8.TargetBounds(lowSc.Built, ""); ok {
				cam := scenecore7.OrbitCamera(wb, 32, 22, 0, 38, 1.0)
				var img *image.RGBA
				if fast {
					var rerr error
					img, _, rerr = renderanime.FastPreview(lowSc.Built, cam, renderlookdev.FastPreviewOptions{
						W:       480,
						H:       480,
						Shading: rendercore.ShadingLit,
					})
					if rerr != nil && !errors.Is(rerr, rendercore.ErrEmptyRender) {
						return fmt.Errorf("preview render: %w", rerr)
					}
					doc.Fast = true
				} else {
					syncBuiltMeshIDs(lowSc.Built)
					syncBuiltMaterialIDs(lowSc.Built)
					restoreLight := scenecore8.ApplyStudioLighting(lowSc.Built)
					defer restoreLight()
					sess, serr := renderanime.NewSession(lowSc.Built, rendercore.Options{
						W:    480,
						H:    480,
						MSAA: 4,
					})
					if serr != nil {
						return fmt.Errorf("preview session: %w", serr)
					}
					defer sess.Close()
					var rerr error
					img, _, rerr = sess.Frame(cam)
					if rerr != nil {
						return fmt.Errorf("preview render: %w", rerr)
					}
				}
				if err := writePNGFile(preview, img); err != nil {
					return err
				}
				doc.Preview = preview
			}
		}

		if !asJSON && len(lodRatios) == 0 {
			fmt.Fprintf(a.stdout, "%s (%d -> %d triangles, %dx%d, hit %.1f%%, %d bytes)\n",
				doc.File, doc.HighTriangles, doc.LowTriangles, doc.Size, doc.Size, doc.RayHitRate*100, doc.Bytes)
			if doc.Preview != "" {
				fmt.Fprintln(a.stdout, doc.Preview)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// Normal map green-channel conventions: OpenGL points +Y up the texture (glTF, Blender, Unity, Godot), DirectX points it down (Unreal, CryEngine), which inverts the green channel.
const (
	normalFormatOpenGL  = "opengl"
	normalFormatDirectX = "directx"
)

// flipNormalGreen returns a copy of a baked normal map with its green channel inverted, converting between the OpenGL and DirectX conventions; the source stays untouched because the .glb material shares it.
func flipNormalGreen(img image.Image) image.Image {
	switch m := img.(type) {
	case *image.NRGBA:
		c := *m
		c.Pix = append([]uint8(nil), m.Pix...)
		for o := 1; o < len(c.Pix); o += 4 {
			c.Pix[o] = 255 - c.Pix[o]
		}
		return &c
	case *image.NRGBA64:
		c := *m
		c.Pix = append([]uint8(nil), m.Pix...)
		for o := 2; o+1 < len(c.Pix); o += 8 {
			g := 65535 - (uint16(c.Pix[o])<<8 | uint16(c.Pix[o+1]))
			c.Pix[o], c.Pix[o+1] = uint8(g>>8), uint8(g)
		}
		return &c
	}
	return img
}

// minBakeUVCoverage is the share of the atlas the low-poly UV charts must cover before kiln bakemaps warns that most of the texture is wasted. Kiln's own unwrap of a plain capsule covers about 0.4 at 512 texels, so the threshold sits below that and catches atlases an order of magnitude emptier.
const minBakeUVCoverage = 0.3

// lowUVCoverage reports that the low-poly UV charts cover only coverage of the atlas, with the fix that fits how the charts were made: packed by the auto low-poly path for packedSize texels, or the -low mesh's own UVs.
func lowUVCoverage(coverage float64, lowPath string, size, packedSize int) diag.Diagnostic {
	fix := "raise -size so the padding between UV charts takes a smaller share, or lower -target-tris or -decimate so fewer, larger charts fill the atlas"
	if packedSize > size {
		fix = fmt.Sprintf("pass -size %d, the atlas the UV charts were packed for, or lower -target-tris or -decimate so they fit -size %d", packedSize, size)
	}
	if lowPath != "" {
		fix = "repack the -low mesh's UVs with -unwrap-uv, or scale its UV charts to fill the 0..1 square"
	}
	return diag.Diagnostic{
		Severity: diag.Warning,
		Code:     diag.CodeBakeUVCoverageLow,
		Stage:    diag.StageBake,
		File:     lowPath,
		Message:  fmt.Sprintf("the low-poly UV charts cover %.1f%% of the %dx%d atlas, so most of the baked texture is wasted and the maps are blurry", coverage*100, size, size),
		Fix:      fix,
	}
}

// builtSkinned reports whether a visible part of b deforms with a skin.
func builtSkinned(b *scenemodel.Built) bool {
	if b == nil {
		return false
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || d.Skin == nil || len(d.Skin.Joints) == 0 || !d.Node.EffectiveVisible() {
			continue
		}
		for pi := range d.Parts {
			if d.Parts[pi].Skin != nil {
				return true
			}
		}
	}
	return false
}

func countVisibleVertices(b *scenemodel.Built) int {
	if b == nil {
		return 0
	}
	total := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		for pi := range d.Parts {
			total += len(d.Parts[pi].Mesh.Positions)
		}
	}
	return total
}

func syncBuiltMeshIDs(b *scenemodel.Built) {
	if b == nil {
		return
	}
	var next uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			d.Parts[pi].MeshID = next
			next++
		}
	}
	b.Meshes = int(next)
}
