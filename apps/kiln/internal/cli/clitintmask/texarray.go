package clitintmask

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/nsgo-game/pkg/ktx2"
)

// texarrayCommand stacks same-size layers into the sliced sheet engines import as a 2D texture array.
var TexarrayCommand = &cliassemble2.Command{
	Name:    "texarray",
	Args:    "[layer.png...]",
	Summary: "Stack same-size layer textures into a sliced sheet that engines import as a 2D texture array, with engine import settings, or into a KTX2 texture array",
	Define:  defineTexArray,
}

type texarrayLayer struct {
	Index  int    `json:"index"`
	File   string `json:"file"`
	Column int    `json:"column"`
	Row    int    `json:"row"`
}

type TexarrayResult struct {
	clicore.JSONResult
	Sheet       string          `json:"sheet"`
	Layout      string          `json:"layout"`
	Columns     int             `json:"columns"`
	Rows        int             `json:"rows"`
	Width       int             `json:"width"`
	Height      int             `json:"height"`
	LayerWidth  int             `json:"layerWidth"`
	LayerHeight int             `json:"layerHeight"`
	Channels    string          `json:"channels"`
	Role        string          `json:"role"`
	SRGB        bool            `json:"srgb"`
	Mipmaps     bool            `json:"mipmaps"`
	Layers      []texarrayLayer `json:"layers"`
	Engines     []string        `json:"engines,omitempty"`
	Written     []string        `json:"written,omitempty"`
	Notes       []string        `json:"notes,omitempty"`
	// UnityPackage is the .unitypackage -unitypackage wrote.
	UnityPackage string `json:"unityPackage,omitempty"`
}

func defineTexArray(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	var (
		ins     clicore.MultiFlag
		out     string
		layout  string
		mips    bool
		srgb    bool
		linear  bool
		normal  bool
		engines string
		outDir  string
		asJSON  bool
		unity   clikit.UnityPackage
	)
	fs.Var(&ins, "in", "layer `png` or quoted glob such as 'layer*.png' (sorted by name); further layers follow as arguments, or repeat -in; layers keep the order given")
	fs.StringVar(&out, "o", "", "output `file` (required): a .png sheet, or a .ktx2 2D texture array with one RGBA8 layer per input, which takes no -engine or -layout")
	fs.StringVar(&layout, "layout", mediatexdelight.TexArrayLayoutColumns, "sheet `layout`: columns (one row), rows (one column) or grid (the factor pair of the layer count closest to square)")
	fs.BoolVar(&mips, "mips", true, "give each slice mipmaps: the engines generate them on import, and a .ktx2 holds them")
	fs.BoolVar(&srgb, "srgb", false, "the layers are sRGB color (the default when the PNGs carry no linear tag)")
	fs.BoolVar(&linear, "linear", false, "the layers are linear data such as ORM or masks")
	fs.BoolVar(&normal, "normal", false, "the layers are tangent-space normal maps (linear, in each engine's normal format)")
	fs.StringVar(&engines, "engine", "", "comma-separated `engines` to write import settings for beside the sheet: unity (.meta), godot (.import), unreal (<sheet>_texarray.py building a Texture2DArray from the layer textures) or nsgo (.import.yaml, cutting the sheet into a texture array)")
	fs.StringVar(&outDir, "out-dir", "", "`directory` to write the sheet and its settings into; -o is then a file name inside it")
	unity.Define(fs, "-engine unity: also pack the sheet with its .meta into this .unitypackage `file`", "-unitypackage: project `folder` the sheet goes in (default Assets/Kiln/<-o file name>)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if out == "" {
			return clicore.Usagef("texarray needs -o <out.png>")
		}
		asKTX2 := false
		switch strings.ToLower(filepath.Ext(out)) {
		case ".png":
		case ".ktx2":
			asKTX2 = true
		default:
			return clicore.Usagef("-o must end in .png or .ktx2, got %q", out)
		}
		if outDir != "" {
			if filepath.IsAbs(out) || strings.ContainsAny(out, `/\`) {
				return clicore.Usagef("with -out-dir, -o must be a file name, got %q", out)
			}
			out = filepath.Join(outDir, out)
		}
		if !slices.Contains(mediatexdelight.TexArrayLayouts, layout) {
			return clicore.Usagef("-layout must be one of %s, got %q", strings.Join(mediatexdelight.TexArrayLayouts, ", "), layout)
		}
		if (srgb && linear) || (srgb && normal) || (linear && normal) {
			return clicore.Usagef("-srgb, -linear and -normal exclude each other")
		}
		engineList, err := parseTexArrayEngines(engines)
		if err != nil {
			return err
		}
		if asKTX2 && (len(engineList) > 0 || unity.File != "") {
			return clicore.Usagef("-o %s: engine import settings are for a .png sheet; a .ktx2 texture array is imported as it is", out)
		}
		if asKTX2 && layout != mediatexdelight.TexArrayLayoutColumns {
			return clicore.Usagef("-layout arranges a .png sheet; a .ktx2 texture array has no layout")
		}
		if err := unity.Check(slices.Contains(engineList, authorglb.TexEngineUnity), "-engine unity", "Assets/Kiln/"+strings.TrimSuffix(filepath.Base(out), filepath.Ext(out))); err != nil {
			return err
		}
		if len(ins) > 1 && len(args) > 0 {
			return clicore.Usagef("give layers either as repeated -in or after one -in, not both: the order would be ambiguous")
		}
		paths, err := expandTexArrayInputs(append(slices.Clone([]string(ins)), args...))
		if err != nil {
			return err
		}
		if len(paths) == 0 {
			return clicore.Usagef("texarray needs layers: -in layer0.png layer1.png ... or -in 'layer*.png'")
		}

		layers, channels, tag, err := loadTexArrayLayers(paths)
		if err != nil {
			return err
		}
		role, notes, err := texArrayRole(srgb, linear, normal, tag)
		if err != nil {
			return err
		}
		if asKTX2 && strings.HasSuffix(channels, "16") {
			return fmt.Errorf("texarray: the layers are %s, but a .ktx2 texture array holds 8-bit RGBA layers; write a .png sheet to keep 16 bits", channels)
		}
		if dir := filepath.Dir(out); dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return fmt.Errorf("create output directory %s: %w", dir, err)
			}
		}
		lw, lh := layers[0].Bounds().Dx(), layers[0].Bounds().Dy()
		cols, rows, width, height := len(layers), 1, lw, lh
		if asKTX2 {
			layout = TexArrayLayoutKTX2
			data, err := ktx2.EncodeArray(layers, ktx2.Options{Mipmaps: mips, SRGB: role == authorglb.TexRoleColor})
			if err != nil {
				return fmt.Errorf("texarray: %w", err)
			}
			if err := mediaexr.WriteFile(out, data); err != nil {
				return err
			}
		} else {
			if cols, rows, err = mediatexdelight.TexArrayGrid(layout, len(layers)); err != nil {
				return err
			}
			sheet, err := mediatexdelight.PackTexArray(layers, cols, rows)
			if err != nil {
				return err
			}
			width, height = sheet.Bounds().Dx(), sheet.Bounds().Dy()
			if err := mediaexr.WritePNG(out, sheet); err != nil {
				return err
			}
		}
		doc := TexarrayResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "texarray"},
			Sheet:      out,
			Layout:     layout,
			Columns:    cols, Rows: rows,
			Width: width, Height: height,
			LayerWidth: lw, LayerHeight: lh,
			Channels: channels,
			Role:     role,
			SRGB:     role == authorglb.TexRoleColor,
			Mipmaps:  mips,
			Engines:  engineList,
			Notes:    notes,
		}
		for i, p := range paths {
			doc.Layers = append(doc.Layers, texarrayLayer{Index: i, File: p, Column: i % cols, Row: i / cols})
		}
		for _, e := range engineList {
			rep, err := authorglb.TexSettings([]string{out}, authorglb.TexSettingsOptions{
				Engine:    e,
				Array:     &authorglb.TexArray{Columns: cols, Rows: rows, LayerFiles: paths},
				Role:      role,
				NoMipmaps: !mips,
			})
			if err != nil {
				return err
			}
			doc.Written = append(doc.Written, rep.Written...)
			for _, n := range rep.Notes {
				doc.Notes = append(doc.Notes, e+": "+n)
			}
		}
		if unity.File != "" {
			if err := unity.Pack(filepath.Dir(out), []string{filepath.Base(out)}); err != nil {
				return fmt.Errorf("texarray: %w", err)
			}
			doc.UnityPackage = unity.File
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			if asKTX2 {
				fmt.Fprintf(w, "stacked %d %dx%d %s layers into a KTX2 texture array (%s) -> %s\n", len(paths), lw, lh, channels, role, out)
			} else {
				fmt.Fprintf(w, "stacked %d %dx%d %s layers into a %dx%d sheet (%d columns x %d rows, %s) -> %s\n", len(paths), lw, lh, channels, doc.Width, doc.Height, cols, rows, role, out)
			}
			for _, l := range doc.Layers {
				fmt.Fprintf(w, "  slice %d (column %d, row %d): %s\n", l.Index, l.Column, l.Row, l.File)
			}
			for _, p := range doc.Written {
				fmt.Fprintf(w, "  wrote %s\n", p)
			}
			if doc.UnityPackage != "" {
				fmt.Fprintf(w, "  wrote %s\n", doc.UnityPackage)
			}
			for _, n := range doc.Notes {
				fmt.Fprintf(w, "note: %s\n", n)
			}
		})
	}
}

// TexArrayLayoutKTX2 is the layout a .ktx2 output reports: one layer of the KTX2 texture array per input, in Columns, with Width and Height a layer's size.
const TexArrayLayoutKTX2 = "ktx2-array"

// parseTexArrayEngines splits -engine into known engines, in the order given and without repeats.
func parseTexArrayEngines(s string) ([]string, error) {
	var out []string
	for e := range strings.SplitSeq(s, ",") {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" {
			continue
		}
		if !slices.Contains(authorglb.TexEngines, e) {
			return nil, clicore.Usagef("-engine: %q must be one of %s", e, strings.Join(authorglb.TexEngines, ", "))
		}
		if !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	return out, nil
}

// expandTexArrayInputs expands glob patterns, each into its matches sorted by name, and keeps other paths in order.
func expandTexArrayInputs(in []string) ([]string, error) {
	var out []string
	for _, p := range in {
		if !strings.ContainsAny(p, "*?[") {
			out = append(out, p)
			continue
		}
		matches, err := filepath.Glob(p)
		if err != nil {
			return nil, clicore.Usagef("-in %q: %v", p, err)
		}
		if len(matches) == 0 {
			return nil, fmt.Errorf("-in %q matches no files", p)
		}
		slices.Sort(matches)
		out = append(out, matches...)
	}
	for _, p := range out {
		if !strings.EqualFold(filepath.Ext(p), ".png") {
			return nil, clicore.Usagef("layer %q must be a .png image", p)
		}
	}
	return out, nil
}

// loadTexArrayLayers decodes the layers and checks that they share one size, channel layout and color-space tag, which it returns ("" when no layer is tagged).
func loadTexArrayLayers(paths []string) ([]image.Image, string, string, error) {
	layers := make([]image.Image, len(paths))
	var channels, tag, tagFile string
	for i, p := range paths {
		img, err := decodePNGSprite(p)
		if err != nil {
			return nil, "", "", err
		}
		c, err := mediatexdelight.TexArrayChannels(img)
		if err != nil {
			return nil, "", "", fmt.Errorf("%s: %w", p, err)
		}
		if i == 0 {
			channels = c
		} else {
			if s, s0 := img.Bounds().Size(), layers[0].Bounds().Size(); s != s0 {
				return nil, "", "", fmt.Errorf("texarray: %s is %dx%d but %s is %dx%d; every layer must be the same size", p, s.X, s.Y, paths[0], s0.X, s0.Y)
			}
			if c != channels {
				return nil, "", "", fmt.Errorf("texarray: %s is %s but %s is %s; every layer must have the same channels and bit depth", p, c, paths[0], channels)
			}
		}
		t, err := PngColorTag(p)
		if err != nil {
			return nil, "", "", err
		}
		if t != "" {
			if tag != "" && t != tag {
				return nil, "", "", fmt.Errorf("texarray: %s is tagged %s but %s is tagged %s; every layer must be in one color space", p, t, tagFile, tag)
			}
			tag, tagFile = t, p
		}
		layers[i] = img
	}
	return layers, channels, tag, nil
}

// texArrayRole picks the role from the flags, else from the layers' color-space tag, and notes a flag that overrides the tag.
func texArrayRole(srgb, linear, normal bool, tag string) (string, []string, error) {
	var role string
	switch {
	case normal:
		role = authorglb.TexRoleNormal
	case linear:
		role = authorglb.TexRoleData
	case srgb:
		role = authorglb.TexRoleColor
	case tag == "linear":
		return authorglb.TexRoleData, nil, nil
	default:
		return authorglb.TexRoleColor, nil, nil
	}
	if (tag == "linear" && role == authorglb.TexRoleColor) || (tag == "srgb" && role != authorglb.TexRoleColor) {
		return role, []string{fmt.Sprintf("the layers are tagged %s, which the flag overrides for import", tag)}, nil
	}
	return role, nil, nil
}

// pngColorTag reads a PNG's color-space chunks before its image data: "srgb" for an sRGB chunk or a gAMA of 1/2.2, "linear" for a gAMA of 1.0, "gamma <g>" for another gAMA, and "" for none.
func PngColorTag(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sig := []byte("\x89PNG\r\n\x1a\n")
	if !bytes.HasPrefix(data, sig) {
		return "", fmt.Errorf("texarray: %s is not a PNG file", path)
	}
	gamma := ""
	for off := len(sig); off+8 <= len(data); {
		n := int(binary.BigEndian.Uint32(data[off:]))
		typ := string(data[off+4 : off+8])
		body := off + 8
		if n < 0 || body+n > len(data) {
			break
		}
		switch typ {
		case "sRGB":
			return "srgb", nil
		case "gAMA":
			if n == 4 {
				switch g := binary.BigEndian.Uint32(data[body:]); {
				case g == 100000:
					gamma = "linear"
				case g >= 45000 && g <= 46000:
					gamma = "srgb"
				default:
					gamma = fmt.Sprintf("gamma %.5f", float64(g)/100000)
				}
			}
		case "IDAT", "IEND":
			return gamma, nil
		}
		off = body + n + 4
	}
	return gamma, nil
}
