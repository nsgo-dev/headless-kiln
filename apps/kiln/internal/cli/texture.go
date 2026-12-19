package cli

import (
	"context"
	"flag"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/scenepalette"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneproctex"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sculpt/sceneassembly"
)

var textureCommand = &command{
	name:    "texture",
	args:    "[file.texture.yaml] [model-file]",
	summary: "Synthesize deterministic, tileable procedural PBR maps (BaseColor, Normal, packed ORM, Height and Emissive) and a *.material.yaml from a -preset or a *.texture.yaml layer stack, or apply them onto a 3D model .glb",
	define:  defineTexture,
}

type textureResult struct {
	result
	Preset        string                 `json:"preset,omitempty"`
	Texture       string                 `json:"texture,omitempty"`
	Bake3D        string                 `json:"bake3d,omitempty"`
	SmartMaterial string                 `json:"smartMaterial,omitempty"`
	Margin        int                    `json:"margin,omitempty"`
	UVCoverage    float64                `json:"uvCoverage,omitempty"`
	From          string                 `json:"from,omitempty"`
	SeamBefore    *float64               `json:"seamBefore,omitempty"`
	SeamAfter     *float64               `json:"seamAfter,omitempty"`
	TilePreview   string                 `json:"tilePreview,omitempty"`
	Strip         string                 `json:"strip,omitempty"`
	Strips        []scenecore3.TrimStrip `json:"strips,omitempty"`
	Input         string                 `json:"input,omitempty"`
	Size          int                    `json:"size"`
	Height        int                    `json:"height"`
	Seed          int64                  `json:"seed"`
	Scale         float64                `json:"scale"`
	TileSize      float64                `json:"tileSize,omitempty"`
	Triplanar     bool                   `json:"triplanar,omitempty"`
	File          string                 `json:"file,omitempty"`
	Bytes         int                    `json:"bytes,omitempty"`
	MaterialFile  string                 `json:"materialFile,omitempty"`
	MapFiles      map[string]string      `json:"mapFiles,omitempty"`
	MeanRoughness float64                `json:"meanRoughness"`
	MeanMetallic  float64                `json:"meanMetallic"`
	MeanAO        float64                `json:"meanAO"`
	MeanWear      float64                `json:"meanWear,omitempty"`
	MeanGrime     float64                `json:"meanGrime,omitempty"`
	Preview       string                 `json:"preview,omitempty"`
}

func decodeImageFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	return img, nil
}

func parseRoughnessRange(s string) ([2]float64, error) {
	parts := strings.Split(s, ",")
	if len(parts) == 1 {
		v, err := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
			return [2]float64{}, fmt.Errorf("-roughness %q must be a float or min,max in [0, 1]", s)
		}
		return [2]float64{v, v}, nil
	}
	if len(parts) != 2 {
		return [2]float64{}, fmt.Errorf("-roughness %q must be a float or min,max in [0, 1]", s)
	}
	v0, err0 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	v1, err1 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err0 != nil || err1 != nil || math.IsNaN(v0) || math.IsInf(v0, 0) || math.IsNaN(v1) || math.IsInf(v1, 0) || v0 < 0 || v0 > 1 || v1 < 0 || v1 > 1 {
		return [2]float64{}, fmt.Errorf("-roughness %q values must be in [0, 1]", s)
	}
	return [2]float64{v0, v1}, nil
}

func defineTexture(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		presetStr        string
		out              string
		name             string
		sizeStr          string
		tileSize         float64
		triplanar        bool
		seed             int64
		scale            float64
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
		asJSON           bool
	)
	presetsHelp := strings.Join(sceneproctex.ProcTexPresets(), ", ")
	smartHelp := strings.Join(sceneterraingen.SmartMaterialPresets(), ", ")
	fs.StringVar(&presetStr, "preset", string(sceneproctex.PresetBrushedMetal), "procedural surface `preset` used without a *.texture.yaml: "+presetsHelp)
	fs.StringVar(&out, "o", "", "output `dir` for PNG maps + *.material.yaml (default out/<name>), or output .glb `file` when a model input is given")
	fs.StringVar(&name, "name", "", "base output `name` for map files and material (default preset name or model stem)")
	fs.StringVar(&sizeStr, "size", "512", "texture size `N|WxH` in texels, each side a power of two in 64..4096 (a *.texture.yaml's size when not given)")
	fs.Float64Var(&tileSize, "tile-size", scenelod.DefaultTileSize, "`metres` one repeat covers across the texture's width: a model gets world-scale box-projected UVs, and with -triplanar the *.material.yaml repeats at that scale; 0 stretches one repeat over the model's UV atlas, as the baked -ao, -curvature, -normal and -basecolor inputs need")
	fs.BoolVar(&triplanar, "triplanar", false, "write uv: {triplanar: true, scale} into the *.material.yaml so NSGo Game projects the maps in object space at -tile-size instead of reading mesh UVs")
	fs.Int64Var(&seed, "seed", 0, "deterministic random `seed`")
	fs.Float64Var(&scale, "scale", 1.0, "procedural pattern frequency `multiplier` (> 0)")
	fs.StringVar(&colorHex, "color", "", "optional hex base color override `#rrggbb` for a -preset")
	fs.StringVar(&wearHex, "wear-color", "", "optional hex secondary/wear color override `#rrggbb`")
	fs.StringVar(&grimeHex, "grime-color", "", "optional hex crevice grime color override `#rrggbb`")
	fs.StringVar(&roughStr, "roughness", "", "optional roughness `min,max` range override in [0, 1] for a -preset")
	fs.Float64Var(&metallic, "metallic", -1, "optional base metallic factor override in [0, 1] for a -preset")
	fs.Float64Var(&bumpStrength, "bump", -1, "optional micro-normal bump strength override (>= 0)")
	fs.Float64Var(&edgeWear, "edge-wear", -1, "optional curvature-driven edge wear intensity in [0, 1]")
	fs.Float64Var(&creviceGrime, "crevice-grime", -1, "optional AO/cavity crevice grime intensity in [0, 1]")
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
	fs.StringVar(&bake3DPath, "bake-3d", "", "bake a seamless 3D object-space UV atlas for this 3D `model` (.glb, .gltf, .obj, .cad.yaml) using -smart-material, a *.texture.yaml, or -preset (default -size 1024)")
	fs.StringVar(&smartMaterialStr, "smart-material", "", "built-in 3D smart material `preset` for -bake-3d: "+smartHelp)
	fs.IntVar(&margin, "margin", 4, "UV island dilation border in `texels` (0..64) for -bake-3d")
	fs.StringVar(&applyTo, "apply-to", "", "optional output .glb `file` with the -bake-3d smart material or 3D texture applied directly onto a copy of the model")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		var stackPath, inPath string
		for _, arg := range args {
			if isTextureFile(arg) && stackPath == "" {
				stackPath = arg
			} else if inPath == "" && !isTextureFile(arg) {
				inPath = arg
			} else {
				return usagef("texture takes at most one *.texture.yaml and one model file, got %q", args)
			}
		}
		if bake3DPath != "" {
			return runTextureBake3D(a, set, textureBake3DArgs{
				bake3DPath:       bake3DPath,
				smartMaterialStr: smartMaterialStr,
				presetStr:        presetStr,
				stackPath:        stackPath,
				inPath:           inPath,
				fromPath:         fromPath,
				strip:            strip,
				out:              out,
				name:             name,
				sizeStr:          sizeStr,
				tileSize:         tileSize,
				seed:             seed,
				scale:            scale,
				margin:           margin,
				applyTo:          applyTo,
				palettePath:      palettePath,
				asJSON:           asJSON,
			})
		}
		if smartMaterialStr != "" {
			return usagef("-smart-material requires -bake-3d <model>")
		}
		if applyTo != "" {
			return usagef("-apply-to requires -bake-3d <model>")
		}
		if set["margin"] {
			return usagef("-margin requires -bake-3d <model>")
		}
		if fromPath != "" {
			if stackPath != "" {
				return usagef("-from replaces the *.texture.yaml %s; give one of them", stackPath)
			}
			for _, f := range []string{"preset", "color", "wear-color", "grime-color", "seed", "scale", "edge-wear", "crevice-grime", "ao", "curvature", "normal", "basecolor"} {
				if set[f] {
					return usagef("-%s does not apply to -from, which takes -size, -roughness, -metallic, -bump and -seam-blend", f)
				}
			}
		} else if set["seam-blend"] {
			return usagef("-seam-blend needs -from")
		}
		var preset sceneproctex.ProcTexPreset
		if fromPath != "" {
			presetStr = ""
		} else if stackPath == "" {
			var err error
			if preset, err = sceneproctex.ParseProcTexPreset(presetStr); err != nil {
				return usagef("%v", err)
			}
		} else {
			for _, f := range []string{"preset", "color", "roughness", "metallic"} {
				if set[f] {
					return usagef("-%s applies to a -preset; set it in %s instead", f, stackPath)
				}
			}
		}
		texW, texH, serr := sceneproctex.ParseTextureSize(sizeStr)
		if serr != nil {
			return usagef("-%v", serr)
		}
		if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
			return usagef("-scale must be positive, got %v", scale)
		}
		if math.IsNaN(tileSize) || math.IsInf(tileSize, 0) || tileSize < 0 {
			return usagef("-tile-size must be a non-negative number of metres, got %v", tileSize)
		}
		if triplanar && tileSize == 0 {
			return usagef("-triplanar needs a positive -tile-size, the metres one repeat covers")
		}
		if strip != "" {
			if stackPath == "" || inPath == "" {
				return usagef("-strip maps a model onto a strip of a *.texture.yaml trim sheet; give both")
			}
			if set["tile-size"] || triplanar {
				return usagef("-strip maps faces onto the strip at its own aspect, so -tile-size and -triplanar do not apply")
			}
			tileSize = 0
		}
		hasBakedMasks := aoPath != "" || curvaturePath != "" || normalPath != "" || baseColorPath != ""
		if hasBakedMasks {
			if set["tile-size"] && tileSize > 0 {
				return usagef("-tile-size reprojects the model's UVs, which the baked -ao, -curvature, -normal and -basecolor inputs are laid out on; drop it or set -tile-size 0")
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
		doc := textureResult{
			result:  result{Version: jsonVersion, Command: "texture", Diagnostics: []diag.Diagnostic{}},
			Preset:  string(preset),
			Texture: stackPath,
			Input:   inPath,
			Scale:   scale,
		}
		// label names the outputs: the preset, or the stack's name or file stem.
		label := string(preset)
		// paletteSrcs are the YAML files whose colours a palette holds: the stack and its strips' files.
		var paletteSrcs []paletteSrc
		if stackPath != "" {
			raw, rerr := os.ReadFile(stackPath)
			if rerr != nil {
				return rerr
			}
			st, ds := sceneassembly.ParseTexture(stackPath, raw)
			if len(ds) > 0 {
				doc.Diagnostics = ds
				return a.finish(asJSON, &doc, &doc.result)
			}
			dir := filepath.Dir(stackPath)
			paletteSrcs = append(paletteSrcs, paletteSrc{stackPath, raw})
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
					paletteSrcs = append(paletteSrcs, paletteSrc{p, raw})
				}
				return p, raw, err
			}); err != nil {
				return err
			}
			if strip != "" && !st.IsTrimSheet() {
				return usagef("-strip %s: %s has no strips", strip, stackPath)
			}
			opts.Stack = st
			if !set["size"] {
				opts.Size, opts.Height = 0, 0
			} else if st.IsTrimSheet() && texW != texH {
				return usagef("-size sets only a trim sheet's width, its strips setting its height; give one number")
			}
			if st.IsTrimSheet() {
				opts.Height = 0
			}
			label = st.Name
			if label == "" {
				label = textureStem(stackPath)
			}
		}
		if colorHex != "" {
			c, cerr := sceneproctex.ParseHexColorRGB(colorHex)
			if cerr != nil {
				return usagef("-color: %v", cerr)
			}
			opts.BaseColor = &c
		}
		if wearHex != "" {
			c, cerr := sceneproctex.ParseHexColorRGB(wearHex)
			if cerr != nil {
				return usagef("-wear-color: %v", cerr)
			}
			opts.SecondaryColor = &c
		}
		if grimeHex != "" {
			c, cerr := sceneproctex.ParseHexColorRGB(grimeHex)
			if cerr != nil {
				return usagef("-grime-color: %v", cerr)
			}
			opts.GrimeColor = &c
		}
		if roughStr != "" {
			rr, rerr := parseRoughnessRange(roughStr)
			if rerr != nil {
				return usagef("%v", rerr)
			}
			opts.Roughness = &rr
		}
		if set["metallic"] {
			if math.IsNaN(metallic) || math.IsInf(metallic, 0) || metallic < 0 || metallic > 1 {
				return usagef("-metallic must be in [0, 1], got %v", metallic)
			}
			opts.Metallic = &metallic
		}
		if set["bump"] {
			if math.IsNaN(bumpStrength) || math.IsInf(bumpStrength, 0) || bumpStrength < 0 {
				return usagef("-bump must be non-negative, got %v", bumpStrength)
			}
			opts.BumpStrength = &bumpStrength
		}
		if set["edge-wear"] {
			if math.IsNaN(edgeWear) || math.IsInf(edgeWear, 0) || edgeWear < 0 || edgeWear > 1 {
				return usagef("-edge-wear must be in [0, 1], got %v", edgeWear)
			}
			opts.EdgeWear = &edgeWear
		}
		if set["crevice-grime"] {
			if math.IsNaN(creviceGrime) || math.IsInf(creviceGrime, 0) || creviceGrime < 0 || creviceGrime > 1 {
				return usagef("-crevice-grime must be in [0, 1], got %v", creviceGrime)
			}
			opts.CreviceGrime = &creviceGrime
		}
		if palettePath != "" {
			pds, perr := texturePaletteFindings(palettePath, paletteSrcs, map[string]string{"color": colorHex, "wear-color": wearHex, "grime-color": grimeHex})
			if perr != nil {
				return perr
			}
			if len(pds) > 0 {
				doc.Diagnostics = pds
				return a.finish(asJSON, &doc, &doc.result)
			}
		}

		if aoPath != "" {
			img, ierr := decodeImageFile(aoPath)
			if ierr != nil {
				return ierr
			}
			opts.AOMap = img
		}
		if curvaturePath != "" {
			img, ierr := decodeImageFile(curvaturePath)
			if ierr != nil {
				return ierr
			}
			opts.CurvatureMap = img
		}
		if normalPath != "" {
			img, ierr := decodeImageFile(normalPath)
			if ierr != nil {
				return ierr
			}
			opts.BaseNormalMap = img
		}
		if baseColorPath != "" {
			img, ierr := decodeImageFile(baseColorPath)
			if ierr != nil {
				return ierr
			}
			opts.BaseColorMap = img
		}

		var res *sceneproctex.ProcTexResult
		if fromPath != "" {
			src, ierr := decodeImageFile(fromPath)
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
				return usagef("-from %s: %v", fromPath, ferr)
			}
			res = ir.ProcTexResult
			doc.From, doc.SeamBefore, doc.SeamAfter = fromPath, &ir.SeamBefore, &ir.SeamAfter
			label = strings.TrimSuffix(filepath.Base(fromPath), filepath.Ext(fromPath))
		} else {
			var err error
			if res, err = sceneterraingen.SynthesizeProcTex(opts); err != nil {
				return err
			}
		}
		if tilePreview != "" {
			if err := writePNGFile(tilePreview, tiledPreview(res.BaseColor, 3, 1536)); err != nil {
				return err
			}
			doc.TilePreview = tilePreview
		}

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
					if err := writePNGFile(p, img); err != nil {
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
			sc, ds, stem, lerr := loadBakeInput(inPath)
			if lerr != nil && sc == nil {
				return lerr
			}
			doc.Diagnostics = ds
			if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
			if name == "" {
				name = sanitizeFilePart(stem + "_" + label)
			}
			if out == "" {
				out = filepath.Join("out", stem+"-"+label+".glb")
			}
			if strings.ToLower(filepath.Ext(out)) != ".glb" {
				return usagef("-o %q must end with .glb when a model input is given", out)
			}
			if err := scenemeshops.ApplyTiledProcTex(context.Background(), sc.Built, res, name, scenelod.TileOptions{TileSize: tileSize, Strip: strip, Repeat: !hasBakedMasks}); err != nil {
				return err
			}
			outBytes, eerr := sceneexportglb.EncodeGLBFull(sc.Built, nil)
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
				syncBuiltMeshIDs(sc.Built)
				syncBuiltMaterialIDs(sc.Built)
				restoreLight := scenecore8.ApplyStudioLighting(sc.Built)
				defer restoreLight()
				if wb, ok, _ := scenecore8.TargetBounds(sc.Built, ""); ok {
					sess, serr := renderanime.NewSession(sc.Built, rendercore.Options{W: 480, H: 480, MSAA: 4})
					if serr != nil {
						return fmt.Errorf("preview session: %w", serr)
					}
					defer sess.Close()
					cam := scenecore7.OrbitCamera(wb, 32, 22, 0, 38, 1.0)
					img, _, rerr := sess.Frame(cam)
					if rerr != nil {
						return fmt.Errorf("preview render: %w", rerr)
					}
					if err := writePNGFile(preview, img); err != nil {
						return err
					}
					doc.Preview = preview
				}
			}
			if !asJSON {
				fmt.Fprintf(a.stdout, "%s (%s, %dx%d, %d bytes)\n", doc.File, label, res.Width, res.Height, doc.Bytes)
				if doc.Preview != "" {
					fmt.Fprintln(a.stdout, doc.Preview)
				}
			}
			return a.finish(asJSON, &doc, &doc.result)
		}

		// Standalone texture + *.material.yaml synthesis mode.
		if name == "" {
			name = sanitizeFilePart(label)
		}
		if out == "" {
			out = filepath.Join("out", name)
		}
		if err := writeMapsDir(out, name); err != nil {
			return err
		}
		if preview != "" {
			if _, perr := renderProcTexPreview(res, name, "sphere", 480, 480, preview); perr != nil {
				return perr
			}
			doc.Preview = preview
		}
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%s, %dx%d, rough %.2f, metal %.2f)\n",
				doc.MaterialFile, label, res.Width, res.Height, res.MeanRoughness, res.MeanMetallic)
			if doc.Preview != "" {
				fmt.Fprintln(a.stdout, doc.Preview)
			}
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// tiledPreview repeats img n times across and down, shrunk by a power of two until no side exceeds maxSide, so a seam shows wherever it meets itself.
func tiledPreview(img *image.NRGBA, n, maxSide int) *image.NRGBA {
	b := img.Bounds()
	step := 1
	for max(b.Dx(), b.Dy())*n/step > maxSide && step < max(b.Dx(), b.Dy()) {
		step *= 2
	}
	w, h := b.Dx()/step, b.Dy()/step
	out := image.NewNRGBA(image.Rect(0, 0, w*n, h*n))
	for y := range h * n {
		for x := range w * n {
			var acc [4]int
			for j := range step {
				for i := range step {
					c := img.NRGBAAt(b.Min.X+(x%w)*step+i, b.Min.Y+(y%h)*step+j)
					acc[0], acc[1], acc[2], acc[3] = acc[0]+int(c.R), acc[1]+int(c.G), acc[2]+int(c.B), acc[3]+int(c.A)
				}
			}
			k := step * step
			out.SetNRGBA(x, y, color.NRGBA{uint8((acc[0] + k/2) / k), uint8((acc[1] + k/2) / k), uint8((acc[2] + k/2) / k), uint8((acc[3] + k/2) / k)})
		}
	}
	return out
}

// isTextureFile reports whether path names a *.texture.yaml layer stack.
func isTextureFile(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".texture.yaml") || strings.HasSuffix(lower, ".texture.yml")
}

// textureStem is a *.texture.yaml file's name without its suffix.
func textureStem(path string) string {
	base := filepath.Base(path)
	for _, suffix := range []string{".texture.yaml", ".texture.yml"} {
		if strings.HasSuffix(strings.ToLower(base), suffix) {
			return base[:len(base)-len(suffix)]
		}
	}
	return base
}

// syncBuiltMaterialIDs numbers b's material IDs from 0 in order of first use and sets b.Materials to their count, as the renderer requires; a CAD file's scene numbers them from 1, which only its export reads.
func syncBuiltMaterialIDs(b *scenemodel.Built) {
	ids := map[uint32]uint32{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			id, ok := ids[p.MaterialID]
			if !ok {
				id = uint32(len(ids))
				ids[p.MaterialID] = id
			}
			p.MaterialID = id
		}
	}
	b.Materials = len(ids)
}

// renderProcTexPreview renders a deterministic studio shader-ball preview of res on shape to outPath.
func renderProcTexPreview(res *sceneproctex.ProcTexResult, name, shape string, w, h int, outPath string) (string, error) {
	stageYAML := buildMaterialStageYAML(shape, "")
	sc, ds, err := sceneclothedit1.LoadBytes("_kiln_proctex_preview.scene.yaml", []byte(stageYAML), scenecore2.LoadOptions{})
	if err != nil && sc == nil {
		return "", err
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return "", fmt.Errorf("material preview stage failed to build")
	}
	// Apply procedural PBR textures only to the specimen drawable (leave the plinth neutral).
	applyProcTexToSpecimen(sc.Built, res, name)
	defer scenecore8.ApplyStudioLighting(sc.Built)()
	aspect := float32(w) / float32(h)
	cam, ok := sc.Built.ActiveCamera(aspect)
	if !ok {
		return "", fmt.Errorf("material preview stage missing camera")
	}
	sess, serr := renderanime.NewSession(sc.Built, rendercore.Options{W: w, H: h, MSAA: 4})
	if serr != nil {
		return "", serr
	}
	defer sess.Close()
	img, _, ferr := sess.Frame(cam)
	if ferr != nil {
		return "", ferr
	}
	if err := writePNGFile(outPath, img); err != nil {
		return "", err
	}
	return renderanime.PixelHash(img), nil
}

func applyProcTexToSpecimen(b *scenemodel.Built, res *sceneproctex.ProcTexResult, name string) {
	if b == nil || res == nil {
		return
	}
	var specDrawables []*scenemodel.Drawable
	for _, d := range b.Drawables {
		if d != nil && d.Object == "specimen" {
			specDrawables = append(specDrawables, d)
		}
	}
	if len(specDrawables) == 0 {
		return
	}
	sub := &scenemodel.Built{Drawables: specDrawables}
	_ = sceneproctex.ApplyProcTexToBuilt(sub, res, name, true)
}

// paletteSrc is a YAML file whose written colours a palette holds.
type paletteSrc struct {
	path string
	raw  []byte
}

// texturePaletteFindings holds the colours srcs write and the colour flags give to the .hex palette at path, one palette-color error each.
func texturePaletteFindings(path string, srcs []paletteSrc, flags map[string]string) ([]diag.Diagnostic, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, usagef("palette: %v", err)
	}
	pal, err := scenepalette.ParsePalette(path, raw)
	if err != nil {
		return nil, usagef("palette: %v", err)
	}
	var ds []diag.Diagnostic
	for _, s := range srcs {
		ds = append(ds, scenepalette.LintPalette(s.path, s.raw, pal)...)
	}
	for _, name := range []string{"color", "wear-color", "grime-color"} {
		hex := flags[name]
		if hex == "" {
			continue
		}
		f, _ := sceneproctex.ParseHexColorRGB(hex)
		c := [3]uint8{uint8(math.Round(f[0] * 255)), uint8(math.Round(f[1] * 255)), uint8(math.Round(f[2] * 255))}
		if q, ok := pal.Nearest(c); !ok {
			ds = append(ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodePaletteColor, Stage: diag.StageLint, Field: "-" + name, Message: fmt.Sprintf("-%s %s is not in the palette %s", name, hex, path), Fix: fmt.Sprintf("use #%02x%02x%02x, the palette's nearest colour, or add the colour to the palette", q[0], q[1], q[2])})
		}
	}
	return ds, nil
}

type textureBake3DArgs struct {
	bake3DPath       string
	smartMaterialStr string
	presetStr        string
	stackPath        string
	inPath           string
	fromPath         string
	strip            string
	out              string
	name             string
	sizeStr          string
	tileSize         float64
	seed             int64
	scale            float64
	margin           int
	applyTo          string
	palettePath      string
	asJSON           bool
}

func runTextureBake3D(a *app, set map[string]bool, cfg textureBake3DArgs) error {
	if cfg.inPath != "" {
		return usagef("-bake-3d takes the model path as its flag value; omit positional model %q", cfg.inPath)
	}
	if cfg.fromPath != "" {
		return usagef("-from cannot be combined with -bake-3d")
	}
	if cfg.strip != "" {
		return usagef("-strip cannot be combined with -bake-3d")
	}
	if cfg.margin < 0 || cfg.margin > 64 {
		return usagef("-margin must be in 0..64, got %d", cfg.margin)
	}
	if math.IsNaN(cfg.scale) || math.IsInf(cfg.scale, 0) || cfg.scale <= 0 {
		return usagef("-scale must be positive, got %v", cfg.scale)
	}
	if math.IsNaN(cfg.tileSize) || math.IsInf(cfg.tileSize, 0) || cfg.tileSize < 0 {
		return usagef("-tile-size must be a non-negative number of metres, got %v", cfg.tileSize)
	}
	if cfg.applyTo != "" && strings.ToLower(filepath.Ext(cfg.applyTo)) != ".glb" {
		return usagef("-apply-to %q must end with .glb", cfg.applyTo)
	}

	bakeSize := 1024
	if set["size"] {
		w, h, err := sceneproctex.ParseTextureSize(cfg.sizeStr)
		if err != nil {
			return usagef("-%v", err)
		}
		if w != h {
			return usagef("-bake-3d requires a square -size, got %dx%d", w, h)
		}
		bakeSize = w
	}

	doc := textureResult{
		result:  result{Version: jsonVersion, Command: "texture", Diagnostics: []diag.Diagnostic{}},
		Bake3D:  cfg.bake3DPath,
		Texture: cfg.stackPath,
		Scale:   cfg.scale,
	}

	var opts sceneterraingen.Bake3DOptions
	opts.Size = bakeSize
	opts.Margin = cfg.margin
	opts.MarginSet = set["margin"]
	opts.Seed = cfg.seed
	opts.Scale = cfg.scale
	if cfg.tileSize > 0 {
		opts.TileSize = cfg.tileSize
	}

	var label string
	if cfg.smartMaterialStr != "" {
		if cfg.stackPath != "" {
			return usagef("-smart-material cannot be combined with %s", cfg.stackPath)
		}
		if set["preset"] {
			return usagef("-smart-material and -preset are mutually exclusive")
		}
		sm, err := sceneterraingen.ParseSmartMaterialPreset(cfg.smartMaterialStr)
		if err != nil {
			return usagef("%v", err)
		}
		opts.SmartMaterial = sm
		doc.SmartMaterial = string(sm)
		label = string(sm)
	} else if cfg.stackPath != "" {
		if set["preset"] {
			return usagef("-preset applies without a *.texture.yaml; drop -preset or %s", cfg.stackPath)
		}
		raw, err := os.ReadFile(cfg.stackPath)
		if err != nil {
			return err
		}
		st, ds := sceneassembly.ParseTexture(cfg.stackPath, raw)
		if len(ds) > 0 {
			doc.Diagnostics = ds
			return a.finish(cfg.asJSON, &doc, &doc.result)
		}
		if st.IsTrimSheet() {
			return usagef("-bake-3d does not support trim sheets (%s)", cfg.stackPath)
		}
		palPath := cfg.palettePath
		if palPath == "" && st.Palette != "" {
			palPath = st.Palette
			if !filepath.IsAbs(palPath) {
				palPath = filepath.Join(filepath.Dir(cfg.stackPath), filepath.FromSlash(st.Palette))
			}
		}
		if palPath != "" {
			pds, perr := texturePaletteFindings(palPath, []paletteSrc{{cfg.stackPath, raw}}, nil)
			if perr != nil {
				return perr
			}
			if len(pds) > 0 {
				doc.Diagnostics = pds
				return a.finish(cfg.asJSON, &doc, &doc.result)
			}
		}
		opts.Stack = st
		label = st.Name
		if label == "" {
			label = textureStem(cfg.stackPath)
		}
	} else {
		preset, err := sceneproctex.ParseProcTexPreset(cfg.presetStr)
		if err != nil {
			return usagef("%v", err)
		}
		opts.Preset = preset
		doc.Preset = string(preset)
		label = string(preset)
	}

	sc, ds, stem, lerr := loadBakeInput(cfg.bake3DPath)
	if lerr != nil && sc == nil {
		return lerr
	}
	doc.Diagnostics = ds
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		return a.finish(cfg.asJSON, &doc, &doc.result)
	}

	bres, err := sceneterraingen.Bake3DAtlas(sc.Built, opts)
	if err != nil {
		return err
	}

	matName := cfg.name
	if matName == "" {
		matName = sanitizeFilePart(stem + "_" + label)
	}
	outDir := cfg.out
	if outDir == "" {
		outDir = filepath.Join("out", sanitizeFilePart(label))
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}

	doc.MapFiles = map[string]string{}
	writeMap := func(key, fname string, img image.Image) error {
		p := filepath.Join(outDir, fname)
		if err := writePNGFile(p, img); err != nil {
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

	if cfg.applyTo != "" {
		if err := sceneproctex.ApplyProcTexToBuilt(sc.Built, bres.ProcTexResult, matName, false); err != nil {
			return err
		}
		outBytes, err := sceneexportglb.EncodeGLBFull(sc.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(cfg.applyTo), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(cfg.applyTo, outBytes); err != nil {
			return err
		}
		doc.File = cfg.applyTo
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

	if !cfg.asJSON {
		fmt.Fprintf(a.stdout, "%s (%s, %dx%d, uv %.1f%%, rough %.2f, metal %.2f)\n",
			doc.MaterialFile, label, bres.Width, bres.Height, bres.UVCoverage*100, bres.MeanRoughness, bres.MeanMetallic)
		if doc.File != "" {
			fmt.Fprintf(a.stdout, "%s (%d bytes)\n", doc.File, doc.Bytes)
		}
	}
	return a.finish(cfg.asJSON, &doc, &doc.result)
}
