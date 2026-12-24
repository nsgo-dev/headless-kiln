package authorglb

import (
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
)

// godotMaxSlices is the largest slices/horizontal or slices/vertical Godot's layered importer accepts.
const godotMaxSlices = 256

// texArraySettings writes the engine's import settings for texture array sheets, with the role, grid and mipmaps of opts.
func texArraySettings(paths []string, engine string, targets []TexTarget, opts TexSettingsOptions) (TexSettingsReport, error) {
	arr := *opts.Array
	if arr.Columns < 1 || arr.Rows < 1 {
		return TexSettingsReport{}, fmt.Errorf("texsettings: an array needs at least one column and one row, got %dx%d", arr.Columns, arr.Rows)
	}
	if engine == TexEngineNSGo && arr.Columns*arr.Rows > importsettings.MaxTextureArrayLayers {
		return TexSettingsReport{}, fmt.Errorf("texsettings: NSGo Game imports at most %d layers, got %dx%d", importsettings.MaxTextureArrayLayers, arr.Columns, arr.Rows)
	}
	if engine == TexEngineGodot && (arr.Columns > godotMaxSlices || arr.Rows > godotMaxSlices) {
		return TexSettingsReport{}, fmt.Errorf("texsettings: Godot imports at most %d slices across and down, got %dx%d", godotMaxSlices, arr.Columns, arr.Rows)
	}
	if n := len(arr.LayerFiles); n != 0 && n != arr.Columns*arr.Rows {
		return TexSettingsReport{}, fmt.Errorf("texsettings: %d layer files for a %dx%d array", n, arr.Columns, arr.Rows)
	}
	role := opts.Role
	if role == "" {
		role = TexRoleColor
	}
	if !slices.Contains([]string{TexRoleColor, TexRoleNormal, TexRoleData}, role) {
		return TexSettingsReport{}, fmt.Errorf("texsettings: role %q must be color, normal or data", role)
	}
	rep := TexSettingsReport{Engine: engine, Targets: targets, Models: []string{}, Textures: []TexSettingsTexture{}, Written: []string{}}
	for _, p := range paths {
		if ext := strings.ToLower(filepath.Ext(p)); ext != ".png" && ext != ".jpg" && ext != ".jpeg" {
			return rep, fmt.Errorf("texsettings: array sheet %s is not a .png or .jpg file", p)
		}
		f, err := os.Open(p)
		if err != nil {
			return rep, err
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			return rep, fmt.Errorf("texsettings: decode %s: %w", p, err)
		}
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		if w%arr.Columns != 0 || h%arr.Rows != 0 {
			return rep, fmt.Errorf("texsettings: %s is %dx%d, which does not divide into %dx%d equal slices", p, w, h, arr.Columns, arr.Rows)
		}
		o, ok := img.(interface{ Opaque() bool })
		t := TexSettingsTexture{File: p, Width: w, Height: h, Role: role, SRGB: role == TexRoleColor, Alpha: !ok || !o.Opaque(), noMips: opts.NoMipmaps}
		a := arr
		t.Array = &a
		for _, tg := range targets {
			format := TexTargetFormat(tg.Format, t.Alpha)
			t.Targets = append(t.Targets, TexTargetSetting{Name: tg.Name, Format: format, EngineFormat: TexEngineFormat(engine, t, tg.Name, format, targets), MaxSize: tg.MaxSize})
		}
		if opts.Preview {
			if err := texSettingsPreview(&t); err != nil {
				return rep, err
			}
		}
		rep.Textures = append(rep.Textures, t)
	}
	written, err := texSettingsWrite(engine, "", rep.Textures, targets)
	if err != nil {
		return rep, err
	}
	rep.Written = append(rep.Written, written...)
	slices.Sort(rep.Written)
	rep.Notes = texArrayNotes(engine, rep.Textures, targets, opts.NoMipmaps)
	return rep, nil
}

// texArrayNotes lists what the engine cannot express of an array sheet's settings.
func texArrayNotes(engine string, texs []TexSettingsTexture, targets []TexTarget, noMips bool) []string {
	var notes []string
	switch engine {
	case TexEngineNSGo:
		notes = append(notes, texSettingsNotes(engine, texs, targets)...)
	case TexEngineUnity:
		notes = append(notes, texSettingsNotes(engine, texs, targets)...)
	case TexEngineUnreal:
		if slices.ContainsFunc(texs, func(t TexSettingsTexture) bool { return len(t.Array.LayerFiles) == 0 }) {
			notes = append(notes, "Unreal builds a Texture2DArray from separate layer textures, not from a sheet: kiln texarray -engine unreal writes the script from its layer images")
		} else {
			notes = append(notes, "import each layer image as a Texture2D before running the _texarray.py script")
		}
		notes = append(notes, texSettingsNotes(engine, texs, targets)...)
	case TexEngineGodot:
		notes = append(notes, "Godot's layered importer has one quality for every platform and no size limit: high_quality follows the desktop target")
		if noMips {
			notes = append(notes, "Godot generates mipmaps for every VRAM-compressed texture array, so mipmaps/generate=false has no effect")
		}
	}
	return notes
}
