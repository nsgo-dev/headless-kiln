package blendsim

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The Dynamic Paint settings kiln reads, as saving files from Blender 5.2 shows them.
const (
	// DynamicPaintModifierData.type
	dpCanvas = 1
	// DynamicPaintSurface.format
	dpFormatVertex = 1
	// DynamicPaintSurface.type
	dpPaint    = 0
	dpDisplace = 1
	dpWeight   = 2
	dpWave     = 3
	// DynamicPaintSurface.flags
	dpActive = 1
	// The cache kind a Dynamic Paint .bphys header names.
	kindDynamicPaint = 5
)

// dpPointSize is the size of one vertex's state in a Dynamic Paint cache, by surface type: a paint's two colours, the first laid over the second, its wetness between them; a displacement's depth; a weight; a wave's height first.
var dpPointSize = map[int]int{dpPaint: 40, dpDisplace: 4, dpWeight: 4, dpWave: 16}

// dynamicPaint is the Dynamic Paint modifier: a brush, and a canvas surface kept as an image sequence, leave the mesh as Blender shows it, as they are; a canvas's vertex surfaces show their baked disk cache at the scene's frame (the first cached frame before the cache, the last after it). A paint surface writes the colour of each vertex, its first paint laid over its second, to the byte colour attribute per corner its first output names and its wetness, as grey, to the one its second names; a weight surface writes each vertex's weight to the vertex group its output names; a displace surface moves each vertex its depth times the displace factor against its normal, and a wave surface its height along it. A vertex surface whose cache is not baked to disk, or holds another vertex count, is an error.
func dynamicPaint(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	if md.Value.Int("type") != dpCanvas {
		return m, nil
	}
	out := m
	for _, s := range md.Value.Get("canvas").List("surfaces") {
		if s.Int("flags")&dpActive == 0 || s.Int("format") != dpFormatVertex {
			continue
		}
		var err error
		if out, err = dpSurface(o, out, md, s); err != nil {
			return nil, fmt.Errorf("surface %q: %w", s.String("name"), err)
		}
	}
	return out, nil
}

// dpSurface shows the vertex surface s on mesh m.
func dpSurface(o *blend.Object, m *blend.Mesh, md blend.Modifier, s blend.Value) (*blend.Mesh, error) {
	kind := int(s.Int("type"))
	size, ok := dpPointSize[kind]
	if !ok {
		return nil, fmt.Errorf("its type %d is not one kiln reads", kind)
	}
	if md.Scene == nil {
		return nil, errors.New("no scene frame was given to read its cache at")
	}
	c, err := Open(s.Get("pointcache"), o.Name, -1, md.Scene.FileName, md.Open)
	if err != nil {
		return nil, err
	}
	if !c.Disk {
		return nil, errors.New("its cache is kept in the file, which Blender does not do for Dynamic Paint and kiln does not read")
	}
	frame := min(max(int(math.Floor(md.Scene.Frame)), c.Start), c.End)
	data, err := c.open(c.File(frame))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.File(frame), err)
	}
	points, err := ParseDynamicPaint(data, kind, size)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.File(frame), err)
	}
	n := len(points) / size
	if n != len(m.Positions) {
		return nil, fmt.Errorf("its cache holds %d points, but the mesh entering it has %d vertices", n, len(m.Positions))
	}
	f := func(v, k int) float64 {
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(points[v*size+k*4:])))
	}
	out := *m
	switch kind {
	case dpPaint:
		colors := make([][4]float64, n)
		for v := range colors {
			a1, a2 := f(v, 3), f(v, 9)
			a := a1 + a2*(1-a1)
			colors[v][3] = a
			if a > 0 {
				for k := range 3 {
					colors[v][k] = (f(v, k)*a1 + f(v, 6+k)*a2*(1-a1)) / a
				}
			}
		}
		dpWriteColors(&out, s.String("output_name"), func(v int) [4]float64 { return colors[v] })
		dpWriteColors(&out, s.String("output_name2"), func(v int) [4]float64 { w := f(v, 4); return [4]float64{w, w, w, 1} })
	case dpWeight:
		groups := o.VertexGroups
		if len(m.VertexGroups) > 0 {
			groups = m.VertexGroups
		}
		g := slices.Index(groups, s.String("output_name"))
		if g < 0 {
			break
		}
		out.Weights = make([][]blend.Weight, n)
		for v := range n {
			var ws []blend.Weight
			if v < len(m.Weights) {
				ws = slices.DeleteFunc(slices.Clone(m.Weights[v]), func(w blend.Weight) bool { return w.Group == g })
			}
			if w := min(max(f(v, 0), 0), 1); w > 0 {
				ws = append(ws, blend.Weight{Group: g, Weight: float32(w)})
			}
			out.Weights[v] = ws
		}
	case dpDisplace, dpWave:
		normals := m.VertexNormals()
		// A wave moves by its height alone; Blender leaves the displace factor to displace surfaces.
		factor := 1.0
		if kind == dpDisplace {
			factor = -s.Float("disp_factor")
		}
		out.Positions = make([][3]float32, n)
		for v, p := range m.Positions {
			d := f(v, 0) * factor
			for k := range 3 {
				out.Positions[v][k] = float32(float64(p[k]) + d*float64(normals[v][k]))
			}
		}
		out.ShapeKeys = nil
	}
	return &out, nil
}

// dpWriteColors replaces the colours of mesh m's byte colour attribute per corner named name, if it has one, with each corner's vertex's colour col gives, stored in bytes as Blender stores them and read back linear as its Python API gives them. Blender writes no other kind of colour attribute.
func dpWriteColors(m *blend.Mesh, name string, col func(v int) [4]float64) {
	if name == "" || !slices.ContainsFunc(m.Attributes, func(a blend.Attribute) bool {
		return a.Name == name && a.Domain == "corner" && a.Type == "byte_color"
	}) {
		return
	}
	data := make([][4]float32, len(m.CornerVerts))
	for c, v := range m.CornerVerts {
		x := col(int(v))
		for k := range 3 {
			data[c][k] = srgbByteToLinear(x[k])
		}
		data[c][3] = float32(math.Round(min(max(x[3], 0), 1)*255) / 255)
	}
	m.Colors = slices.Clone(m.Colors)
	for i, c := range m.Colors {
		if c.Name == name && c.Corner {
			m.Colors[i].Data = data
		}
	}
	m.Attributes = slices.Clone(m.Attributes)
	for i, a := range m.Attributes {
		if a.Name == name && a.Domain == "corner" && a.Type == "byte_color" {
			vals := make([]float32, 0, 4*len(data))
			for _, d := range data {
				vals = append(vals, d[:]...)
			}
			m.Attributes[i].Values = vals
		}
	}
}

// srgbByteToLinear is the linear value of the sRGB byte Blender stores x in.
func srgbByteToLinear(x float64) float32 {
	c := math.Round(min(max(x, 0), 1)*255) / 255
	if c <= 0.04045 {
		return float32(c / 12.92)
	}
	return float32(math.Pow((c+0.055)/1.055, 2.4))
}

// ParseDynamicPaint reads one frame of a Dynamic Paint disk cache, a .bphys file: the 8-byte magic BPHYSICS, then little-endian the cache kind (5), the point count and a data type word, the 4-byte version 1.01, the surface type, and the points' states of size bytes each as one array, stored as it is or, after a byte naming the compression and its size in a uint32, as Zstandard over the array split into byte planes, each delta coded. kind is the surface type the file must hold. It returns the array.
func ParseDynamicPaint(data []byte, kind, size int) ([]byte, error) {
	if len(data) < 29 || string(data[:8]) != "BPHYSICS" {
		return nil, errors.New("not a Blender point cache file")
	}
	le := binary.LittleEndian
	if k := le.Uint32(data[8:]) & 0xffff; k != kindDynamicPaint {
		return nil, fmt.Errorf("the file caches a simulation of kind %d, not Dynamic Paint", k)
	}
	n := int(le.Uint32(data[12:]))
	if t := int(le.Uint32(data[24:])); t != kind {
		return nil, fmt.Errorf("the file caches a surface of type %d, not %d; two surfaces of one canvas share their cache files", t, kind)
	}
	if n < 0 || n*size > 64*len(data)+1<<20 {
		return nil, fmt.Errorf("the file claims %d points", n)
	}
	off := 28
	switch mode := data[off]; mode {
	case compressNone:
		off++
		if off+n*size > len(data) {
			return nil, errors.New("the file ends inside its points")
		}
		return data[off : off+n*size], nil
	case compressZstdFil:
		off++
		if off+4 > len(data) {
			return nil, errors.New("the file ends inside its points")
		}
		packed := int(le.Uint32(data[off:]))
		off += 4
		if packed < 0 || off+packed > len(data) {
			return nil, errors.New("the file ends inside its points")
		}
		plain, err := blend.DecompressZstd(data[off:off+packed], n*size)
		if err != nil {
			return nil, err
		}
		if len(plain) != n*size {
			return nil, fmt.Errorf("the file holds %d bytes for %d points", len(plain), n)
		}
		return unfilter(plain, size), nil
	default:
		return nil, fmt.Errorf("the file names compression %d, which kiln does not read", mode)
	}
}
