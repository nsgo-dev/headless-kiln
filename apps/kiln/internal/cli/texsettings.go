package cli

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author/authorglb"
	"slices"
	"strings"
	"text/tabwriter"
)

var texsettingsCommand = &command{
	name:    "texsettings",
	args:    "<model.glb|dir|sheet.png>...",
	summary: "Write per-engine texture import settings (color space, compression, mipmaps, per-platform formats) from each texture's material role",
	define:  defineTexsettings,
}

type texsettingsResult struct {
	result
	*authorglb.TexSettingsReport
}

func defineTexsettings(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		engine     string
		targetsStr string
		preview    bool
		specAA     bool
		shape      string
		role       string
		asJSON     bool
	)
	fs.StringVar(&engine, "engine", authorglb.TexEngineNSGo, "`engine` to write settings for: nsgo (<tex>.import.yaml), unity (<tex>.meta), unreal (<model>_texsettings.py) or godot (<tex>.import)")
	fs.StringVar(&targetsStr, "targets", authorglb.DefaultTexTargets, "per-platform `formats` as name=format[:maxSize] pairs, names desktop and mobile, formats rgba8, bc1, bc3, bc7, etc2, etc2-rgba, astc4x4 or uastc")
	fs.BoolVar(&preview, "preview", false, "encode each texture in each target format with NSGo Game's KTX2 encoder and report the PSNR")
	fs.BoolVar(&specAA, "specular-aa", false, "turn on the engine's import-time specular anti-aliasing for each metallic-roughness texture with a normal map: Godot's roughness/mode and roughness/src_normal (needs a project.godot above the textures), Unreal's composite texture (CompositeTexture, CompositeTextureMode); NSGo Game and Unity have none and get a note")
	fs.StringVar(&shape, "shape", "2d", "texture `shape`: 2d for the textures of models, or array:COLUMNSxROWS for .png or .jpg sheets of equal slices, cut row by row from the top left, that Unity and Godot import as a 2D texture array")
	fs.StringVar(&role, "role", authorglb.TexRoleColor, "`role` of -shape array sheets: color (sRGB), normal or data (linear)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) == 0 {
			return usagef("texsettings takes one or more .glb files or directories")
		}
		targets, err := authorglb.ParseTexTargets(targetsStr)
		if err != nil {
			return usagef("-targets: %v", err)
		}
		engine = strings.ToLower(strings.TrimSpace(engine))
		if !slices.Contains(authorglb.TexEngines, engine) {
			return usagef("-engine must be one of %s, got %q", strings.Join(authorglb.TexEngines, ", "), engine)
		}
		opts := authorglb.TexSettingsOptions{Engine: engine, Targets: targets, Preview: preview, SpecularAA: specAA}
		arr, err := parseTexShape(shape)
		if err != nil {
			return err
		}
		if arr != nil {
			if specAA {
				return usagef("-specular-aa applies to the textures of models, not -shape array sheets")
			}
			opts.Array, opts.Role = arr, strings.ToLower(strings.TrimSpace(role))
		} else if role != authorglb.TexRoleColor {
			return usagef("-role applies to -shape array sheets; the textures of models take their role from their material slots")
		}
		rep, err := authorglb.TexSettings(args, opts)
		if err != nil {
			return err
		}
		doc := texsettingsResult{result: result{Version: jsonVersion, Command: "texsettings"}, TexSettingsReport: &rep}
		if !asJSON {
			printTexsettings(a, rep, preview)
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// parseTexShape parses -shape: nil for 2d, else the grid of array:COLUMNSxROWS.
func parseTexShape(s string) (*authorglb.TexArray, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "2d" {
		return nil, nil
	}
	grid, ok := strings.CutPrefix(s, "array:")
	var cols, rows int
	if ok {
		if _, err := fmt.Sscanf(grid, "%dx%d", &cols, &rows); err != nil || fmt.Sprintf("%dx%d", cols, rows) != grid {
			ok = false
		}
	}
	if !ok || cols < 1 || rows < 1 {
		return nil, usagef("-shape must be 2d or array:COLUMNSxROWS such as array:4x2, got %q", s)
	}
	return &authorglb.TexArray{Columns: cols, Rows: rows}, nil
}

func printTexsettings(a *app, rep authorglb.TexSettingsReport, preview bool) {
	tw := tabwriter.NewWriter(a.stdout, 0, 0, 2, ' ', 0)
	header := "TEXTURE\tROLE\tSRGB\tALPHA"
	for _, t := range rep.Targets {
		header += "\t" + strings.ToUpper(t.Name)
	}
	fmt.Fprintln(tw, header)
	for _, t := range rep.Textures {
		alpha := "-"
		if t.Alpha {
			alpha = "used"
		}
		line := fmt.Sprintf("%s\t%s\t%t\t%s", t.File, t.Role, t.SRGB, alpha)
		for _, s := range t.Targets {
			cell := s.Format
			if s.EngineFormat != "" {
				cell = s.EngineFormat
			}
			if s.MaxSize > 0 {
				cell += fmt.Sprintf(":%d", s.MaxSize)
			}
			if preview && s.PSNR != nil {
				cell += fmt.Sprintf(" (%.2f dB)", *s.PSNR)
			}
			line += "\t" + cell
		}
		fmt.Fprintln(tw, line)
	}
	_ = tw.Flush()
	for _, t := range rep.Textures {
		if t.Conflict != "" {
			fmt.Fprintf(a.stdout, "conflict: %s image %d is %s; set as %s\n", t.Model, t.Image, t.Conflict, t.Role)
		}
	}
	for _, s := range rep.Skipped {
		fmt.Fprintf(a.stdout, "skipped: %s image %d: %s\n", s.Model, s.Image, s.Reason)
	}
	for _, n := range rep.Notes {
		fmt.Fprintf(a.stdout, "note: %s\n", n)
	}
	fmt.Fprintf(a.stdout, "texsettings (%s): %d texture(s) in %d model(s), %d conflict(s), wrote %d file(s)\n", rep.Engine, len(rep.Textures), len(rep.Models), rep.Conflicts, len(rep.Written))
}
