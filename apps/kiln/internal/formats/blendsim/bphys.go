package blendsim

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The flag a .bphys header sets above its kind when each data array starts with its compression.
const bphysCompressed = 1 << 16

// The compressions a .bphys data array names: stored as it is, or Zstandard over the array split into byte planes, each plane delta coded, as Blender 5.2 writes them. Blender once wrote LZO and LZMA too, which kiln does not read.
const (
	compressNone    = 0
	compressLZO     = 1
	compressLZMA    = 2
	compressZstdFil = 3
)

// ParseBPhys reads one frame of a disk point cache, a .bphys file: the 8-byte magic BPHYSICS, then little-endian the cache's kind and flags, its point count and a bit per data type it holds, then each of those data arrays in type order. When the header's flags say so, each array starts with a byte naming its compression and, for a compressed one, its size in a uint32. kind, when not -1, is the kind the file must hold. The frame number is the file name's, which the caller sets.
func ParseBPhys(data []byte, kind int) (*Frame, error) {
	if len(data) < 20 || string(data[:8]) != "BPHYSICS" {
		return nil, errors.New("not a Blender point cache file")
	}
	le := binary.LittleEndian
	typeFlag, n, types := le.Uint32(data[8:]), int(le.Uint32(data[12:])), le.Uint32(data[16:])
	if kind >= 0 && int(typeFlag&0xffff) != kind {
		return nil, fmt.Errorf("the file caches a simulation of kind %d, not %d", typeFlag&0xffff, kind)
	}
	if typeFlag&bphysCompressed == 0 {
		return nil, errors.New("the file keeps its points interleaved, as Blender versions without per-array compression wrote them, which kiln does not read")
	}
	if n < 0 || n > len(data) {
		return nil, fmt.Errorf("the file claims %d points", n)
	}
	words := make([][]uint32, numData)
	off := 20
	for t := range numData {
		if types&(1<<t) == 0 {
			continue
		}
		size := n * dataWords[t] * 4
		if off >= len(data) {
			return nil, fmt.Errorf("the file ends before its data of type %d", t)
		}
		mode := data[off]
		off++
		var raw []byte
		switch mode {
		case compressNone:
			if off+size > len(data) {
				return nil, fmt.Errorf("the file ends inside its data of type %d", t)
			}
			raw = data[off : off+size]
			off += size
		case compressZstdFil:
			if off+4 > len(data) {
				return nil, fmt.Errorf("the file ends inside its data of type %d", t)
			}
			packed := int(le.Uint32(data[off:]))
			off += 4
			if packed < 0 || off+packed > len(data) {
				return nil, fmt.Errorf("the file ends inside its data of type %d", t)
			}
			plain, err := blend.DecompressZstd(data[off:off+packed], size)
			if err != nil {
				return nil, fmt.Errorf("data of type %d: %w", t, err)
			}
			off += packed
			if len(plain) != size {
				return nil, fmt.Errorf("data of type %d holds %d bytes for %d points", t, len(plain), n)
			}
			raw = unfilter(plain, dataWords[t]*4)
		case compressLZO, compressLZMA:
			return nil, fmt.Errorf("data of type %d is compressed with %s, which kiln does not read; bake the cache again in Blender 5.2 or later", t, map[byte]string{compressLZO: "LZO", compressLZMA: "LZMA"}[mode])
		default:
			return nil, fmt.Errorf("data of type %d names compression %d, which kiln does not know", t, mode)
		}
		w := make([]uint32, n*dataWords[t])
		for i := range w {
			w[i] = le.Uint32(raw[i*4:])
		}
		words[t] = w
	}
	return frameOf(n, words), nil
}

// unfilter undoes the filter a compressed .bphys array is stored with: byte k of every element of elem bytes is gathered into plane k, and each plane holds the differences between its successive bytes.
func unfilter(b []byte, elem int) []byte {
	n := len(b) / elem
	out := make([]byte, len(b))
	for k := range elem {
		plane := b[k*n : (k+1)*n]
		var acc byte
		for i, d := range plane {
			acc += d
			out[i*elem+k] = acc
		}
	}
	return out
}
