package clitintmask

import (
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
)

var TexvolumeCommand = &cliassemble2.Command{
	Name:    "texvolume",
	Summary: "Generate seamlessly tileable 3D noise volumes for volumetric clouds, fog and smoke detail: Nubis-style Perlin-Worley shape and Worley detail volumes, curl distortion and a cloud weather map",
	Define:  defineTexVolume,
	Out:     clikit.OutFolder,
}

const (
	texvolumeNubis       = "nubis"
	texvolumeMaxSide     = 256
	texvolumeWeatherFreq = 4
)

// texvolumeTypes are the noises -type takes, in the order the help lists them.
var texvolumeTypes = append([]string{texvolumeNubis}, mediatrimsheet.VolumeNoiseTypes...)

// texvolumeFormats are the encodings -format takes, in the order the help lists them.
var texvolumeFormats = []string{"slices-png", "raw-half", "raw-float"}

// texvolumeMeta is volume.json: each texture, what its channels hold and how to load it so it keeps tiling.
type TexvolumeMeta struct {
	Version   int                `json:"version"`
	Type      string             `json:"type"`
	Seed      int64              `json:"seed"`
	Format    string             `json:"format"`
	Sampling  string             `json:"sampling"`
	Tiling    string             `json:"tiling"`
	AxisOrder []string           `json:"axisOrder"`
	Textures  []texvolumeTexture `json:"textures"`
	Weather   *texvolumeWeather  `json:"weather,omitempty"`
}

// texvolumeTexture is one file; Encoding turns a stored value back into the channel's: value = stored * scale + offset.
type texvolumeTexture struct {
	Name       string                 `json:"name"`
	File       string                 `json:"file"`
	Resolution [3]int                 `json:"resolution"`
	Channels   []texvolumeChannel     `json:"channels"`
	Encoding   clispatial.SdfEncoding `json:"encoding"`
	Atlas      *clispatial.SdfAtlas   `json:"atlas,omitempty"`
	Unity      string                 `json:"unity"`
	Unreal     string                 `json:"unreal"`
}

// texvolumeChannel is one component of a texture. Octaves lists each octave's cell count along X, Y and Z; octave o weighs 2^-o.
type texvolumeChannel struct {
	Channel   string   `json:"channel"`
	Noise     string   `json:"noise"`
	Meaning   string   `json:"meaning,omitempty"`
	Range     [2]int   `json:"range"`
	Frequency int      `json:"frequency"`
	Octaves   [][3]int `json:"octaves"`
	Seed      int64    `json:"seed"`
}

// texvolumeWeather is the -weather map; File is relative to volume.json when it can be.
type texvolumeWeather struct {
	File      string            `json:"file"`
	Size      int               `json:"size"`
	Frequency int               `json:"frequency"`
	Channels  map[string]string `json:"channels"`
}

type TexvolumeResult struct {
	clicore.JSONResult
	Dir     string   `json:"dir,omitempty"`
	Meta    string   `json:"meta,omitempty"`
	Files   []string `json:"files,omitempty"`
	Weather string   `json:"weather,omitempty"`
}

// texvolumePlan is one texture to generate: its channels' noises, in R, G, B, A order.
type texvolumePlan struct {
	name     string
	dims     [3]int
	noises   []mediatrimsheet.VolumeNoise
	meanings []string
	freqs    []int
}

func defineTexVolume(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		kind, resStr, format, out, weather  string
		frequency, octaves, channels, wsize int
		seed                                int64
		asJSON                              bool
	)
	fs.StringVar(&kind, "type", texvolumeNubis, "noise `type`: "+strings.Join(texvolumeTypes, ", ")+"; nubis writes the shape, detail and curl textures of Guerrilla's Nubis clouds")
	fs.StringVar(&resStr, "resolution", "128", fmt.Sprintf("voxels `N` a side, or WxHxD, at most %d; a depth of 1 makes a 2D texture; for nubis the shape volume's, the detail volume getting a quarter and the curl texture W×H", texvolumeMaxSide))
	fs.IntVar(&frequency, "frequency", 0, "noise `cells` across the longest side in the first octave of the first channel (default 8 for nubis, else 4)")
	fs.IntVar(&octaves, "octaves", 3, "fBm `octaves` (1-8), each with twice the cells and half the weight of the last; octaves finer than two voxels a cell are left out")
	fs.IntVar(&channels, "channels", 0, "channels `N` (1-4) of a perlin-worley, worley or perlin volume, channel c at frequency·2^c (default 1)")
	fs.Int64Var(&seed, "seed", 1, "noise `seed`")
	fs.StringVar(&format, "format", "slices-png", "volume `encoding`: "+strings.Join(texvolumeFormats, ", ")+"; slices-png is one 16-bit atlas of the Z slices in kiln sdfbake's layout")
	fs.StringVar(&out, "o", "", "output `directory` for the textures and volume.json (default out/texvolume)")
	fs.StringVar(&weather, "weather", "", "also write a tileable cloud weather map to this PNG `file`: R coverage, G cloud type")
	fs.IntVar(&wsize, "weather-size", 512, "weather map side in `pixels`")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("gen tex volume takes no positional arguments, got %d", len(args))
		}
		if !slices.Contains(texvolumeTypes, kind) {
			return clicore.Usagef("-type must be one of %s, got %q", strings.Join(texvolumeTypes, ", "), kind)
		}
		if !slices.Contains(texvolumeFormats, format) {
			return clicore.Usagef("-format must be one of %s, got %q", strings.Join(texvolumeFormats, ", "), format)
		}
		dims, err := parseTexvolumeRes(resStr)
		if err != nil {
			return clicore.Usagef("-resolution: %v", err)
		}
		if octaves < 1 || octaves > 8 {
			return clicore.Usagef("-octaves must be between 1 and 8, got %d", octaves)
		}
		if frequency == 0 {
			frequency = 4
			if kind == texvolumeNubis {
				frequency = 8
			}
		}
		if frequency < 1 {
			return clicore.Usagef("-frequency must be positive, got %d", frequency)
		}
		fixed := kind == texvolumeNubis || kind == mediatrimsheet.VolumeCurl
		if channels != 0 && fixed {
			return clicore.Usagef("-channels does not apply to -type %s, whose channels are fixed", kind)
		}
		if channels == 0 {
			channels = 1
		}
		if channels < 1 || channels > 4 {
			return clicore.Usagef("-channels must be between 1 and 4, got %d", channels)
		}
		if weather != "" && !strings.EqualFold(filepath.Ext(weather), ".png") {
			return clicore.Usagef("-weather must name a .png file, got %q", weather)
		}
		if wsize < 8 || wsize > 4096 {
			return clicore.Usagef("-weather-size must be between 8 and 4096, got %d", wsize)
		}
		plans, err := texvolumePlans(kind, dims, frequency, octaves, channels, seed)
		if err != nil {
			return clicore.Usagef("%v", err)
		}
		if out == "" {
			out = filepath.Join("out", "texvolume")
		}

		doc := TexvolumeResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "texvolume"}}
		meta := TexvolumeMeta{
			Version: 1, Type: kind, Seed: seed, Format: format,
			Sampling:  "voxel centres: voxel (i, j, k) samples the unit cube at ((i+0.5)/X, (j+0.5)/Y, (k+0.5)/Z)",
			Tiling:    "every texture repeats seamlessly on all three axes; sample it with wrap (repeat) addressing at any scale",
			AxisOrder: []string{"x", "y", "z"},
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
		}
		for _, p := range plans {
			tex, data, err := encodeTexvolume(p, format)
			if err != nil {
				return err
			}
			path := filepath.Join(out, tex.File)
			if err := mediaexr.WriteFile(path, data); err != nil {
				return err
			}
			doc.Files = append(doc.Files, path)
			meta.Textures = append(meta.Textures, tex)
		}
		if weather != "" {
			if dir := filepath.Dir(weather); dir != "" {
				if err := os.MkdirAll(dir, 0o755); err != nil {
					return err
				}
			}
			if err := mediaexr.WritePNG(weather, mediatrimsheet.CloudWeatherMap(wsize, texvolumeWeatherFreq, octaves, seed)); err != nil {
				return err
			}
			rel, err := filepath.Abs(weather)
			if err != nil {
				return err
			}
			if absOut, err := filepath.Abs(out); err == nil {
				if r, err := filepath.Rel(absOut, rel); err == nil {
					rel = r
				}
			}
			meta.Weather = &texvolumeWeather{
				File: filepath.ToSlash(rel), Size: wsize, Frequency: texvolumeWeatherFreq,
				Channels: map[string]string{"r": "coverage: 0 clear sky, 1 overcast", "g": "cloud type: 0 stratus, 0.5 stratocumulus, 1 cumulus", "b": "unused, 0"},
			}
			doc.Weather = weather
		}
		b, err := json.MarshalIndent(meta, "", "  ")
		if err != nil {
			return err
		}
		doc.Meta = filepath.Join(out, "volume.json")
		if err := mediaexr.WriteFile(doc.Meta, append(b, '\n')); err != nil {
			return err
		}
		doc.Dir = out
		if !asJSON {
			for _, t := range meta.Textures {
				fmt.Fprintf(a.Stdout, "%s (%dx%dx%d, %d channels)\n", filepath.Join(out, t.File), t.Resolution[0], t.Resolution[1], t.Resolution[2], len(t.Channels))
			}
			if weather != "" {
				fmt.Fprintf(a.Stdout, "%s (%dx%d weather map)\n", weather, wsize, wsize)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

// texvolumePlans lays out the textures of kind. Nubis follows Schneider's layout as Hillaire's TileableVolumeNoise builds it: a shape volume with Perlin-Worley in R and Worley fBm at frequency, twice and four times it in G, B and A; a detail volume a quarter the size with Worley fBm at a quarter, half and the whole frequency; and a 2D curl texture at half the frequency to distort the detail.
func texvolumePlans(kind string, dims [3]int, frequency, octaves, channels int, seed int64) ([]texvolumePlan, error) {
	chSeed := func(tex, c int) int64 { return seed*1000003 + int64(tex*4+c) }
	var plans []texvolumePlan
	add := func(name string, d [3]int, types []string, freqs []int, meanings []string) error {
		p := texvolumePlan{name: name, dims: d, meanings: meanings, freqs: freqs}
		for c, t := range types {
			n := mediatrimsheet.VolumeNoise{Type: t, Octaves: mediatrimsheet.VolumeOctaves(d, freqs[c], octaves), Seed: chSeed(len(plans), c)}
			if len(n.Octaves) == 0 {
				return fmt.Errorf("-frequency is too fine for %s: %d cells across %d voxels leaves less than two voxels a cell (lower -frequency or raise -resolution)", name, freqs[c], max(d[0], d[1], d[2]))
			}
			p.noises = append(p.noises, n)
		}
		plans = append(plans, p)
		return nil
	}
	if kind == texvolumeNubis {
		if min(dims[0], dims[1], dims[2]) < 16 {
			return nil, fmt.Errorf("-resolution: nubis needs at least 16 voxels a side, got %v", dims)
		}
		f := frequency
		df := max(1, f/4)
		dd := [3]int{max(4, dims[0]/4), max(4, dims[1]/4), max(4, dims[2]/4)}
		errs := []error{
			add("shape", dims, []string{mediatrimsheet.VolumePerlinWorley, mediatrimsheet.VolumeWorley, mediatrimsheet.VolumeWorley, mediatrimsheet.VolumeWorley}, []int{f, f, 2 * f, 4 * f},
				[]string{"base shape: Perlin-Worley, the billowy low-frequency cloud", "Worley fBm, lowest of the three erosion bands", "Worley fBm, middle band", "Worley fBm, highest band"}),
			add("detail", dd, []string{mediatrimsheet.VolumeWorley, mediatrimsheet.VolumeWorley, mediatrimsheet.VolumeWorley}, []int{df, 2 * df, 4 * df},
				[]string{"Worley fBm edge detail, lowest band", "Worley fBm, middle band", "Worley fBm, highest band"}),
			add("curl", [3]int{dims[0], dims[1], 1}, []string{mediatrimsheet.VolumeCurl}, []int{max(1, f/2)}, nil),
		}
		for _, err := range errs {
			if err != nil {
				return nil, err
			}
		}
		return plans, nil
	}
	if kind == mediatrimsheet.VolumeCurl {
		return plans, add("curl", dims, []string{kind}, []int{frequency}, nil)
	}
	types := make([]string, channels)
	freqs := make([]int, channels)
	for c := range channels {
		types[c], freqs[c] = kind, frequency<<c
	}
	return plans, add(kind, dims, types, freqs, make([]string, channels))
}

// encodeTexvolume generates p and encodes it in format. Scalars are stored as they are, in [0, 1]; curl's velocity components are stored in [-1, 1], and slices-png maps them to [0, 1].
func encodeTexvolume(p texvolumePlan, format string) (texvolumeTexture, []byte, error) {
	var vals [][]float32
	var chans []texvolumeChannel
	names := []string{"r", "g", "b", "a"}
	curl := len(p.noises) == 1 && p.noises[0].Type == mediatrimsheet.VolumeCurl
	for c, n := range p.noises {
		if err := n.Validate(); err != nil {
			return texvolumeTexture{}, nil, err
		}
		vals = append(vals, n.Fill(p.dims)...)
		if curl {
			for a, axis := range []string{"x", "y", "z"} {
				chans = append(chans, texvolumeChannel{Channel: names[a], Noise: n.Type, Meaning: "curl noise velocity " + axis + ", divergence-free", Range: [2]int{-1, 1}, Frequency: p.freqs[c], Octaves: n.Octaves, Seed: n.Seed})
			}
			continue
		}
		chans = append(chans, texvolumeChannel{Channel: names[c], Noise: n.Type, Meaning: p.meanings[c], Range: [2]int{0, 1}, Frequency: p.freqs[c], Octaves: n.Octaves, Seed: n.Seed})
	}
	tex := texvolumeTexture{Name: p.name, Resolution: p.dims, Channels: chans}
	is2D := p.dims[2] == 1
	switch format {
	case "raw-half", "raw-float":
		tex.File, tex.Encoding = p.name+".raw", clispatial.SdfEncoding{Type: "float32", Endian: "little", Scale: 1}
		half := format == "raw-half"
		if half {
			tex.File, tex.Encoding.Type = p.name+"-half.raw", "float16"
		}
		unityFmt := map[int]string{1: "R", 2: "RG", 3: "RGBA", 4: "RGBA"}[len(vals)] + map[bool]string{true: "Half", false: "Float"}[half]
		pad := ""
		if len(vals) == 3 {
			pad = " after padding each voxel's three values with a fourth"
		}
		shape := "Texture3D(X, Y, Z"
		if is2D {
			shape = "Texture2D(X, Y"
		}
		tex.Unity = fmt.Sprintf("Components interleaved per voxel, X varying fastest, then Y, then Z: load with new %s, TextureFormat.%s, false){ wrapMode = TextureWrapMode.Repeat } and SetPixelData%s", shape, unityFmt, pad)
		tex.Unreal = "Unreal imports no raw volumes; write slices-png for a Volume Texture"
		return tex, encodeTexvolumeRaw(vals, half), nil
	}

	tex.File = p.name + ".png"
	tex.Encoding = clispatial.SdfEncoding{Type: "uint16", Scale: 1.0 / 65535, UnormScale: 1}
	quant := func(x float32) uint16 { return uint16(max(0, min(65535, math.Round(float64(x)*65535)))) }
	if curl {
		tex.Encoding = clispatial.SdfEncoding{Type: "uint16", Scale: 2.0 / 65535, Offset: -1, UnormScale: 2}
		quant = func(x float32) uint16 { return uint16(max(0, min(65535, math.Round((float64(x)+1)/2*65535)))) }
	}
	columns, rows := TexvolumeAtlasGrid(p.dims)
	data, err := clispatial.EncodeAtlas16(vals, p.dims, columns, rows, quant)
	if err != nil {
		return tex, nil, err
	}
	unrealComp := "Masks"
	if len(vals) == 1 {
		unrealComp = "Grayscale"
	}
	if is2D {
		tex.Unity = "A 2D texture: import with sRGB off, Wrap Mode Repeat and Compression None to keep 16 bits"
		tex.Unreal = fmt.Sprintf("A 2D texture: import with sRGB off, Compression Settings %s, or HDR to keep all 16 bits, and Tiling Wrap", unrealComp)
		return tex, data, nil
	}
	tex.Atlas = &clispatial.SdfAtlas{Columns: columns, Rows: rows, TileWidth: p.dims[0], TileHeight: p.dims[1]}
	tex.Unity = fmt.Sprintf("Import with Texture Shape 3D, Columns %d and Rows %d, sRGB off, Wrap Mode Repeat and Compression None to keep 16 bits", columns, rows)
	if extra := columns*rows - p.dims[2]; extra > 0 {
		tex.Unity += fmt.Sprintf("; the last %d tiles are empty and become slices, which breaks tiling along Z, so prefer a depth with a divisor near its square root", extra)
	}
	tex.Unreal = fmt.Sprintf("Import with sRGB off and Compression Settings %s, or HDR to keep all 16 bits, then Create Volume Texture with Source 2D Tile Size %d x %d and set its Address Mode to Wrap", unrealComp, p.dims[0], p.dims[1])
	return tex, data, nil
}

// texvolumeAtlasGrid picks sdfbake's tile grid, slice k at tile (k mod columns, k / columns), with columns the smallest divisor of the depth not below its square root, so engines that count columns × rows slices read exactly the volume and its Z tiling holds. A depth whose grid would grow wider than 16384 pixels, the largest texture Unity and Unreal import, falls back to scene.SDFAtlasGrid's near-square grid.
func TexvolumeAtlasGrid(dims [3]int) (columns, rows int) {
	z := dims[2]
	for c := int(math.Ceil(math.Sqrt(float64(z)))); c <= z; c++ {
		if z%c == 0 {
			if c*dims[0] <= 16384 {
				return c, z / c
			}
			break
		}
	}
	return sceneperf.SDFAtlasGrid(z)
}

// encodeTexvolumeRaw interleaves vals per voxel as little-endian float32s, or IEEE half floats when half is set.
func encodeTexvolumeRaw(vals [][]float32, half bool) []byte {
	size := 4
	if half {
		size = 2
	}
	b := make([]byte, 0, size*len(vals)*len(vals[0]))
	for i := range vals[0] {
		for _, ch := range vals {
			if half {
				b = binary.LittleEndian.AppendUint16(b, mediaexr.Float32ToHalf(ch[i]))
			} else {
				b = binary.LittleEndian.AppendUint32(b, math.Float32bits(ch[i]))
			}
		}
	}
	return b
}

// parseTexvolumeRes reads N, a cube, or WxHxD, with every side 1 to texvolumeMaxSide and the width and height at least 4.
func parseTexvolumeRes(s string) ([3]int, error) {
	var dims [3]int
	parts := strings.Split(strings.ToLower(s), "x")
	if len(parts) == 1 {
		parts = []string{parts[0], parts[0], parts[0]}
	}
	if len(parts) != 3 {
		return dims, fmt.Errorf("want N or WxHxD, got %q", s)
	}
	for a, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		lo := 4
		if a == 2 {
			lo = 1
		}
		if err != nil || n < lo || n > texvolumeMaxSide {
			return dims, fmt.Errorf("want sides of %d-%d voxels (depth 1-%d), got %q", 4, texvolumeMaxSide, texvolumeMaxSide, s)
		}
		dims[a] = n
	}
	return dims, nil
}
