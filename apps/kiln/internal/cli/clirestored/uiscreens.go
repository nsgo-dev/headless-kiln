package clirestored

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/uikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/uiscreens"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
)

var UiscreensCommand = &cliassemble2.Command{
	Name:    "uiscreens",
	Summary: "Write starter NSGo Game gameui screens (title, pause, settings and HUD) that draw with a kiln uikit theme, with safe-area anchors, 44-point touch targets, gamepad focus order, an English string table and CPU previews",
	Define:  defineUiscreens,
}

type uiscreensFile struct {
	Screen  string `json:"screen"`
	File    string `json:"file"`
	Preview string `json:"preview"`
}

type UiscreensResult struct {
	clicore.JSONResult
	OutDir      string                 `json:"outDir"`
	Theme       string                 `json:"theme"`
	Orientation string                 `json:"orientation"`
	Design      [2]float32             `json:"designSize"`
	Look        uiscreens.Look         `json:"look"`
	Screens     []uiscreensFile        `json:"screens"`
	Strings     string                 `json:"strings"`
	Manifest    string                 `json:"manifest"`
	Specs       []uiscreens.ScreenSpec `json:"specs"`
	Issues      []uiscreens.Issue      `json:"issues,omitempty"`
	Notes       []string               `json:"notes,omitempty"`
}

// projectRoot is the nearest directory at or above dir holding game.yaml, and whether there is one.
func projectRoot(dir string) (string, bool) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	for d := abs; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, project.FileName)); err == nil {
			return d, true
		}
		if filepath.Dir(d) == d {
			return "", false
		}
	}
}

func defineUiscreens(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		screens, orientation, theme, outDir string
		designWidth                         float64
		asJSON                              bool
	)
	fs.StringVar(&screens, "screens", "", "comma-separated `screens` (default all): "+strings.Join(uiscreens.Screens, ", "))
	fs.StringVar(&orientation, "orientation", "landscape", "`layout`: "+strings.Join(uiscreens.Orientations, " or "))
	fs.Float64Var(&designWidth, "design-width", 0, fmt.Sprintf("design canvas `width` in points, %d to %d; the height is 16:9 or 9:16 of it (default %d landscape, %d portrait)", uiscreens.MinDesignWidth, uiscreens.MaxDesignWidth, uiscreens.DefaultLandscapeWidth, uiscreens.DefaultPortraitWidth))
	fs.StringVar(&theme, "theme", "", "NSGo Game `theme` (*.theme.yaml) kiln uikit wrote, with its images; empty writes kiln uikit's flat kit into -out-dir and uses it")
	fs.StringVar(&outDir, "out-dir", "out/uiscreens", "output `directory`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("uiscreens takes no positional arguments, got %d", len(args))
		}
		screenList, err := uikit.ParseList(screens, uiscreens.Screens, "screen")
		if err != nil {
			return clicore.Usagef("-screens: %v", err)
		}
		orientation = strings.ToLower(strings.TrimSpace(orientation))
		if orientation != "landscape" && orientation != "portrait" {
			return clicore.Usagef("-orientation must be landscape or portrait, got %q", orientation)
		}
		if designWidth != 0 && (designWidth < uiscreens.MinDesignWidth || designWidth > uiscreens.MaxDesignWidth || designWidth != float64(int(designWidth))) {
			return clicore.Usagef("-design-width must be a whole number from %d to %d, got %v", uiscreens.MinDesignWidth, uiscreens.MaxDesignWidth, designWidth)
		}
		if strings.TrimSpace(outDir) == "" {
			return clicore.Usagef("-out-dir must not be empty")
		}
		if theme != "" {
			if !strings.HasSuffix(theme, ".theme.yaml") {
				return clicore.Usagef("-theme must name a *.theme.yaml file, got %q", theme)
			}
			if _, err := os.Stat(theme); err != nil {
				return clicore.Usagef("-theme: %v", err)
			}
		}
		doc := UiscreensResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "uiscreens"}, OutDir: outDir, Orientation: orientation}

		// The theme names its images, and the screens the theme, from the project root: the directory with game.yaml above the theme, or else the directory kiln uikit wrote it in.
		themeFile := theme
		if themeFile == "" {
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				return err
			}
			root, ok := projectRoot(outDir)
			if !ok {
				root, _ = filepath.Abs(outDir)
				doc.Notes = append(doc.Notes, fmt.Sprintf("no %s above %s, so the screens name the theme, and it its images, relative to %s, as if it were the project's root", project.FileName, outDir, outDir))
			}
			abs, _ := filepath.Abs(outDir)
			prefix, err := filepath.Rel(root, abs)
			if err != nil {
				return err
			}
			if prefix == "." {
				prefix = ""
			}
			kit, err := uikit.Generate(uikit.Options{Style: "flat"})
			if err != nil {
				return err
			}
			files, err := kit.Files("flat", []string{"nsgo"}, filepath.ToSlash(prefix), nil)
			if err != nil {
				return err
			}
			for _, f := range files {
				if !strings.HasPrefix(f.Name, "nsgo/") && !strings.HasSuffix(f.Name, ".theme.yaml") {
					continue
				}
				if err := writeScreenFile(filepath.Join(outDir, filepath.FromSlash(f.Name)), f.Data); err != nil {
					return err
				}
			}
			themeFile = filepath.Join(outDir, "flat.theme.yaml")
		}
		root, ok := projectRoot(filepath.Dir(themeFile))
		if !ok {
			root, _ = filepath.Abs(filepath.Dir(themeFile))
			if theme != "" {
				doc.Notes = append(doc.Notes, fmt.Sprintf("no %s above %s, so the screens name it, and it its images, relative to its directory, as kiln uikit does without a project", project.FileName, theme))
			}
		}
		absTheme, _ := filepath.Abs(themeFile)
		rel, err := filepath.Rel(root, absTheme)
		if err != nil {
			return err
		}
		th, err := uiscreens.LoadTheme(os.DirFS(root), filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		if absOut, _ := filepath.Abs(outDir); !strings.HasPrefix(absOut+string(filepath.Separator), root+string(filepath.Separator)) {
			doc.Notes = append(doc.Notes, fmt.Sprintf("%s is outside the project at %s that the theme is in, whose paths the screens name", outDir, root))
		}
		if th.Look.Panel == "" {
			doc.Notes = append(doc.Notes, "the theme pictures no panel, so plates are filled with its panel background")
		}
		set, err := uiscreens.Generate(uiscreens.Options{Screens: screenList, Orientation: orientation, DesignWidth: float32(designWidth), Theme: th})
		if err != nil {
			return err
		}
		doc.Theme, doc.Design, doc.Look = th.Path, [2]float32{set.Width, set.Height}, th.Look
		for _, sc := range set.Screens {
			file := filepath.Join(outDir, sc.File)
			if err := writeScreenFile(file, sc.Data); err != nil {
				return err
			}
			img, err := uiscreens.Preview(sc.Doc, th, set.Text)
			if err != nil {
				return err
			}
			var buf bytes.Buffer
			if err := mediaexr.EncodePNG(&buf, img); err != nil {
				return err
			}
			preview := filepath.Join(outDir, sc.Name+"-preview.png")
			if err := writeScreenFile(preview, buf.Bytes()); err != nil {
				return err
			}
			doc.Screens = append(doc.Screens, uiscreensFile{Screen: sc.Name, File: file, Preview: preview})
			doc.Specs = append(doc.Specs, sc.Spec)
		}
		doc.Strings = filepath.Join(outDir, uiscreens.StringsFile)
		doc.Manifest = filepath.Join(outDir, uiscreens.ManifestFile)
		if err := writeScreenFile(doc.Strings, set.Strings); err != nil {
			return err
		}
		if err := writeScreenFile(doc.Manifest, set.Manifest); err != nil {
			return err
		}
		doc.Issues = set.Check(th)
		// gameui's theme cannot picture sliders and toggles (nsgo-game#4105), so they draw in the theme's colours.
		doc.Notes = append(doc.Notes, "sliders and toggles draw in the theme's colours: an NSGo Game theme cannot picture them (https://github.com/nsgo-dev/nsgo-game/issues/4105)")
		if !asJSON {
			for _, s := range doc.Screens {
				fmt.Fprintln(a.Stdout, s.File)
				fmt.Fprintln(a.Stdout, s.Preview)
			}
			fmt.Fprintln(a.Stdout, doc.Strings)
			fmt.Fprintln(a.Stdout, doc.Manifest)
			for _, is := range doc.Issues {
				fmt.Fprintf(a.Stderr, "%s: %s: %s\n", is.Severity, is.Screen, is.Message)
			}
			for _, n := range doc.Notes {
				fmt.Fprintln(a.Stderr, "note:", n)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func writeScreenFile(p string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return mediaexr.WriteFile(p, data)
}
