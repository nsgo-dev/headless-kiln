package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneperf"
)

var sdfbakeCommand = &command{
	name:    "sdfbake",
	args:    "<input.glb|.gltf|.obj|.stl|scene.yaml>",
	summary: "Bake a mesh into a 3D signed distance field volume texture for VFX collision, distance-field AO and raymarching",
	define:  defineSDFBake,
}

// sdfbakeFormats are the volume encodings -format takes, in the order the help lists them.
var sdfbakeFormats = []string{"slices-png", "raw16", "raw-float"}

// sdfMeta is sdf.json, everything an importer needs to rebuild the volume from its file.
type sdfMeta struct {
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
	Encoding  sdfEncoding `json:"encoding"`
	Atlas     *sdfAtlas   `json:"atlas,omitempty"`
}

// sdfEncoding turns a stored value back into metres: distance = value*scale + offset.
type sdfEncoding struct {
	Type       string  `json:"type"`
	Endian     string  `json:"endian,omitempty"`
	Scale      float64 `json:"scale"`
	Offset     float64 `json:"offset"`
	UnormScale float64 `json:"unormScale,omitempty"`
}

// sdfAtlas places Z slice k at tile (k mod columns, k / columns), counted from the top-left tile; inside a tile X runs right and Y runs up.
type sdfAtlas struct {
	Columns    int `json:"columns"`
	Rows       int `json:"rows"`
	TileWidth  int `json:"tileWidth"`
	TileHeight int `json:"tileHeight"`
}

type sdfbakeResult struct {
	result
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

func defineSDFBake(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		resolution int
		padding    int
		narrowBand float64
		format     string
		out        string
		asJSON     bool
	)
	fs.IntVar(&resolution, "resolution", sceneperf.SDFBakeDefaultResolution, fmt.Sprintf("voxel count `N` along the longest axis, padding included (%d-%d); voxels are cubes", sceneperf.SDFBakeMinResolution, sceneperf.SDFBakeMaxResolution))
	fs.IntVar(&padding, "padding", sceneperf.SDFBakeDefaultPadding, "margin in `voxels` between the mesh bounds and each face of the volume")
	fs.Float64Var(&narrowBand, "narrow-band", 0, "clamp distances to ±`metres` around the surface and spend the 16-bit range on that band (0 keeps the full distance)")
	fs.StringVar(&format, "format", "slices-png", "volume `encoding`: "+strings.Join(sdfbakeFormats, ", ")+"; slices-png is one 16-bit grayscale atlas of the Z slices")
	fs.StringVar(&out, "o", "", "output `directory` for the volume and sdf.json (default out/<name>-sdf)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return usagef("sdfbake takes one input mesh or scene file, got %d arguments", len(args))
		}
		inputPath := args[0]
		if resolution < sceneperf.SDFBakeMinResolution || resolution > sceneperf.SDFBakeMaxResolution {
			return usagef("-resolution must be between %d and %d, got %d", sceneperf.SDFBakeMinResolution, sceneperf.SDFBakeMaxResolution, resolution)
		}
		if padding < 0 || 2*padding >= resolution {
			return usagef("-padding must be between 0 and %d for -resolution %d, got %d", (resolution-1)/2, resolution, padding)
		}
		if math.IsNaN(narrowBand) || math.IsInf(narrowBand, 0) || narrowBand < 0 {
			return usagef("-narrow-band must be non-negative, got %v", narrowBand)
		}
		var ext string
		switch format {
		case "slices-png":
			ext = ".png"
		case "raw16", "raw-float":
			ext = ".raw"
		default:
			return usagef("-format must be one of %s, got %q", strings.Join(sdfbakeFormats, ", "), format)
		}

		stem := strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath))
		if !isMeshModel(inputPath) {
			stem = sceneBase(inputPath)
		}
		stem = sanitizeFilePart(stem)
		if out == "" {
			out = filepath.Join("out", stem+"-sdf")
		}

		doc := sdfbakeResult{
			result: result{Version: jsonVersion, Command: "sdfbake"},
			Input:  inputPath,
			Format: format,
		}
		srcScene, ds, err := loadMeshInput(inputPath)
		if err != nil && srcScene == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || srcScene == nil || srcScene.Built == nil {
			return a.finish(asJSON, &doc, &doc.result)
		}

		vol, err := sceneperf.BakeSDFVolume(srcScene.Built, sceneperf.SDFBakeOptions{
			Resolution: resolution,
			Padding:    padding,
			NarrowBand: narrowBand,
			FillAtlas:  format == "slices-png",
		})
		if err != nil {
			return err
		}
		data, meta, err := encodeSDFVolume(vol, format, narrowBand)
		if err != nil {
			return err
		}
		meta.File = "sdf" + ext
		meta.Padding = padding

		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
		}
		file := filepath.Join(out, meta.File)
		if err := mediaexr.WriteFile(file, data); err != nil {
			return err
		}
		metaBytes, err := json.MarshalIndent(meta, "", "  ")
		if err != nil {
			return err
		}
		metaPath := filepath.Join(out, "sdf.json")
		if err := mediaexr.WriteFile(metaPath, append(metaBytes, '\n')); err != nil {
			return err
		}

		doc.Dir = out
		doc.File = file
		doc.Meta = metaPath
		doc.Bytes = len(data)
		doc.Triangles = vol.Triangles
		doc.Resolution = vol.Dims
		doc.VoxelSize = sig6(vol.Voxel)
		doc.InsideVoxels = vol.Inside
		doc.MinDistance = sig6(vol.MinDistance)
		doc.MaxDistance = sig6(vol.MaxDistance)
		doc.Bounds = meta.Bounds
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%dx%d voxels of %.4g m, %d inside, %d bytes)\n",
				file, vol.Dims[0], vol.Dims[1], vol.Dims[2], vol.Voxel, vol.Inside, len(data))
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// encodeSDFVolume encodes vol in format and describes it in an sdf.json without its file name and padding. The 16-bit encodings spend their range on ±band, or on ±the volume diagonal, which bounds every distance, without a band; zero maps exactly to 32768.
func encodeSDFVolume(vol *sceneperf.SDFVolume, format string, band float64) ([]byte, sdfMeta, error) {
	nx, ny, nz := vol.Dims[0], vol.Dims[1], vol.Dims[2]
	meta := sdfMeta{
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
	if format == "raw-float" {
		meta.Encoding = sdfEncoding{Type: "float32", Endian: "little", Scale: 1}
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
	meta.Encoding = sdfEncoding{Type: "uint16", Scale: scale, Offset: offset, UnormScale: scale * 65535}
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

	meta.Atlas = &sdfAtlas{Columns: vol.Columns, Rows: vol.Rows, TileWidth: nx, TileHeight: ny}
	data, err := encodeGray16Atlas(vol.Distances, [3]int{nx, ny, nz}, vol.Columns, vol.Rows, quant)
	return data, meta, err
}

// encodeGray16Atlas writes vals, X varying fastest, as one 16-bit grayscale PNG of its Z slices in a columns by rows tile grid: slice k at tile (k mod columns, k / columns) from the top left, X running right and Y up inside a tile. Unused tiles hold 0.
func encodeGray16Atlas(vals []float32, dims [3]int, columns, rows int, quant func(float32) uint16) ([]byte, error) {
	return encodeAtlas16([][]float32{vals}, dims, columns, rows, quant)
}

// encodeAtlas16 is encodeGray16Atlas for one to four channels: one is grayscale, more fill R, G, B and A in order, A opaque when there are fewer than four, and unused tiles hold 0 in every channel but such an A.
func encodeAtlas16(chans [][]float32, dims [3]int, columns, rows int, quant func(float32) uint16) ([]byte, error) {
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
