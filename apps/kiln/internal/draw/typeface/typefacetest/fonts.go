// Package typefacetest makes small fonts for tests.
package typefacetest

import (
	"encoding/binary"
	"math"
)

// Glyphs are the outlines of letters.
type Glyphs map[rune][][][2]int16

// Collect makes TrueType fonts with a letter for each of their glyphs, whose outlines are straight and in hundredths of an em, and after them a collection of all.
func Collect(fonts ...Glyphs) [][]byte {
	be := binary.BigEndian
	var out [][]byte
	type table struct {
		tag  string
		data []byte
	}
	build := func(glyphs Glyphs, at int) []byte {
		var letters []rune
		for r := rune(0); r < 0x10000; r++ {
			if _, ok := glyphs[r]; ok {
				letters = append(letters, r)
			}
		}
		n := len(letters) + 1
		u16 := func(b []byte, vs ...int) []byte {
			for _, v := range vs {
				b = be.AppendUint16(b, uint16(v))
			}
			return b
		}
		loca, glyf := be.AppendUint32(nil, 0), []byte{}
		loca = be.AppendUint32(loca, 0)
		for _, r := range letters {
			loops := glyphs[r]
			lo, hi := [2]int16{math.MaxInt16, math.MaxInt16}, [2]int16{math.MinInt16, math.MinInt16}
			for _, l := range loops {
				for _, p := range l {
					for k := range 2 {
						lo[k], hi[k] = min(lo[k], p[k]), max(hi[k], p[k])
					}
				}
			}
			glyf = u16(glyf, len(loops), int(lo[0]), int(lo[1]), int(hi[0]), int(hi[1]))
			end := -1
			for _, l := range loops {
				end += len(l)
				glyf = u16(glyf, end)
			}
			glyf = u16(glyf, 0)
			for range end + 1 {
				glyf = append(glyf, 1) // on the curve, both coordinates as words
			}
			for k := range 2 {
				last := int16(0)
				for _, l := range loops {
					for _, p := range l {
						glyf = u16(glyf, int(p[k]-last))
						last = p[k]
					}
				}
			}
			for len(glyf)%4 != 0 {
				glyf = append(glyf, 0)
			}
			loca = be.AppendUint32(loca, uint32(len(glyf)))
		}
		head := make([]byte, 54)
		be.PutUint32(head, 0x10000)
		be.PutUint32(head[12:], 0x5f0f3cf5)
		be.PutUint16(head[18:], 100)
		be.PutUint16(head[50:], 1)
		hhea := make([]byte, 36)
		be.PutUint32(hhea, 0x10000)
		be.PutUint16(hhea[4:], 88)
		be.PutUint16(hhea[6:], uint16(0xfff4))
		be.PutUint16(hhea[18:], 1)
		be.PutUint16(hhea[34:], uint16(n))
		maxp := make([]byte, 32)
		be.PutUint32(maxp, 0x10000)
		be.PutUint16(maxp[4:], uint16(n))
		var hmtx []byte
		for range n {
			hmtx = u16(hmtx, 100, 0)
		}
		// One segment of the character map for each letter, and the last that ends it.
		k := len(letters) + 1
		sub := u16(nil, 4, 16+8*k, 0, 2*k, 0, 0, 0)
		for _, r := range letters {
			sub = u16(sub, int(r))
		}
		sub = u16(sub, 0xffff, 0)
		for _, r := range letters {
			sub = u16(sub, int(r))
		}
		sub = u16(sub, 0xffff)
		for i, r := range letters {
			sub = u16(sub, i+1-int(r))
		}
		sub = u16(sub, 1)
		for range k {
			sub = u16(sub, 0)
		}
		cmap := append(be.AppendUint32(u16(nil, 0, 1, 3, 1), 12), sub...)
		post := make([]byte, 32)
		be.PutUint32(post, 0x30000)
		tables := []table{{"cmap", cmap}, {"glyf", glyf}, {"head", head}, {"hhea", hhea}, {"hmtx", hmtx}, {"loca", loca}, {"maxp", maxp}, {"post", post}}
		b := u16(be.AppendUint32(nil, 0x10000), len(tables), 128, 3, 0)
		pos := at + len(b) + 16*len(tables)
		var body []byte
		for _, t := range tables {
			b = append(b, t.tag...)
			b = be.AppendUint32(b, 0)
			b = be.AppendUint32(b, uint32(pos+len(body)))
			b = be.AppendUint32(b, uint32(len(t.data)))
			body = append(body, t.data...)
			for len(body)%4 != 0 {
				body = append(body, 0)
			}
		}
		return append(b, body...)
	}
	all := append([]byte("ttcf"), 0, 1, 0, 0)
	all = be.AppendUint32(all, uint32(len(fonts)))
	at := len(all) + 4*len(fonts)
	var body []byte
	for _, f := range fonts {
		out = append(out, build(f, 0))
		all = be.AppendUint32(all, uint32(at+len(body)))
		body = append(body, build(f, at+len(body))...)
	}
	return append(out, append(all, body...))
}

func rect(x0, y0, x1, y1 int16) [][2]int16 { return [][2]int16{{x0, y0}, {x0, y1}, {x1, y1}, {x1, y0}} }

func hole(x0, y0, x1, y1 int16) [][2]int16 { return [][2]int16{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}} }

// Letters are a mouth with its hole, a field of two strokes that cross over a frame, two squares that touch at a corner, and a plain capital.
var Letters = Glyphs{
	'口': {rect(10, 0, 90, 76), hole(20, 10, 80, 66)},
	'田': {rect(10, 0, 90, 76), hole(20, 10, 80, 66), rect(46, 4, 54, 70), rect(14, 34, 86, 42)},
	'々': {rect(10, 0, 50, 40), rect(50, 40, 90, 80)},
	'I': {rect(10, 0, 30, 70)},
}
