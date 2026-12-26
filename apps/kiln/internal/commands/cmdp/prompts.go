package cmdp

import (
	"encoding/json"
	"flag"
	"fmt"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/inputprompts"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/input"
)

// PromptsCommand draws input prompt glyphs.
var PromptsCommand = &clikit.Command{
	Name:    "prompts",
	Summary: "Draw keyboard, mouse and gamepad input prompt glyphs in one style (flat, outline or 3d) into a packed atlas PNG with a JSON file of each sprite's rectangle and an NSGo Game glyph set naming them by input token",
	Define:  promptsDefine,
}

// PromptsSheet is the -meta sidecar.
type PromptsSheet struct {
	Version int    `json:"version"`
	Image   string `json:"image"`
	Glyphs  string `json:"glyphs"`
	Style   string `json:"style"`
	Size    int    `json:"size"`
	Font    string `json:"font"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
	// Sprites are by name; an alias shares the rectangle of the sprite it names.
	Sprites []inputprompts.Sprite `json:"sprites"`
}

type promptsResult struct {
	clikit.Result
	Output  string `json:"output"`
	Meta    string `json:"meta"`
	Glyphs  string `json:"glyphs"`
	Split   string `json:"split,omitempty"`
	Sprites int    `json:"sprites"`
	// Aliases counts the sprites that share another's pixels.
	Aliases    int     `json:"aliases"`
	Entries    int     `json:"entries"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	Efficiency float64 `json:"efficiency"`
}

// promptsList splits a comma-separated flag, dropping empty items.
func promptsList(s string) []string {
	var out []string
	for item := range strings.SplitSeq(s, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func promptsDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		out, meta, glyphs, split, style, fg, bg, outline, fontPath, devices, tokens string
		size                                                                        int
		pressed, asJSON                                                             bool
	)
	fs.StringVar(&out, "o", "prompts.png", "atlas PNG `file`")
	fs.StringVar(&meta, "meta", "", "JSON `file` of every sprite's rectangle (default -o with .json)")
	fs.StringVar(&glyphs, "glyphs", "", "NSGo Game glyph-set YAML `file` (default -o with .glyphs.yaml)")
	fs.StringVar(&split, "split", "", "also write every sprite as its own PNG into this `dir`")
	fs.StringVar(&style, "style", inputprompts.StyleFlat, "`style`: "+strings.Join(inputprompts.Styles, ", ")+" (3d adds a bevel and a shadow)")
	fs.IntVar(&size, "size", inputprompts.DefaultSize, fmt.Sprintf("height of a key or button in `pixels` (%d-%d); wide keys, bumpers and triggers scale with it", inputprompts.MinSize, inputprompts.MaxSize))
	fs.StringVar(&fg, "fg", promptsColor(inputprompts.DefaultFG), "glyph and label `colour`, #rrggbb or #rrggbbaa")
	fs.StringVar(&bg, "bg-color", promptsColor(inputprompts.DefaultBG), "key and button `colour`, #rrggbb or #rrggbbaa")
	fs.StringVar(&outline, "outline", "", "border `colour` (default the glyph colour for outline, a darker -bg-color otherwise)")
	fs.StringVar(&fontPath, "font", "", "TrueType or OpenType `file` for the labels (default Go Bold)")
	fs.BoolVar(&pressed, "pressed", false, "add a pressed variant of every sprite, named <name>"+inputprompts.PressedSuffix)
	fs.StringVar(&devices, "devices", strings.Join(inputprompts.Devices, ","), "device `groups` to draw: "+strings.Join(inputprompts.Devices, ", "))
	fs.StringVar(&tokens, "tokens", "", "keep only these input `tokens` or sprite names, such as space,KeyW,left,south,gamepad_xbox_a")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("prompts takes no arguments, got %d", len(args))
		}
		opts := inputprompts.Options{Style: strings.ToLower(style), Size: size, Pressed: pressed, Devices: promptsList(devices), Tokens: promptsList(tokens)}
		var err error
		if opts.FG, err = inputprompts.ParseColor(fg); err != nil {
			return clikit.Usagef("-fg: %v", err)
		}
		if opts.BG, err = inputprompts.ParseColor(bg); err != nil {
			return clikit.Usagef("-bg-color: %v", err)
		}
		if outline != "" {
			c, err := inputprompts.ParseColor(outline)
			if err != nil {
				return clikit.Usagef("-outline: %v", err)
			}
			opts.Outline = &c
		}
		if len(opts.Devices) == 0 {
			return clikit.Usagef("-devices names no device group")
		}
		if err := inputprompts.Validate(opts); err != nil {
			return clikit.Usagef("%v", err)
		}
		if !strings.EqualFold(filepath.Ext(out), ".png") {
			return clikit.Usagef("-o must end in .png, got %q", out)
		}
		base := strings.TrimSuffix(out, filepath.Ext(out))
		if meta == "" {
			meta = base + ".json"
		}
		if glyphs == "" {
			glyphs = base + ".glyphs.yaml"
		}
		fontName := "Go Bold"
		if fontPath != "" {
			if opts.Font, err = os.ReadFile(fontPath); err != nil {
				return err
			}
			fontName = filepath.Base(fontPath)
		}

		atlas, err := inputprompts.Build(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		yaml, err := input.EncodeGlyphSet(atlas.Glyphs)
		if err != nil {
			return err
		}
		sheet := PromptsSheet{
			Version: 1, Image: filepath.Base(out), Glyphs: filepath.Base(glyphs), Style: opts.Style, Size: opts.Size, Font: fontName,
			Width: atlas.Image.Rect.Dx(), Height: atlas.Image.Rect.Dy(), Sprites: atlas.Sprites,
		}
		data, err := json.MarshalIndent(sheet, "", "  ")
		if err != nil {
			return err
		}
		for _, p := range []string{out, meta, glyphs} {
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
		}
		if err := mediaexr.WritePNG(out, atlas.Image); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(meta, append(data, '\n')); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(glyphs, yaml); err != nil {
			return err
		}
		if split != "" {
			if err := os.MkdirAll(split, 0o755); err != nil {
				return err
			}
			for _, s := range atlas.Sprites {
				if err := mediaexr.WritePNG(filepath.Join(split, s.Name+".png"), atlas.Crop(s)); err != nil {
					return err
				}
			}
		}

		doc := promptsResult{
			Result: clikit.Result{Version: clikit.JSONVersion, Command: "prompts", Diagnostics: []diag.Diagnostic{}},
			Output: out, Meta: meta, Glyphs: glyphs, Split: split, Sprites: len(atlas.Sprites),
			Width: sheet.Width, Height: sheet.Height, Efficiency: atlas.Efficiency,
		}
		for _, s := range atlas.Sprites {
			if s.AliasOf != "" {
				doc.Aliases++
			}
		}
		for _, m := range atlas.Glyphs.Devices {
			doc.Entries += len(m)
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "%d sprite(s), %d sharing another's pixels -> %s (%dx%d)\n", doc.Sprites, doc.Aliases, out, doc.Width, doc.Height)
			fmt.Fprintf(w, "rectangles -> %s\n%d glyph-set entries -> %s\n", meta, doc.Entries, glyphs)
			if split != "" {
				fmt.Fprintf(w, "sprites -> %s\n", split)
			}
		})
	}
}

// promptsColor formats a colour as the flags take it.
func promptsColor(c color.NRGBA) string { return fmt.Sprintf("%02x%02x%02x", c.R, c.G, c.B) }
