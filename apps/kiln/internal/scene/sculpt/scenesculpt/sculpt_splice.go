package scenesculpt

import (
	"bytes"
	"fmt"
	"strconv"
	"unicode/utf8"
)

// FormatSculptNumber is how kiln writes a number into a sculpt file: the shortest decimal that reads back as v, without an exponent or a negative zero.
func FormatSculptNumber(v float64) string {
	if v == 0 {
		return "0"
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// byteOffset is the byte offset of 1-based line and column in data, the column counting characters as yaml.v3 counts them.
func ByteOffset(data []byte, line, col int) (int, error) {
	off := 0
	for l := 1; l < line; l++ {
		i := bytes.IndexByte(data[off:], '\n')
		if i < 0 {
			return 0, fmt.Errorf("line %d is past the end of the file", line)
		}
		off += i + 1
	}
	for c := 1; c < col; c++ {
		if off >= len(data) || data[off] == '\n' {
			return 0, fmt.Errorf("column %d is past the end of line %d", col, line)
		}
		_, n := utf8.DecodeRune(data[off:])
		off += n
	}
	return off, nil
}

// SculptNearest is a primitive near a point of a sculpt, as NearestPrimitives ranks them.
type SculptNearest struct {
	// Path is the primitive's field path: "primitives[i]", or "primitives[i]#j" for the j-th copy of a repeat.
	Path string `json:"path"`
	// Line is where the primitive is written in the file, filled in by the caller that has the file (SculptFieldLine).
	Line int `json:"line,omitempty"`
	// Mirrored is whether the primitive's mirrored reflection, not the primitive itself, is the nearer.
	Mirrored bool `json:"mirrored,omitempty"`
	// Distance is the primitive's own signed distance at the point in metres, negative inside it, before any blend.
	Distance float64 `json:"distance"`
}

// SculptFieldLine is the line and column of a sculpt field path in data, a repeated copy ("primitives[i]#j") placed on its repeat.
func SculptFieldLine(data []byte, field string) (line, col int) {
	return SculptFindField(data, field)
}
