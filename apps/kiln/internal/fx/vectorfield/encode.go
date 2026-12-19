package vectorfield

import (
	"bytes"
	"encoding/binary"
	"errors"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"image"
	"image/color"
	"math"
	"strconv"
)

// EncodeFGA writes g as Unreal's ASCII vector field: the cell counts, the box's min and max corners, then one velocity per cell with X varying fastest, every value followed by a comma. Unreal's FGA importer (UVectorFieldStaticFactory) reads the values in that order and ignores the line breaks. Pass a grid already In(Unreal).
func EncodeFGA(g *Grid) []byte {
	var b []byte
	line := func(vs ...float64) {
		for _, v := range vs {
			b = strconv.AppendFloat(b, v, 'g', -1, 32)
			b = append(b, ',')
		}
		b = append(b, '\n')
	}
	for _, d := range g.Dims {
		b = strconv.AppendInt(b, int64(d), 10)
		b = append(b, ',')
	}
	b = append(b, '\n')
	line(float64(float32(g.Min[0])), float64(float32(g.Min[1])), float64(float32(g.Min[2])))
	line(float64(float32(g.Max[0])), float64(float32(g.Max[1])), float64(float32(g.Max[2])))
	for _, v := range g.Vel {
		line(float64(v[0]), float64(v[1]), float64(v[2]))
	}
	return b
}

// EncodeVF writes g as Unity VFX Graph's binary vector field: the four bytes "VF_V", the cell counts as little-endian uint16s, then three little-endian float32s per cell with X varying fastest. The file carries no bounds; the graph's field transform places it. Pass a grid already In(Unity).
func EncodeVF(g *Grid) ([]byte, error) {
	for _, d := range g.Dims {
		if d < 1 || d > math.MaxUint16 {
			return nil, errors.New("vf: a side must have 1-65535 cells")
		}
	}
	b := make([]byte, 0, 10+12*len(g.Vel))
	b = append(b, "VF_V"...)
	for _, d := range g.Dims {
		b = binary.LittleEndian.AppendUint16(b, uint16(d))
	}
	for _, v := range g.Vel {
		for _, c := range v {
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(c))
		}
	}
	return b, nil
}

// EncodeRaw writes g's velocities as little-endian RGB float32s, or IEEE half floats when half is set, X varying fastest.
func EncodeRaw(g *Grid, half bool) []byte {
	size := 4
	if half {
		size = 2
	}
	b := make([]byte, 0, 3*size*len(g.Vel))
	for _, v := range g.Vel {
		for _, c := range v {
			if half {
				b = binary.LittleEndian.AppendUint16(b, mediaexr.Float32ToHalf(c))
			} else {
				b = binary.LittleEndian.AppendUint32(b, math.Float32bits(c))
			}
		}
	}
	return b
}

// SliceScale is the step of EncodeSlicesPNG's 16-bit channels for a grid whose largest speed is maxMag: a component is value·scale + offset with offset = -32768·scale, so 32768 is exactly zero and ±maxMag fits.
func SliceScale(maxMag float64) (scale, offset float64) {
	scale = max(maxMag, 1e-9) / 32767
	return scale, -32768 * scale
}

// EncodeSlicesPNG writes g as one 16-bit RGB PNG of its Z slices in a columns-wide tile grid, slice k at tile (k mod columns, k / columns) from the top left, X running right and Y up inside a tile; the velocity's X, Y and Z are R, G and B, encoded with SliceScale. Unused tiles hold zero velocity.
func EncodeSlicesPNG(g *Grid, columns int, maxMag float64) ([]byte, error) {
	nx, ny, nz := g.Dims[0], g.Dims[1], g.Dims[2]
	rows := (nz + columns - 1) / columns
	scale, offset := SliceScale(maxMag)
	img := image.NewRGBA64(image.Rect(0, 0, columns*nx, rows*ny))
	for p := 0; p < len(img.Pix); p += 8 {
		copy(img.Pix[p:p+8], []byte{0x80, 0, 0x80, 0, 0x80, 0, 0xff, 0xff})
	}
	q := func(c float32) uint16 {
		return uint16(max(0, min(65535, math.Round((float64(c)-offset)/scale))))
	}
	for k := range nz {
		tx, ty := (k%columns)*nx, (k/columns)*ny
		for j := range ny {
			for i := range nx {
				v := g.Vel[g.Index(i, j, k)]
				img.SetRGBA64(tx+i, ty+ny-1-j, color.RGBA64{R: q(v[0]), G: q(v[1]), B: q(v[2]), A: 0xffff})
			}
		}
	}
	var buf bytes.Buffer
	if err := mediaexr.EncodePNG(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
