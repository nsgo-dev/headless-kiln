package mediatexwear

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported texunpack preset names.
const (
	TexUnpackPresetRGBA        = "rgba"
	TexUnpackPresetORM         = mediatexpack.TexPackPresetORM
	TexUnpackPresetRMA         = mediatexpack.TexPackPresetRMA
	TexUnpackPresetMRA         = mediatexpack.TexPackPresetMRA
	TexUnpackPresetUnityMask   = mediatexpack.TexPackPresetUnityMask
	TexUnpackPresetUnityURP    = mediatexpack.TexPackPresetUnityURP
	TexUnpackPresetAlbedoAlpha = mediatexpack.TexPackPresetAlbedoAlpha
)

// tunpMap is one map a packed layout holds: its role and the channels it is stored in, one for a grayscale map and "rgb" for a colour one.
type tunpMap struct {
	channels, role string
}

// tunpLayouts are the maps of each preset, in the order they are written.
var tunpLayouts = map[string][]tunpMap{
	TexUnpackPresetRGBA:        {{"r", "r"}, {"g", "g"}, {"b", "b"}, {"a", "a"}},
	TexUnpackPresetORM:         {{"r", "ao"}, {"g", "roughness"}, {"b", "metallic"}, {"a", "alpha"}},
	TexUnpackPresetRMA:         {{"r", "roughness"}, {"g", "metallic"}, {"b", "ao"}, {"a", "alpha"}},
	TexUnpackPresetMRA:         {{"r", "metallic"}, {"g", "roughness"}, {"b", "ao"}, {"a", "alpha"}},
	TexUnpackPresetUnityMask:   {{"r", "metallic"}, {"g", "ao"}, {"b", "detail"}, {"a", "smoothness"}},
	TexUnpackPresetUnityURP:    {{"r", "metallic"}, {"a", "smoothness"}},
	TexUnpackPresetAlbedoAlpha: {{"rgb", "albedo"}, {"a", "alpha"}},
}

// ParseTexUnpackPreset returns the canonical name of a preset; "" is rgba.
func ParseTexUnpackPreset(name string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(name))
	if p == "" {
		return TexUnpackPresetRGBA, nil
	}
	if _, ok := tunpLayouts[p]; !ok {
		return "", fmt.Errorf("unknown preset %q%s, want rgba, orm, rma, mra, unity-mask, unity-urp or albedo-alpha", name, mediatexpack.LayoutHint(name))
	}
	return p, nil
}

// TexUnpackOptions configures TexUnpack and TexUnpackFile.
type TexUnpackOptions struct {
	// Preset selects the channel layout, one of the TexUnpackPreset names; empty is "rgba".
	Preset string
	// Prefix is prepended to each output filename as "<prefix>_<role>.png".
	// In TexUnpackFile, an empty Prefix defaults to the input filename stem.
	Prefix string
	// Channels restricts output to a subset of "r", "g", "b", "a" (e.g. "rgb" or "rg").
	// Empty selects all channels (subject to SkipOpaqueAlpha).
	Channels string
	// Invert lists channels to invert as 255-v (e.g. "a" to convert Unity smoothness to roughness).
	Invert string
	// SkipOpaqueAlpha omits the alpha output when every pixel has A==255, unless "a" was explicitly requested in Channels or the preset stores smoothness or opacity in it.
	SkipOpaqueAlpha bool
	// EmitRoughness also writes the roughness of a preset that stores smoothness, its inverse.
	EmitRoughness bool
}

// DefaultTexUnpackOptions returns unpack options with standard game-dev defaults.
func DefaultTexUnpackOptions() TexUnpackOptions {
	return TexUnpackOptions{
		Preset:          TexUnpackPresetRGBA,
		SkipOpaqueAlpha: true,
	}
}

// TexUnpackChannel summarizes one unpacked map.
type TexUnpackChannel struct {
	Channel  string  `json:"channel"`
	Role     string  `json:"role"`
	Filename string  `json:"filename"`
	Path     string  `json:"path,omitempty"`
	Inverted bool    `json:"inverted"`
	Min      float64 `json:"min"`
	Max      float64 `json:"max"`
	Mean     float64 `json:"mean"`
}

// TexUnpackReport summarizes a completed packed-texture channel unpack pass.
type TexUnpackReport struct {
	Input        string             `json:"input,omitempty"`
	OutDir       string             `json:"outDir,omitempty"`
	Width        int                `json:"width"`
	Height       int                `json:"height"`
	Preset       string             `json:"preset"`
	WrittenCount int                `json:"writtenCount"`
	Channels     []TexUnpackChannel `json:"channels"`
}

type tunpResolved struct {
	preset          string
	prefix          string
	wantChannel     [4]bool
	explicitAlpha   bool
	invertChannel   [4]bool
	skipOpaqueAlpha bool
	emitRoughness   bool
}

// TexUnpack splits a packed RGBA texture into deterministic opaque *image.NRGBA maps, keyed by role name: grayscale (R=G=B=v, A=255), or the colour of a map that takes three channels.
func TexUnpack(img image.Image, opts TexUnpackOptions) (map[string]*image.NRGBA, TexUnpackReport, error) {
	if img == nil {
		return nil, TexUnpackReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexUnpackReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tunpResolveOptions(opts)
	if err != nil {
		return nil, TexUnpackReport{}, err
	}

	type output struct {
		tunpMap
		invert [4]bool
	}
	var outputs []output
	for _, m := range tunpLayouts[cfg.preset] {
		want := false
		for i := range len(m.channels) {
			want = want || cfg.wantChannel[tunpChannelIndex(m.channels[i])]
		}
		if !want {
			continue
		}
		// The alpha of a layout that keeps nothing there is worth a file only when it is not opaque.
		unused := m.role == "a" || m.role == "alpha" && cfg.preset != TexUnpackPresetAlbedoAlpha
		if unused && cfg.skipOpaqueAlpha && !cfg.explicitAlpha && tunpIsOpaqueAlpha(in, w, h) {
			continue
		}
		if m.role == "smoothness" && cfg.invertChannel[3] {
			m.role = "roughness"
		}
		outputs = append(outputs, output{m, cfg.invertChannel})
	}
	if cfg.emitRoughness {
		outputs = append(outputs, output{tunpMap{"a", "roughness"}, [4]bool{3: true}})
	}

	outMaps := make(map[string]*image.NRGBA, len(outputs))
	channels := make([]TexUnpackChannel, 0, len(outputs))
	for _, o := range outputs {
		// A grayscale map repeats its one channel.
		var src [3]int
		for c := range src {
			src[c] = tunpChannelIndex(o.channels[min(c, len(o.channels)-1)])
		}
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		var minU8, maxU8 uint8 = 255, 0
		var sum uint64
		for y := range h {
			sRow, dRow := y*in.Stride, y*dst.Stride
			for x := range w {
				for c, chIdx := range src {
					v := in.Pix[sRow+x*4+chIdx]
					if o.invert[chIdx] {
						v = 255 - v
					}
					minU8, maxU8 = min(minU8, v), max(maxU8, v)
					sum += uint64(v)
					dst.Pix[dRow+x*4+c] = v
				}
				dst.Pix[dRow+x*4+3] = 255
			}
		}
		outMaps[o.role] = dst
		channels = append(channels, TexUnpackChannel{
			Channel:  o.channels,
			Role:     o.role,
			Filename: tunpFilename(cfg.prefix, o.role),
			Inverted: o.invert[src[0]],
			Min:      tunpRound6(float64(minU8) / 255.0),
			Max:      tunpRound6(float64(maxU8) / 255.0),
			Mean:     tunpRound6(float64(sum) / (float64(3*w*h) * 255.0)),
		})
	}

	report := TexUnpackReport{
		Width:        w,
		Height:       h,
		Preset:       cfg.preset,
		WrittenCount: len(channels),
		Channels:     channels,
	}
	return outMaps, report, nil
}

// TexUnpackFile reads a packed image from inPath, unpacks its channels with
// TexUnpack, and atomically writes each grayscale PNG into outDir.
func TexUnpackFile(inPath, outDir string, opts TexUnpackOptions) (TexUnpackReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexUnpackReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outDir) == "" {
		return TexUnpackReport{}, fmt.Errorf("media: output directory is empty")
	}

	effectiveOpts := opts
	if strings.TrimSpace(effectiveOpts.Prefix) == "" {
		base := filepath.Base(inPath)
		effectiveOpts.Prefix = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if _, err := tunpResolveOptions(effectiveOpts); err != nil {
		return TexUnpackReport{}, err
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexUnpackReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexUnpackReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outMaps, report, err := TexUnpack(src, effectiveOpts)
	if err != nil {
		return TexUnpackReport{}, err
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return TexUnpackReport{}, fmt.Errorf("media: mkdir %s: %w", outDir, err)
	}

	for i := range report.Channels {
		ch := &report.Channels[i]
		outPath := filepath.Join(outDir, ch.Filename)
		if err := mediaexr.WritePNG(outPath, outMaps[ch.Role]); err != nil {
			return TexUnpackReport{}, err
		}
		ch.Path = outPath
	}

	report.Input = inPath
	report.OutDir = outDir
	return report, nil
}

func tunpResolveOptions(opts TexUnpackOptions) (tunpResolved, error) {
	preset, err := ParseTexUnpackPreset(opts.Preset)
	if err != nil {
		return tunpResolved{}, fmt.Errorf("media: %w", err)
	}

	prefix := strings.TrimSpace(opts.Prefix)
	if strings.ContainsAny(prefix, `/\`) || strings.Contains(prefix, "..") {
		return tunpResolved{}, fmt.Errorf("media: prefix %q must not contain path separators or '..'", opts.Prefix)
	}

	var want [4]bool
	explicitAlpha := false
	chSpec := strings.ToLower(strings.TrimSpace(opts.Channels))
	if chSpec == "" {
		want = [4]bool{true, true, true, true}
	} else {
		parsed, err := tunpParseChannelSet("channels", chSpec)
		if err != nil {
			return tunpResolved{}, err
		}
		want = parsed
		explicitAlpha = parsed[3]
	}

	var inv [4]bool
	invSpec := strings.ToLower(strings.TrimSpace(opts.Invert))
	if invSpec != "" {
		parsed, err := tunpParseChannelSet("invert", invSpec)
		if err != nil {
			return tunpResolved{}, err
		}
		inv = parsed
	}

	if opts.EmitRoughness {
		if preset != TexUnpackPresetUnityMask && preset != TexUnpackPresetUnityURP {
			return tunpResolved{}, fmt.Errorf("media: only the unity-mask and unity-urp presets store smoothness to make roughness of, not %s", preset)
		}
		if inv[3] {
			return tunpResolved{}, fmt.Errorf("media: inverting channel a already writes the roughness in place of the smoothness")
		}
	}

	return tunpResolved{
		preset:          preset,
		prefix:          prefix,
		wantChannel:     want,
		explicitAlpha:   explicitAlpha,
		invertChannel:   inv,
		skipOpaqueAlpha: opts.SkipOpaqueAlpha,
		emitRoughness:   opts.EmitRoughness,
	}, nil
}

func tunpChannelIndex(c byte) int { return strings.IndexByte("rgba", c) }

func tunpParseChannelSet(name, spec string) ([4]bool, error) {
	var set [4]bool
	for i := range len(spec) {
		switch spec[i] {
		case 'r':
			set[0] = true
		case 'g':
			set[1] = true
		case 'b':
			set[2] = true
		case 'a':
			set[3] = true
		default:
			return [4]bool{}, fmt.Errorf("media: %s contains invalid channel %q (want subset of r, g, b, a)", name, spec[i])
		}
	}
	return set, nil
}

func tunpFilename(prefix, role string) string {
	if prefix == "" {
		return role + ".png"
	}
	return prefix + "_" + role + ".png"
}

func tunpIsOpaqueAlpha(in *image.NRGBA, w, h int) bool {
	for y := range h {
		row := y * in.Stride
		for x := range w {
			if in.Pix[row+x*4+3] != 255 {
				return false
			}
		}
	}
	return true
}

func tunpRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
