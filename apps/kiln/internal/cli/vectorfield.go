package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/sceneperf"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/vectorfield"
)

var vectorfieldCommand = &command{
	name:    "vectorfield",
	summary: "Bake a 3D vector field for GPU particles from curl noise, vortices, attractors and wind deflected around a mesh, as Unreal .fga, Unity VFX Graph .vf, raw or slice-atlas volumes",
	define:  defineVectorfield,
}

// vectorfieldFormats are the outputs -format takes, in the order the help lists them.
var vectorfieldFormats = []string{"fga", "vf", "slices-png", "raw-half", "raw-float"}

// vfMeta is field.json: what each output holds and how it maps into its engine.
type vfMeta struct {
	Version int `json:"version"`
	// Resolution, Bounds and CellSize are in Kiln's frame: glTF's right-handed Y up, metres.
	Resolution   [3]int         `json:"resolution"`
	Bounds       scenecore4.Box `json:"bounds"`
	CellSize     [3]float64     `json:"cellSize"`
	Sampling     string         `json:"sampling"`
	MaxMagnitude float64        `json:"maxMagnitude"`
	Units        string         `json:"units"`
	Axes         string         `json:"axes"`
	Outputs      []vfOutput     `json:"outputs"`
}

// vfOutput is one file of the field in its own frame; its resolution, bounds and maxMagnitude are in that frame's units.
type vfOutput struct {
	Format       string            `json:"format"`
	File         string            `json:"file"`
	Frame        vectorfield.Frame `json:"frame"`
	Resolution   [3]int            `json:"resolution"`
	Bounds       scenecore4.Box    `json:"bounds"`
	MaxMagnitude float64           `json:"maxMagnitude"`
	AxisOrder    []string          `json:"axisOrder"`
	Encoding     *sdfEncoding      `json:"encoding,omitempty"`
	Atlas        *sdfAtlas         `json:"atlas,omitempty"`
	Import       string            `json:"import"`
}

type vectorfieldResult struct {
	result
	Dir          string         `json:"dir,omitempty"`
	Meta         string         `json:"meta,omitempty"`
	Files        []string       `json:"files,omitempty"`
	Preview      string         `json:"preview,omitempty"`
	Resolution   [3]int         `json:"resolution"`
	Bounds       scenecore4.Box `json:"bounds"`
	MaxMagnitude float64        `json:"maxMagnitude"`
	Triangles    int            `json:"triangles,omitempty"`
}

func defineVectorfield(a *app, fs *flag.FlagSet) func(args []string) error {
	var (
		resStr, boundsStr, windStr, meshPath, formatStr, previewAxis, out string
		fromSmoke                                                         string
		vortices, attractors, repulsors                                   multiFlag
		curl                                                              vectorfield.Curl
		falloff, strength                                                 float64
		normalize, asJSON                                                 bool
	)
	fs.StringVar(&resStr, "resolution", "32", "cells `N` along the longest side of the box (the others in proportion), or X,Y,Z; at most 256 a side")
	fs.StringVar(&boundsStr, "bounds", "", "box `minX,minY,minZ,maxX,maxY,maxZ` in metres (default the mesh's bounds grown by a quarter of its longest side and the falloff, else -1,-1,-1,1,1,1)")
	fs.StringVar(&windStr, "wind", "0,0,0", "uniform base velocity `x,y,z` in m/s")
	fs.Float64Var(&curl.Strength, "curl", 0, "curl noise `speed` in m/s, divergence-free; 0 leaves it out")
	fs.Float64Var(&curl.Scale, "curl-scale", 0.5, "size in `metres` of the coarsest curl noise cell")
	fs.IntVar(&curl.Octaves, "octaves", 3, "curl noise `octaves` (1-8), each half the size and speed of the last")
	fs.Int64Var(&curl.Seed, "seed", 1, "curl noise `seed`")
	fs.Var(&vortices, "vortex", "vortex `cx,cy,cz,ax,ay,az,speed,radius`: counterclockwise about the axis seen from its tip, speed m/s at radius metres from it; repeatable")
	fs.Var(&attractors, "attractor", "attractor `cx,cy,cz,speed,radius`: pulls toward the centre at speed m/s at radius metres, less nearer and farther; repeatable")
	fs.Var(&repulsors, "repulsor", "repulsor `cx,cy,cz,speed,radius`: an attractor pushing away; repeatable")
	fs.StringVar(&meshPath, "mesh", "", "obstacle `file` (.glb, .gltf, .obj, .stl or scene): the field flows around it, tangent at its surface and unchanged beyond -falloff, zero inside")
	fs.Float64Var(&falloff, "falloff", 0, "distance in `metres` over which the mesh's deflection fades (default a fifth of the mesh's longest side)")
	fs.StringVar(&fromSmoke, "from-smokesim", "", "bake the velocity of a kiln smokesim -volume `directory` (its first frame) or of one of its velocity files, at its own grid and bounds, instead of sampling sources")
	fs.Float64Var(&strength, "strength", 1, "`factor` multiplying the whole field, or with -normalize its largest speed")
	fs.BoolVar(&normalize, "normalize", false, "scale the field so its largest speed is -strength")
	fs.StringVar(&formatStr, "format", "fga,vf,slices-png", "comma-separated `outputs`: "+strings.Join(vectorfieldFormats, ", "))
	fs.StringVar(&previewAxis, "preview", "y", "middle slice drawn to preview.png with speed and arrows, across `axis` x, y or z, or none")
	fs.StringVar(&out, "o", "", "output `directory` (default out/vectorfield, or out/<mesh>-vectorfield)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return usagef("vectorfield takes no positional arguments, got %d; pass a mesh with -mesh", len(args))
		}
		f := &vectorfield.Field{Curl: curl, Scale: strength}
		var err error
		if f.Wind, err = parseVec3CSV(windStr); err != nil {
			return usagef("-wind: %v", err)
		}
		for _, s := range vortices {
			v, err := vfNumbers(s, 8)
			if err != nil {
				return usagef("-vortex: %v", err)
			}
			f.Vortices = append(f.Vortices, vectorfield.Vortex{Center: vectorfield.Vec(v[0:3]), Axis: vectorfield.Vec(v[3:6]), Strength: v[6], Radius: v[7]})
		}
		for _, l := range []struct {
			list multiFlag
			sign float64
		}{{attractors, 1}, {repulsors, -1}} {
			for _, s := range l.list {
				v, err := vfNumbers(s, 5)
				if err != nil {
					return usagef("-attractor and -repulsor: %v", err)
				}
				f.Attractors = append(f.Attractors, vectorfield.Attractor{Center: vectorfield.Vec(v[0:3]), Strength: l.sign * v[3], Radius: v[4]})
			}
		}
		if fromSmoke != "" {
			var clash []string
			fs.Visit(func(fl *flag.Flag) {
				if slices.Contains([]string{"resolution", "bounds", "wind", "curl", "curl-scale", "octaves", "seed", "vortex", "attractor", "repulsor", "mesh", "falloff"}, fl.Name) {
					clash = append(clash, "-"+fl.Name)
				}
			})
			if len(clash) > 0 {
				return usagef("-from-smokesim takes its grid and velocity from the volume, so it cannot be combined with %s", strings.Join(clash, ", "))
			}
		} else if f.Curl.Strength == 0 && len(f.Vortices) == 0 && len(f.Attractors) == 0 && f.Wind == (vectorfield.Vec{}) {
			return usagef("nothing to sample: give -curl, -vortex, -attractor, -repulsor, -wind or -from-smokesim")
		}
		if !(strength > 0) || math.IsInf(strength, 0) {
			return usagef("-strength must be positive, got %v", strength)
		}
		if math.IsNaN(falloff) || math.IsInf(falloff, 0) || falloff < 0 {
			return usagef("-falloff must be non-negative, got %v", falloff)
		}
		if previewAxis != "none" && !slices.Contains(vectorfield.PreviewAxes, previewAxis) {
			return usagef("-preview must be x, y, z or none, got %q", previewAxis)
		}
		var formats []string
		for _, s := range strings.Split(formatStr, ",") {
			s = strings.TrimSpace(s)
			if !slices.Contains(vectorfieldFormats, s) {
				return usagef("-format takes %s, got %q", strings.Join(vectorfieldFormats, ", "), s)
			}
			if !slices.Contains(formats, s) {
				formats = append(formats, s)
			}
		}

		doc := vectorfieldResult{result: result{Version: jsonVersion, Command: "vectorfield"}}
		var lo, hi vectorfield.Vec
		haveBounds := boundsStr != ""
		if haveBounds {
			b, err := vfNumbers(boundsStr, 6)
			if err != nil {
				return usagef("-bounds: %v", err)
			}
			lo, hi = vectorfield.Vec(b[0:3]), vectorfield.Vec(b[3:6])
			for i := range 3 {
				if !(hi[i] > lo[i]) {
					return usagef("-bounds: max must exceed min on every axis, got %v", boundsStr)
				}
			}
		} else {
			lo, hi = vectorfield.Vec{-1, -1, -1}, vectorfield.Vec{1, 1, 1}
		}

		stem := "vectorfield"
		if meshPath != "" {
			stem = sanitizeFilePart(strings.TrimSuffix(filepath.Base(meshPath), filepath.Ext(meshPath)))
			if !isMeshModel(meshPath) {
				stem = sanitizeFilePart(sceneBase(meshPath))
			}
			stem += "-vectorfield"
			src, ds, err := loadMeshInput(meshPath)
			if err != nil && src == nil {
				return err
			}
			doc.Diagnostics = append(doc.Diagnostics, ds...)
			if diag.HasErrors(ds) || src == nil || src.Built == nil {
				return a.finish(asJSON, &doc, &doc.result)
			}
			sdf, err := sceneperf.NewMeshSDF(src.Built)
			if err != nil {
				return err
			}
			doc.Triangles = sdf.Triangles
			longest := max(sdf.Max[0]-sdf.Min[0], sdf.Max[1]-sdf.Min[1], sdf.Max[2]-sdf.Min[2])
			if falloff == 0 {
				falloff = max(longest/5, 1e-3)
			}
			if !haveBounds {
				pad := longest/4 + falloff
				for i := range 3 {
					lo[i], hi[i] = sdf.Min[i]-pad, sdf.Max[i]+pad
				}
			}
			f.Obstacle = &vectorfield.Obstacle{Falloff: falloff, Nearest: sdf.Nearest}
		}
		var g *vectorfield.Grid
		var dims [3]int
		if fromSmoke != "" {
			if g, err = loadSmokeVelocity(fromSmoke); err != nil {
				return err
			}
			dims, lo, hi = g.Dims, g.Min, g.Max
			stem = sanitizeFilePart(filepath.Base(filepath.Clean(fromSmoke)))
			if st, err := os.Stat(fromSmoke); err == nil && !st.IsDir() {
				stem = sanitizeFilePart(filepath.Base(filepath.Dir(filepath.Clean(fromSmoke))))
			}
			stem += "-vectorfield"
			if !normalize {
				g.Scale(strength)
			}
		} else {
			if err := f.Validate(); err != nil {
				return usagef("%v", err)
			}
			if dims, err = parseVectorfieldResolution(resStr, lo, hi); err != nil {
				return usagef("-resolution: %v", err)
			}
			g = vectorfield.Sample(f, dims, lo, hi)
		}
		if out == "" {
			out = filepath.Join("out", stem)
		}

		maxMag := g.MaxMagnitude()
		if normalize && maxMag > 0 {
			g.Scale(strength / maxMag)
			maxMag = g.MaxMagnitude()
		}
		if err := os.MkdirAll(out, 0o755); err != nil {
			return err
		}
		meta := vfMeta{
			Version: 1, Resolution: dims, Bounds: scenecore4.Box{Min: scenecore2.Vec(lo), Max: scenecore2.Vec(hi)},
			Sampling: "cell centres: cell (i, j, k) is at min + (i+0.5, j+0.5, k+0.5) * cellSize", MaxMagnitude: sig6(maxMag),
			Units: "positions in metres, velocities in m/s", Axes: vectorfield.GLTF.Axes,
		}
		for i := range 3 {
			meta.CellSize[i] = sig6((hi[i] - lo[i]) / float64(dims[i]))
		}
		write := func(name string, data []byte) error {
			p := filepath.Join(out, name)
			if err := mediaexr.WriteFile(p, data); err != nil {
				return err
			}
			doc.Files = append(doc.Files, p)
			return nil
		}
		for _, format := range formats {
			o, data, err := encodeVectorfield(g, format, maxMag)
			if err != nil {
				return err
			}
			if err := write(o.File, data); err != nil {
				return err
			}
			meta.Outputs = append(meta.Outputs, o)
		}
		if previewAxis != "none" {
			img, err := vectorfield.Preview(g, previewAxis, maxMag)
			if err != nil {
				return err
			}
			doc.Preview = filepath.Join(out, "preview.png")
			if err := mediaexr.WritePNG(doc.Preview, img); err != nil {
				return err
			}
		}
		metaBytes, err := json.MarshalIndent(meta, "", "  ")
		if err != nil {
			return err
		}
		doc.Meta = filepath.Join(out, "field.json")
		if err := mediaexr.WriteFile(doc.Meta, append(metaBytes, '\n')); err != nil {
			return err
		}
		doc.Dir, doc.Resolution, doc.Bounds, doc.MaxMagnitude = out, dims, meta.Bounds, meta.MaxMagnitude
		if !asJSON {
			fmt.Fprintf(a.stdout, "%s (%dx%dx%d cells, max %.4g m/s: %s)\n", out, dims[0], dims[1], dims[2], maxMag, strings.Join(formats, ", "))
		}
		return a.finish(asJSON, &doc, &doc.result)
	}
}

// encodeVectorfield writes g in format, converted to the frame of the engine that reads it, and describes the file.
func encodeVectorfield(g *vectorfield.Grid, format string, maxMag float64) (vfOutput, []byte, error) {
	frame := vectorfield.GLTF
	switch format {
	case "fga":
		frame = vectorfield.Unreal
	case "vf":
		frame = vectorfield.Unity
	}
	eg := g.In(frame)
	o := vfOutput{
		Format: format, Frame: frame, Resolution: eg.Dims,
		Bounds:       scenecore4.Box{Min: sig6v(eg.Min), Max: sig6v(eg.Max)},
		MaxMagnitude: sig6(maxMag * frame.PerMetre),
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
		o.Encoding = &sdfEncoding{Type: "float32", Endian: "little", Scale: 1}
		if format == "raw-half" {
			o.File, o.Encoding.Type = "field-half.raw", "float16"
		}
		o.Import = "RGB per cell, X varying fastest, then Y, then Z"
		data = vectorfield.EncodeRaw(eg, format == "raw-half")
	case "slices-png":
		o.File = "field.png"
		columns, rows := sceneperf.SDFAtlasGrid(eg.Dims[2])
		scale, offset := vectorfield.SliceScale(maxMag)
		o.Encoding = &sdfEncoding{Type: "uint16", Scale: sig6(scale), Offset: sig6(offset), UnormScale: sig6(scale * 65535)}
		o.Atlas = &sdfAtlas{Columns: columns, Rows: rows, TileWidth: eg.Dims[0], TileHeight: eg.Dims[1]}
		o.Import = "One 16-bit RGB atlas of the Z slices: slice k at tile (k mod columns, k / columns) from the top left, Y up inside a tile; component = value * scale + offset"
		data, err = vectorfield.EncodeSlicesPNG(eg, columns, maxMag)
	}
	return o, data, err
}

// parseVectorfieldResolution reads N, cells along the longest side of the box with the others in proportion, or X,Y,Z.
func parseVectorfieldResolution(s string, lo, hi vectorfield.Vec) ([3]int, error) {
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
func vfNumbers(s string, n int) ([]float64, error) {
	v, err := parseFloatList(s)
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
	return scenecore2.Vec{sig6(v[0]), sig6(v[1]), sig6(v[2])}
}
