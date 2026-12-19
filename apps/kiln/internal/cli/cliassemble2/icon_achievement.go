package cliassemble2

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaachieve"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
)

// achievementFlags are the flags of kiln icon -achievement.
type achievementFlags struct {
	manifest  string
	platform  string
	sizes     string
	format    string
	locked    string
	lockGlyph bool
	sheet     string
}

func defineAchievementFlags(fs *flag.FlagSet, f *achievementFlags) {
	fs.StringVar(&f.manifest, "achievement", "", "achievement manifest `file` (YAML or JSON, keys in kiln spec achievements): draw each achievement's unlocked and locked icons at -platform's sizes into -out-dir, with achievements.json listing them; -rarity is the default rarity")
	fs.StringVar(&f.platform, "platform", mediaachieve.PresetSteam, "achievement store `preset`: steam (256x256, <id>_ACHIEVED and <id>_UNACHIEVED), xbox (1920x1080 PNG), playstation (240x240 PNG) or generic (256, 128 and 64)")
	fs.StringVar(&f.sizes, "sizes", "", "comma-separated achievement icon `sizes`, each N or WxH, replacing -platform's; more than one adds _<W>x<H> to the names")
	fs.StringVar(&f.format, "format", "", "achievement icon `format`, png or jpg (steam and generic only; default png)")
	fs.StringVar(&f.locked, "locked", mediaachieve.LockedGray, "locked achievement `look`: gray (no colour, darker), dim (a little colour, darker still) or silhouette (the item's shape in near black)")
	fs.BoolVar(&f.lockGlyph, "lock-glyph", false, "draw a padlock badge on locked achievement icons")
	fs.StringVar(&f.sheet, "sheet", "", "also write a contact sheet PNG `file` of every achievement, unlocked beside locked, at the first size")
}

// checkUnused refuses the achievement flags without -achievement.
func (f achievementFlags) checkUnused(fs *flag.FlagSet) error {
	var err error
	fs.Visit(func(fl *flag.Flag) {
		switch fl.Name {
		case "platform", "sizes", "format", "locked", "lock-glyph", "sheet":
			err = clicore.Usagef("-%s needs -achievement", fl.Name)
		}
	})
	return err
}

// achievementRender is what kiln icon's other flags give every achievement's render.
type achievementRender struct {
	assetRoot             string
	ss, msaa              int
	device                string
	vars                  clicore.ModelVars
	json                  bool
	target                string
	isoIDs, hideIDs       []string
	preset                string
	studioRotate          float64
	yaw, pitch, roll, fov float64
	icon                  mediatexdelight.IconOptions
	rarity                string
	outDir                string
}

func (a *App) runAchievements(f achievementFlags, r achievementRender) error {
	preset, err := mediaachieve.LookupPreset(f.platform)
	if err != nil {
		return clicore.Usagef("-platform %v", err)
	}
	sizes := preset.Sizes
	if f.sizes != "" {
		if sizes, err = mediaachieve.ParseSizes(f.sizes); err != nil {
			return clicore.Usagef("-sizes: %v", err)
		}
	}
	if err := preset.CheckSizes(sizes); err != nil {
		return clicore.Usagef("-sizes: %v", err)
	}
	format, err := preset.CheckFormat(f.format)
	if err != nil {
		return clicore.Usagef("-format: %v", err)
	}
	look, err := mediaachieve.ParseLocked(f.locked)
	if err != nil {
		return clicore.Usagef("-locked %v", err)
	}
	if f.sheet != "" && !strings.EqualFold(filepath.Ext(f.sheet), ".png") {
		return clicore.Usagef("-sheet writes a .png file, got %q", f.sheet)
	}
	data, err := os.ReadFile(f.manifest)
	if err != nil {
		return err
	}
	m, err := mediaachieve.ParseManifest(f.manifest, data)
	if err != nil {
		return clicore.Usagef("%v", err)
	}
	outDir := r.outDir
	if outDir == "" {
		stem := strings.TrimSuffix(filepath.Base(f.manifest), filepath.Ext(f.manifest))
		outDir = filepath.Join("out", strings.TrimSuffix(stem, ".achievements")+"-achievements")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}

	doc := clicore.AchievementResult{
		JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "icon", Diagnostics: []diag.Diagnostic{}},
		Manifest:   f.manifest,
		OutDir:     outDir,
		Output: mediaachieve.Output{
			Platform: preset.Name, Format: format, Locked: look, LockGlyph: f.lockGlyph,
			Achievements: []mediaachieve.OutputEntry{}, Sheet: f.sheet, GOARCH: runtime.GOARCH,
		},
	}
	for _, s := range sizes {
		doc.Sizes = append(doc.Sizes, s.String())
	}
	c := &clicore.Common{
		AssetRoot: r.assetRoot, Ss: r.ss, Msaa: r.msaa, Fxaa: "auto", FxaaMode: rendercore.FXAAAuto,
		Device: r.device, Json: r.json, Renders: true, Vars: r.vars,
	}
	finish := func() error {
		diag.Sort(doc.Diagnostics)
		if c.Pinned != nil {
			doc.DeviceDoc = clicore.DeviceDocOf(*c.Pinned)
		}
		return a.Finish(r.json, &doc, &doc.JSONResult)
	}

	baseDir := filepath.Dir(f.manifest)
	var tiles []mediaachieve.SheetTile
	for _, e := range m.Achievements {
		st := mediaachieve.StyleOf(e, r.rarity)
		at := fmt.Sprintf("%s:%d:%d: achievement %q", f.manifest, e.Line, e.Column, e.ID)
		key, src := e.Source()
		if src != "" && !filepath.IsAbs(src) {
			src = filepath.Join(baseDir, src)
		}
		itemEdge := 0
		for _, s := range sizes {
			itemEdge = max(itemEdge, mediaachieve.ItemEdge(s, st.Frame))
		}
		var raw *image.RGBA
		switch key {
		case "image":
			img, err := climesh.DecodeImageFile(src)
			if err != nil {
				return fmt.Errorf("%s image: %w", at, err)
			}
			raw = image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
			draw.Draw(raw, raw.Rect, img, img.Bounds().Min, draw.Src)
		case "model", "scene":
			isModel := clispatial.IsModelFile(src)
			if key == "model" && !isModel {
				return clicore.Usagef("%s: model %s is not a *.glb, *.sculpt.yaml, *.cad.yaml or *.assembly.yaml file; a scene goes in scene", at, e.Model)
			}
			if key == "scene" && isModel {
				return clicore.Usagef("%s: scene %s is a model file; it goes in model", at, e.Scene)
			}
			if err := clibakemaps.RequireModelVars(c.Vars, src); err != nil {
				return err
			}
			if itemEdge*r.ss > clicore.MaxEdge {
				return clicore.Usagef("an item %dx%d with -ss %d renders larger than %dx%d; lower -sizes or -ss", itemEdge, itemEdge, r.ss, clicore.MaxEdge, clicore.MaxEdge)
			}
			c.Size = clicore.Size{W: itemEdge, H: itemEdge}
			img, ds, _, err := a.RenderIconSubject(src, c, r.target, r.isoIDs, r.hideIDs, r.preset, r.studioRotate, r.yaw, r.pitch, r.roll, r.fov, itemEdge)
			if err != nil {
				return fmt.Errorf("%s %s: %w", at, key, err)
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(ds) {
				return finish()
			}
			raw = img
		}

		entry := mediaachieve.OutputEntry{ID: e.ID, Name: e.Name, Hidden: e.Hidden, Rarity: st.Rarity, Frame: st.Frame, Source: e.Model + e.Scene + e.Image}
		for si, size := range sizes {
			ie := mediaachieve.ItemEdge(size, st.Frame)
			var item *image.RGBA
			if raw != nil {
				opts := r.icon
				opts.Size = ie
				if opts.Outline > 0 {
					opts.Outline = max(1, int(math.Round(float64(opts.Outline)*float64(ie)/float64(itemEdge))))
				}
				item, _ = mediatexdelight.ComposeIcon(raw, opts)
			}
			var unlocked, locked *image.RGBA
			unlockedPlaceholder := item == nil
			if unlockedPlaceholder {
				unlocked = mediaachieve.Hidden(size, st)
			} else {
				unlocked = mediaachieve.Unlocked(item, size, st)
			}
			if e.Hidden {
				locked = mediaachieve.Hidden(size, st)
			} else {
				locked = mediaachieve.Locked(item, size, st, look, f.lockGlyph)
			}
			for _, v := range []struct {
				variant     string
				img         *image.RGBA
				placeholder bool
			}{{mediaachieve.VariantUnlocked, unlocked, unlockedPlaceholder}, {mediaachieve.VariantLocked, locked, e.Hidden}} {
				name := preset.FileName(e.ID, v.variant, size, len(sizes), format)
				path := filepath.Join(outDir, name)
				hash, err := writeAchievementIcon(path, v.img, format)
				if err != nil {
					return err
				}
				entry.Files = append(entry.Files, mediaachieve.OutputFile{Variant: v.variant, File: name, Width: size.W, Height: size.H, Placeholder: v.placeholder, PixelHash: hash})
				if !r.json {
					fmt.Fprintln(a.Stdout, path)
				}
			}
			if si == 0 && f.sheet != "" {
				label := e.Name
				if label == "" {
					label = e.ID
				}
				lockedLabel := "LOCKED"
				if e.Hidden {
					lockedLabel = "HIDDEN"
				}
				tiles = append(tiles, mediaachieve.SheetTile{Img: unlocked, Label: label}, mediaachieve.SheetTile{Img: locked, Label: lockedLabel})
			}
		}
		doc.Achievements = append(doc.Achievements, entry)
	}

	if f.sheet != "" {
		sheet := mediaachieve.Sheet(tiles, mediaachieve.SheetColumns(len(m.Achievements)))
		if err := climesh.WritePNGFile(f.sheet, sheet); err != nil {
			return err
		}
		if !r.json {
			fmt.Fprintln(a.Stdout, f.sheet)
		}
	}
	listing, err := json.MarshalIndent(doc.Output, "", "  ")
	if err != nil {
		return err
	}
	listPath := filepath.Join(outDir, "achievements.json")
	if err := mediaexr.WriteFileAtomic(listPath, func(w io.Writer) error {
		_, err := w.Write(append(listing, '\n'))
		return err
	}); err != nil {
		return err
	}
	if !r.json {
		fmt.Fprintln(a.Stdout, listPath)
	}
	return finish()
}

// writeAchievementIcon writes img as format, flattened onto black for JPEG, and returns the hash of the pixels written.
func writeAchievementIcon(path string, img *image.RGBA, format string) (string, error) {
	if format == mediaachieve.FormatJPG {
		img = mediaachieve.Flatten(img, color.RGBA{A: 255})
		return renderanime.PixelHash(img), mediaexr.WriteFileAtomic(path, func(w io.Writer) error {
			return jpeg.Encode(w, img, &jpeg.Options{Quality: 92})
		})
	}
	return renderanime.PixelHash(img), climesh.WritePNGFile(path, img)
}
