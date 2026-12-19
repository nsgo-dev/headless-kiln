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
	TexUnpackPresetRGBA    = "rgba"
	TexUnpackPresetORM     = "orm"
	TexUnpackPresetMaskMap = "maskmap"
	TexUnpackPresetMRA     = "mra"
)

// TexUnpackOptions configures TexUnpack and TexUnpackFile.
type TexUnpackOptions struct {
	// Preset selects the channel role naming scheme: "rgba", "orm", "maskmap", or "mra".
	// Empty defaults to "rgba".
	Preset string
	// Prefix is prepended to each output filename as "<prefix>_<role>.png".
	// In TexUnpackFile, an empty Prefix defaults to the input filename stem.
	Prefix string
	// Channels restricts output to a subset of "r", "g", "b", "a" (e.g. "rgb" or "rg").
	// Empty selects all channels (subject to SkipOpaqueAlpha).
	Channels string
	// Invert lists channels to invert as 255-v (e.g. "a" to convert Unity smoothness to roughness).
	Invert string
	// SkipOpaqueAlpha omits the alpha output when every pixel has A==255, unless
	// "a" was explicitly requested in Channels or Preset is "maskmap".
	SkipOpaqueAlpha bool
}

// DefaultTexUnpackOptions returns unpack options with standard game-dev defaults.
func DefaultTexUnpackOptions() TexUnpackOptions {
	return TexUnpackOptions{
		Preset:          TexUnpackPresetRGBA,
		SkipOpaqueAlpha: true,
	}
}

// TexUnpackChannel summarizes one unpacked grayscale channel map.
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
}

// TexUnpack splits a packed RGBA texture into deterministic opaque grayscale
// *image.NRGBA channel maps (R=G=B=v, A=255), keyed by role name.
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

	// Determine whether the alpha channel is uniformly opaque (A == 255).
	opaqueAlpha := true
	if cfg.wantChannel[3] && cfg.skipOpaqueAlpha && !cfg.explicitAlpha && cfg.preset != TexUnpackPresetMaskMap {
		opaqueAlpha = tunpIsOpaqueAlpha(in, w, h)
	}

	channelKeys := [4]string{"r", "g", "b", "a"}
	roles := tunpPresetRoles(cfg.preset, cfg.invertChannel[3])

	outMaps := make(map[string]*image.NRGBA, 4)
	channels := make([]TexUnpackChannel, 0, 4)
	n := float64(w * h)

	for chIdx := range 4 {
		if !cfg.wantChannel[chIdx] {
			continue
		}
		if chIdx == 3 && cfg.skipOpaqueAlpha && !cfg.explicitAlpha && cfg.preset != TexUnpackPresetMaskMap && opaqueAlpha {
			continue
		}

		inv := cfg.invertChannel[chIdx]
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		var minU8 uint8 = 255
		var maxU8 uint8 = 0
		var sum uint64

		for y := range h {
			sRow := y * in.Stride
			dRow := y * dst.Stride
			for x := range w {
				v := in.Pix[sRow+x*4+chIdx]
				if inv {
					v = 255 - v
				}
				if v < minU8 {
					minU8 = v
				}
				if v > maxU8 {
					maxU8 = v
				}
				sum += uint64(v)

				dOff := dRow + x*4
				dst.Pix[dOff+0] = v
				dst.Pix[dOff+1] = v
				dst.Pix[dOff+2] = v
				dst.Pix[dOff+3] = 255
			}
		}

		role := roles[chIdx]
		filename := tunpFilename(cfg.prefix, role)
		outMaps[role] = dst
		channels = append(channels, TexUnpackChannel{
			Channel:  channelKeys[chIdx],
			Role:     role,
			Filename: filename,
			Inverted: inv,
			Min:      tunpRound6(float64(minU8) / 255.0),
			Max:      tunpRound6(float64(maxU8) / 255.0),
			Mean:     tunpRound6(float64(sum) / (n * 255.0)),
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
	preset := strings.ToLower(strings.TrimSpace(opts.Preset))
	if preset == "" {
		preset = TexUnpackPresetRGBA
	}
	switch preset {
	case TexUnpackPresetRGBA, TexUnpackPresetORM, TexUnpackPresetMaskMap, TexUnpackPresetMRA:
	default:
		return tunpResolved{}, fmt.Errorf("media: unknown preset %q (want rgba, orm, maskmap, or mra)", opts.Preset)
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

	return tunpResolved{
		preset:          preset,
		prefix:          prefix,
		wantChannel:     want,
		explicitAlpha:   explicitAlpha,
		invertChannel:   inv,
		skipOpaqueAlpha: opts.SkipOpaqueAlpha,
	}, nil
}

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

func tunpPresetRoles(preset string, invertA bool) [4]string {
	switch preset {
	case TexUnpackPresetORM:
		return [4]string{"ao", "roughness", "metallic", "alpha"}
	case TexUnpackPresetMaskMap:
		alphaRole := "smoothness"
		if invertA {
			alphaRole = "roughness"
		}
		return [4]string{"metallic", "ao", "detail", alphaRole}
	case TexUnpackPresetMRA:
		return [4]string{"metallic", "roughness", "ao", "alpha"}
	default:
		return [4]string{"r", "g", "b", "a"}
	}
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
