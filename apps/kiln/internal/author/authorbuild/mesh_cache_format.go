package authorbuild

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
)

// Mesh cache file formats, named by their file extensions.
const (
	MeshCachePC2 = "pc2"
	MeshCacheMDD = "mdd"
)

// pc2Signature opens every Point Cache 2 file; pc2HeaderSize is the signature, version, point count, start frame, sample rate and sample count.
const (
	pc2Signature  = "POINTCACHE2\x00"
	pc2HeaderSize = 32
)

// MeshCache is a vertex-animation cache: one position per point per frame, in the file's own axes.
type MeshCache struct {
	Format string
	// Version is the PC2 header version, 1 in files Blender writes.
	Version int
	// StartFrame and SampleRate are the PC2 header's first frame and frames per sample; Blender's Mesh Cache modifier reads frames by index and ignores them.
	StartFrame float64
	SampleRate float64
	// Times are the MDD frame times in seconds.
	Times  []float64
	Points int
	Frames [][][3]float32
}

// MeshCacheFormatFromPath returns the format a .pc2 or .mdd path names.
func MeshCacheFormatFromPath(path string) (string, error) {
	switch ext := strings.ToLower(filepath.Ext(path)); ext {
	case ".pc2":
		return MeshCachePC2, nil
	case ".mdd":
		return MeshCacheMDD, nil
	default:
		return "", fmt.Errorf("mesh cache %q must end with .pc2 or .mdd", path)
	}
}

// ParseMeshCache decodes a PC2 (little-endian) or MDD (big-endian) file, checking that its counts match its size.
func ParseMeshCache(data []byte, format string) (*MeshCache, error) {
	switch format {
	case MeshCachePC2:
		return parsePC2(data)
	case MeshCacheMDD:
		return parseMDD(data)
	default:
		return nil, fmt.Errorf("meshcache: unknown cache format %q", format)
	}
}

func parsePC2(data []byte) (*MeshCache, error) {
	if len(data) < pc2HeaderSize {
		return nil, fmt.Errorf("meshcache: pc2 file is %d bytes, shorter than its %d-byte header", len(data), pc2HeaderSize)
	}
	if string(data[:12]) != pc2Signature {
		return nil, errors.New("meshcache: pc2 file does not start with POINTCACHE2")
	}
	le := binary.LittleEndian
	c := &MeshCache{
		Format:     MeshCachePC2,
		Version:    int(int32(le.Uint32(data[12:]))),
		Points:     int(int32(le.Uint32(data[16:]))),
		StartFrame: float64(math.Float32frombits(le.Uint32(data[20:]))),
		SampleRate: float64(math.Float32frombits(le.Uint32(data[24:]))),
	}
	samples := int(int32(le.Uint32(data[28:])))
	frames, err := readMeshCacheFrames(data[pc2HeaderSize:], c.Points, samples, le, "pc2")
	if err != nil {
		return nil, err
	}
	c.Frames = frames
	return c, nil
}

func parseMDD(data []byte) (*MeshCache, error) {
	if len(data) < 8 {
		return nil, fmt.Errorf("meshcache: mdd file is %d bytes, shorter than its 8-byte header", len(data))
	}
	be := binary.BigEndian
	frames := int(int32(be.Uint32(data[0:])))
	points := int(int32(be.Uint32(data[4:])))
	if frames <= 0 || points <= 0 {
		return nil, fmt.Errorf("meshcache: mdd header has %d frames and %d points", frames, points)
	}
	if int64(frames)*4 > int64(len(data)-8) {
		return nil, fmt.Errorf("meshcache: mdd file is truncated in its %d frame times", frames)
	}
	c := &MeshCache{Format: MeshCacheMDD, Points: points, Times: make([]float64, frames)}
	for i := range frames {
		c.Times[i] = float64(math.Float32frombits(be.Uint32(data[8+4*i:])))
	}
	body, err := readMeshCacheFrames(data[8+4*frames:], points, frames, be, "mdd")
	if err != nil {
		return nil, err
	}
	c.Frames = body
	return c, nil
}

func readMeshCacheFrames(body []byte, points, frames int, order binary.ByteOrder, label string) ([][][3]float32, error) {
	if points <= 0 || frames <= 0 {
		return nil, fmt.Errorf("meshcache: %s header has %d points and %d frames", label, points, frames)
	}
	want := int64(points) * int64(frames) * 12
	if int64(len(body)) < want {
		return nil, fmt.Errorf("meshcache: %s file holds %d bytes of positions, %d points x %d frames need %d", label, len(body), points, frames, want)
	}
	out := make([][][3]float32, frames)
	off := 0
	for f := range frames {
		fr := make([][3]float32, points)
		for p := range points {
			for c := range 3 {
				v := math.Float32frombits(order.Uint32(body[off:]))
				if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
					return nil, fmt.Errorf("meshcache: %s frame %d point %d is not finite", label, f, p)
				}
				fr[p][c] = v
				off += 4
			}
		}
		out[f] = fr
	}
	return out, nil
}

// EncodeMeshCache writes c as Blender's exporters do: a PC2 with c's version (1 when unset), start frame and sample rate (1 when unset), or an MDD with c's frame times.
func EncodeMeshCache(c *MeshCache) ([]byte, error) {
	if c == nil || len(c.Frames) == 0 || c.Points <= 0 {
		return nil, errors.New("meshcache: nothing to encode")
	}
	for f, fr := range c.Frames {
		if len(fr) != c.Points {
			return nil, fmt.Errorf("meshcache: frame %d has %d points, want %d", f, len(fr), c.Points)
		}
	}
	var buf bytes.Buffer
	switch c.Format {
	case MeshCachePC2:
		le := binary.LittleEndian
		version, rate := c.Version, c.SampleRate
		if version == 0 {
			version = 1
		}
		if rate == 0 {
			rate = 1
		}
		buf.WriteString(pc2Signature)
		for _, v := range []any{int32(version), int32(c.Points), float32(c.StartFrame), float32(rate), int32(len(c.Frames))} {
			_ = binary.Write(&buf, le, v)
		}
		writeMeshCacheFrames(&buf, c.Frames, le)
	case MeshCacheMDD:
		if len(c.Times) != len(c.Frames) {
			return nil, fmt.Errorf("meshcache: mdd needs one time per frame, got %d for %d frames", len(c.Times), len(c.Frames))
		}
		be := binary.BigEndian
		_ = binary.Write(&buf, be, int32(len(c.Frames)))
		_ = binary.Write(&buf, be, int32(c.Points))
		for _, t := range c.Times {
			_ = binary.Write(&buf, be, float32(t))
		}
		writeMeshCacheFrames(&buf, c.Frames, be)
	default:
		return nil, fmt.Errorf("meshcache: unknown cache format %q", c.Format)
	}
	return buf.Bytes(), nil
}

func writeMeshCacheFrames(buf *bytes.Buffer, frames [][][3]float32, order binary.ByteOrder) {
	var w [4]byte
	for _, fr := range frames {
		for _, p := range fr {
			for _, v := range p {
				order.PutUint32(w[:], math.Float32bits(v))
				buf.Write(w[:])
			}
		}
	}
}

// meshCacheAxes converts between a cache's axes and Kiln's: m takes a cache position to Kiln space and its transpose takes it back.
type meshCacheAxes struct {
	m        [3][3]float64
	identity bool
}

// meshCacheAxisVector parses x, y, z, optionally signed, into a unit axis.
func meshCacheAxisVector(s string) ([3]float64, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	sign := 1.0
	switch {
	case strings.HasPrefix(s, "-"):
		sign, s = -1, s[1:]
	case strings.HasPrefix(s, "+"):
		s = s[1:]
	}
	var v [3]float64
	switch s {
	case "x":
		v[0] = sign
	case "y":
		v[1] = sign
	case "z":
		v[2] = sign
	default:
		return v, fmt.Errorf("axis must be x, y, z, -x, -y or -z, got %q", s)
	}
	return v, nil
}

func cross3(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// newMeshCacheAxes builds the conversion that maps the cache's forward axis to Kiln's forward (-Z, the axis Blender's glTF exporter maps to its +Y) and its up axis to Kiln's +Y, then negates the Kiln axes in flip, as Blender's Mesh Cache modifier does after its axis conversion.
func newMeshCacheAxes(forward, up, flip string) (meshCacheAxes, error) {
	f, err := meshCacheAxisVector(forward)
	if err != nil {
		return meshCacheAxes{}, fmt.Errorf("forward axis: %w", err)
	}
	u, err := meshCacheAxisVector(up)
	if err != nil {
		return meshCacheAxes{}, fmt.Errorf("up axis: %w", err)
	}
	r := cross3(f, u)
	if r == ([3]float64{}) {
		return meshCacheAxes{}, fmt.Errorf("forward axis %s and up axis %s must be different axes", forward, up)
	}
	kf, ku := [3]float64{0, 0, -1}, [3]float64{0, 1, 0}
	kr := cross3(kf, ku)
	var a meshCacheAxes
	// M = [kf ku kr] * [f u r]^T, an orthonormal signed permutation.
	for i := range 3 {
		for j := range 3 {
			a.m[i][j] = kf[i]*f[j] + ku[i]*u[j] + kr[i]*r[j]
		}
	}
	for _, ch := range strings.ToLower(strings.ReplaceAll(strings.TrimSpace(flip), ",", "")) {
		var k int
		switch ch {
		case 'x':
			k = 0
		case 'y':
			k = 1
		case 'z':
			k = 2
		default:
			return meshCacheAxes{}, fmt.Errorf("flip axis must list x, y and/or z, got %q", flip)
		}
		for j := range 3 {
			a.m[k][j] = -a.m[k][j]
		}
	}
	a.identity = a.m == [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	return a, nil
}

// CheckMeshCacheAxes reports whether forward, up and flip name a valid axis conversion.
func CheckMeshCacheAxes(forward, up, flip string) error {
	_, err := newMeshCacheAxes(forward, up, flip)
	return err
}

// toKiln takes a cache position to Kiln space.
func (a meshCacheAxes) toKiln(p [3]float32) [3]float64 {
	v := [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}
	if a.identity {
		return v
	}
	var o [3]float64
	for i := range 3 {
		o[i] = a.m[i][0]*v[0] + a.m[i][1]*v[1] + a.m[i][2]*v[2]
	}
	return o
}

// toCache takes a Kiln position to the cache's axes, the transpose of toKiln.
func (a meshCacheAxes) toCache(v [3]float64) [3]float32 {
	if a.identity {
		return [3]float32{float32(v[0]), float32(v[1]), float32(v[2])}
	}
	var o [3]float32
	for j := range 3 {
		o[j] = float32(a.m[0][j]*v[0] + a.m[1][j]*v[1] + a.m[2][j]*v[2])
	}
	return o
}
