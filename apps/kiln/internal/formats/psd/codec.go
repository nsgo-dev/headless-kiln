package psd

import (
	"bytes"
	"compress/zlib"
	"io"
)

// Channel compression methods.
const (
	compRaw     = 0
	compRLE     = 1
	compZIP     = 2
	compZIPPred = 3
)

// minRLERow is the fewest PackBits bytes a row of n bytes takes: a header and a byte for every run of up to 128.
func minRLERow(n int) int { return 2 * ((n + 127) / 128) }

// decodePlane reads one layer channel, its compression first, as w x h 8-bit samples.
func decodePlane(r *reader, w, h, depth int) ([]byte, error) {
	comp := int(r.u16())
	if r.err != nil {
		return nil, errTruncated
	}
	planes, err := readPlanes(r, comp, w, h, depth, 1, 1)
	if err != nil {
		return nil, err
	}
	return planes[0], nil
}

// decodePlanes reads the composite's channels, compressed together, and returns the first want of them.
func decodePlanes(r *reader, w, h, depth, channels, want int) ([][]byte, error) {
	comp := int(r.u16())
	if r.err != nil {
		return nil, errTruncated
	}
	return readPlanes(r, comp, w, h, depth, channels, want)
}

// readPlanes decodes want of channels planes of w x h samples at depth bits, stored one after another with compression comp, and scales them to 8 bits. Run lengths come first for every row of every channel, as both layer channels (one channel) and the composite store them.
func readPlanes(r *reader, comp, w, h, depth, channels, want int) ([][]byte, error) {
	rowBytes := w * depth / 8
	size := rowBytes * h
	out := make([][]byte, want)
	switch comp {
	case compRaw:
		for c := range want {
			raw := r.bytes(size)
			if r.err != nil {
				return nil, formatErr("raw channel data is shorter than %d bytes", size)
			}
			out[c] = to8(raw, depth)
		}
	case compRLE:
		rows := channels * h
		if !r.need(2 * rows) {
			return nil, formatErr("the run length table for %d rows is truncated", rows)
		}
		counts := make([]int, rows)
		total := 0
		for i := range counts {
			counts[i] = int(r.u16())
			total += counts[i]
		}
		if total > r.len() {
			return nil, formatErr("run length rows total %d bytes, %d remain", total, r.len())
		}
		if minRLERow(rowBytes)*want*h > total {
			return nil, formatErr("run length rows are too short for %d-byte rows", rowBytes)
		}
		buf := make([]byte, size)
		for c := range want {
			for y := range h {
				src := r.bytes(counts[c*h+y])
				if err := unpackBits(buf[y*rowBytes:(y+1)*rowBytes], src); err != nil {
					return nil, err
				}
			}
			out[c] = to8(buf, depth)
		}
	case compZIP, compZIPPred:
		zr, err := zlib.NewReader(bytes.NewReader(r.b[r.off:]))
		if err != nil {
			return nil, formatErr("zip channel data: %v", err)
		}
		all, err := io.ReadAll(io.LimitReader(zr, int64(size*want)))
		if err != nil || len(all) != size*want {
			return nil, formatErr("zip channel data inflates to %d of %d bytes", len(all), size*want)
		}
		r.off = len(r.b)
		for c := range want {
			p := all[c*size : (c+1)*size]
			if comp == compZIPPred {
				unpredict(p, rowBytes, h, depth)
			}
			out[c] = to8(p, depth)
		}
	default:
		return nil, formatErr("unknown compression %d", comp)
	}
	return out, nil
}

// unpackBits expands one PackBits row into dst, which it must fill exactly.
func unpackBits(dst, src []byte) error {
	i, o := 0, 0
	for i < len(src) && o < len(dst) {
		n := int(int8(src[i]))
		i++
		switch {
		case n >= 0:
			c := n + 1
			if i+c > len(src) || o+c > len(dst) {
				return formatErr("a PackBits literal overruns its row")
			}
			copy(dst[o:], src[i:i+c])
			i += c
			o += c
		case n == -128:
		default:
			c := 1 - n
			if i >= len(src) || o+c > len(dst) {
				return formatErr("a PackBits run overruns its row")
			}
			for k := range c {
				dst[o+k] = src[i]
			}
			i++
			o += c
		}
	}
	if o != len(dst) {
		return formatErr("a PackBits row holds %d of %d bytes", o, len(dst))
	}
	return nil
}

// unpredict undoes ZIP-with-prediction's horizontal differencing, row by row, on 8- or 16-bit samples.
func unpredict(p []byte, rowBytes, h, depth int) {
	for y := range h {
		row := p[y*rowBytes : (y+1)*rowBytes]
		if depth == 8 {
			for x := 1; x < len(row); x++ {
				row[x] += row[x-1]
			}
			continue
		}
		for x := 2; x+1 < len(row); x += 2 {
			v := (uint16(row[x])<<8 | uint16(row[x+1])) + (uint16(row[x-2])<<8 | uint16(row[x-1]))
			row[x], row[x+1] = byte(v>>8), byte(v)
		}
	}
}

// to8 returns samples at 8 bits: a copy of 8-bit ones, 16-bit big-endian ones rounded to the nearest 8-bit value.
func to8(p []byte, depth int) []byte {
	if depth == 8 {
		return bytes.Clone(p)
	}
	out := make([]byte, len(p)/2)
	for i := range out {
		v := uint32(p[2*i])<<8 | uint32(p[2*i+1])
		out[i] = uint8((v*255 + 32767) / 65535)
	}
	return out
}
