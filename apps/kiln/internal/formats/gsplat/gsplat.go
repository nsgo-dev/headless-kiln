// Package gsplat reads, cleans and writes 3D Gaussian splat clouds for kiln gsplat: the INRIA .ply layout of the 3DGS reference code and antimatter15's 32-byte .splat, cropping, floater removal, reorientation with spherical harmonics rotated along, importance decimation and a density-grid mesh through scene's marching cubes.
package gsplat

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/ply"
)

// SHC0 is the degree-0 spherical harmonic constant: a splat's base colour is 0.5 + SHC0·DC.
const SHC0 = 0.28209479177387814

// Splat is one Gaussian: its centre, its standard deviations along its own axes (linear, not the log the .ply stores), its unit rotation quaternion (w, x, y, z), its opacity from 0 to 1 (not the logit the .ply stores) and its degree-0 spherical harmonic coefficients per channel.
type Splat struct {
	Pos     [3]float32
	Scale   [3]float32
	Rot     [4]float32
	Opacity float32
	DC      [3]float32
}

// Color is the splat's base colour, its view-independent term, 0 to 1 per channel as the 3DGS renderer clamps it.
func (s Splat) Color() [3]float64 {
	var c [3]float64
	for i := range 3 {
		c[i] = min(1, max(0, 0.5+SHC0*float64(s.DC[i])))
	}
	return c
}

// Importance is opacity times the volume of the splat's ellipsoid, up to a constant, which decimation keeps the largest of.
func (s Splat) Importance() float64 {
	return float64(s.Opacity) * float64(s.Scale[0]) * float64(s.Scale[1]) * float64(s.Scale[2])
}

// Cloud is a splat cloud. Rest holds the higher spherical harmonic coefficients, RestPerChannel per colour channel per splat in the .ply's order: all of red's, then green's, then blue's, by band; it is empty for a cloud of degree 0.
type Cloud struct {
	Splats         []Splat
	RestPerChannel int
	Rest           []float32
}

// Degree is the spherical harmonic degree, 0 to 3.
func (c *Cloud) Degree() int {
	switch c.RestPerChannel {
	case 3:
		return 1
	case 8:
		return 2
	case 15:
		return 3
	}
	return 0
}

// rest returns splat i's higher coefficients.
func (c *Cloud) rest(i int) []float32 {
	n := 3 * c.RestPerChannel
	return c.Rest[i*n : (i+1)*n]
}

// keep keeps the splats keep reports true for, in order, and returns how many it removed.
func (c *Cloud) keep(keep func(i int) bool) int {
	n := 3 * c.RestPerChannel
	j := 0
	for i := range c.Splats {
		if !keep(i) {
			continue
		}
		if i != j {
			c.Splats[j] = c.Splats[i]
			copy(c.Rest[j*n:(j+1)*n], c.Rest[i*n:(i+1)*n])
		}
		j++
	}
	removed := len(c.Splats) - j
	c.Splats = c.Splats[:j]
	c.Rest = c.Rest[:j*n]
	return removed
}

// IsSplatFile reports whether path names a file Load reads: a .ply or a .splat.
func IsSplatFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ply", ".splat":
		return true
	}
	return false
}

// Load reads the splat cloud at path, a .ply or a .splat.
func Load(path string) (*Cloud, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ply":
		return ReadPLY(r)
	case ".splat":
		st, err := f.Stat()
		if err != nil {
			return nil, err
		}
		return ReadSplat(r, st.Size())
	}
	return nil, fmt.Errorf("gsplat: %s is neither a .ply nor a .splat", path)
}

// Save writes c to path, a .ply or a .splat, through a temporary file renamed into place.
func Save(path string, c *Cloud) error {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".ply" && ext != ".splat" {
		return fmt.Errorf("gsplat: %s is neither a .ply nor a .splat", path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := atomicfile.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	if ext == ".ply" {
		err = WritePLY(tmp, c)
	} else {
		err = WriteSplat(tmp, c)
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// ReadPLY reads a 3D Gaussian splat .ply in the INRIA layout: a vertex element with x, y, z, f_dc_0..2, f_rest_0.. (0, 9, 24 or 45 of them), opacity (a logit), scale_0..2 (logs) and rot_0..3 (w, x, y, z, not necessarily unit). Other vertex properties, such as the zero normals 3DGS writes, are ignored.
func ReadPLY(r io.Reader) (*Cloud, error) {
	c := &Cloud{}
	var idx struct {
		pos, dc, scale [3]int
		rot            [4]int
		opacity        int
		rest           []int
	}
	_, err := ply.Read(r, func(e *ply.Element, i int, row *ply.Row) error {
		if e.Name != "vertex" {
			return nil
		}
		if i == 0 {
			if e.Prop("packed_position") >= 0 || e.Prop("packed_rotation") >= 0 {
				return errors.New("gsplat: the .ply is a compressed splat (packed_position, packed_rotation); decompress it to the INRIA layout first")
			}
			find := func(name string) (int, error) {
				j := e.Prop(name)
				if j < 0 || e.Props[j].List() {
					return 0, fmt.Errorf("gsplat: the .ply vertex element has no %s, so it is not a 3D Gaussian splat in the INRIA layout", name)
				}
				return j, nil
			}
			var err error
			for k, n := range []string{"x", "y", "z"} {
				if idx.pos[k], err = find(n); err != nil {
					return err
				}
			}
			for k := range 3 {
				if idx.dc[k], err = find("f_dc_" + strconv.Itoa(k)); err != nil {
					return err
				}
				if idx.scale[k], err = find("scale_" + strconv.Itoa(k)); err != nil {
					return err
				}
			}
			for k := range 4 {
				if idx.rot[k], err = find("rot_" + strconv.Itoa(k)); err != nil {
					return err
				}
			}
			if idx.opacity, err = find("opacity"); err != nil {
				return err
			}
			for k := 0; ; k++ {
				j := e.Prop("f_rest_" + strconv.Itoa(k))
				if j < 0 {
					break
				}
				idx.rest = append(idx.rest, j)
			}
			switch len(idx.rest) {
			case 0, 9, 24, 45:
			default:
				return fmt.Errorf("gsplat: the .ply has %d f_rest properties, want 0, 9, 24 or 45 (spherical harmonics of degree 0 to 3)", len(idx.rest))
			}
			c.RestPerChannel = len(idx.rest) / 3
			c.Splats = make([]Splat, 0, e.Count)
			c.Rest = make([]float32, 0, e.Count*len(idx.rest))
		}
		v := row.Values
		var s Splat
		for k := range 3 {
			s.Pos[k] = float32(v[idx.pos[k]])
			s.DC[k] = float32(v[idx.dc[k]])
			s.Scale[k] = float32(math.Exp(v[idx.scale[k]]))
		}
		var q [4]float64
		for k := range 4 {
			q[k] = v[idx.rot[k]]
		}
		s.Rot = unitQuat(q)
		s.Opacity = float32(sigmoid(v[idx.opacity]))
		c.Splats = append(c.Splats, s)
		for _, j := range idx.rest {
			c.Rest = append(c.Rest, float32(v[j]))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(c.Splats) == 0 {
		return nil, errors.New("gsplat: the .ply has no splats")
	}
	return c, nil
}

// WritePLY writes c as a binary little-endian .ply in the INRIA layout, with zero normals as the 3DGS reference code writes them.
func WritePLY(w io.Writer, c *Cloud) error {
	names := []string{"x", "y", "z", "nx", "ny", "nz", "f_dc_0", "f_dc_1", "f_dc_2"}
	for k := range 3 * c.RestPerChannel {
		names = append(names, "f_rest_"+strconv.Itoa(k))
	}
	names = append(names, "opacity", "scale_0", "scale_1", "scale_2", "rot_0", "rot_1", "rot_2", "rot_3")
	e := ply.Element{Name: "vertex", Count: len(c.Splats)}
	for _, n := range names {
		e.Props = append(e.Props, ply.Property{Name: n, Type: ply.Float32})
	}
	h := ply.Header{Format: ply.BinaryLittleEndian, Elements: []ply.Element{e}}
	nRest := 3 * c.RestPerChannel
	return ply.Write(w, h, func(_ *ply.Element, i int, row *ply.Row) {
		s := c.Splats[i]
		v := row.Values
		for k := range 3 {
			v[k] = float64(s.Pos[k])
			v[3+k] = 0
			v[6+k] = float64(s.DC[k])
		}
		for k, x := range c.rest(i) {
			v[9+k] = float64(x)
		}
		o := 9 + nRest
		v[o] = logit(float64(s.Opacity))
		for k := range 3 {
			v[o+1+k] = math.Log(math.Max(float64(s.Scale[k]), 1e-30))
		}
		for k := range 4 {
			v[o+4+k] = float64(s.Rot[k])
		}
	})
}

// splatRecord is the size of one splat in antimatter15's .splat: position and scale as six little-endian float32s, colour and opacity as four bytes and the rotation (w, x, y, z) as four bytes mapping -1..1 to 0..255.
const splatRecord = 32

// ReadSplat reads size bytes of an antimatter15 .splat from r. The format keeps only the base colour, so the cloud is of degree 0, and its colours and rotations are quantized to bytes.
func ReadSplat(r io.Reader, size int64) (*Cloud, error) {
	if size <= 0 || size%splatRecord != 0 {
		return nil, fmt.Errorf("gsplat: a .splat is a whole number of %d-byte splats, got %d bytes", splatRecord, size)
	}
	n := int(size / splatRecord)
	c := &Cloud{Splats: make([]Splat, n)}
	var b [splatRecord]byte
	for i := range n {
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return nil, fmt.Errorf("gsplat: .splat splat %d: %w", i, err)
		}
		s := &c.Splats[i]
		for k := range 3 {
			s.Pos[k] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*k:]))
			s.Scale[k] = math.Float32frombits(binary.LittleEndian.Uint32(b[12+4*k:]))
			s.DC[k] = float32((float64(b[24+k])/255 - 0.5) / SHC0)
		}
		s.Opacity = float32(float64(b[27]) / 255)
		var q [4]float64
		for k := range 4 {
			q[k] = (float64(b[28+k]) - 128) / 128
		}
		s.Rot = unitQuat(q)
	}
	return c, nil
}

// WriteSplat writes c as an antimatter15 .splat, dropping its higher spherical harmonics.
func WriteSplat(w io.Writer, c *Cloud) error {
	bw := bufio.NewWriterSize(w, 1<<16)
	var b [splatRecord]byte
	byteOf := func(v float64) byte { return byte(math.Round(min(255, max(0, v)))) }
	for _, s := range c.Splats {
		col := s.Color()
		for k := range 3 {
			binary.LittleEndian.PutUint32(b[4*k:], math.Float32bits(s.Pos[k]))
			binary.LittleEndian.PutUint32(b[12+4*k:], math.Float32bits(s.Scale[k]))
			b[24+k] = byteOf(col[k] * 255)
		}
		b[27] = byteOf(float64(s.Opacity) * 255)
		for k := range 4 {
			b[28+k] = byteOf(float64(s.Rot[k])*128 + 128)
		}
		bw.Write(b[:])
	}
	return bw.Flush()
}

func sigmoid(x float64) float64 { return 1 / (1 + math.Exp(-x)) }

// logit inverts sigmoid, keeping opacities of exactly 0 or 1 finite.
func logit(p float64) float64 {
	p = min(1-1e-7, max(1e-7, p))
	return math.Log(p / (1 - p))
}

// unitQuat normalizes q, taking the identity for a zero quaternion.
func unitQuat(q [4]float64) [4]float32 {
	l := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if l == 0 || math.IsNaN(l) || math.IsInf(l, 0) {
		return [4]float32{1, 0, 0, 0}
	}
	return [4]float32{float32(q[0] / l), float32(q[1] / l), float32(q[2] / l), float32(q[3] / l)}
}

// rotMatrix is the rotation of unit quaternion q (w, x, y, z); its columns are the splat's axes.
func rotMatrix(q [4]float32) [3][3]float64 {
	w, x, y, z := float64(q[0]), float64(q[1]), float64(q[2]), float64(q[3])
	return [3][3]float64{
		{1 - 2*(y*y+z*z), 2 * (x*y - w*z), 2 * (x*z + w*y)},
		{2 * (x*y + w*z), 1 - 2*(x*x+z*z), 2 * (y*z - w*x)},
		{2 * (x*z - w*y), 2 * (y*z + w*x), 1 - 2*(x*x+y*y)},
	}
}
