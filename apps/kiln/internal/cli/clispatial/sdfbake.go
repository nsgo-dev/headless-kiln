package clispatial

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/fx/sdfnsgo"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
)

// sdfbakeFormats are the volume encodings -format takes, in the order the help lists them.
var SdfbakeFormats = []string{"slices-png", "raw16", "raw-float", "nsgo"}

// sdfMeta is sdf.json, everything an importer needs to rebuild the volume from its file.
type SdfMeta struct {
	Version int    `json:"version"`
	File    string `json:"file"`
	Format  string `json:"format"`
	// Resolution is the voxel count on X, Y and Z.
	Resolution [3]int  `json:"resolution"`
	VoxelSize  float64 `json:"voxelSize"`
	// Bounds is the volume box; voxel centres sit half a voxel inside it.
	Bounds     scenecore4.Box `json:"bounds"`
	MeshBounds scenecore4.Box `json:"meshBounds"`
	Padding    int            `json:"padding"`
	NarrowBand float64        `json:"narrowBand"`
	// AxisOrder lists the axes from fastest to slowest varying in the raw arrays.
	AxisOrder []string    `json:"axisOrder"`
	Sign      string      `json:"sign"`
	Inside    string      `json:"inside"`
	Encoding  SdfEncoding `json:"encoding"`
	Atlas     *SdfAtlas   `json:"atlas,omitempty"`
}

// sdfEncoding turns a stored value back into metres: distance = value*scale + offset.
type SdfEncoding struct {
	Type       string  `json:"type"`
	Endian     string  `json:"endian,omitempty"`
	Scale      float64 `json:"scale"`
	Offset     float64 `json:"offset"`
	UnormScale float64 `json:"unormScale,omitempty"`
}

// sdfAtlas places Z slice k at tile (k mod columns, k / columns), counted from the top-left tile; inside a tile X runs right and Y runs up.
type SdfAtlas struct {
	Columns    int `json:"columns"`
	Rows       int `json:"rows"`
	TileWidth  int `json:"tileWidth"`
	TileHeight int `json:"tileHeight"`
}

type SdfbakeResult struct {
	clicore.JSONResult
	Input        string         `json:"input"`
	Dir          string         `json:"dir,omitempty"`
	File         string         `json:"file,omitempty"`
	Meta         string         `json:"meta,omitempty"`
	Format       string         `json:"format"`
	Bytes        int            `json:"bytes,omitempty"`
	Triangles    int            `json:"triangles,omitempty"`
	Resolution   [3]int         `json:"resolution"`
	VoxelSize    float64        `json:"voxelSize,omitempty"`
	InsideVoxels int            `json:"insideVoxels"`
	MinDistance  float64        `json:"minDistance"`
	MaxDistance  float64        `json:"maxDistance"`
	Bounds       scenecore4.Box `json:"bounds"`
}

// encodeSDFVolume encodes vol in format and describes it in an sdf.json without its file name and padding. The 16-bit encodings spend their range on ±band, or on ±the volume diagonal, which bounds every distance, without a band; zero maps exactly to 32768.
func EncodeSDFVolume(vol *sceneperf.SDFVolume, format string, band float64) ([]byte, SdfMeta, error) {
	nx, ny, nz := vol.Dims[0], vol.Dims[1], vol.Dims[2]
	meta := SdfMeta{
		Version:    1,
		Format:     format,
		Resolution: vol.Dims,
		VoxelSize:  vol.Voxel,
		Bounds:     scenecore4.Box{Min: scenecore2.Vec(vol.Min), Max: scenecore2.Vec(vol.Max)},
		MeshBounds: scenecore4.Box{Min: scenecore2.Vec(vol.MeshMin), Max: scenecore2.Vec(vol.MeshMax)},
		NarrowBand: band,
		AxisOrder:  []string{"x", "y", "z"},
		Sign:       "generalized-winding-number",
		Inside:     "negative",
	}
	if format == "nsgo" {
		// NSGo Game's grid sits on the voxel centres; Bounds stays the volume's box, half a voxel outside them.
		meta.Encoding = SdfEncoding{Type: "float32", Scale: 1}
		cfg, err := sdfnsgo.Emitter(&sdfnsgo.Volume{Dims: vol.Dims, Min: vol.Min, Max: vol.Max, MeshMin: vol.MeshMin, MeshMax: vol.MeshMax, Distances: vol.Distances})
		if err != nil {
			return nil, meta, err
		}
		data, err := sdfnsgo.Encode(cfg)
		return data, meta, err
	}
	if format == "raw-float" {
		meta.Encoding = SdfEncoding{Type: "float32", Endian: "little", Scale: 1}
		data := make([]byte, 4*len(vol.Distances))
		for i, d := range vol.Distances {
			binary.LittleEndian.PutUint32(data[4*i:], math.Float32bits(d))
		}
		return data, meta, nil
	}

	limit := band
	if limit == 0 {
		var diagSq float64
		for a := range 3 {
			diagSq += (vol.Max[a] - vol.Min[a]) * (vol.Max[a] - vol.Min[a])
		}
		limit = math.Sqrt(diagSq)
	}
	scale := limit / 32767
	offset := -32768 * scale
	meta.Encoding = SdfEncoding{Type: "uint16", Scale: scale, Offset: offset, UnormScale: scale * 65535}
	quant := func(d float32) uint16 {
		return uint16(max(0, min(65535, math.Round((float64(d)-offset)/scale))))
	}

	if format == "raw16" {
		meta.Encoding.Endian = "little"
		data := make([]byte, 2*len(vol.Distances))
		for i, d := range vol.Distances {
			binary.LittleEndian.PutUint16(data[2*i:], quant(d))
		}
		return data, meta, nil
	}

	meta.Atlas = &SdfAtlas{Columns: vol.Columns, Rows: vol.Rows, TileWidth: nx, TileHeight: ny}
	data, err := EncodeGray16Atlas(vol.Distances, [3]int{nx, ny, nz}, vol.Columns, vol.Rows, quant)
	return data, meta, err
}

// encodeGray16Atlas writes vals, X varying fastest, as one 16-bit grayscale PNG of its Z slices in a columns by rows tile grid: slice k at tile (k mod columns, k / columns) from the top left, X running right and Y up inside a tile. Unused tiles hold 0.
func EncodeGray16Atlas(vals []float32, dims [3]int, columns, rows int, quant func(float32) uint16) ([]byte, error) {
	return EncodeAtlas16([][]float32{vals}, dims, columns, rows, quant)
}

// encodeAtlas16 is encodeGray16Atlas for one to four channels: one is grayscale, more fill R, G, B and A in order, A opaque when there are fewer than four, and unused tiles hold 0 in every channel but such an A.
func EncodeAtlas16(chans [][]float32, dims [3]int, columns, rows int, quant func(float32) uint16) ([]byte, error) {
	nx, ny, nz := dims[0], dims[1], dims[2]
	if len(chans) < 1 || len(chans) > 4 {
		return nil, fmt.Errorf("atlas: want 1-4 channels, got %d", len(chans))
	}
	rect := image.Rect(0, 0, columns*nx, rows*ny)
	var img image.Image
	var pix []byte
	var stride, px int
	if len(chans) == 1 {
		g := image.NewGray16(rect)
		img, pix, stride, px = g, g.Pix, g.Stride, 2
	} else {
		c := image.NewNRGBA64(rect)
		if len(chans) < 4 {
			for p := 6; p < len(c.Pix); p += 8 {
				c.Pix[p], c.Pix[p+1] = 0xff, 0xff
			}
		}
		img, pix, stride, px = c, c.Pix, c.Stride, 8
	}
	for k := range nz {
		tx, ty := (k%columns)*nx, (k/columns)*ny
		for j := range ny {
			// Image rows run down while Y runs up, so a slice reads as the model seen from +Z.
			row := (ty+ny-1-j)*stride + px*tx
			for i := range nx {
				idx := (k*ny+j)*nx + i
				for c, vals := range chans {
					binary.BigEndian.PutUint16(pix[row+px*i+2*c:], quant(vals[idx]))
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := mediaexr.EncodePNG(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
