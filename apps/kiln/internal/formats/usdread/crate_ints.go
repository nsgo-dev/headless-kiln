package usdread

import (
	"encoding/binary"
	"math"
)

// Integer arrays are coded as OpenUSD's sdf/integerCoding.cpp describes: the differences between neighbours, as the most common difference, two bits per integer saying how the next is stored, and the stored differences of one, two or four bytes (two, four or eight for 64-bit integers), the whole then packed as an LZ4 block.

// codedInts returns the bytes n integers of size bytes take before packing, at the least: the common difference and the codes.
func codedInts(n, size int) int { return size + (n+3)/4 }

// maxCount is the most elements an array read may count, so that sizes computed from it do not overflow.
const maxCount = math.MaxInt32

// decodeInts unpacks n integers of size 4 or 8 bytes from the packed block src and calls put with each in turn, as a signed integer. It fails before the caller's memory for them is needed when src cannot hold n: check is called once src is known to.
func decodeInts(src []byte, n, size int, check func() error, put func(i int, v int64)) error {
	if n < 0 || n > maxCount {
		return errLZ4
	}
	// The codes alone bound n by what src unpacks to.
	if n > 0 && codedInts(n, size) > lz4MaxRatio*len(src) {
		return errLZ4
	}
	data, err := fastDecompress(src, codedInts(n, size)+n*size)
	if err != nil {
		return err
	}
	if n == 0 {
		return check()
	}
	if len(data) < codedInts(n, size) {
		return errLZ4
	}
	if err := check(); err != nil {
		return err
	}
	read := func(b []byte, w int) (int64, bool) {
		if len(b) < w {
			return 0, false
		}
		switch w {
		case 1:
			return int64(int8(b[0])), true
		case 2:
			return int64(int16(binary.LittleEndian.Uint16(b))), true
		case 4:
			return int64(int32(binary.LittleEndian.Uint32(b))), true
		}
		return int64(binary.LittleEndian.Uint64(b)), true
	}
	common, _ := read(data, size)
	codes := data[size:codedInts(n, size)]
	rest := data[codedInts(n, size):]
	widths := [4]int{0, size / 4, size / 2, size}
	var prev int64
	for i := range n {
		d := common
		if w := widths[codes[i/4]>>(2*(i%4))&3]; w > 0 {
			var ok bool
			if d, ok = read(rest, w); !ok {
				return errLZ4
			}
			rest = rest[w:]
		}
		prev += d
		if size == 4 {
			prev = int64(int32(prev))
		}
		put(i, prev)
	}
	return nil
}

// encodeInts packs vals, integers of 4 bytes, as decodeInts reads them.
func encodeInts(vals []int32) []byte {
	if len(vals) == 0 {
		return fastCompress(nil)
	}
	counts := map[int32]int{}
	var prev, common int32
	best := 0
	for _, v := range vals {
		d := v - prev
		prev = v
		counts[d]++
		// The largest of the most common differences is the one kept, which saves the most.
		if c := counts[d]; c > best || c == best && d > common {
			best, common = c, d
		}
	}
	head := codedInts(len(vals), 4)
	out := make([]byte, head, head+len(vals))
	binary.LittleEndian.PutUint32(out, uint32(common))
	prev = 0
	for i, v := range vals {
		d := v - prev
		prev = v
		code := byte(3)
		switch {
		case d == common:
			code = 0
		case d >= math.MinInt8 && d <= math.MaxInt8:
			code = 1
			out = append(out, byte(d))
		case d >= math.MinInt16 && d <= math.MaxInt16:
			code = 2
			out = binary.LittleEndian.AppendUint16(out, uint16(d))
		default:
			out = binary.LittleEndian.AppendUint32(out, uint32(d))
		}
		out[4+i/4] |= code << (2 * (i % 4))
	}
	return fastCompress(out)
}
