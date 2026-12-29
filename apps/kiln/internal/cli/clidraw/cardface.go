package clidraw

import (
	"flag"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/cards/deck"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/cardface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// CardfaceCommand draws card faces from an NSGo Game card set.
var CardfaceCommand = &cliassemble2.Command{
	Name:    "cardface",
	Args:    "<cards.yaml>",
	Summary: "Draw a card game's faces from its NSGo Game card set (kiln spec cardset) through a *.cardface.yaml layout (kiln spec cardface): a frame coloured by a field, art from images or rendered models, a title, cost and stat badges and rules text that wraps and shrinks to fit, and a card back, as PNGs named by card id, with an optional packed atlas and print sheets with bleed and crop marks",
	Define:  defineCardface,
}

// CardfaceResult is kiln cardface's -json document.
type CardfaceResult struct {
	clicore.JSONResult
	Deck      string                `json:"deck"`
	Layout    string                `json:"layout"` // "builtin" without -layout
	Locale    string                `json:"locale,omitempty"`
	OutDir    string                `json:"outDir,omitempty"`
	Cards     []cardface.CardReport `json:"cards,omitempty"`
	Back      string                `json:"back,omitempty"`
	Atlas     string                `json:"atlas,omitempty"`
	AtlasData string                `json:"atlasData,omitempty"`
	Print     *CardfacePrint        `json:"print,omitempty"`
	clicore.DeviceDoc
	GOARCH string `json:"goarch"`
}

// CardfacePrint describes the print sheets kiln cardface -print wrote.
type CardfacePrint struct {
	Paper   string   `json:"paper"`
	DPI     float64  `json:"dpi"`
	BleedMM float64  `json:"bleedMM"`
	Columns int      `json:"columns"`
	Rows    int      `json:"rows"`
	CardPx  [2]int   `json:"cardPx"`
	BleedPx int      `json:"bleedPx"`
	Faces   []string `json:"faces"`
	Backs   []string `json:"backs,omitempty"`
}

func defineCardface(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		layoutPath, outDir, only, locale, atlasFormat, bleedStr, paper, device string
		tables                                                                 clicore.MultiFlag
		atlas, printSheets, spec, jsonOut                                      bool
		atlasMax                                                               int
		dpi                                                                    float64
	)
	fs.StringVar(&layoutPath, "layout", "", "card layout `file` (*.cardface.yaml; default the built-in layout, see -spec)")
	fs.StringVar(&outDir, "o", "", "output `directory` for <id>.png per card and back.png (default out/<deck>-cards)")
	fs.StringVar(&only, "cards", "", "comma-separated card `ids` to draw (default every card)")
	fs.Var(&tables, "strings", "string table `file` (.csv, .po, .xlf) translating card names, after the layout's; repeatable")
	fs.StringVar(&locale, "locale", "", "`locale` of the string tables (default the layout's, else the tables' first)")
	fs.BoolVar(&atlas, "atlas", false, "also pack every face and the back into atlas.png with metadata naming each card id's rectangle")
	fs.StringVar(&atlasFormat, "atlas-format", mediasprite.SpriteAtlasFormatJSON, "atlas metadata `format`: "+strings.Join(mediasprite.SpriteAtlasFormats, ", "))
	fs.IntVar(&atlasMax, "atlas-max-size", 4096, "largest atlas width and height in `pixels`")
	fs.BoolVar(&printSheets, "print", false, "also write print-<n>.png pages of faces with bleed and crop marks, and print-back-<n>.png pages mirrored for long-edge duplex")
	fs.Float64Var(&dpi, "dpi", cardface.DefaultDPI, "print sheet `resolution`, recorded in each PNG")
	fs.StringVar(&bleedStr, "bleed", "3mm", "print bleed `length` beyond the trim, mm, cm, in or pt")
	fs.StringVar(&paper, "paper", cardface.DefaultPaper, "print `paper`: "+strings.Join(cardface.PaperNames(), ", "))
	clicore.AddAssetDeviceFlag(fs, &device)
	fs.BoolVar(&spec, "spec", false, "print the *.cardface.yaml language reference and exit")
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if spec {
			f, err := cardface.Format()
			if err != nil {
				return err
			}
			_, err = io.WriteString(a.Stdout, formspec.Spec(f))
			return err
		}
		if len(args) != 1 {
			return clicore.Usagef("cardface takes one NSGo Game card set <cards.yaml>, got %d arguments", len(args))
		}
		parsedDevice, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}
		bleedMM, err := cardface.ParseMM(bleedStr)
		if err != nil {
			return clicore.Usagef("-bleed: %v", err)
		}
		if atlasFormat, err = mediasprite.ParseSpriteAtlasFormat(atlasFormat); err != nil {
			return clicore.Usagef("-atlas-format: %v", err)
		}
		if atlasMax < 64 || atlasMax > 16384 {
			return clicore.Usagef("-atlas-max-size must be from 64 to 16384, got %d", atlasMax)
		}
		if err := clikit.CheckValue("paper", paper, cardface.PaperNames()...); err != nil {
			return err
		}
		paper = strings.ToLower(strings.TrimSpace(paper))
		deckPath := args[0]
		doc := CardfaceResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "cardface", Diagnostics: []diag.Diagnostic{}},
			Deck:       deckPath,
			Layout:     "builtin",
			GOARCH:     runtime.GOARCH,
		}
		var pinned *clicore.Common
		finish := func() error {
			diag.Sort(doc.Diagnostics)
			if pinned != nil && pinned.Pinned != nil {
				doc.DeviceDoc = clicore.DeviceDocOf(*pinned.Pinned)
			}
			return a.Finish(jsonOut, &doc, &doc.JSONResult)
		}

		deckData, err := os.ReadFile(deckPath)
		if err != nil {
			return err
		}
		set, err := deck.ParseCardSet(deckData)
		if err != nil {
			d, ok := diag.FromLoadErr(err, diag.StageParse)
			if !ok {
				return err
			}
			d.File = deckPath
			if strings.Contains(d.Message, "unknown field") {
				if d.Fix, err = cardface.CardSetKeysFix(); err != nil {
					return err
				}
			}
			doc.Diagnostics = append(doc.Diagnostics, d)
			return finish()
		}
		opts := cardface.Options{Deck: set, DeckFile: deckPath, DeckData: deckData, Strings: tables, Locale: locale}
		if layoutPath == "" {
			opts.Layout, opts.LayoutData = cardface.DefaultLayout()
			opts.BaseDir = filepath.Dir(deckPath)
		} else {
			doc.Layout = layoutPath
			data, err := os.ReadFile(layoutPath)
			if err != nil {
				return err
			}
			l, err := cardface.ParseLayout(layoutPath, data)
			if err != nil {
				d, ok := diag.FromLoadErr(err, diag.StageParse)
				if !ok {
					return err
				}
				doc.Diagnostics = append(doc.Diagnostics, d)
				return finish()
			}
			opts.Layout, opts.LayoutFile, opts.LayoutData, opts.BaseDir = l, layoutPath, data, filepath.Dir(layoutPath)
		}
		for id := range strings.SplitSeq(only, ",") {
			if id = strings.TrimSpace(id); id != "" {
				opts.Only = append(opts.Only, id)
			}
		}
		opts.Art = func(path string, w, h int) (image.Image, []diag.Diagnostic, error) {
			switch strings.ToLower(filepath.Ext(path)) {
			case ".png", ".jpg", ".jpeg":
				return cardface.LoadImage(path, w, h)
			}
			return cardfaceModelArt(a, path, max(w, h), parsedDevice, jsonOut, &pinned)
		}
		res, err := cardface.Build(opts)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		doc.Locale = res.Locale
		doc.Diagnostics = append(doc.Diagnostics, res.Diagnostics...)

		if outDir == "" {
			base := strings.TrimSuffix(filepath.Base(deckPath), filepath.Ext(deckPath))
			outDir = filepath.Join("out", base+"-cards")
		}
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		doc.OutDir = outDir
		for _, f := range res.Faces {
			rep := f.Report
			rep.File = f.ID + ".png"
			rep.PixelHash = cardface.PixelHash(f.Image)
			if err := mediaexr.WritePNG(filepath.Join(outDir, rep.File), f.Image); err != nil {
				return err
			}
			doc.Cards = append(doc.Cards, rep)
		}
		if res.Back != nil {
			doc.Back = filepath.Join(outDir, cardface.NameBack+".png")
			if err := mediaexr.WritePNG(doc.Back, res.Back); err != nil {
				return err
			}
		}
		if atlas {
			packed, err := res.Atlas(atlasMax, 2)
			if err != nil {
				return clicore.Usagef("-atlas: %v; raise -atlas-max-size", err)
			}
			doc.Atlas = filepath.Join(outDir, cardface.NameAtlas+".png")
			meta, ext, err := mediasprite.EncodeSpriteAtlasMetadata(packed, atlasFormat, cardface.NameAtlas+".png")
			if err != nil {
				return err
			}
			doc.AtlasData = filepath.Join(outDir, cardface.NameAtlas+ext)
			if err := mediaexr.WritePNG(doc.Atlas, packed.Image); err != nil {
				return err
			}
			if err := mediaexr.WriteFileAtomic(doc.AtlasData, func(w io.Writer) error { _, err := w.Write(meta); return err }); err != nil {
				return err
			}
		}
		if printSheets {
			sheets, err := res.Print(cardface.PrintOptions{DPI: dpi, BleedMM: bleedMM, Paper: paper})
			if err != nil {
				return clicore.Usagef("-print: %v", err)
			}
			p := &CardfacePrint{Paper: paper, DPI: dpi, BleedMM: bleedMM, Columns: sheets.Columns, Rows: sheets.Rows, CardPx: sheets.CardPx, BleedPx: sheets.BleedPx}
			for i, page := range sheets.Faces {
				name := filepath.Join(outDir, fmt.Sprintf("print-%d.png", i+1))
				if err := cardface.WritePNGDPI(name, page, dpi); err != nil {
					return err
				}
				p.Faces = append(p.Faces, name)
			}
			for i, page := range sheets.Backs {
				name := filepath.Join(outDir, fmt.Sprintf("print-back-%d.png", i+1))
				if err := cardface.WritePNGDPI(name, page, dpi); err != nil {
					return err
				}
				p.Backs = append(p.Backs, name)
			}
			doc.Print = p
		}
		if !jsonOut {
			fmt.Fprintf(a.Stdout, "%d card face(s) at %dx%d px -> %s\n", len(res.Faces), opts.Layout.Size[0], opts.Layout.Size[1], outDir)
		}
		return finish()
	}
}

// cardfaceModelArt renders a model as kiln icon frames it, trimmed on transparency, for an art region whose longer side is size pixels.
func cardfaceModelArt(a *cliassemble2.App, path string, size int, device string, jsonOut bool, pinned **clicore.Common) (image.Image, []diag.Diagnostic, error) {
	size = min(1024, max(64, size))
	c := &clicore.Common{
		Size:     clicore.Size{W: size, H: size},
		Ss:       1,
		Fxaa:     "auto",
		FxaaMode: rendercore.FXAAAuto,
		Device:   device,
		Json:     jsonOut,
		Renders:  true,
	}
	*pinned = c
	raw, ds, _, err := a.RenderIconSubject(path, c, "", nil, nil, scenecore3.StudioPresetProduct, 0, 35, 20, 0, 35, size)
	if err != nil {
		return nil, ds, err
	}
	if diag.HasErrors(ds) || raw == nil || mediatexdelight.AlphaBounds(raw, 0).Empty() {
		return nil, ds, nil
	}
	icon, _ := mediatexdelight.ComposeIcon(raw, mediatexdelight.IconOptions{Size: size, Trim: true, Pad: 0.06, Rarity: mediatexdelight.IconRarityNone})
	return icon, ds, nil
}
