package cli

import (
	"flag"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
)

// texatlasCommand packs 2D sprites, icons and VFX frames into a MaxRects texture atlas.
var texatlasCommand = &command{
	name:    "texatlas",
	args:    "<dir-or-png...>",
	summary: "Pack 2D sprites, icons and VFX frames into a MaxRects texture atlas with multi-engine metadata",
	define:  defineTexAtlas,
}

type texatlasResult struct {
	result
	Name         string                   `json:"name"`
	Format       string                   `json:"format"`
	OutDir       string                   `json:"outDir"`
	Image        string                   `json:"image"`
	MetaFile     string                   `json:"metaFile"`
	Width        int                      `json:"width"`
	Height       int                      `json:"height"`
	Count        int                      `json:"count"`
	Efficiency   float64                  `json:"efficiency"`
	TrimSavedPct float64                  `json:"trimSavedPct"`
	Trimmed      bool                     `json:"trimmed"`
	Pow2         bool                     `json:"pow2"`
	Pad          int                      `json:"pad"`
	Extrude      int                      `json:"extrude"`
	Sprites      []media.SpriteAtlasEntry `json:"sprites"`
}

func defineTexAtlas(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		outDir  string
		name    string
		maxSize int
		pad     int
		extrude int
		trim    bool
		pow2    bool
		format  string
		asJSON  bool
	)

	fs.StringVar(&outDir, "out-dir", "", "output `directory` for the packed atlas PNG and metadata file (required)")
	fs.StringVar(&name, "name", "atlas", "base `name` for output files (<name>.png and <name>.json or <name>.tres)")
	fs.IntVar(&maxSize, "max-size", media.DefaultSpriteAtlasMaxSize,
		fmt.Sprintf("maximum atlas width and height in `pixels` (%d-%d)", media.MinSpriteAtlasMaxSize, media.MaxSpriteAtlasMaxSize))
	fs.IntVar(&pad, "pad", media.DefaultSpriteAtlasPad, "transparent padding gutter in `pixels` between packed sprites (>= 0)")
	fs.IntVar(&extrude, "extrude", media.DefaultSpriteAtlasExtrude, "outer edge bleed extrusion in `pixels` around each sprite (>= 0)")
	fs.BoolVar(&trim, "trim", true, "auto-trim transparent alpha borders while preserving original pivot offsets")
	fs.BoolVar(&pow2, "pow2", true, "round atlas width and height up to minimal power of two")
	fs.StringVar(&format, "format", media.SpriteAtlasFormatJSON, "metadata `format`: json, phaser, godot or unity")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) == 0 {
			return usagef("texatlas needs at least one input directory or .png file")
		}
		if strings.TrimSpace(outDir) == "" {
			return usagef("texatlas needs -out-dir <dir>")
		}
		cleanName := strings.TrimSpace(name)
		if cleanName == "" || strings.ContainsAny(cleanName, `/\`) {
			return usagef("-name must be a non-empty base file name without path separators, got %q", name)
		}
		if maxSize < media.MinSpriteAtlasMaxSize || maxSize > media.MaxSpriteAtlasMaxSize {
			return usagef("-max-size must be between %d and %d, got %d", media.MinSpriteAtlasMaxSize, media.MaxSpriteAtlasMaxSize, maxSize)
		}
		if pad < 0 {
			return usagef("-pad must be >= 0, got %d", pad)
		}
		if extrude < 0 {
			return usagef("-extrude must be >= 0, got %d", extrude)
		}
		fmtName, err := media.ParseSpriteAtlasFormat(format)
		if err != nil {
			return usagef("-format: %v", err)
		}

		paths, err := collectSpritePNGPaths(args)
		if err != nil {
			return err
		}
		if len(paths) == 0 {
			return fmt.Errorf("no .png sprite files found in inputs")
		}

		inputs := make([]media.SpriteAtlasInput, 0, len(paths))
		for _, p := range paths {
			img, derr := decodePNGSprite(p)
			if derr != nil {
				return derr
			}
			base := filepath.Base(p)
			stem := strings.TrimSuffix(base, filepath.Ext(base))
			inputs = append(inputs, media.SpriteAtlasInput{
				Name:  stem,
				Image: img,
			})
		}

		res, err := media.PackSpriteAtlas(inputs, media.SpriteAtlasOptions{
			MaxSize: maxSize,
			Pad:     pad,
			Extrude: extrude,
			Trim:    trim,
			Pow2:    pow2,
		})
		if err != nil {
			return err
		}

		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", outDir, err)
		}

		imageBase := cleanName + ".png"
		imagePath := filepath.Join(outDir, imageBase)
		if err := media.WritePNG(imagePath, res.Image); err != nil {
			return err
		}

		metaBytes, metaExt, err := media.EncodeSpriteAtlasMetadata(res, fmtName, imageBase)
		if err != nil {
			return err
		}
		metaPath := filepath.Join(outDir, cleanName+metaExt)
		if err := media.WriteFile(metaPath, metaBytes); err != nil {
			return err
		}

		doc := texatlasResult{
			result: result{
				Version:     jsonVersion,
				Command:     "texatlas",
				Diagnostics: []diag.Diagnostic{},
			},
			Name:         cleanName,
			Format:       fmtName,
			OutDir:       outDir,
			Image:        imagePath,
			MetaFile:     metaPath,
			Width:        res.Width,
			Height:       res.Height,
			Count:        len(res.Entries),
			Efficiency:   res.Efficiency,
			TrimSavedPct: res.TrimSavedPct,
			Trimmed:      res.Trimmed,
			Pow2:         res.Pow2,
			Pad:          res.Pad,
			Extrude:      res.Extrude,
			Sprites:      res.Entries,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "packed %d sprites into %dx%d atlas (%.1f%% efficiency, format=%s) -> %s, %s\n",
				len(res.Entries), res.Width, res.Height, res.Efficiency, fmtName, imagePath, metaPath)
		})
	}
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
		if !strings.EqualFold(filepath.Ext(arg), ".png") {
			return nil, usagef("input file must be a .png image, got %q", arg)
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
