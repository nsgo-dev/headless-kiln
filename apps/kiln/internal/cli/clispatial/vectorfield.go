package clispatial

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/particles"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/vectorfield"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/vectorfieldnsgo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
)

// vectorfieldFormats are the outputs -format takes, in the order the help lists them.
var VectorfieldFormats = []string{"fga", "vf", "slices-png", "raw-half", "raw-float", "nsgo"}

// vfMeta is field.json: what each output holds and how it maps into its engine.
type VfMeta struct {
	Version int `json:"version"`
	// Resolution, Bounds and CellSize are in Kiln's frame: glTF's right-handed Y up, metres.
	Resolution   [3]int         `json:"resolution"`
	Bounds       scenecore4.Box `json:"bounds"`
	CellSize     [3]float64     `json:"cellSize"`
	Sampling     string         `json:"sampling"`
	MaxMagnitude float64        `json:"maxMagnitude"`
	Units        string         `json:"units"`
	Axes         string         `json:"axes"`
	Outputs      []VfOutput     `json:"outputs"`
}

// vfOutput is one file of the field in its own frame; its resolution, bounds and maxMagnitude are in that frame's units.
type VfOutput struct {
	Format       string            `json:"format"`
	File         string            `json:"file"`
	Frame        vectorfield.Frame `json:"frame"`
	Resolution   [3]int            `json:"resolution"`
	Bounds       scenecore4.Box    `json:"bounds"`
	MaxMagnitude float64           `json:"maxMagnitude"`
	AxisOrder    []string          `json:"axisOrder"`
	Encoding     *SdfEncoding      `json:"encoding,omitempty"`
	Atlas        *SdfAtlas         `json:"atlas,omitempty"`
	Import       string            `json:"import"`
}

type VectorfieldResult struct {
	clicore.JSONResult
	Dir          string         `json:"dir,omitempty"`
	Meta         string         `json:"meta,omitempty"`
	Files        []string       `json:"files,omitempty"`
	Preview      string         `json:"preview,omitempty"`
	Resolution   [3]int         `json:"resolution"`
	Bounds       scenecore4.Box `json:"bounds"`
	MaxMagnitude float64        `json:"maxMagnitude"`
	Triangles    int            `json:"triangles,omitempty"`
}

// encodeVectorfield writes g in format, converted to the frame of the engine that reads it, and describes the file; tightness is how fast nsgo's particles take up the field's velocity, in 1/s.
func EncodeVectorfield(g *vectorfield.Grid, format string, maxMag, tightness float64) (VfOutput, []byte, error) {
	frame := vectorfield.GLTF
	switch format {
	case "fga":
		frame = vectorfield.Unreal
	case "vf":
		frame = vectorfield.Unity
	}
	eg := g.In(frame)
	o := VfOutput{
		Format: format, Frame: frame, Resolution: eg.Dims,
		Bounds:       scenecore4.Box{Min: sig6v(eg.Min), Max: sig6v(eg.Max)},
		MaxMagnitude: Sig6(maxMag * frame.PerMetre),
		AxisOrder:    []string{"x", "y", "z"},
	}
	var data []byte
	var err error
	switch format {
	case "fga":
		o.File = "field.fga"
		o.Import = "Import as a Vector Field Static; its bounds come from the file and an Intensity of 1 reads the velocities in cm/s"
		data = vectorfield.EncodeFGA(eg)
	case "vf":
		o.File = "field.vf"
		o.Import = "Import as a 3D texture through the VFX Graph's .vf importer; set the field transform's centre to the bounds' centre and its scale to their size, since the file has no bounds"
		data, err = vectorfield.EncodeVF(eg)
	case "raw-half", "raw-float":
		o.File = "field.raw"
		o.Encoding = &SdfEncoding{Type: "float32", Endian: "little", Scale: 1}
		if format == "raw-half" {
			o.File, o.Encoding.Type = "field-half.raw", "float16"
		}
		o.Import = "RGB per cell, X varying fastest, then Y, then Z"
		data = vectorfield.EncodeRaw(eg, format == "raw-half")
	case "slices-png":
		o.File = "field.png"
		columns, rows := sceneperf.SDFAtlasGrid(eg.Dims[2])
		scale, offset := vectorfield.SliceScale(maxMag)
		o.Encoding = &SdfEncoding{Type: "uint16", Scale: Sig6(scale), Offset: Sig6(offset), UnormScale: Sig6(scale * 65535)}
		o.Atlas = &SdfAtlas{Columns: columns, Rows: rows, TileWidth: eg.Dims[0], TileHeight: eg.Dims[1]}
		o.Import = "One 16-bit RGB atlas of the Z slices: slice k at tile (k mod columns, k / columns) from the top left, Y up inside a tile; component = value * scale + offset"
		data, err = vectorfield.EncodeSlicesPNG(eg, columns, maxMag)
	case "nsgo":
		o.File = "field.particles3d.yaml"
		f := vectorfieldnsgo.Field(eg)
		o.Bounds = scenecore4.Box{Min: sig6v(vectorfield.Vec{float64(f.Min.X), float64(f.Min.Y), float64(f.Min.Z)}), Max: sig6v(vectorfield.Vec{float64(f.Max.X), float64(f.Max.Y), float64(f.Max.Z)})}
		o.Import = "An NSGo Game particles3d emitter (particles.LoadConfig3DFile, or a scene object's particles3d file) whose vectorField attractor is the field, with nodes at the cell centres, so its bounds are the first and last cell centres; the attractor is tight, taking up the field's velocity at -tightness per second"
		var cfg particles.Emitter3DConfig
		if cfg, err = vectorfieldnsgo.Emitter(eg, maxMag, tightness); err == nil {
			data, err = vectorfieldnsgo.Encode(cfg)
		}
	}
	return o, data, err
}

// parseVectorfieldResolution reads N, cells along the longest side of the box with the others in proportion, or X,Y,Z.
func ParseVectorfieldResolution(s string, lo, hi vectorfield.Vec) ([3]int, error) {
	var dims [3]int
	parts := strings.Split(s, ",")
	switch len(parts) {
	case 1:
		n, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil || n < 2 || n > 256 {
			return dims, fmt.Errorf("want 2-256 cells, got %q", s)
		}
		longest := max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
		for i := range 3 {
			dims[i] = min(256, max(2, int(math.Round(float64(n)*(hi[i]-lo[i])/longest))))
		}
	case 3:
		for i, p := range parts {
			n, err := strconv.Atoi(strings.TrimSpace(p))
			if err != nil || n < 2 || n > 256 {
				return dims, fmt.Errorf("want 2-256 cells a side, got %q", s)
			}
			dims[i] = n
		}
	default:
		return dims, fmt.Errorf("want N or X,Y,Z, got %q", s)
	}
	return dims, nil
}

// vfNumbers reads exactly n comma-separated finite numbers.
func VfNumbers(s string, n int) ([]float64, error) {
	v, err := ParseFloatList(s)
	if err != nil {
		return nil, err
	}
	if len(v) != n {
		return nil, fmt.Errorf("want %d comma-separated numbers, got %q", n, s)
	}
	for _, x := range v {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, fmt.Errorf("numbers must be finite, got %q", s)
		}
	}
	return v, nil
}

func sig6v(v vectorfield.Vec) scenecore2.Vec {
	return scenecore2.Vec{Sig6(v[0]), Sig6(v[1]), Sig6(v[2])}
}
