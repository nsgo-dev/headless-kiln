package clitintmask

import (
	"flag"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/unitypackage"
)

var TexsettingsCommand = &cliassemble2.Command{
	Name:    "texsettings",
	Args:    "<model.glb|dir|sheet.png>...",
	Summary: "Write per-engine texture import settings (color space, compression, mipmaps, per-platform formats) from each texture's material role",
	Define:  defineTexsettings,
}

type TexsettingsResult struct {
	clicore.JSONResult
	*authorglb.TexSettingsReport
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
}

func defineTexsettings(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		engine     string
		targetsStr string
		preview    bool
		specAA     bool
		shape      string
		role       string
		asJSON     bool
		unity      clikit.UnityPackage
	)
	fs.StringVar(&engine, "engine", authorglb.TexEngineNSGo, "`engine` to write settings for: nsgo (<tex>.import.yaml), unity (<tex>.meta), unreal (<model>_texsettings.py) or godot (<tex>.import)")
	fs.StringVar(&targetsStr, "targets", authorglb.DefaultTexTargets, "per-platform `formats` as name=format[:maxSize] pairs, names desktop and mobile, formats rgba8, bc1, bc3, bc7, etc2, etc2-rgba, astc4x4 or uastc")
	fs.BoolVar(&preview, "preview", false, "encode each texture in each target format with NSGo Game's KTX2 encoder and report the PSNR")
	fs.BoolVar(&specAA, "specular-aa", false, "turn on the engine's import-time specular anti-aliasing for each metallic-roughness texture with a normal map: Godot's roughness/mode and roughness/src_normal (needs a project.godot above the textures), Unreal's composite texture (CompositeTexture, CompositeTextureMode); NSGo Game and Unity have none and get a note")
	fs.StringVar(&shape, "shape", "2d", "texture `shape`: 2d for the textures of models, or array:COLUMNSxROWS for .png or .jpg sheets of equal slices, cut row by row from the top left, that Unity and Godot import as a 2D texture array")
	fs.StringVar(&role, "role", authorglb.TexRoleColor, "`role` of -shape array sheets: color (sRGB), normal or data (linear)")
	unity.Define(fs, "-engine unity: also pack the textures with their .meta into this .unitypackage `file`, in the folders they share below their common directory", "-unitypackage: project `folder` the textures go in (default Assets/Kiln/<first input name>)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) == 0 {
			return clicore.Usagef("texsettings takes one or more .glb files or directories")
		}
		targets, err := authorglb.ParseTexTargets(targetsStr)
		if err != nil {
			return clicore.Usagef("-targets: %v", err)
		}
		engine = strings.ToLower(strings.TrimSpace(engine))
		if !slices.Contains(authorglb.TexEngines, engine) {
			return clicore.Usagef("-engine must be one of %s, got %q", strings.Join(authorglb.TexEngines, ", "), engine)
		}
		first := filepath.Base(filepath.Clean(args[0]))
		if err := unity.Check(engine == authorglb.TexEngineUnity, "-engine unity", "Assets/Kiln/"+strings.TrimSuffix(first, filepath.Ext(first))); err != nil {
			return err
		}
		opts := authorglb.TexSettingsOptions{Engine: engine, Targets: targets, Preview: preview, SpecularAA: specAA}
		arr, err := ParseTexShape(shape)
		if err != nil {
			return err
		}
		if arr != nil {
			if specAA {
				return clicore.Usagef("-specular-aa applies to the textures of models, not -shape array sheets")
			}
			opts.Array, opts.Role = arr, strings.ToLower(strings.TrimSpace(role))
		} else if role != authorglb.TexRoleColor {
			return clicore.Usagef("-role applies to -shape array sheets; the textures of models take their role from their material slots")
		}
		rep, err := authorglb.TexSettings(args, opts)
		if err != nil {
			return err
		}
		doc := TexsettingsResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "texsettings"}, TexSettingsReport: &rep}
		if unity.File != "" {
			sources, err := texsettingsSources(rep.Written)
			if err != nil {
				return fmt.Errorf("texsettings: %w", err)
			}
			if err := unity.PackFiles(sources); err != nil {
				return fmt.Errorf("texsettings: %w", err)
			}
			doc.UnityPackage = unity.File
		}
		if !asJSON {
			printTexsettings(a, rep, preview)
			if doc.UnityPackage != "" {
				fmt.Fprintf(a.Stdout, "unitypackage: %s\n", doc.UnityPackage)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// texsettingsSources are the textures whose .meta texsettings wrote, each placed by its path from the directory all of them lie below, so textures of several models keep the folders that tell them apart.
func texsettingsSources(metas []string) ([]unitypackage.Source, error) {
	var files, dirs []string
	for _, m := range metas {
		f, err := filepath.Abs(strings.TrimSuffix(m, ".meta"))
		if err != nil {
			return nil, err
		}
		files = append(files, f)
		dirs = append(dirs, filepath.Dir(f))
	}
	if len(files) == 0 {
		return nil, nil
	}
	base := dirs[0]
	for _, d := range dirs[1:] {
		for base != d && !strings.HasPrefix(d, strings.TrimSuffix(base, string(filepath.Separator))+string(filepath.Separator)) {
			parent := filepath.Dir(base)
			if parent == base {
				return nil, fmt.Errorf("%s and %s share no directory", dirs[0], d)
			}
			base = parent
		}
	}
	var out []unitypackage.Source
	for _, f := range files {
		rel, err := filepath.Rel(base, f)
		if err != nil {
			return nil, err
		}
		out = append(out, unitypackage.Source{File: f, Path: filepath.ToSlash(rel)})
	}
	return out, nil
}

// parseTexShape parses -shape: nil for 2d, else the grid of array:COLUMNSxROWS.
func ParseTexShape(s string) (*authorglb.TexArray, error) {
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
		return nil, clicore.Usagef("-shape must be 2d or array:COLUMNSxROWS such as array:4x2, got %q", s)
	}
	return &authorglb.TexArray{Columns: cols, Rows: rows}, nil
}

func printTexsettings(a *cliassemble2.App, rep authorglb.TexSettingsReport, preview bool) {
	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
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
			fmt.Fprintf(a.Stdout, "conflict: %s image %d is %s; set as %s\n", t.Model, t.Image, t.Conflict, t.Role)
		}
	}
	for _, s := range rep.Skipped {
		fmt.Fprintf(a.Stdout, "skipped: %s image %d: %s\n", s.Model, s.Image, s.Reason)
	}
	for _, n := range rep.Notes {
		fmt.Fprintf(a.Stdout, "note: %s\n", n)
	}
	fmt.Fprintf(a.Stdout, "texsettings (%s): %d texture(s) in %d model(s), %d conflict(s), wrote %d file(s)\n", rep.Engine, len(rep.Textures), len(rep.Models), rep.Conflicts, len(rep.Written))
}
