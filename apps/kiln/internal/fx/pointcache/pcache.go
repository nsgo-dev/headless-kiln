package pointcache

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// Attr is a per-point attribute a cache can carry.
type Attr string

const (
	Position Attr = "position"
	Normal   Attr = "normal"
	Color    Attr = "color"
	UV       Attr = "uv"
	Albedo   Attr = "albedo"
)

// Attrs lists every attribute in the order caches write them.
var Attrs = []Attr{Position, Normal, Color, UV, Albedo}

// Components are the property suffixes of attribute a in a .pcache, the names Unity's PCache writer gives Vector3, Color and Vector2 properties.
func (a Attr) Components() []string {
	switch a {
	case Position, Normal:
		return []string{"x", "y", "z"}
	case Color, Albedo:
		return []string{"r", "g", "b", "a"}
	case UV:
		return []string{"x", "y"}
	}
	return nil
}

// ParseAttrs reads a comma-separated attribute list, which must name position, and returns it in the order of Attrs.
func ParseAttrs(s string) ([]Attr, error) {
	want := map[Attr]bool{}
	for f := range strings.SplitSeq(s, ",") {
		f = strings.TrimSpace(strings.ToLower(f))
		if f == "" {
			continue
		}
		a := Attr(f)
		if a.Components() == nil {
			return nil, fmt.Errorf("unknown attribute %q; the attributes are position, normal, color, uv and albedo", f)
		}
		want[a] = true
	}
	if !want[Position] {
		return nil, fmt.Errorf("the attributes must include position, got %q", s)
	}
	var out []Attr
	for _, a := range Attrs {
		if want[a] {
			out = append(out, a)
		}
	}
	return out, nil
}

// Values returns point i's components of attribute a.
func (c *Cloud) Values(a Attr, i int) []float32 {
	switch a {
	case Position:
		return c.Positions[i][:]
	case Normal:
		return c.Normals[i][:]
	case Color:
		return c.Colors[i][:]
	case UV:
		return c.UVs[i][:]
	case Albedo:
		return c.Albedo[i][:]
	}
	return nil
}

// EncodePCache writes c's attrs as a Unity VFX Graph point cache: the pcache header with one comment line per entry of comments, format ascii 1.0 or binary 1.0, the element count, one float property per component (position.x ... albedo.a) and end_header, then each point's values in property order, as text lines or little-endian float32.
func EncodePCache(w io.Writer, c *Cloud, attrs []Attr, binaryFormat bool, comments []string) error {
	bw := bufio.NewWriter(w)
	bw.WriteString("pcache\n")
	for _, cm := range comments {
		fmt.Fprintf(bw, "comment %s\n", strings.ReplaceAll(cm, "\n", " "))
	}
	if binaryFormat {
		bw.WriteString("format binary 1.0\n")
	} else {
		bw.WriteString("format ascii 1.0\n")
	}
	fmt.Fprintf(bw, "elements %d\n", c.Len())
	for _, a := range attrs {
		for _, comp := range a.Components() {
			fmt.Fprintf(bw, "property float %s.%s\n", a, comp)
		}
	}
	bw.WriteString("end_header\n")
	var buf [4]byte
	var line []byte
	for i := range c.Len() {
		line = line[:0]
		for _, a := range attrs {
			for _, v := range c.Values(a, i) {
				if binaryFormat {
					binary.LittleEndian.PutUint32(buf[:], math.Float32bits(v))
					bw.Write(buf[:])
					continue
				}
				if len(line) > 0 {
					line = append(line, ' ')
				}
				line = strconv.AppendFloat(line, float64(v), 'g', -1, 32)
			}
		}
		if !binaryFormat {
			line = append(line, '\n')
			bw.Write(line)
		}
	}
	return bw.Flush()
}
