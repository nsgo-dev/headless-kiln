package clitintmask

import (
	"flag"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/layersprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

// texatlasCommand packs 2D sprites, icons and VFX frames into a MaxRects texture atlas.
var TexatlasCommand = &cliassemble2.Command{
	Name:    "texatlas",
	Args:    "<dir|png|psd|ora...>",
	Summary: "Pack 2D sprites, icons and VFX frames into a MaxRects or polygon texture atlas with multi-engine metadata",
	Define:  defineTexAtlas,
}

type TexatlasResult struct {
	clicore.JSONResult
	Name         string                         `json:"name"`
	Format       string                         `json:"format"`
	OutDir       string                         `json:"outDir"`
	Image        string                         `json:"image"`
	MetaFile     string                         `json:"metaFile"`
	Width        int                            `json:"width"`
	Height       int                            `json:"height"`
	Count        int                            `json:"count"`
	Efficiency   float64                        `json:"efficiency"`
	TrimSavedPct float64                        `json:"trimSavedPct"`
	Trimmed      bool                           `json:"trimmed"`
	Pow2         bool                           `json:"pow2"`
	Pad          int                            `json:"pad"`
	Extrude      int                            `json:"extrude"`
	Sprites      []mediasprite.SpriteAtlasEntry `json:"sprites"`
	// Rotated and Aliases count the first scale's sprites stored turned and stored once for another name.
	Rotated int `json:"rotated,omitempty"`
	Aliases int `json:"aliases,omitempty"`
	// Packing, PolygonArea and RectArea say, with -polygon, which packer the first scale kept and the sheet area in pixels each reached over its pages.
	Packing     string `json:"packing,omitempty"`
	PolygonArea int    `json:"polygonArea,omitempty"`
	RectArea    int    `json:"rectArea,omitempty"`
	// Pages lists every page of every scale when -multipack or -scales is given; the fields above describe the first.
	Pages []texatlasPage `json:"pages,omitempty"`
	// Warnings are what reading .psd and .ora inputs read past or could not apply, naming the file and layer.
	Warnings []string `json:"warnings,omitempty"`
}

type texatlasPage struct {
	Scale      float64                        `json:"scale,omitempty"`
	Page       int                            `json:"page"`
	Image      string                         `json:"image"`
	MetaFile   string                         `json:"metaFile"`
	Width      int                            `json:"width"`
	Height     int                            `json:"height"`
	Count      int                            `json:"count"`
	Efficiency float64                        `json:"efficiency"`
	Packing    string                         `json:"packing,omitempty"`
	Sprites    []mediasprite.SpriteAtlasEntry `json:"sprites"`
}

func defineTexAtlas(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		outDir    string
		name      string
		maxSize   int
		pad       int
		extrude   int
		trim      bool
		pow2      bool
		format    string
		rotate    bool
		multipack bool
		alias     bool
		scales    string
		polygon   bool
		polyVerts int
		threshold float64
		dilateArg string
		asJSON    bool
		lo        = layersprite.DefaultOptions()
	)

	fs.StringVar(&outDir, "out-dir", "", "output `directory` for the packed atlas PNG and metadata file (required)")
	fs.StringVar(&name, "name", "atlas", "base `name` for output files (<name>.png and <name>.json, .tres, .atlas, .xml or .plist)")
	fs.IntVar(&maxSize, "max-size", mediasprite.DefaultSpriteAtlasMaxSize,
		fmt.Sprintf("maximum atlas width and height in `pixels` (%d-%d)", mediasprite.MinSpriteAtlasMaxSize, mediasprite.MaxSpriteAtlasMaxSize))
	fs.IntVar(&pad, "pad", mediasprite.DefaultSpriteAtlasPad, "transparent padding gutter in `pixels` between packed sprites (>= 0)")
	fs.IntVar(&extrude, "extrude", mediasprite.DefaultSpriteAtlasExtrude, "outer edge bleed extrusion in `pixels` around each sprite (>= 0)")
	fs.BoolVar(&trim, "trim", true, "auto-trim transparent alpha borders while preserving original pivot offsets")
	fs.BoolVar(&pow2, "pow2", true, "round atlas width and height up to minimal power of two")
	fs.StringVar(&format, "atlas-format", mediasprite.SpriteAtlasFormatJSON, "metadata `format`: json, phaser, godot, unity, libgdx, spine, starling, cocos2d or nsgo (the JSON NSGo Game's sprite.LoadAtlas loads, one file per -multipack page)")
	fs.BoolVar(&rotate, "rotate", false, "let MaxRects turn sprites 90 degrees where they pack tighter, in the direction -atlas-format's engine reads (not godot, unity or nsgo)")
	fs.BoolVar(&multipack, "multipack", false, "start a new page <name>-<n> whenever sprites no longer fit -max-size, instead of failing; libgdx, spine and godot list every page in one file")
	fs.BoolVar(&alias, "alias", false, "store pixel-identical sprites once, every name pointing at the shared rectangle")
	fs.StringVar(&scales, "scales", "", "comma-separated `scales`, such as 1,0.5: pack each scale of the sprites as its own variant, 1 as <name> and others as <name>@<scale>x")
	fs.BoolVar(&polygon, "polygon", false, "pack sprites by their outline polygons, which may interlock where their rectangles would overlap, and write each sprite's mesh; keeps the rectangle packing when that is no larger (json, phaser, unity or cocos2d)")
	fs.IntVar(&polyVerts, "polygon-verts", mediasprite.DefaultSpritePolygonVerts, fmt.Sprintf("-polygon: most outline `vertices` per sprite (%d-%d); a larger budget keeps more of a concave outline", mediasprite.MinSpritePolygonVerts, mediasprite.MaxSpritePolygonVerts))
	fs.Float64Var(&threshold, "threshold", mediasprite.DefaultCardfitThreshold, "-polygon: alpha `fraction` (0-1) a pixel must exceed for the outline to keep it, as kiln cardfit counts it")
	fs.StringVar(&dilateArg, "dilate", "1px", fmt.Sprintf("-polygon: grow the opaque area by this many `pixels` (0-%d, rounded up to whole pixels) before fitting the outline, as kiln cardfit does", mediasprite.MaxCardfitDilate))
	lo.Define(fs, ".psd/.ora inputs: ")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) == 0 {
			return clicore.Usagef("texatlas needs at least one input directory, .png, .psd or .ora file")
		}
		if strings.TrimSpace(outDir) == "" {
			return clicore.Usagef("texatlas needs -out-dir <dir>")
		}
		cleanName := strings.TrimSpace(name)
		if cleanName == "" || strings.ContainsAny(cleanName, `/\`) {
			return clicore.Usagef("-name must be a non-empty base file name without path separators, got %q", name)
		}
		if maxSize < mediasprite.MinSpriteAtlasMaxSize || maxSize > mediasprite.MaxSpriteAtlasMaxSize {
			return clicore.Usagef("-max-size must be between %d and %d, got %d", mediasprite.MinSpriteAtlasMaxSize, mediasprite.MaxSpriteAtlasMaxSize, maxSize)
		}
		if pad < 0 {
			return clicore.Usagef("-pad must be >= 0, got %d", pad)
		}
		if extrude < 0 {
			return clicore.Usagef("-extrude must be >= 0, got %d", extrude)
		}
		fmtName, err := mediasprite.ParseSpriteAtlasFormat(format)
		if err != nil {
			return clicore.Usagef("-atlas-format: %v", err)
		}
		opts := mediasprite.SpriteAtlasOptions{
			MaxSize: maxSize,
			Pad:     pad,
			Extrude: extrude,
			Trim:    trim,
			Pow2:    pow2,
			Alias:   alias,
		}
		if rotate {
			if opts.Rotate, err = mediasprite.SpriteAtlasFormatRotation(fmtName); err != nil {
				return clicore.Usagef("-rotate: %v", err)
			}
		}
		if polygon {
			if !mediasprite.SpriteAtlasFormatMeshes(fmtName) {
				return clicore.Usagef("-polygon: atlas format %q has no sprite meshes; use json, phaser, unity or cocos2d", fmtName)
			}
			if polyVerts < mediasprite.MinSpritePolygonVerts || polyVerts > mediasprite.MaxSpritePolygonVerts {
				return clicore.Usagef("-polygon-verts must be from %d to %d, got %d", mediasprite.MinSpritePolygonVerts, mediasprite.MaxSpritePolygonVerts, polyVerts)
			}
			if math.IsNaN(threshold) || threshold < 0 || threshold >= 1 {
				return clicore.Usagef("-threshold must be at least 0 and below 1, got %g", threshold)
			}
			d, derr := mediasprite.ParseCardfitDilate(dilateArg)
			if derr != nil {
				return clicore.Usagef("-dilate: %v", derr)
			}
			opts.Polygon, opts.PolygonVerts, opts.PolygonThreshold, opts.PolygonDilate = true, polyVerts, threshold, int(math.Ceil(d))
		}
		// A scale of 0 is the single unscaled atlas without an @<scale>x suffix.
		variants := []float64{0}
		if strings.TrimSpace(scales) != "" {
			if variants, err = parseTexAtlasScales(scales); err != nil {
				return clicore.Usagef("-scales: %v", err)
			}
		}

		if err := lo.Validate(); err != nil {
			return clicore.Usagef("%v", err)
		}
		paths, err := collectSpritePNGPaths(args)
		if err != nil {
			return err
		}
		if len(paths) == 0 {
			return fmt.Errorf("no .png sprite files found in inputs")
		}

		inputs := make([]mediasprite.SpriteAtlasInput, 0, len(paths))
		var warnings []string
		for _, p := range paths {
			base := filepath.Base(p)
			stem := strings.TrimSuffix(base, filepath.Ext(base))
			if layersprite.Supported(p) {
				// Each sprite is packed from its whole canvas, so trimming keeps its place in the document.
				doc, err := layersprite.ReadFile(p)
				if err != nil {
					return err
				}
				lo.Name = stem
				res, err := layersprite.Map(doc, lo)
				if err != nil {
					return fmt.Errorf("%s: %w", p, err)
				}
				for _, w := range res.Warnings {
					warnings = append(warnings, p+": "+w)
				}
				for _, s := range res.Sprites {
					inputs = append(inputs, mediasprite.SpriteAtlasInput{Name: stem + "/" + s.Name, Image: res.Canvas(s)})
				}
				continue
			}
			img, derr := decodePNGSprite(p)
			if derr != nil {
				return derr
			}
			inputs = append(inputs, mediasprite.SpriteAtlasInput{
				Name:  stem,
				Image: img,
			})
		}

		type variant struct {
			scale  float64
			suffix string
			pages  []*mediasprite.SpriteAtlasResult
		}
		packed := make([]variant, 0, len(variants))
		for _, s := range variants {
			v := variant{scale: s}
			ins := inputs
			if s != 0 {
				// Scale 1 keeps the plain name: NSGo Game's assets.WithAtlasScale finds <name>@<scale>x variants only beside an atlas whose name carries no scale, and TexturePacker and Phaser name the base resolution the same way.
				if s != 1 {
					v.suffix = "@" + strconv.FormatFloat(s, 'f', -1, 64) + "x"
					ins = make([]mediasprite.SpriteAtlasInput, len(inputs))
					for i, in := range inputs {
						ins[i] = mediasprite.SpriteAtlasInput{Name: in.Name, Image: mediasprite.ScaleSpriteImage(in.Image, s)}
					}
				}
			}
			if multipack {
				v.pages, err = mediasprite.PackSpriteAtlasPages(ins, opts)
			} else {
				var res *mediasprite.SpriteAtlasResult
				res, err = mediasprite.PackSpriteAtlas(ins, opts)
				v.pages = []*mediasprite.SpriteAtlasResult{res}
			}
			if err != nil {
				if s != 0 {
					return fmt.Errorf("scale %g: %w", s, err)
				}
				return err
			}
			for _, p := range v.pages {
				p.Scale = s
			}
			packed = append(packed, v)
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", outDir, err)
		}

		var pages []texatlasPage
		for _, v := range packed {
			bases := make([]string, len(v.pages))
			for i := range v.pages {
				bases[i] = cleanName + v.suffix
				if multipack {
					bases[i] = fmt.Sprintf("%s-%d%s", cleanName, i, v.suffix)
				}
			}
			imageFiles := make([]string, len(v.pages))
			for i, p := range v.pages {
				imageFiles[i] = bases[i] + ".png"
				if err := mediaexr.WritePNG(filepath.Join(outDir, imageFiles[i]), p.Image); err != nil {
					return err
				}
			}
			metaPaths := make([]string, len(v.pages))
			if multipack && mediasprite.SpriteAtlasFormatMultiPage(fmtName) {
				metaBytes, metaExt, err := mediasprite.EncodeSpriteAtlasPages(v.pages, fmtName, imageFiles)
				if err != nil {
					return err
				}
				metaPath := filepath.Join(outDir, cleanName+v.suffix+metaExt)
				if err := mediaexr.WriteFile(metaPath, metaBytes); err != nil {
					return err
				}
				for i := range metaPaths {
					metaPaths[i] = metaPath
				}
			} else {
				for i, p := range v.pages {
					metaBytes, metaExt, err := mediasprite.EncodeSpriteAtlasMetadata(p, fmtName, imageFiles[i])
					if err != nil {
						return err
					}
					metaPaths[i] = filepath.Join(outDir, bases[i]+metaExt)
					if err := mediaexr.WriteFile(metaPaths[i], metaBytes); err != nil {
						return err
					}
				}
			}
			for i, p := range v.pages {
				pages = append(pages, texatlasPage{
					Scale:      v.scale,
					Page:       i,
					Image:      filepath.Join(outDir, imageFiles[i]),
					MetaFile:   metaPaths[i],
					Width:      p.Width,
					Height:     p.Height,
					Count:      len(p.Entries),
					Efficiency: p.Efficiency,
					Packing:    p.Packing,
					Sprites:    p.Entries,
				})
			}
		}

		res := packed[0].pages[0]
		doc := TexatlasResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "texatlas",
				Diagnostics: []diag.Diagnostic{},
			},
			Name:         cleanName,
			Format:       fmtName,
			OutDir:       outDir,
			Image:        pages[0].Image,
			MetaFile:     pages[0].MetaFile,
			Width:        res.Width,
			Height:       res.Height,
			Count:        len(inputs),
			Efficiency:   res.Efficiency,
			TrimSavedPct: res.TrimSavedPct,
			Trimmed:      res.Trimmed,
			Pow2:         res.Pow2,
			Pad:          res.Pad,
			Extrude:      res.Extrude,
			Sprites:      res.Entries,
			Packing:      res.Packing,
			PolygonArea:  res.PolygonArea,
			RectArea:     res.RectArea,
			Warnings:     warnings,
		}
		for _, p := range packed[0].pages {
			doc.Aliases += p.Aliases
			for _, e := range p.Entries {
				if e.Rotated {
					doc.Rotated++
				}
			}
		}
		if multipack || len(packed) > 1 || packed[0].scale != 0 {
			doc.Pages = pages
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			for _, warn := range doc.Warnings {
				fmt.Fprintf(a.Stderr, "kiln texatlas: warning: %s\n", warn)
			}
			switch {
			case doc.Packing == mediasprite.SpritePackingPolygon:
				fmt.Fprintf(w, "polygon packing: %d px of sheet against %d px for rectangles\n", doc.PolygonArea, doc.RectArea)
			case doc.Packing == mediasprite.SpritePackingRect && doc.PolygonArea == 0:
				fmt.Fprintf(w, "note: the sprite outlines did not fit -max-size; kept the rectangle packing (%d px), with meshes\n", doc.RectArea)
			case doc.Packing == mediasprite.SpritePackingRect:
				fmt.Fprintf(w, "note: polygon packing (%d px of sheet) was no smaller than rectangles (%d px); kept the rectangle packing, with meshes\n", doc.PolygonArea, doc.RectArea)
			}
			if doc.Pages == nil {
				fmt.Fprintf(w, "packed %d sprites into %dx%d atlas (%.1f%% efficiency, format=%s) -> %s, %s\n",
					len(res.Entries), res.Width, res.Height, res.Efficiency, fmtName, doc.Image, doc.MetaFile)
				return
			}
			fmt.Fprintf(w, "packed %d sprites into %d page(s) at %d scale(s) (format=%s):\n", len(inputs), len(pages), len(packed), fmtName)
			for _, p := range pages {
				fmt.Fprintf(w, "  %dx%d, %d sprites, %.1f%% efficiency -> %s, %s\n", p.Width, p.Height, p.Count, p.Efficiency, p.Image, p.MetaFile)
			}
		})
	}
}

// parseTexAtlasScales reads -scales: distinct scales above 0 and at most 8.
func parseTexAtlasScales(raw string) ([]float64, error) {
	var out []float64
	for part := range strings.SplitSeq(raw, ",") {
		s, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || s <= 0 || s > 8 || math.IsNaN(s) {
			return nil, fmt.Errorf("want scales above 0 and at most 8, got %q", strings.TrimSpace(part))
		}
		if slices.Contains(out, s) {
			return nil, fmt.Errorf("scale %g is listed twice", s)
		}
		out = append(out, s)
	}
	return out, nil
}

func collectSpritePNGPaths(args []string) ([]string, error) {
	var paths []string
	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil {
			return nil, fmt.Errorf("stat %s: %w", arg, err)
		}
		if info.IsDir() {
			entries, err := os.ReadDir(arg)
			if err != nil {
				return nil, fmt.Errorf("read directory %s: %w", arg, err)
			}
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				if strings.EqualFold(filepath.Ext(e.Name()), ".png") {
					paths = append(paths, filepath.Join(arg, e.Name()))
				}
			}
			continue
		}
		if !strings.EqualFold(filepath.Ext(arg), ".png") && !layersprite.Supported(arg) {
			return nil, clicore.Usagef("input file must be a .png image or a .psd or .ora document, got %q", arg)
		}
		paths = append(paths, arg)
	}
	slices.Sort(paths)
	return paths, nil
}

func decodePNGSprite(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	return img, nil
}
