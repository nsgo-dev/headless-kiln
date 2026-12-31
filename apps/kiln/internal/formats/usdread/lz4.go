package usdread

import (
	"encoding/binary"
	"errors"
	"math"
)

// A crate's sections and number arrays are LZ4 blocks (https://github.com/lz4/lz4/blob/dev/doc/lz4_Block_format.md) in the framing of OpenUSD's TfFastCompression: a byte counting chunks, 0 for one chunk that fills the rest, else each chunk after its length as an int32.

const (
	lz4MinMatch = 4
	// lz4MaxChunk is the largest input of one block, LZ4_MAX_INPUT_SIZE.
	lz4MaxChunk = 0x7E000000
	// lz4MaxRatio bounds how many bytes one byte of a block can unpack to: an extended match length byte stands for 255.
	lz4MaxRatio = 255
)

var errLZ4 = errors.New("a compressed block is corrupt")

// lz4Decode appends the block src unpacks to to dst, which may grow to limit bytes at most.
func lz4Decode(dst, src []byte, limit int) ([]byte, error) {
	base := len(dst)
	length := func(n, i int) (int, int, error) {
		if n < 15 {
			return n, i, nil
		}
		for {
			if i >= len(src) {
				return 0, 0, errLZ4
			}
			b := src[i]
			i++
			n += int(b)
			if b != 255 {
				return n, i, nil
			}
		}
	}
	for i := 0; i < len(src); {
		tok := src[i]
		lit, j, err := length(int(tok>>4), i+1)
		if err != nil {
			return nil, err
		}
		if lit > len(src)-j || lit > limit-len(dst) {
			return nil, errLZ4
		}
		dst = append(dst, src[j:j+lit]...)
		i = j + lit
		if i == len(src) {
			// The last sequence holds only literals.
			return dst, nil
		}
		if len(src)-i < 2 {
			return nil, errLZ4
		}
		off := int(binary.LittleEndian.Uint16(src[i:]))
		n, j, err := length(int(tok&15), i+2)
		if err != nil {
			return nil, err
		}
		i = j
		n += lz4MinMatch
		if off == 0 || off > len(dst)-base || n > limit-len(dst) {
			return nil, errLZ4
		}
		// A match may overlap what it writes, so it is copied in runs no longer than its offset, which double.
		for n > 0 {
			from := len(dst) - off
			run := min(n, off)
			dst = append(dst, dst[from:from+run]...)
			n -= run
			off += run
		}
	}
	return nil, errLZ4
}

// fastDecompress unpacks a TfFastCompression buffer into at most limit bytes. It allocates no more than src can unpack to.
func fastDecompress(src []byte, limit int) ([]byte, error) {
	if len(src) == 0 {
		return nil, errLZ4
	}
	if most := len(src); most < limit/lz4MaxRatio {
		limit = most * lz4MaxRatio
	}
	chunks := int(src[0])
	src = src[1:]
	if chunks == 0 {
		return lz4Decode(make([]byte, 0, min(limit, 4*len(src)+64)), src, limit)
	}
	var dst []byte
	for range chunks {
		if len(src) < 4 {
			return nil, errLZ4
		}
		n := binary.LittleEndian.Uint32(src)
		src = src[4:]
		if uint64(n) > uint64(len(src)) {
			return nil, errLZ4
		}
		// Each chunk is a block of its own, whose matches do not reach the one before.
		out, err := lz4Decode(dst, src[:n], limit)
		if err != nil {
			return nil, err
		}
		dst, src = out, src[n:]
	}
	return dst, nil
}

// lz4Encode appends src to dst as one block, by a greedy search over a hash table of the positions last seen, as LZ4's own fast compressor searches.
func lz4Encode(dst, src []byte) []byte {
	const (
		hashBits = 16
		// The format ends a block with at least five literals and starts no match in its last twelve bytes.
		lastLiterals = 5
		matchLimit   = 12
		maxOffset    = math.MaxUint16
	)
	extend := func(n int) {
		for ; n >= 255; n -= 255 {
			dst = append(dst, 255)
		}
		dst = append(dst, byte(n))
	}
	sequence := func(lit []byte, off, match int) {
		tok := byte(min(len(lit), 15)) << 4
		if off > 0 {
			tok |= byte(min(match-lz4MinMatch, 15))
		}
		dst = append(dst, tok)
		if len(lit) >= 15 {
			extend(len(lit) - 15)
		}
		dst = append(dst, lit...)
		if off > 0 {
			dst = binary.LittleEndian.AppendUint16(dst, uint16(off))
			if match-lz4MinMatch >= 15 {
				extend(match - lz4MinMatch - 15)
			}
		}
	}
	var table [1 << hashBits]int32 // position + 1, 0 for none
	anchor, i, misses := 0, 0, 0
	for i < len(src)-matchLimit {
		v := binary.LittleEndian.Uint32(src[i:])
		h := v * 2654435761 >> (32 - hashBits)
		cand := int(table[h]) - 1
		table[h] = int32(i + 1)
		if cand < 0 || i-cand > maxOffset || binary.LittleEndian.Uint32(src[cand:]) != v {
			// Data that does not repeat is stepped over faster the longer it goes on.
			i += 1 + misses>>6
			misses++
			continue
		}
		misses = 0
		for i > anchor && cand > 0 && src[i-1] == src[cand-1] {
			i, cand = i-1, cand-1
		}
		n := lz4MinMatch
		for i+n < len(src)-lastLiterals && src[i+n] == src[cand+n] {
			n++
		}
		sequence(src[anchor:i], i-cand, n)
		i += n
		anchor = i
	}
	sequence(src[anchor:], 0, 0)
	return dst
}

// fastCompress packs src as TfFastCompression does.
func fastCompress(src []byte) []byte {
	if len(src) <= lz4MaxChunk {
		return lz4Encode([]byte{0}, src)
	}
	out := []byte{byte((len(src) + lz4MaxChunk - 1) / lz4MaxChunk)}
	for len(src) > 0 {
		n := min(len(src), lz4MaxChunk)
		at := len(out)
		out = lz4Encode(append(out, 0, 0, 0, 0), src[:n])
		binary.LittleEndian.PutUint32(out[at:], uint32(len(out)-at-4))
		src = src[n:]
	}
	return out
}
