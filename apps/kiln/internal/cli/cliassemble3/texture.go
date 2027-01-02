package cliassemble3

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"maps"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmtlx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportusd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenesurface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneautorig"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

var TextureCommand = &cliassemble2.Command{
	Name:    "texture",
	Args:    "[file.texture.yaml] [model-file]",
	Summary: "Synthesize deterministic, tileable procedural PBR maps (BaseColor, Normal, packed ORM, Height and Emissive) and a *.material.yaml from a -preset or a *.texture.yaml layer stack or graph, apply them onto a 3D model .glb, or with -auto give all its flat-coloured materials fitting wood, metal, stone, cloth and other maps at once, or export a graph as a procedural MaterialX document; kiln gen tex has more materials and styles, as loose maps",
	Define:  defineTexture,
}

func defineTexture(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		presetStr        string
		out              string
		name             string
		sizeStr          string
		tileSize         float64
		triplanar        bool
		seed             int64
		scale            float64
		wear             float64
		list             bool
		colorHex         string
		wearHex          string
		grimeHex         string
		roughStr         string
		metallic         float64
		bumpStrength     float64
		edgeWear         float64
		creviceGrime     float64
		aoPath           string
		curvaturePath    string
		normalPath       string
		baseColorPath    string
		mapsDir          string
		preview          string
		fromPath         string
		seamBlend        float64
		tilePreview      string
		strip            string
		palettePath      string
		bake3DPath       string
		smartMaterialStr string
		margin           int
		applyTo          string
		mtlxPath         string
		mtlxShader       string
		auto             bool
		only, skip, as   string
		grain            string
		strength         float64
		strict           bool
		asJSON           bool
	)
	presetsHelp := strings.Join(texturePresets(), ", ")
	smartHelp := strings.Join(sceneterraingen.SmartMaterialPresets(), ", ")
	fs.StringVar(&presetStr, "preset", string(sceneproctex.PresetBrushedMetal), "procedural surface `preset` used without a *.texture.yaml (-list describes some): "+presetsHelp)
	fs.StringVar(&out, "o", "", "output `dir` for PNG maps + *.material.yaml (default out/<name>), or output .glb file when a model input is given")
	fs.StringVar(&name, "name", "", "base output `name` for map files and material (default preset name or model stem)")
	fs.StringVar(&sizeStr, "size", "512", "texture size `N|WxH` in texels, each side a power of two in 64..4096, or any 16..4096 for the presets from clay-brick on (a *.texture.yaml's size when not given; with -auto -wear, the whole model's atlas, 1024 to 4096 by its surface when not given)")
	fs.Float64Var(&tileSize, "tile-size", scenelod.DefaultTileSize, "`metres` one repeat covers across the texture's width: a model gets world-scale box-projected UVs, and with -triplanar the *.material.yaml repeats at that scale; with -auto, one that suits each surface and the model unless given; 0 stretches one repeat over the model's UV atlas, as the baked -ao, -curvature, -normal and -basecolor inputs need")
	fs.BoolVar(&triplanar, "triplanar", false, "write uv: {triplanar: true, scale} into the *.material.yaml so NSGo Game projects the maps in object space at -tile-size instead of reading mesh UVs")
	fs.Int64Var(&seed, "seed", 0, "deterministic random `seed`")
	fs.Float64Var(&scale, "scale", 1.0, "procedural pattern frequency `multiplier` (> 0), a whole number 1..16 for the presets from clay-brick on")
	fs.StringVar(&colorHex, "color", "", "optional hex base color override `#rrggbb` for a -preset")
	fs.StringVar(&wearHex, "wear-color", "", "optional hex secondary/wear color override `#rrggbb`")
	fs.StringVar(&grimeHex, "grime-color", "", "optional hex crevice grime color override `#rrggbb`")
	fs.StringVar(&roughStr, "roughness", "", "optional roughness `min,max` range override in [0, 1] for a -preset")
	fs.Float64Var(&metallic, "metallic", -1, "optional base metallic factor override in [0, 1] for a -preset")
	fs.Float64Var(&bumpStrength, "bump", -1, "optional micro-normal bump strength override (>= 0; default 2.5 and above 0 for the presets from clay-brick on)")
	fs.Float64Var(&wear, "wear", 0, "wear `amount` in [0, 1]: with -auto, how used the model looks, with bare metal or wood along the edges of what is painted, rubbed edges on the rest, dirt in the crevices and each material's own colour between them, baked with the detail to one set of UVs; of the presets from clay-brick on, weathering, grime and roughness, the others taking -edge-wear and -crevice-grime")
	fs.BoolVar(&list, "list", false, "list the presets and exit")
	fs.Float64Var(&edgeWear, "edge-wear", -1, "optional edge wear intensity in [0, 1], where -curvature is convex or, without -ao and -curvature, on the ridges of the texture's own height")
	fs.Float64Var(&creviceGrime, "crevice-grime", -1, "optional crevice grime intensity in [0, 1], where -ao is dark or -curvature is concave or, without either, in the hollows of the texture's own height")
	fs.StringVar(&aoPath, "ao", "", "optional input baked AO PNG `file`")
	fs.StringVar(&curvaturePath, "curvature", "", "optional input baked curvature PNG `file`")
	fs.StringVar(&normalPath, "normal", "", "optional input baked tangent-space normal PNG `file` (blended via RNM)")
	fs.StringVar(&baseColorPath, "basecolor", "", "optional input baked basecolor PNG `file`")
	fs.StringVar(&mapsDir, "maps-dir", "", "optional `directory` to also save standalone PNG maps and *.material.yaml when exporting a .glb")
	fs.StringVar(&preview, "preview", "", "optional studio PBR preview PNG `file`")
	fs.StringVar(&fromPath, "from", "", "make the maps from a photo or generated `image` (PNG or JPEG) instead of a preset: centre-cropped and resampled to -size (default each side rounded down to a power of two), blended with wrapped copies so it tiles, with height, normal, roughness (-roughness, default 0.55,0.9) and AO derived from its high-passed luminance")
	fs.Float64Var(&seamBlend, "seam-blend", 0.5, "with -from, the `fraction` of each half of the texture over which the wrapped copy fades in toward the edges (0 keeps the image's own edges)")
	fs.StringVar(&strip, "strip", "", "map the model's faces onto this `strip` of a *.texture.yaml trim sheet: each face's height spans the strip once and its length repeats it at the strip's aspect, in place of -tile-size")
	fs.StringVar(&tilePreview, "tile-preview", "", "also write the base colour tiled 3x3 to this PNG `file`, at most 1536 px a side, to show any seam")
	fs.StringVar(&palettePath, "palette", "", "fail on any colour the *.texture.yaml, its strips' files or -color, -wear-color and -grime-color give that is not in this .hex `file`, in place of the texture file's palette key")
	fs.StringVar(&bake3DPath, "bake-3d", "", "bake a seamless 3D object-space UV atlas for this 3D `model` ("+clicore.ModelArgExts+", *.cad.yaml) using -smart-material, a *.texture.yaml, or -preset (default -size 1024)")
	fs.StringVar(&smartMaterialStr, "smart-material", "", "built-in 3D smart material `preset` for -bake-3d: "+smartHelp)
	fs.IntVar(&margin, "margin", 4, "UV island dilation border in `texels` (0..64) for -bake-3d")
	fs.StringVar(&applyTo, "apply-to", "", "optional output .glb `file` with the -bake-3d smart material or 3D texture applied directly onto a copy of the model")
	fs.StringVar(&mtlxPath, "mtlx", "", "write the *.texture.yaml graph as a procedural MaterialX 1.39 `file` (.mtlx) an engine evaluates itself, in place of maps")
	fs.StringVar(&mtlxShader, "mtlx-shader", sceneexportmtlx.MtlxOpenPBR, "MaterialX surface `shader` of -mtlx: "+strings.Join(sceneexportmtlx.MtlxShaders, " or "))
	fs.BoolVar(&auto, "auto", false, "give every flat-coloured material of the model input the detail its name and look call for (wood grain along each board, finer and quiet up to a roughness of 0.6, polished, brushed, cast or worn metal, stone, marble, concrete, plaster, level courses of brick, masonry and tiles, clay tiles, slates, shingles or thatch down the slopes of a roof, bark, rings on sawn ends, soil, sand, moss, cloth, twill, knit, velvet, leather, rope, foliage, grass, straw, paint, painted wood, crystals milky at the root and clear at the tip) in one step, at a scale that suits the model's size and with planks on each broad piece of wood, with lighter bevels and darker joints from the model's own shape, keeping its colours and the materials that have textures; -wear 0.4 makes it look used; takes -wear, -only, -skip, -as, -grain, -strict, -strength, -o, -size, -tile-size, -seed, -preview and -json")
	fs.StringVar(&only, "only", "", "with -auto, texture only these comma-separated `materials`, by name or glob")
	fs.StringVar(&skip, "skip", "", "with -auto, leave these comma-separated `materials` exactly as they are, by name or glob; one list serves every model, each skipping those it has")
	fs.StringVar(&as, "as", "", "with -auto, comma-separated `material=surface` pairs that say what a material is when its name does not: "+surfaceNames()+"; one list serves every model of a set, as a pair whose material this model lacks is only a warning")
	fs.BoolVar(&strict, "strict", false, "with -auto, fail when an -as pair names a material the model lacks")
	fs.StringVar(&grain, "grain", "", "with -auto, comma-separated `material=direction` pairs that turn the boards, fibres or courses of a material: up, level, along (each piece's longest side) or across; by themselves brick and stone courses lie level, bark goes up a trunk and wood along each board")
	fs.Float64Var(&strength, "strength", 1, "with -auto, how strongly the detail shows, by `factor`: 0 (not at all) to 2")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if list {
			return listTexturePresets(a, set, args, asJSON)
		}
		var stackPath, inPath string
		for _, arg := range args {
			if climesh.IsTextureFile(arg) && stackPath == "" {
				stackPath = arg
			} else if inPath == "" && !climesh.IsTextureFile(arg) {
				inPath = arg
			} else {
				return clicore.Usagef("texture takes at most one *.texture.yaml and one model file, got %q", args)
			}
		}
		if auto {
			if stackPath != "" {
				return clicore.Usagef("-auto picks the maps itself and takes no *.texture.yaml, got %s", stackPath)
			}
			opts := scenesurface.Options{Seed: seed, Strength: strength, Wear: wear, Only: nameList(only), Skip: nameList(skip)}
			for _, pair := range nameList(as) {
				material, surface, ok := strings.Cut(pair, "=")
				if !ok {
					return clicore.Usagef("-as %q must be material=surface, one of %s", pair, surfaceNames())
				}
				opts.As = append(opts.As, scenesurface.As{Material: strings.TrimSpace(material), Surface: scenesurface.Surface(strings.ToLower(strings.TrimSpace(surface)))})
			}
			for _, pair := range nameList(grain) {
				material, way, ok := strings.Cut(pair, "=")
				if !ok {
					return clicore.Usagef("-grain %q must be material=direction, one of up, level, along, across", pair)
				}
				opts.Turns = append(opts.Turns, scenesurface.Turn{Material: strings.TrimSpace(material), Grain: scenesurface.Grain(strings.ToLower(strings.TrimSpace(way)))})
			}
			return runTextureAuto(a, set, inPath, out, preview, sizeStr, tileSize, opts, strict, asJSON)
		}
		for _, f := range []string{"only", "skip", "as", "grain", "strength", "strict"} {
			if set[f] {
				return clicore.Usagef("-%s applies with -auto", f)
			}
		}
		if mtlxPath != "" || set["mtlx-shader"] {
			return runTextureMtlx(a, set, stackPath, inPath, mtlxPath, mtlxShader, asJSON)
		}
		library, isLibrary := libraryPreset(presetStr)
		if set["wear"] && (!isLibrary || stackPath != "" || fromPath != "") {
			return clicore.Usagef("-wear applies to -preset %s; use -edge-wear and -crevice-grime instead", strings.Join(mediasprite.PBRMaterials(), ", "))
		}
		if bake3DPath != "" {
			if isLibrary && smartMaterialStr == "" && stackPath == "" {
				return clicore.Usagef("-bake-3d cannot use -preset %s, which is a flat tile; use one of %s", library, strings.Join(sceneproctex.ProcTexPresets(), ", "))
			}
			return runTextureBake3D(a, set, climesh.TextureBake3DArgs{
				Bake3DPath:       bake3DPath,
				SmartMaterialStr: smartMaterialStr,
				PresetStr:        presetStr,
				StackPath:        stackPath,
				InPath:           inPath,
				FromPath:         fromPath,
				Strip:            strip,
				Out:              out,
				Name:             name,
				SizeStr:          sizeStr,
				TileSize:         tileSize,
				Seed:             seed,
				Scale:            scale,
				Margin:           margin,
				ApplyTo:          applyTo,
				PalettePath:      palettePath,
				AsJSON:           asJSON,
			})
		}
		if smartMaterialStr != "" {
			return clicore.Usagef("-smart-material requires -bake-3d <model>")
		}
		if applyTo != "" {
			return clicore.Usagef("-apply-to requires -bake-3d <model>")
		}
		if set["margin"] {
			return clicore.Usagef("-margin requires -bake-3d <model>")
		}
		if fromPath != "" {
			if stackPath != "" {
				return clicore.Usagef("-from replaces the *.texture.yaml %s; give one of them", stackPath)
			}
			for _, f := range []string{"preset", "color", "wear-color", "grime-color", "seed", "scale", "edge-wear", "crevice-grime", "ao", "curvature", "normal", "basecolor"} {
				if set[f] {
					return clicore.Usagef("-%s does not apply to -from, which takes -size, -roughness, -metallic, -bump and -seam-blend", f)
				}
			}
		} else if set["seam-blend"] {
			return clicore.Usagef("-seam-blend needs -from")
		}
		var preset sceneproctex.ProcTexPreset
		if fromPath != "" {
			presetStr = ""
		} else if stackPath == "" && isLibrary {
			if err := checkLibraryFlags(set, library); err != nil {
				return err
			}
			preset = sceneproctex.ProcTexPreset(library)
		} else if stackPath == "" {
			var err error
			if preset, err = sceneproctex.ParseProcTexPreset(presetStr); err != nil {
				return clicore.Usagef("unknown -preset %q (want %s)", presetStr, presetsHelp)
			}
		} else {
			for _, f := range []string{"preset", "color", "roughness", "metallic"} {
				if set[f] {
					return clicore.Usagef("-%s applies to a -preset; set it in %s instead", f, stackPath)
				}
			}
		}
		isLibrary = isLibrary && stackPath == "" && fromPath == ""
		parseSize := sceneproctex.ParseTextureSize
		if isLibrary {
			parseSize = parseLibrarySize
		}
		texW, texH, serr := parseSize(sizeStr)
		if serr != nil {
			return clicore.Usagef("-%v", serr)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return clicore.Usagef("-scale must be positive, got %v", scale)
		}
		if math.IsNaN(tileSize) || math.IsInf(tileSize, 0) || tileSize < 0 {
			return clicore.Usagef("-tile-size must be a non-negative number of metres, got %v", tileSize)
		}
		if triplanar && tileSize == 0 {
			return clicore.Usagef("-triplanar needs a positive -tile-size, the metres one repeat covers")
		}
		if strip != "" {
			if stackPath == "" || inPath == "" {
				return clicore.Usagef("-strip maps a model onto a strip of a *.texture.yaml trim sheet; give both")
			}
			if set["tile-size"] || triplanar {
				return clicore.Usagef("-strip maps faces onto the strip at its own aspect, so -tile-size and -triplanar do not apply")
			}
			tileSize = 0
		}
		hasBakedMasks := aoPath != "" || curvaturePath != "" || normalPath != "" || baseColorPath != ""
		if hasBakedMasks {
			if set["tile-size"] && tileSize > 0 {
				return clicore.Usagef("-tile-size reprojects the model's UVs, which the baked -ao, -curvature, -normal and -basecolor inputs are laid out on; drop it or set -tile-size 0")
			}
			tileSize = 0
		}

		opts := sceneassembly.ProcTexOptions{
			Preset: preset,
			Size:   texW,
			Height: texH,
			Seed:   seed,
			Scale:  scale,
		}
		doc := climesh.TextureResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "texture", Diagnostics: []diag.Diagnostic{}},
			Preset:     string(preset),
			Texture:    stackPath,
			Input:      inPath,
			Scale:      scale,
		}
		// label names the outputs: the preset, or the stack's name or file stem.
		label := string(preset)
		// paletteSrcs are the YAML files whose colours a palette holds: the stack and its strips' files.
		var paletteSrcs []climesh.PaletteSrc
		if stackPath != "" {
			raw, rerr := os.ReadFile(stackPath)
			if rerr != nil {
				return rerr
			}
			st, ds := sceneassembly.ParseTexture(stackPath, raw)
			if len(ds) > 0 {
				doc.Diagnostics = ds
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			dir := filepath.Dir(stackPath)
			paletteSrcs = append(paletteSrcs, climesh.PaletteSrc{Path: stackPath, Raw: raw})
			if palettePath == "" && st.Palette != "" {
				palettePath = st.Palette
				if !filepath.IsAbs(palettePath) {
					palettePath = filepath.Join(dir, filepath.FromSlash(st.Palette))
				}
			}
			if err := st.ResolveStrips(func(rel string) (string, []byte, error) {
				p := rel
				if !filepath.IsAbs(p) {
					p = filepath.Join(dir, filepath.FromSlash(rel))
				}
				raw, err := os.ReadFile(p)
				if err == nil {
					paletteSrcs = append(paletteSrcs, climesh.PaletteSrc{Path: p, Raw: raw})
				}
				return p, raw, err
			}); err != nil {
				return err
			}
			if strip != "" && !st.IsTrimSheet() {
				return clicore.Usagef("-strip %s: %s has no strips", strip, stackPath)
			}
			opts.Stack = st
			if !set["size"] {
				opts.Size, opts.Height = 0, 0
			} else if st.IsTrimSheet() && texW != texH {
				return clicore.Usagef("-size sets only a trim sheet's width, its strips setting its height; give one number")
			}
			if st.IsTrimSheet() {
				opts.Height = 0
			}
			label = st.Name
			if label == "" {
				label = climesh.TextureStem(stackPath)
			}
		}
		if colorHex != "" {
			c, cerr := sceneproctex.ParseHexColorRGB(colorHex)
			if cerr != nil {
				return clicore.Usagef("-color: %v", cerr)
			}
			opts.BaseColor = &c
		}
		if wearHex != "" {
			c, cerr := sceneproctex.ParseHexColorRGB(wearHex)
			if cerr != nil {
				return clicore.Usagef("-wear-color: %v", cerr)
			}
			opts.SecondaryColor = &c
		}
		if grimeHex != "" {
			c, cerr := sceneproctex.ParseHexColorRGB(grimeHex)
			if cerr != nil {
				return clicore.Usagef("-grime-color: %v", cerr)
			}
			opts.GrimeColor = &c
		}
		if roughStr != "" {
			rr, rerr := climesh.ParseRoughnessRange(roughStr)
			if rerr != nil {
				return clicore.Usagef("%v", rerr)
			}
			opts.Roughness = &rr
		}
		if set["metallic"] {
			if math.IsNaN(metallic) || math.IsInf(metallic, 0) || metallic < 0 || metallic > 1 {
				return clicore.Usagef("-metallic must be in [0, 1], got %v", metallic)
			}
			opts.Metallic = &metallic
		}
		if set["bump"] {
			if math.IsNaN(bumpStrength) || math.IsInf(bumpStrength, 0) || bumpStrength < 0 {
				return clicore.Usagef("-bump must be non-negative, got %v", bumpStrength)
			}
			opts.BumpStrength = &bumpStrength
		}
		if set["edge-wear"] {
			if math.IsNaN(edgeWear) || math.IsInf(edgeWear, 0) || edgeWear < 0 || edgeWear > 1 {
				return clicore.Usagef("-edge-wear must be in [0, 1], got %v", edgeWear)
			}
			opts.EdgeWear = &edgeWear
		}
		if set["crevice-grime"] {
			if math.IsNaN(creviceGrime) || math.IsInf(creviceGrime, 0) || creviceGrime < 0 || creviceGrime > 1 {
				return clicore.Usagef("-crevice-grime must be in [0, 1], got %v", creviceGrime)
			}
			opts.CreviceGrime = &creviceGrime
		}
		opts.OwnRelief = set["edge-wear"] || set["crevice-grime"]
		if palettePath != "" {
			pds, perr := climesh.TexturePaletteFindings(palettePath, paletteSrcs, map[string]string{"color": colorHex, "wear-color": wearHex, "grime-color": grimeHex})
			if perr != nil {
				return perr
			}
			if len(pds) > 0 {
				doc.Diagnostics = pds
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
		}

		if aoPath != "" {
			img, ierr := climesh.DecodeImageFile(aoPath)
			if ierr != nil {
				return ierr
			}
			opts.AOMap = img
		}
		if curvaturePath != "" {
			img, ierr := climesh.DecodeImageFile(curvaturePath)
			if ierr != nil {
				return ierr
			}
			opts.CurvatureMap = img
		}
		if normalPath != "" {
			img, ierr := climesh.DecodeImageFile(normalPath)
			if ierr != nil {
				return ierr
			}
			opts.BaseNormalMap = img
		}
		if baseColorPath != "" {
			img, ierr := climesh.DecodeImageFile(baseColorPath)
			if ierr != nil {
				return ierr
			}
			opts.BaseColorMap = img
		}

		var res *sceneproctex.ProcTexResult
		if fromPath != "" {
			src, ierr := climesh.DecodeImageFile(fromPath)
			if ierr != nil {
				return ierr
			}
			io := sceneterraingen.DefaultImagePBROptions()
			if set["size"] {
				io.Width, io.Height = texW, texH
			}
			io.Blend = seamBlend
			if opts.Roughness != nil {
				io.Roughness = *opts.Roughness
			}
			if opts.Metallic != nil {
				io.Metallic = *opts.Metallic
			}
			if opts.BumpStrength != nil {
				io.Bump = *opts.BumpStrength
			}
			ir, ferr := sceneterraingen.ImageToPBR(context.Background(), src, io)
			if ferr != nil {
				return clicore.Usagef("-from %s: %v", fromPath, ferr)
			}
			res = ir.ProcTexResult
			doc.From, doc.SeamBefore, doc.SeamAfter = fromPath, &ir.SeamBefore, &ir.SeamAfter
			label = strings.TrimSuffix(filepath.Base(fromPath), filepath.Ext(fromPath))
		} else if isLibrary {
			var err error
			if res, doc.Library, err = bakeLibraryPreset(library, opts, wear); err != nil {
				return clicore.Usagef("%v", err)
			}
		} else {
			var err error
			if res, err = sceneterraingen.SynthesizeProcTex(opts); err != nil {
				return err
			}
		}
		if tilePreview != "" {
			if err := climesh.WritePNGFile(tilePreview, climesh.TiledPreview(res.BaseColor, 3, 1536)); err != nil {
				return err
			}
			doc.TilePreview = tilePreview
		}

		doc.Diagnostics = append(doc.Diagnostics, thinLayerDiags(stackPath, opts.Stack, scale, seed)...)
		doc.Size, doc.Height, doc.Seed = res.Width, res.Height, res.Seed
		doc.Strips, doc.Strip = res.Strips, strip
		if inPath != "" || triplanar {
			doc.TileSize, doc.Triplanar = tileSize, triplanar
		}
		tile := scenelod.TileRepeat(tileSize, res.Width, res.Height)
		doc.MeanRoughness, doc.MeanMetallic, doc.MeanAO = res.MeanRoughness, res.MeanMetallic, res.MeanAO
		doc.MeanWear, doc.MeanGrime = res.MeanWear, res.MeanGrime

		writeMapsDir := func(dir, stem string) error {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			maps := map[string]image.Image{"basecolor": res.BaseColor, "normal": res.Normal, "orm": res.ORM, "height": res.HeightMap}
			if res.Emissive != nil {
				maps["emissive"] = res.Emissive
			}
			doc.MapFiles = map[string]string{}
			for _, k := range []string{"basecolor", "normal", "orm", "height", "emissive"} {
				if img, ok := maps[k]; ok {
					p := filepath.Join(dir, stem+"_"+k+".png")
					if err := climesh.WritePNGFile(p, img); err != nil {
						return err
					}
					doc.MapFiles[k] = p
				}
			}
			emisFile := ""
			if res.Emissive != nil {
				emisFile = stem + "_emissive.png"
			}
			matPath := filepath.Join(dir, stem+".material.yaml")
			var uv *[2]float64
			if triplanar {
				uv = &[2]float64{1 / tile[0], 1 / tile[1]}
			}
			matYAML := sceneproctex.FormatProcTexMaterialYAML(stem, stem+"_basecolor.png", stem+"_normal.png", stem+"_orm.png", emisFile, true, uv)
			if err := mediaexr.WriteFile(matPath, []byte(matYAML)); err != nil {
				return err
			}
			doc.MaterialFile = matPath
			return nil
		}

		if inPath != "" {
			sc, ds, stem, lerr := clibakemaps.LoadBakeInput(inPath)
			if lerr != nil && sc == nil {
				return lerr
			}
			doc.Diagnostics = ds
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.Finish(asJSON, &doc, &doc.JSONResult)
			}
			if name == "" {
				name = clicore.SanitizeFilePart(stem + "_" + label)
			}
			if out == "" {
				out = filepath.Join("out", stem+"-"+label+".glb")
			}
			if strings.ToLower(filepath.Ext(out)) != ".glb" {
				return clicore.Usagef("-o %q must end with .glb when a model input is given", out)
			}
			if err := scenemeshops.ApplyTiledProcTex(context.Background(), sc.Built, res, name, scenelod.TileOptions{TileSize: tileSize, Strip: strip, Repeat: !hasBakedMasks}); err != nil {
				return err
			}
			outBytes, eerr := encodeTextured(sc, inPath)
			if eerr != nil {
				return eerr
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(out, outBytes); err != nil {
				return err
			}
			doc.File = out
			doc.Bytes = len(outBytes)
			if mapsDir != "" {
				if err := writeMapsDir(mapsDir, name); err != nil {
					return err
				}
			}
			if preview != "" {
				if err := writeModelPreview(sc.Built, preview); err != nil {
					return err
				}
				doc.Preview = preview
			}
			if !asJSON {
				fmt.Fprintf(a.Stdout, "%s (%s, %dx%d, %d bytes)\n", doc.File, label, res.Width, res.Height, doc.Bytes)
				if doc.Preview != "" {
					fmt.Fprintln(a.Stdout, doc.Preview)
				}
			}
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		// Standalone texture + *.material.yaml synthesis mode.
		if name == "" {
			name = clicore.SanitizeFilePart(label)
		}
		if out == "" {
			out = filepath.Join("out", name)
		}
		if err := writeMapsDir(out, name); err != nil {
			return err
		}
		if preview != "" {
			if _, perr := climesh.RenderProcTexPreview(res, name, "sphere", 480, 480, preview); perr != nil {
				return perr
			}
			doc.Preview = preview
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%s, %dx%d, rough %.2f, metal %.2f)\n",
				doc.MaterialFile, label, res.Width, res.Height, res.MeanRoughness, res.MeanMetallic)
			if doc.Preview != "" {
				fmt.Fprintln(a.Stdout, doc.Preview)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// runTextureMtlx writes the texture graph at stackPath as a procedural MaterialX document of shader at path.
func runTextureMtlx(a *cliassemble2.App, set map[string]bool, stackPath, inPath, path, shader string, asJSON bool) error {
	if path == "" {
		return clicore.Usagef("-mtlx-shader needs -mtlx <file>")
	}
	if stackPath == "" || inPath != "" {
		return clicore.Usagef("-mtlx exports one *.texture.yaml graph and takes no model")
	}
	for name := range set {
		if name != "mtlx" && name != "mtlx-shader" && name != "json" {
			return clicore.Usagef("-%s does not apply to -mtlx, which writes only the MaterialX document", name)
		}
	}
	if sceneexportmtlx.MtlxShaderDef(shader) == "" {
		return clicore.Usagef("-mtlx-shader must be one of %s, got %q", strings.Join(sceneexportmtlx.MtlxShaders, ", "), shader)
	}
	doc := climesh.TextureResult{
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "texture", Diagnostics: []diag.Diagnostic{}},
		Texture:    stackPath,
	}
	raw, err := os.ReadFile(stackPath)
	if err != nil {
		return err
	}
	st, ds := sceneassembly.ParseTexture(stackPath, raw)
	if len(ds) > 0 {
		doc.Diagnostics = ds
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	g, notes, err := sceneexportmtlx.TextureGraphMtlx(st, shader)
	if err != nil {
		return fmt.Errorf("%s: %w", stackPath, err)
	}
	name := st.Name
	if name == "" {
		name = climesh.TextureStem(stackPath)
	}
	data := sceneexportusd.EncodeMtlxGraph(name, g)
	if err := sceneexportmtlx.ValidateMaterialX(data); err != nil {
		return fmt.Errorf("%s: the MaterialX document does not validate: %w", stackPath, err)
	}
	if dir := filepath.Dir(path); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := mediaexr.WriteFile(path, data); err != nil {
		return err
	}
	doc.Mtlx, doc.Notes, doc.Bytes = path, notes, len(data)
	if !asJSON {
		fmt.Fprintln(a.Stdout, path)
		for _, n := range notes {
			fmt.Fprintln(a.Stdout, "note: "+n)
		}
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}

func runTextureBake3D(a *cliassemble2.App, set map[string]bool, cfg climesh.TextureBake3DArgs) error {
	if cfg.InPath != "" {
		return clicore.Usagef("-bake-3d takes the model path as its flag value; omit positional model %q", cfg.InPath)
	}
	if cfg.FromPath != "" {
		return clicore.Usagef("-from cannot be combined with -bake-3d")
	}
	if cfg.Strip != "" {
		return clicore.Usagef("-strip cannot be combined with -bake-3d")
	}
	if cfg.Margin < 0 || cfg.Margin > 64 {
		return clicore.Usagef("-margin must be in 0..64, got %d", cfg.Margin)
	}
	if math.IsNaN(cfg.Scale) || math.IsInf(cfg.Scale, 0) || cfg.Scale <= 0 {
		return clicore.Usagef("-scale must be positive, got %v", cfg.Scale)
	}
	if math.IsNaN(cfg.TileSize) || math.IsInf(cfg.TileSize, 0) || cfg.TileSize < 0 {
		return clicore.Usagef("-tile-size must be a non-negative number of metres, got %v", cfg.TileSize)
	}
	if cfg.ApplyTo != "" && strings.ToLower(filepath.Ext(cfg.ApplyTo)) != ".glb" {
		return clicore.Usagef("-apply-to %q must end with .glb", cfg.ApplyTo)
	}

	bakeSize := 1024
	if set["size"] {
		w, h, err := sceneproctex.ParseTextureSize(cfg.SizeStr)
		if err != nil {
			return clicore.Usagef("-%v", err)
		}
		if w != h {
			return clicore.Usagef("-bake-3d requires a square -size, got %dx%d", w, h)
		}
		bakeSize = w
	}

	doc := climesh.TextureResult{
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "texture", Diagnostics: []diag.Diagnostic{}},
		Bake3D:     cfg.Bake3DPath,
		Texture:    cfg.StackPath,
		Scale:      cfg.Scale,
	}

	var opts sceneterraingen.Bake3DOptions
	opts.Size = bakeSize
	opts.Margin = cfg.Margin
	opts.MarginSet = set["margin"]
	opts.Seed = cfg.Seed
	opts.Scale = cfg.Scale
	if cfg.TileSize > 0 {
		opts.TileSize = cfg.TileSize
	}

	var label string
	if cfg.SmartMaterialStr != "" {
		if cfg.StackPath != "" {
			return clicore.Usagef("-smart-material cannot be combined with %s", cfg.StackPath)
		}
		if set["preset"] {
			return clicore.Usagef("-smart-material and -preset are mutually exclusive")
		}
		sm, err := sceneterraingen.ParseSmartMaterialPreset(cfg.SmartMaterialStr)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		opts.SmartMaterial = sm
		doc.SmartMaterial = string(sm)
		label = string(sm)
	} else if cfg.StackPath != "" {
		if set["preset"] {
			return clicore.Usagef("-preset applies without a *.texture.yaml; drop -preset or %s", cfg.StackPath)
		}
		raw, err := os.ReadFile(cfg.StackPath)
		if err != nil {
			return err
		}
		st, ds := sceneassembly.ParseTexture(cfg.StackPath, raw)
		if len(ds) > 0 {
			doc.Diagnostics = ds
			return a.Finish(cfg.AsJSON, &doc, &doc.JSONResult)
		}
		if st.IsTrimSheet() {
			return clicore.Usagef("-bake-3d does not support trim sheets (%s)", cfg.StackPath)
		}
		palPath := cfg.PalettePath
		if palPath == "" && st.Palette != "" {
			palPath = st.Palette
			if !filepath.IsAbs(palPath) {
				palPath = filepath.Join(filepath.Dir(cfg.StackPath), filepath.FromSlash(st.Palette))
			}
		}
		if palPath != "" {
			pds, perr := climesh.TexturePaletteFindings(palPath, []climesh.PaletteSrc{{Path: cfg.StackPath, Raw: raw}}, nil)
			if perr != nil {
				return perr
			}
			if len(pds) > 0 {
				doc.Diagnostics = pds
				return a.Finish(cfg.AsJSON, &doc, &doc.JSONResult)
			}
		}
		opts.Stack = st
		label = st.Name
		if label == "" {
			label = climesh.TextureStem(cfg.StackPath)
		}
	} else {
		preset, err := sceneproctex.ParseProcTexPreset(cfg.PresetStr)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		opts.Preset = preset
		doc.Preset = string(preset)
		label = string(preset)
	}

	sc, ds, stem, lerr := clibakemaps.LoadBakeInput(cfg.Bake3DPath)
	if lerr != nil && sc == nil {
		return lerr
	}
	doc.Diagnostics = ds
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return a.Finish(cfg.AsJSON, &doc, &doc.JSONResult)
	}

	bres, err := sceneterraingen.Bake3DAtlas(sc.Built, opts)
	if err != nil {
		return err
	}

	matName := cfg.Name
	if matName == "" {
		matName = clicore.SanitizeFilePart(stem + "_" + label)
	}
	outDir := cfg.Out
	if outDir == "" {
		outDir = filepath.Join("out", clicore.SanitizeFilePart(label))
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}

	doc.MapFiles = map[string]string{}
	writeMap := func(key, fname string, img image.Image) error {
		p := filepath.Join(outDir, fname)
		if err := climesh.WritePNGFile(p, img); err != nil {
			return err
		}
		doc.MapFiles[key] = p
		return nil
	}
	if err := writeMap("basecolor", "basecolor.png", bres.BaseColor); err != nil {
		return err
	}
	if err := writeMap("normal", "normal.png", bres.Normal); err != nil {
		return err
	}
	if err := writeMap("orm", "orm.png", bres.ORM); err != nil {
		return err
	}
	emisFile := ""
	if bres.Emissive != nil {
		emisFile = "emissive.png"
		if err := writeMap("emissive", emisFile, bres.Emissive); err != nil {
			return err
		}
	}

	matPath := filepath.Join(outDir, "material.yaml")
	matYAML := sceneproctex.FormatProcTexMaterialYAML(matName, "basecolor.png", "normal.png", "orm.png", emisFile, false, nil)
	if err := mediaexr.WriteFile(matPath, []byte(matYAML)); err != nil {
		return err
	}
	doc.MaterialFile = matPath

	if cfg.ApplyTo != "" {
		if err := sceneproctex.ApplyProcTexToBuilt(sc.Built, bres.ProcTexResult, matName, false); err != nil {
			return err
		}
		outBytes, err := encodeTextured(sc, cfg.Bake3DPath)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(cfg.ApplyTo), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(cfg.ApplyTo, outBytes); err != nil {
			return err
		}
		doc.File = cfg.ApplyTo
		doc.Bytes = len(outBytes)
	}

	doc.Size = bres.Width
	doc.Height = bres.Height
	doc.Seed = bres.Seed
	doc.Margin = bres.Margin
	doc.UVCoverage = bres.UVCoverage
	doc.MeanRoughness = bres.MeanRoughness
	doc.MeanMetallic = bres.MeanMetallic
	doc.MeanAO = bres.MeanAO

	if !cfg.AsJSON {
		fmt.Fprintf(a.Stdout, "%s (%s, %dx%d, uv %.1f%%, rough %.2f, metal %.2f)\n",
			doc.MaterialFile, label, bres.Width, bres.Height, bres.UVCoverage*100, bres.MeanRoughness, bres.MeanMetallic)
		if doc.File != "" {
			fmt.Fprintf(a.Stdout, "%s (%d bytes)\n", doc.File, doc.Bytes)
		}
	}
	return a.Finish(cfg.AsJSON, &doc, &doc.JSONResult)
}

// writeModelPreview renders b under studio light to the PNG at path.
func writeModelPreview(b *scenemodel.Built, path string) error {
	clibakemaps.SyncBuiltMeshIDs(b)
	climesh.SyncBuiltMaterialIDs(b)
	restoreLight := scenecore8.ApplyPreviewStudio(b)
	defer restoreLight()
	wb, ok, _ := scenecore8.TargetBounds(b, "")
	if !ok {
		return fmt.Errorf("preview: the model has nothing to draw")
	}
	sess, err := renderanime.NewSession(b, rendercore.Options{W: 480, H: 480, MSAA: 4})
	if err != nil {
		return fmt.Errorf("preview session: %w", err)
	}
	defer sess.Close()
	img, _, err := sess.Frame(scenecore8.FittedOrbitCamera(b, "", wb, 32, 22, 38, 1.0))
	if err != nil {
		return fmt.Errorf("preview render: %w", err)
	}
	return climesh.WritePNGFile(path, img)
}

// nameList splits a comma-separated flag into its names.
func nameList(s string) []string {
	return strings.FieldsFunc(strings.ReplaceAll(s, ", ", ","), func(r rune) bool { return r == ',' })
}

func surfaceNames() string {
	names := make([]string, len(scenesurface.Surfaces))
	for i, s := range scenesurface.Surfaces {
		names[i] = string(s)
	}
	return strings.Join(names, ", ")
}

// encodeTextured writes sc, the model at inPath in its new materials, as a .glb that keeps the names of its solids, by which kiln rig tells a figure's plates from its body.
func encodeTextured(sc *sceneclothedit1.Scene, inPath string) ([]byte, error) {
	out, err := sceneexportglb.EncodeGLBFull(sc.Built, scenefbx.ModelAnimations(sc.Built))
	if err != nil {
		return nil, err
	}
	if clicore.IsCADFile(inPath) {
		return sceneautorig.SetPartNames(out, clicore.CADPartNames(sc))
	}
	if strings.ToLower(filepath.Ext(inPath)) != ".glb" {
		return out, nil
	}
	in, err := os.ReadFile(inPath)
	if err != nil {
		return nil, err
	}
	return sceneautorig.SetPartNames(out, sceneautorig.ReadPartNames(in))
}

// runTextureAuto gives the untextured materials of the model at inPath the maps of the surfaces they stand for and writes it to out.
func runTextureAuto(a *cliassemble2.App, set map[string]bool, inPath, out, preview, sizeStr string, tileSize float64, opts scenesurface.Options, strict, asJSON bool) error {
	for _, f := range slices.Sorted(maps.Keys(set)) {
		if !slices.Contains([]string{"auto", "only", "skip", "as", "grain", "strict", "strength", "wear", "o", "size", "tile-size", "seed", "preview", "json"}, f) {
			return clicore.Usagef("-%s does not apply to -auto, which takes -wear, -only, -skip, -as, -grain, -strict, -strength, -o, -size, -tile-size, -seed and -preview", f)
		}
	}
	if inPath == "" {
		return clicore.Usagef("-auto needs the model to texture: kiln texture -auto model.glb -o textured.glb")
	}
	if math.IsNaN(opts.Strength) || opts.Strength < 0 || opts.Strength > 2 {
		return clicore.Usagef("-strength must be between 0 and 2, got %v", opts.Strength)
	}
	if math.IsNaN(opts.Wear) || opts.Wear < 0 || opts.Wear > 1 {
		return clicore.Usagef("-wear must be between 0 and 1, got %v", opts.Wear)
	}
	if set["size"] {
		w, h, err := sceneproctex.ParseTextureSize(sizeStr)
		if err != nil {
			return clicore.Usagef("-%v", err)
		}
		if w != h {
			return clicore.Usagef("-auto needs a square -size, got %dx%d", w, h)
		}
		opts.Size = w
	}
	if set["tile-size"] {
		if math.IsNaN(tileSize) || math.IsInf(tileSize, 0) || tileSize <= 0 {
			return clicore.Usagef("-tile-size must be a positive number of metres with -auto, got %v", tileSize)
		}
		opts.Repeat = tileSize
	}
	doc := climesh.TextureResult{
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "texture", Diagnostics: []diag.Diagnostic{}},
		Input:      inPath,
		Seed:       opts.Seed,
		Scale:      1,
	}
	sc, ds, stem, err := clibakemaps.LoadBakeInput(inPath)
	if err != nil {
		return err
	}
	if sc == nil || diag.HasErrors(ds) {
		doc.Diagnostics = ds
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
	if out == "" {
		out = filepath.Join("out", stem+"-textured.glb")
	}
	if strings.ToLower(filepath.Ext(out)) != ".glb" {
		return clicore.Usagef("-o %q must end with .glb when a model input is given", out)
	}
	opts.Kept = clicore.KeptTiles()
	res, err := scenesurface.Dress(context.Background(), sc.Built, opts, func(p *scenemodel.Part) string { return sceneexportmesh.MaterialName(p, nil) })
	if err != nil {
		return err
	}
	if err := unusedAs(inPath, res, len(opts.As), strict, &doc); err != nil {
		return err
	}
	if err := unskipped(inPath, res, len(opts.Skip), strict, &doc); err != nil {
		return err
	}
	raw, err := encodeTextured(sc, inPath)
	if err != nil {
		return err
	}
	// Cut ends and sides of one wood now differ, so flush ones would flicker.
	if raw, _, err = authorglb.SeparateCoplanar(raw); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err := mediaexr.WriteFile(out, raw); err != nil {
		return err
	}
	doc.File, doc.Bytes, doc.Surfaces = out, len(raw), res.Slots
	doc.Size, doc.Height, doc.TileSize, doc.TexelSize = res.Size, res.Size, opts.Repeat, res.Texel
	if preview != "" {
		if err := writeModelPreview(sc.Built, preview); err != nil {
			return err
		}
		doc.Preview = preview
	}
	if !asJSON {
		fmt.Fprintf(a.Stdout, "%s (%d bytes)\n", out, len(raw))
		for _, s := range res.Slots {
			fmt.Fprintf(a.Stdout, "  %s: %s", s.Material, s.Surface)
			if s.Repeat > 0 {
				fmt.Fprintf(a.Stdout, ", %.3g m a repeat", s.Repeat)
			}
			fmt.Fprintln(a.Stdout)
		}
		if res.Texel > 0 {
			fmt.Fprintf(a.Stdout, "  worn atlas %d, %.3g mm a texel\n", res.Size, 1000*res.Texel)
		}
		if preview != "" {
			fmt.Fprintln(a.Stdout, preview)
		}
	}
	return a.Finish(asJSON, &doc, &doc.JSONResult)
}

// thinLayerDiags warns of the layers of texture file path whose one value never fills the mask they are given.
func thinLayerDiags(path string, st *sceneassembly.TextureStack, scale float64, seed int64) []diag.Diagnostic {
	var ds []diag.Diagnostic
	for _, l := range sceneterraingen.ThinLayers(st, scale, seed) {
		name := fmt.Sprintf("layers[%d]", l.Index)
		if l.Name != "" {
			name += " (" + l.Name + ")"
		}
		ds = append(ds, diag.Diagnostic{
			Severity: diag.Warning, Code: diag.CodeTextureLayerThin, Stage: diag.StageLint, File: path, Field: fmt.Sprintf("layers[%d].pattern", l.Index),
			Message: fmt.Sprintf("%s covers about %.0f%% of its mask: a single value paints as strongly as its pattern is bright", name, 100*l.Cover),
			Fix:     "set pattern: solid to fill the mask, or give the layer levels to say which part of it to cover",
		})
	}
	return ds
}

// unusedAs warns in doc of the -as pairs of texture -auto that no material of the model at in takes, as one list often serves every part of a scene. It is an error with strict, and when none of the total pairs names a material of this model or of a .glb beside it: then the names are wrong, not meant for another part.
func unusedAs(in string, res *scenesurface.Result, total int, strict bool, doc *climesh.TextureResult) error {
	if len(res.Unused) == 0 {
		return nil
	}
	names := make([]string, len(res.Unused))
	for i, a := range res.Unused {
		names[i] = a.Material
	}
	lacks := fmt.Sprintf("no material %s; the model has %s", strings.Join(names, ", "), strings.Join(res.Materials, ", "))
	if strict {
		return clicore.Usagef("-as: %s; leave the pair out, or -strict", lacks)
	}
	if len(res.Unused) == total && !materialBeside(in, names) {
		return clicore.Usagef("-as: %s, and no .glb beside it has one of that name either", lacks)
	}
	doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
		Severity: diag.Warning, Code: diag.CodeTextureAsUnused, Stage: diag.StageMesh, File: in, Field: "as",
		Message: fmt.Sprintf("-as %s: the model has no such material, so those pairs did nothing; it has %s", strings.Join(names, ", "), strings.Join(res.Materials, ", ")),
		Fix:     "nothing to do when the list is for several models; -strict makes it an error",
	})
	return nil
}

// unskipped warns in doc of the names of texture -auto's -skip that no material of the model at in has, as one list often serves every model. It is an error with strict, and when the model has none of the total names but one so like one of them that it must be meant.
func unskipped(in string, res *scenesurface.Result, total int, strict bool, doc *climesh.TextureResult) error {
	if len(res.Unskipped) == 0 {
		return nil
	}
	lacks := fmt.Sprintf("no material %s; the model has %s", strings.Join(res.Unskipped, ", "), strings.Join(res.Materials, ", "))
	if strict {
		return clicore.Usagef("-skip: %s; leave the name out, or -strict", lacks)
	}
	if len(res.Unskipped) == total {
		for _, p := range res.Unskipped {
			for _, name := range res.Materials {
				if _, ok := formspec.Typo(p, name); ok && !materialBeside(in, []string{p}) {
					return clicore.Usagef("-skip: no material %s; write -skip %s", p, name)
				}
			}
		}
	}
	doc.Diagnostics = append(doc.Diagnostics, diag.Diagnostic{
		Severity: diag.Warning, Code: diag.CodeTextureAsUnused, Stage: diag.StageMesh, File: in, Field: "skip",
		Message: fmt.Sprintf("-skip %s: the model has no such material; it has %s", strings.Join(res.Unskipped, ", "), strings.Join(res.Materials, ", ")),
		Fix:     "nothing to do when the list is for several models; -strict makes it an error",
	})
	return nil
}

// besideFiles is the most .glb files beside a model that materialBeside opens.
const besideFiles = 200

// materialBeside reports whether a .glb in the folder of in, other than in, has a material one of the patterns names.
func materialBeside(in string, patterns []string) bool {
	files, _ := filepath.Glob(filepath.Join(filepath.Dir(in), "*.glb"))
	for _, f := range files[:min(len(files), besideFiles)] {
		if filepath.Base(f) == filepath.Base(in) {
			continue
		}
		for _, name := range glbMaterialNames(f) {
			for _, p := range patterns {
				if ok, err := path.Match(strings.ToLower(p), strings.ToLower(name)); err == nil && ok {
					return true
				}
			}
		}
	}
	return false
}

// glbMaterialNames reads only the JSON chunk of the .glb at path; a file that is none has no names.
func glbMaterialNames(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var head [20]byte
	if _, err := io.ReadFull(f, head[:]); err != nil || string(head[:4]) != "glTF" || string(head[16:20]) != "JSON" {
		return nil
	}
	var doc struct {
		Materials []struct {
			Name string `json:"name"`
		} `json:"materials"`
	}
	if json.NewDecoder(io.LimitReader(f, int64(binary.LittleEndian.Uint32(head[12:16])))).Decode(&doc) != nil {
		return nil
	}
	var names []string
	for _, m := range doc.Materials {
		if m.Name != "" {
			names = append(names, m.Name)
		}
	}
	return names
}
