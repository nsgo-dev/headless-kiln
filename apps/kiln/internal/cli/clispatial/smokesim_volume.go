package clispatial

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/smokesim"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/vectorfield"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
)

// smokeVolumeFormats are the encodings -volume-format takes, in the order the help lists them.
var SmokeVolumeFormats = []string{"slices-png", "raw-half", "raw-float", "vdb"}

// smokeVolumeMaxBytes bounds the grids a bake holds before writing them, since every channel's range spans all frames.
const SmokeVolumeMaxBytes = 1 << 30

// smokeVolumeMeta is volume.json: the grid, its frames and channels, and where it sits in each engine.
type SmokeVolumeMeta struct {
	Version int `json:"version"`
	Frames  int `json:"frames"`
	// FrameStep is the sheet frames between volumes: volume n is sheet frame n * frameStep.
	FrameStep     int     `json:"frameStep"`
	FrameRate     float64 `json:"frameRate"`
	Resolution    [3]int  `json:"resolution"`
	SimResolution [3]int  `json:"simResolution"`
	// Bounds and CellSize are in Kiln's frame: glTF's right-handed Y up, metres, x and z centred on the domain and y up from its floor.
	Bounds    scenecore4.Box       `json:"bounds"`
	CellSize  [3]float64           `json:"cellSize"`
	Sampling  string               `json:"sampling"`
	Axes      string               `json:"axes"`
	AxisOrder []string             `json:"axisOrder"`
	Formats   []string             `json:"formats"`
	Atlas     *SdfAtlas            `json:"atlas,omitempty"`
	Channels  []smokeVolumeChannel `json:"channels"`
	Engines   []smokeVolumeEngine  `json:"engines"`
}

// smokeVolumeChannel is one quantity; Files maps each format to its file name pattern, the volume's index in place of %04d.
type smokeVolumeChannel struct {
	Name       string `json:"name"`
	Components int    `json:"components"`
	Units      string `json:"units,omitempty"`
	// Range is a scalar's smallest and largest value over every frame; MaxMagnitude is a vector's largest length.
	Range        *[2]float64       `json:"range,omitempty"`
	MaxMagnitude float64           `json:"maxMagnitude,omitempty"`
	Files        map[string]string `json:"files"`
	// Encoding is slices-png's: value = stored * scale + offset, the same for every frame.
	Encoding *SdfEncoding `json:"encoding,omitempty"`
}

// smokeVolumeEngine places the volume in an engine: its bounds in the engine's frame and units, and the engine axis each coordinate of the imported texture grows along.
type smokeVolumeEngine struct {
	Name   string         `json:"name"`
	Axes   string         `json:"axes"`
	Units  string         `json:"units"`
	Bounds scenecore4.Box `json:"bounds"`
	UVW    [3]string      `json:"uvw"`
	Import string         `json:"import"`
}

// smokeVolumeEngines are the engines volume.json places the volume in. The atlas holds X across a tile, Y up a tile and Z through the slices; engines whose texture v runs down the image see Y falling along v, and Unity, which loads images bottom row first, sees it rising.
var smokeVolumeEngines = []struct {
	frame      vectorfield.Frame
	uvw        [3]string
	importNote string
}{
	{vectorfield.Unreal, [3]string{"+X", "-Z", "+Y"}, "Import each atlas uncompressed (Grayscale for a scalar, HDR for velocity), Create Volume Texture with the atlas's tile size, and sample it in a Heterogeneous Volume's material at uvw = ((X - min.X) / size.X, (max.Z - Z) / size.Z, (Y - min.Y) / size.Y) of the local position in these bounds"},
	{vectorfield.Unity, [3]string{"-X", "+Y", "+Z"}, "Import each atlas with Texture Shape 3D, the atlas's columns and rows, sRGB off and no compression, and sample it in VFX Graph with Sample Texture3D at uvw = ((max.X - X) / size.X, (Y - min.Y) / size.Y, (Z - min.Z) / size.Z) in these bounds"},
	{vectorfield.Frame{Name: "godot", Axes: "Godot: right-handed, Y up, metres; glTF axes kept (Godot's glTF importer)", Units: "m", PerMetre: 1, Perm: [3]int{0, 1, 2}, Sign: [3]float64{1, 1, 1}}, [3]string{"+X", "-Y", "+Z"}, "Import each atlas as a Texture3D with the atlas's columns and rows as horizontal and vertical slices, and sample it in a fog shader on a FogVolume of these bounds' size at vec3(UVW.x, 1.0 - UVW.y, UVW.z)"},
}

// smokeVolumeReport is what -json reports of the volumes.
type smokeVolumeReport struct {
	Dir        string `json:"dir"`
	Meta       string `json:"meta"`
	Frames     int    `json:"frames"`
	Resolution [3]int `json:"resolution"`
	Files      int    `json:"files"`
}

// writeSmokeVolumes writes every volume of baked in each format into dir and describes them in volume.json.
func WriteSmokeVolumes(dir string, baked *smokesim.BakeResult, formats []string, every, fps int) (*smokeVolumeReport, error) {
	if len(baked.Volumes) == 0 {
		return nil, errors.New("smokesim: no volumes to write")
	}
	dims := baked.Volumes[0].Dims
	size := [3]float64{float64(baked.Grid[0]) * baked.DX, float64(baked.Grid[1]) * baked.DX, float64(baked.Grid[2]) * baked.DX}
	lo := vectorfield.Vec{-size[0] / 2, 0, -size[2] / 2}
	hi := vectorfield.Vec{size[0] / 2, size[1], size[2] / 2}
	meta := SmokeVolumeMeta{
		Version: 1, Frames: len(baked.Volumes), FrameStep: every, FrameRate: Sig6(float64(fps) / float64(every)),
		Resolution: dims, SimResolution: baked.Grid, Bounds: scenecore4.Box{Min: sig6v(lo), Max: sig6v(hi)},
		Sampling:  "cell centres: cell (i, j, k) is at min + (i+0.5, j+0.5, k+0.5) * cellSize, the mean of the simulation cells it covers",
		Axes:      vectorfield.GLTF.Axes,
		AxisOrder: []string{"x", "y", "z"},
		Formats:   formats,
	}
	for a := range 3 {
		meta.CellSize[a] = Sig6(size[a] / float64(dims[a]))
	}
	columns, rows := sceneperf.SDFAtlasGrid(dims[2])
	if slices.Contains(formats, "slices-png") {
		meta.Atlas = &SdfAtlas{Columns: columns, Rows: rows, TileWidth: dims[0], TileHeight: dims[1]}
	}
	for _, e := range smokeVolumeEngines {
		elo, ehi := e.frame.Box(lo, hi)
		meta.Engines = append(meta.Engines, smokeVolumeEngine{
			Name: e.frame.Name, Axes: e.frame.Axes, Units: e.frame.Units,
			Bounds: scenecore4.Box{Min: sig6v(elo), Max: sig6v(ehi)}, UVW: e.uvw, Import: e.importNote,
		})
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	rep := &smokeVolumeReport{Dir: dir, Meta: filepath.Join(dir, "volume.json"), Frames: len(baked.Volumes), Resolution: dims}
	write := func(pattern string, n int, data []byte) error {
		rep.Files++
		return mediaexr.WriteFile(filepath.Join(dir, fmt.Sprintf(pattern, n)), data)
	}
	patterns := func(name string) map[string]string {
		files := map[string]string{}
		for _, f := range formats {
			if f == "vdb" {
				files[f] = smokeVDBFile
				continue
			}
			files[f] = name + "_%04d" + map[string]string{"slices-png": ".png", "raw-half": "-half.raw", "raw-float": ".raw"}[f]
		}
		return files
	}

	scalars := []struct {
		name string
		get  func(*smokesim.Volume) []float32
	}{
		{"density", func(v *smokesim.Volume) []float32 { return v.Density }},
		{"temperature", func(v *smokesim.Volume) []float32 { return v.Temperature }},
		{"flame", func(v *smokesim.Volume) []float32 { return v.Flame }},
	}
	for _, sc := range scalars {
		if sc.get(baked.Volumes[0]) == nil {
			continue
		}
		vmin, vmax := math.Inf(1), math.Inf(-1)
		for _, v := range baked.Volumes {
			for _, x := range sc.get(v) {
				vmin, vmax = min(vmin, float64(x)), max(vmax, float64(x))
			}
		}
		ch := smokeVolumeChannel{Name: sc.name, Components: 1, Range: &[2]float64{vmin, vmax}, Files: patterns(sc.name)}
		offset := min(0, vmin)
		scale := max(vmax-offset, 1e-9) / 65535
		if slices.Contains(formats, "slices-png") {
			ch.Encoding = &SdfEncoding{Type: "uint16", Scale: scale, Offset: offset, UnormScale: scale * 65535}
		}
		quant := func(x float32) uint16 { return uint16(max(0, min(65535, math.Round((float64(x)-offset)/scale)))) }
		for n, v := range baked.Volumes {
			vals := sc.get(v)
			for _, f := range formats {
				var data []byte
				var err error
				switch f {
				case "vdb":
					continue
				case "slices-png":
					data, err = EncodeGray16Atlas(vals, dims, columns, rows, quant)
				default:
					data = encodeScalarRaw(vals, f == "raw-half")
				}
				if err != nil {
					return nil, err
				}
				if err := write(ch.Files[f], n, data); err != nil {
					return nil, err
				}
			}
		}
		meta.Channels = append(meta.Channels, ch)
	}

	if baked.Volumes[0].Velocity != nil {
		grids := make([]*vectorfield.Grid, len(baked.Volumes))
		var maxMag float64
		for n, v := range baked.Volumes {
			grids[n] = &vectorfield.Grid{Dims: dims, Min: lo, Max: hi, Vel: v.Velocity}
			maxMag = max(maxMag, grids[n].MaxMagnitude())
		}
		ch := smokeVolumeChannel{Name: "velocity", Components: 3, Units: "m/s", MaxMagnitude: maxMag, Files: patterns("velocity")}
		if slices.Contains(formats, "slices-png") {
			scale, offset := vectorfield.SliceScale(maxMag)
			ch.Encoding = &SdfEncoding{Type: "uint16", Scale: scale, Offset: offset, UnormScale: scale * 65535}
		}
		for n, g := range grids {
			for _, f := range formats {
				var data []byte
				var err error
				switch f {
				case "vdb":
					continue
				case "slices-png":
					data, err = vectorfield.EncodeSlicesPNG(g, columns, maxMag)
				default:
					data = vectorfield.EncodeRaw(g, f == "raw-half")
				}
				if err != nil {
					return nil, err
				}
				if err := write(ch.Files[f], n, data); err != nil {
					return nil, err
				}
			}
		}
		meta.Channels = append(meta.Channels, ch)
	}

	if slices.Contains(formats, "vdb") {
		peaks := smokePeaks(baked.Volumes)
		cell := [3]float64{size[0] / float64(dims[0]), size[1] / float64(dims[1]), size[2] / float64(dims[2])}
		for n, v := range baked.Volumes {
			data, err := encodeSmokeVDB(v, peaks, lo, cell)
			if err != nil {
				return nil, err
			}
			if err := write(smokeVDBFile, n, data); err != nil {
				return nil, err
			}
		}
	}

	b, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := mediaexr.WriteFile(rep.Meta, append(b, '\n')); err != nil {
		return nil, err
	}
	return rep, nil
}

// encodeScalarRaw writes vals as little-endian float32s, or IEEE half floats when half is set.
func encodeScalarRaw(vals []float32, half bool) []byte {
	if half {
		b := make([]byte, 0, 2*len(vals))
		for _, x := range vals {
			b = binary.LittleEndian.AppendUint16(b, mediaexr.Float32ToHalf(x))
		}
		return b
	}
	b := make([]byte, 0, 4*len(vals))
	for _, x := range vals {
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(x))
	}
	return b
}

// parseSmokeVolumeFormats reads -volume-format's comma-separated list, dropping repeats.
func ParseSmokeVolumeFormats(s string) ([]string, error) {
	var formats []string
	for _, f := range strings.Split(s, ",") {
		f = strings.TrimSpace(f)
		if !slices.Contains(SmokeVolumeFormats, f) {
			return nil, fmt.Errorf("-volume-format takes %s, got %q", strings.Join(SmokeVolumeFormats, ", "), f)
		}
		if !slices.Contains(formats, f) {
			formats = append(formats, f)
		}
	}
	return formats, nil
}

// loadSmokeVelocity reads the velocity of a kiln smokesim -volume directory, its first frame, or of one of its velocity files, as a grid in Kiln's frame.
func LoadSmokeVelocity(path string) (*vectorfield.Grid, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	dir, file := path, ""
	if !st.IsDir() {
		dir, file = filepath.Dir(path), filepath.Base(path)
	}
	b, err := os.ReadFile(filepath.Join(dir, "volume.json"))
	if err != nil {
		return nil, fmt.Errorf("%s is not a kiln smokesim -volume directory: %w", dir, err)
	}
	var meta SmokeVolumeMeta
	if err := json.Unmarshal(b, &meta); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(dir, "volume.json"), err)
	}
	i := slices.IndexFunc(meta.Channels, func(c smokeVolumeChannel) bool { return c.Name == "velocity" })
	if i < 0 {
		return nil, fmt.Errorf("%s has no velocity; bake it with kiln smokesim -volume-velocity", dir)
	}
	ch := meta.Channels[i]
	format := ""
	if file == "" {
		for _, f := range []string{"raw-float", "raw-half", "slices-png"} {
			if p, ok := ch.Files[f]; ok {
				format, file = f, fmt.Sprintf(p, 0)
				break
			}
		}
	} else {
		for f, p := range ch.Files {
			for n := range meta.Frames {
				if fmt.Sprintf(p, n) == file {
					format = f
				}
			}
		}
	}
	if format == "" {
		return nil, fmt.Errorf("%s is not one of %s's velocity files", file, dir)
	}
	dims := meta.Resolution
	if dims[0] < 1 || dims[1] < 1 || dims[2] < 1 || dims[0]*dims[1]*dims[2] > vectorfield.MaxCells {
		return nil, fmt.Errorf("%s: resolution %v is out of range", dir, dims)
	}
	data, err := os.ReadFile(filepath.Join(dir, file))
	if err != nil {
		return nil, err
	}
	g := &vectorfield.Grid{Dims: dims, Min: vectorfield.Vec(meta.Bounds.Min), Max: vectorfield.Vec(meta.Bounds.Max), Vel: make([][3]float32, dims[0]*dims[1]*dims[2])}
	switch format {
	case "raw-float", "raw-half":
		size := 4
		if format == "raw-half" {
			size = 2
		}
		if len(data) != 3*size*len(g.Vel) {
			return nil, fmt.Errorf("%s holds %d bytes, want %d for %v cells", file, len(data), 3*size*len(g.Vel), dims)
		}
		for c := range g.Vel {
			for a := range 3 {
				o := (3*c + a) * size
				if size == 2 {
					g.Vel[c][a] = mediaexr.HalfToFloat32(binary.LittleEndian.Uint16(data[o:]))
				} else {
					g.Vel[c][a] = math.Float32frombits(binary.LittleEndian.Uint32(data[o:]))
				}
			}
		}
	default:
		if ch.Encoding == nil || meta.Atlas == nil {
			return nil, fmt.Errorf("%s: volume.json has no atlas encoding", dir)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		cols := meta.Atlas.Columns
		if r := img.Bounds(); cols < 1 || r.Dx() < cols*dims[0] || r.Dy() < ((dims[2]+cols-1)/cols)*dims[1] {
			return nil, fmt.Errorf("%s does not hold %v cells in %d columns", file, dims, cols)
		}
		for k := range dims[2] {
			tx, ty := (k%cols)*dims[0], (k/cols)*dims[1]
			for j := range dims[1] {
				for i := range dims[0] {
					r, gr, bl, _ := img.At(tx+i, ty+dims[1]-1-j).RGBA()
					for a, q := range [3]uint32{r, gr, bl} {
						g.Vel[g.Index(i, j, k)][a] = float32(float64(q)*ch.Encoding.Scale + ch.Encoding.Offset)
					}
				}
			}
		}
	}
	return g, nil
}
