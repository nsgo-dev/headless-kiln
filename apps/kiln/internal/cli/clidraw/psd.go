package clidraw

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/layersprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
)

var PsdCommand = &cliassemble2.Command{
	Name:    "psd",
	Args:    "<file.psd|file.ora>",
	Summary: "Import a layered Photoshop .psd or OpenRaster .ora file (Krita, GIMP) as trimmed sprites keeping their place on the canvas, packed into an atlas, with groups as parts or skins and a kiln rig2d skeleton of the parts",
	Define:  definePsd,
}

// PsdSprite is one sprite in the -json result: where its layer was on the canvas and where it is on the sheet.
type PsdSprite struct {
	layersprite.Sprite
	Frame mediasprite.SpriteRect `json:"frame"`
}

type PsdResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	// Format is psd or ora; Depth and ColorMode are a .psd file's.
	Format    string `json:"format"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Depth     int    `json:"depth,omitempty"`
	ColorMode string `json:"colorMode,omitempty"`
	Groups    string `json:"groups"`
	Hidden    string `json:"hidden"`
	Sheet     string `json:"sheet"`
	Atlas     string `json:"atlas"`
	// AtlasFormat is -atlas-format.
	AtlasFormat string `json:"atlasFormat"`
	SheetWidth  int    `json:"sheetWidth"`
	SheetHeight int    `json:"sheetHeight"`
	// Rig2d is the -rig2d skeleton file.
	Rig2d string `json:"rig2d,omitempty"`
	// Layers counts the layers and groups read.
	Layers   int                   `json:"layers"`
	Sprites  []PsdSprite           `json:"sprites"`
	Skipped  []layersprite.Skipped `json:"skipped,omitempty"`
	Warnings []string              `json:"warnings,omitempty"`
}

func definePsd(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out, atlasPath, format, rigPath string
		maxSize, pad, extrude           int
		pow2, asJSON                    bool
		lo                              = layersprite.DefaultOptions()
	)
	fs.StringVar(&out, "o", "", "sheet PNG `file` (default <file>.png)")
	fs.StringVar(&atlasPath, "atlas", "", "atlas metadata `file` (default -o with the extension -atlas-format writes)")
	fs.StringVar(&format, "atlas-format", mediasprite.SpriteAtlasFormatJSON, "atlas metadata `format`, as kiln texatlas writes it: "+strings.Join(mediasprite.SpriteAtlasFormats, ", "))
	lo.Define(fs, "")
	fs.StringVar(&rigPath, "rig2d", "", "also write a kiln rig2d skeleton `file` (.skeleton.yaml) of the parts in draw order, each on a bone from its centre, which kiln rig2d -in <file> -skeleton reads")
	fs.IntVar(&maxSize, "max-size", mediasprite.DefaultSpriteAtlasMaxSize, fmt.Sprintf("largest sheet side in `pixels` (%d-%d)", mediasprite.MinSpriteAtlasMaxSize, mediasprite.MaxSpriteAtlasMaxSize))
	fs.IntVar(&pad, "pad", mediasprite.DefaultSpriteAtlasPad, "transparent `pixels` between sprites on the sheet")
	fs.IntVar(&extrude, "extrude", mediasprite.DefaultSpriteAtlasExtrude, "`pixels` of each sprite's edge repeated around it")
	fs.BoolVar(&pow2, "pow2", true, "round the sheet's sides up to powers of two")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("psd takes one .psd or .ora file, got %d arguments", len(args))
		}
		in := args[0]
		if !layersprite.Supported(in) {
			return clicore.Usagef("psd reads .psd and .ora files, got %q", in)
		}
		if err := lo.Validate(); err != nil {
			return clicore.Usagef("%v", err)
		}
		fmtName, err := mediasprite.ParseSpriteAtlasFormat(format)
		if err != nil {
			return clicore.Usagef("-atlas-format: %v", err)
		}
		if maxSize < mediasprite.MinSpriteAtlasMaxSize || maxSize > mediasprite.MaxSpriteAtlasMaxSize {
			return clicore.Usagef("-max-size must be between %d and %d, got %d", mediasprite.MinSpriteAtlasMaxSize, mediasprite.MaxSpriteAtlasMaxSize, maxSize)
		}
		if pad < 0 || extrude < 0 {
			return clicore.Usagef("-pad and -extrude must be >= 0, got %d and %d", pad, extrude)
		}
		stem := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
		if out == "" {
			out = strings.TrimSuffix(in, filepath.Ext(in)) + ".png"
		}
		for _, p := range []string{out, atlasPath, rigPath} {
			if p != "" && filepath.Clean(p) == filepath.Clean(in) {
				return clicore.Usagef("%s would overwrite the input; name another output", p)
			}
		}
		doc, err := layersprite.ReadFile(in)
		if err != nil {
			return err
		}
		lo.Name = stem
		res, err := layersprite.Map(doc, lo)
		if err != nil {
			return fmt.Errorf("%s: %w", in, err)
		}

		// The sprites are trimmed already; pack them as they are and record their place on the canvas, which keeps only their own pixels in memory.
		inputs := make([]mediasprite.SpriteAtlasInput, len(res.Sprites))
		for i, s := range res.Sprites {
			inputs[i] = mediasprite.SpriteAtlasInput{Name: s.Name, Image: s.Image}
		}
		opts := mediasprite.DefaultSpriteAtlasOptions()
		opts.MaxSize, opts.Pad, opts.Extrude, opts.Pow2, opts.Trim = maxSize, pad, extrude, pow2, false
		page, err := mediasprite.PackSpriteAtlas(inputs, opts)
		if err != nil {
			return err
		}
		placeOnCanvas(page, res)

		if atlasPath == "" {
			_, ext, err := mediasprite.EncodeSpriteAtlasMetadata(page, fmtName, filepath.Base(out))
			if err != nil {
				return err
			}
			atlasPath = strings.TrimSuffix(out, filepath.Ext(out)) + ext
		}
		meta, _, err := mediasprite.EncodeSpriteAtlasMetadata(page, fmtName, atlasRelPath(atlasPath, out))
		if err != nil {
			return err
		}
		for _, p := range []string{out, atlasPath} {
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
		}
		if err := mediaexr.WritePNG(out, page.Image); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(atlasPath, meta); err != nil {
			return err
		}
		docOut := PsdResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "psd"}, Input: in, Format: doc.Format, Width: doc.Width, Height: doc.Height, Depth: doc.Depth, ColorMode: doc.ColorMode, Groups: lo.Groups, Hidden: lo.Hidden, Sheet: out, Atlas: atlasPath, AtlasFormat: fmtName, SheetWidth: page.Width, SheetHeight: page.Height, Layers: res.Layers, Skipped: res.Skipped, Warnings: res.Warnings}
		frames := map[string]mediasprite.SpriteRect{}
		for _, e := range page.Entries {
			frames[e.Name] = e.Frame
		}
		for _, s := range res.Sprites {
			docOut.Sprites = append(docOut.Sprites, PsdSprite{Sprite: s, Frame: frames[s.Name]})
		}
		if rigPath != "" {
			data, err := res.Skeleton().Marshal()
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(rigPath), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(rigPath, data); err != nil {
				return err
			}
			docOut.Rig2d = rigPath
		}
		return a.FinishReport(asJSON, &docOut, &docOut.JSONResult, func(w io.Writer) {
			for _, warn := range docOut.Warnings {
				fmt.Fprintf(a.Stderr, "kiln psd: warning: %s\n", warn)
			}
			fmt.Fprintf(w, "%d sprites from %d layers of %dx%d (%s), %d skipped, on a %dx%d sheet\n  %s\n  %s\n", len(docOut.Sprites), docOut.Layers, doc.Width, doc.Height, doc.Format, len(docOut.Skipped), page.Width, page.Height, out, atlasPath)
			for _, s := range docOut.Skipped {
				fmt.Fprintf(w, "  skipped %s (%s)\n", s.Layer, s.Reason)
			}
			if docOut.Rig2d != "" {
				fmt.Fprintf(w, "  %s\n", docOut.Rig2d)
			}
		})
	}
}

// placeOnCanvas records each packed entry's place in the document, as trimming a canvas-sized sprite would have: its rectangle within the canvas and the canvas as its source size.
func placeOnCanvas(page *mediasprite.SpriteAtlasResult, res *layersprite.Result) {
	byName := map[string]layersprite.Sprite{}
	for _, s := range res.Sprites {
		byName[s.Name] = s
	}
	source := 0
	for i := range page.Entries {
		e := &page.Entries[i]
		s := byName[e.Name]
		e.SpriteSourceSize = mediasprite.SpriteRect{X: s.X, Y: s.Y, W: s.W, H: s.H}
		e.SourceSize = mediasprite.SpriteSize{W: res.Width, H: res.Height}
		e.Trimmed = s.W != res.Width || s.H != res.Height
		source += res.Width * res.Height
	}
	page.Trimmed = true
	page.SourceArea = source
	if source > 0 {
		page.TrimSavedPct = math.Round((1-float64(page.PackedArea)/float64(source))*10000) / 100
	}
}
