package quakemap

import (
	"math"
	"strconv"
	"strings"
)

// Write encodes m as a Valve 220 .map, as TrenchBroom writes one: worldspawn carries "mapversion" "220", and each classic face is rewritten with the explicit axes its projection uses, so it textures the same. Numbers are written in their shortest form after rounding to 1e-6, so the same map always gives the same bytes.
func Write(m *Map) []byte {
	var b strings.Builder
	b.WriteString("// Game: Generic\n// Format: Valve\n")
	for ei, e := range m.Entities {
		b.WriteString("// entity " + strconv.Itoa(ei) + "\n{\n")
		props := e.Props
		if e.Classname() == "worldspawn" {
			if _, ok := e.Get("mapversion"); !ok {
				props = append([]KeyValue(nil), props...)
				at := 0
				if len(props) > 0 && props[0].Key == "classname" {
					at = 1
				}
				props = append(props[:at], append([]KeyValue{{"mapversion", "220"}}, props[at:]...)...)
			} else {
				props = append([]KeyValue(nil), props...)
				for i := range props {
					if props[i].Key == "mapversion" {
						props[i].Value = "220"
					}
				}
			}
		}
		for _, kv := range props {
			b.WriteString(quote(kv.Key) + " " + quote(kv.Value) + "\n")
		}
		for bi, br := range e.Brushes {
			b.WriteString("// brush " + strconv.Itoa(bi) + "\n{\n")
			for _, f := range br.Faces {
				writeFace(&b, f)
			}
			b.WriteString("}\n")
		}
		b.WriteString("}\n")
	}
	return []byte(b.String())
}

func quote(s string) string { return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"` }

func writeFace(b *strings.Builder, f Face) {
	for _, p := range f.Points {
		b.WriteString("( " + Num(p[0]) + " " + Num(p[1]) + " " + Num(p[2]) + " ) ")
	}
	tex := f.Texture
	if tex == "" || strings.ContainsAny(tex, " \t\"(){}[]") {
		tex = quote(tex)
	}
	u, v, off, scale := f.UAxis, f.VAxis, f.Offset, f.Scale
	if !f.Valve {
		S, s, T, t := f.TexelAxes()
		u, v = S.Normalize(), T.Normalize()
		scale = [2]float64{1 / S.Len(), 1 / T.Len()}
		off = [2]float64{s, t}
	}
	b.WriteString(tex)
	b.WriteString(" [ " + Num(u[0]) + " " + Num(u[1]) + " " + Num(u[2]) + " " + Num(off[0]) + " ]")
	b.WriteString(" [ " + Num(v[0]) + " " + Num(v[1]) + " " + Num(v[2]) + " " + Num(off[1]) + " ]")
	b.WriteString(" " + Num(f.Rotation) + " " + Num(scale[0]) + " " + Num(scale[1]))
	for _, x := range f.Extra {
		b.WriteString(" " + x)
	}
	b.WriteString("\n")
}

// Num formats v as the .map writer does: rounded to 1e-6, shortest form, never "-0".
func Num(v float64) string {
	r := math.Round(v*1e6) / 1e6
	if r == 0 {
		return "0"
	}
	return strconv.FormatFloat(r, 'f', -1, 64)
}
