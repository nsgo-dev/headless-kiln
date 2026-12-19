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
