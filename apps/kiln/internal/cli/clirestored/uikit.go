package clirestored

import (
	"flag"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/project"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formats/unitypackage"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/game2d/uikit"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
)

var UikitCommand = &cliassemble2.Command{
	Name:    "uikit",
	Summary: "Draw a game UI skin (buttons, panels, sliders, checkboxes, toggles, progress bars, scrollbars, tabs, tooltips and text fields in their states) as 9-slice sprites in one atlas, with Godot, Unity, Unreal and NSGo Game theme files",
	Define:  defineUikit,
}

type uikitAtlas struct {
	Scale    int    `json:"scale"`
	Image    string `json:"image"`
	Metadata string `json:"metadata"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

type UikitResult struct {
	clicore.JSONResult
	Style   string         `json:"style"`
	Name    string         `json:"name"`
	OutDir  string         `json:"outDir"`
	Colors  uikit.Colors   `json:"colors"`
	Atlases []uikitAtlas   `json:"atlases"`
	Preview string         `json:"preview"`
	Engine  []string       `json:"engine,omitempty"`
	Sprites []uikit.Sprite `json:"sprites"`
	Notes   []string       `json:"notes,omitempty"`
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
}

// uikitPalette reads -palette: comma-separated #RRGGBB colours, or a .hex or .png palette file whose first colours fill the roles in order.
func uikitPalette(raw string) ([]color.RGBA, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	if ext := strings.ToLower(filepath.Ext(raw)); ext == ".hex" || ext == ".png" {
		pal, err := mediacore.ReadPalette(raw)
		if err != nil {
			return nil, err
		}
		return pal[:min(len(pal), len(uikit.PaletteRoles))], nil
	}
	return uikit.ParsePaletteColors(raw)
}

// nsgoProjectPrefix is the slash-separated path from the NSGo Game project holding dir (the nearest directory above it with game.yaml) to dir, and whether there is one.
func nsgoProjectPrefix(dir string) (string, bool) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	for d := abs; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, project.FileName)); err == nil {
			rel, err := filepath.Rel(d, abs)
			if err != nil {
				return "", false
			}
			if rel == "." {
				rel = ""
			}
			return filepath.ToSlash(rel), true
		}
		if filepath.Dir(d) == d {
			return "", false
		}
	}
}

func defineUikit(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		style, palette, widgets, states, scales, engines, name, outDir string
		unityPkg, unityRoot                                            string
		asJSON                                                         bool
	)
	fs.StringVar(&style, "style", "flat", "visual `style`: "+strings.Join(uikit.Styles, ", "))
	fs.StringVar(&palette, "palette", "", "`colours` for the roles "+strings.Join(uikit.PaletteRoles, ", ")+", in that order: comma-separated #RRGGBB, or a .hex or .png palette file; roles left out take the style's")
	fs.StringVar(&widgets, "widgets", "", "comma-separated `widgets` (default all): "+strings.Join(uikit.Widgets, ", "))
	fs.StringVar(&states, "states", "", "comma-separated `states` (default all): "+strings.Join(uikit.States, ", ")+"; a part with no states, such as a panel, is always drawn")
	fs.StringVar(&scales, "scale", "1", "comma-separated pixel `scales` from 1 to 8, an atlas each, such as 1,2")
	fs.StringVar(&engines, "engine", strings.Join(uikit.Engines, ","), "comma-separated engine `files` to write: godot (Theme .tres), unity (sprite .meta), unreal (Slate brushes and import script), nsgo (theme and nine-slice images); empty for none")
	fs.StringVar(&name, "name", "", "file `name` of the atlas and theme files (default: the style)")
	fs.StringVar(&outDir, "out-dir", "out/uikit", "output `directory`")
	fs.StringVar(&unityPkg, "unitypackage", "", "-engine unity: also pack the atlases with their sprite .meta into this .unitypackage `file`")
	fs.StringVar(&unityRoot, "unity-root", "", "-unitypackage: project `folder` the atlases go in (default Assets/Kiln/<name>)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("uikit takes no positional arguments, got %d", len(args))
		}
		if unityPkg == "" && unityRoot != "" {
			return clicore.Usagef("-unity-root needs -unitypackage")
		}
		style = strings.ToLower(strings.TrimSpace(style))
		if !slices.Contains(uikit.Styles, style) {
			return clicore.Usagef("-style must be one of %s, got %q", strings.Join(uikit.Styles, ", "), style)
		}
		pal, err := uikitPalette(palette)
		if err != nil {
			return clicore.Usagef("-palette: %v", err)
		}
		widgetList, err := uikit.ParseList(widgets, uikit.Widgets, "widget")
		if err != nil {
			return clicore.Usagef("-widgets: %v", err)
		}
		stateList, err := uikit.ParseList(states, uikit.States, "state")
		if err != nil {
			return clicore.Usagef("-states: %v", err)
		}
		scaleList, err := uikit.ParseScales(scales)
		if err != nil {
			return clicore.Usagef("-scale: %v", err)
		}
		var engineList []string
		if strings.TrimSpace(engines) != "" {
			if engineList, err = uikit.ParseList(engines, uikit.Engines, "engine"); err != nil {
				return clicore.Usagef("-engine: %v", err)
			}
		}
		if name == "" {
			name = style
		}
		if strings.ContainsAny(name, `/\`) || strings.TrimSpace(name) == "" || name == "." || name == ".." {
			return clicore.Usagef("-name must be a file name without a directory, got %q", name)
		}
		if strings.TrimSpace(outDir) == "" {
			return clicore.Usagef("-out-dir must not be empty")
		}

		if unityPkg != "" {
			if !slices.Contains(engineList, "unity") {
				return clicore.Usagef("-unitypackage needs unity among the -engine files")
			}
			if unityRoot == "" {
				unityRoot = "Assets/Kiln/" + name
			}
			if err := unitypackage.CheckRoot(unityRoot); err != nil {
				return clicore.Usagef("-unity-root: %v", err)
			}
		}

		kit, err := uikit.Generate(uikit.Options{Style: style, Palette: pal, Widgets: widgetList, States: stateList, Scales: scaleList})
		if err != nil {
			return err
		}
		doc := UikitResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "uikit"}, Style: style, Name: name, OutDir: outDir, Colors: kit.Colors, Sprites: kit.Sprites}
		prefix := ""
		if slices.Contains(engineList, "nsgo") {
			var ok bool
			if prefix, ok = nsgoProjectPrefix(outDir); !ok {
				doc.Notes = append(doc.Notes, fmt.Sprintf("nsgo: no %s above %s, so %s.theme.yaml names its images relative to %s, as if it were the project's root", project.FileName, outDir, name, outDir))
			}
		}
		guid := func(file string, data []byte) (string, error) {
			return authorglb.UnityGUID(filepath.Join(outDir, filepath.FromSlash(file)+".meta"), file, func() ([]byte, error) { return data, nil })
		}
		files, err := kit.Files(name, engineList, prefix, guid)
		if err != nil {
			return err
		}
		for _, f := range files {
			p := filepath.Join(outDir, filepath.FromSlash(f.Name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(p, f.Data); err != nil {
				return err
			}
		}
		if unityPkg != "" {
			// The Unity files are the atlases' sprite .meta; the package carries each with its atlas.
			var pack []string
			for _, f := range files {
				if base, ok := strings.CutSuffix(f.Name, ".meta"); ok {
					pack = append(pack, base)
				}
			}
			if err := unitypackage.Pack(unityPkg, outDir, unityRoot, pack); err != nil {
				return fmt.Errorf("uikit: %w", err)
			}
			doc.UnityPackage = unityPkg
		}
		atlasFiles := map[string]bool{}
		for _, at := range kit.Atlases {
			stem := uikit.Stem(name, at.Scale)
			doc.Atlases = append(doc.Atlases, uikitAtlas{Scale: at.Scale, Image: filepath.Join(outDir, stem+".png"), Metadata: filepath.Join(outDir, stem+".json"), Width: at.Image.Bounds().Dx(), Height: at.Image.Bounds().Dy()})
			atlasFiles[stem+".png"], atlasFiles[stem+".json"] = true, true
		}
		doc.Preview = filepath.Join(outDir, name+"-preview.png")
		for _, f := range files {
			// Engine files, without the per-sprite images, which the sprites list names.
			if atlasFiles[f.Name] || f.Name == name+"-preview.png" || strings.HasSuffix(f.Name, ".png") || strings.HasSuffix(f.Name, ".png.import.yaml") {
				continue
			}
			doc.Engine = append(doc.Engine, filepath.Join(outDir, filepath.FromSlash(f.Name)))
		}
		if !asJSON {
			for _, at := range doc.Atlases {
				fmt.Fprintf(a.Stdout, "%s (%dx%d, %d sprites at %dx)\n", at.Image, at.Width, at.Height, len(kit.Sprites), at.Scale)
			}
			fmt.Fprintln(a.Stdout, doc.Preview)
			for _, p := range doc.Engine {
				fmt.Fprintln(a.Stdout, p)
			}
			if doc.UnityPackage != "" {
				fmt.Fprintln(a.Stdout, doc.UnityPackage)
			}
			for _, n := range doc.Notes {
				fmt.Fprintln(a.Stderr, "note:", n)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
