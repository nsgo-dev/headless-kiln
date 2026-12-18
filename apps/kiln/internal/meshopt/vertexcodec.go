// Package meshopt encodes the meshoptimizer bitstreams of the EXT_meshopt_compression and KHR_meshopt_compression glTF extensions in pure Go: the attribute codec (versions 0 and 1), the triangle and index sequence codecs, and the octahedral, quaternion, exponential and color filters.
//
// It is a port of meshoptimizer's scalar encoders (MIT License; see the LICENSE file in this directory). NSGo Game's encoders (https://github.com/nsgo-dev/nsgo-game/issues/4049) are internal to its gltf package, reachable only through gltf.CompressGLB, which quantizes float positions, normals and tangents lossily and has neither the COLOR filter nor a lossless mode, while Kiln's meshopt compression keeps float data exact and filters only data that is already quantized; Kiln keeps this package until the encoders are exported.
//
// Every encoder is integer or explicitly rounded float32 code, so its output is the same bytes on every architecture.
package meshopt

import (
	"math"
	"math/bits"
)

const (
	vertexHeader   = 0xa0
	blockSizeBytes = 8192
	blockMaxSize   = 256
	byteGroupSize  = 16
	tailMinSizeV0  = 32
	tailMinSizeV1  = 24
	// encodeLevel is meshoptimizer's default encoding level: version 1 picks byte or 16-bit deltas per channel, but not the xor channel that level 3 adds.
	encodeLevel = 2
)

var (
	bitsV0 = [4]int{0, 2, 4, 8}
	bitsV1 = [5]int{0, 1, 2, 4, 8}
)

// vertexBlockSize is part of the format: the number of elements in each block.
func vertexBlockSize(size int) int {
	return min((blockSizeBytes/size)&^(byteGroupSize-1), blockMaxSize)
}

// EncodeVertexBuffer encodes count elements of size bytes (a multiple of 4, at most 256) from data with the attribute codec. Version 0 is what EXT_meshopt_compression reads; version 1 needs KHR_meshopt_compression. It panics on an invalid layout.
func EncodeVertexBuffer(data []byte, count, size, version int) []byte {
	if size <= 0 || size > 256 || size%4 != 0 || count < 0 || len(data) < count*size || version < 0 || version > 1 {
		panic("meshopt: invalid vertex buffer layout")
	}
	out := []byte{byte(vertexHeader | version)}

	var first, last [256]byte
	if count > 0 {
		copy(first[:size], data[:size])
	}
	last = first

	blockSize := vertexBlockSize(size)
	var channels [64]byte
	if version != 0 && count > 1 {
		for k := 0; k < size; k += 4 {
			channels[k/4] = byte(estimateChannel(data, count, size, k, blockSize, 3, 2))
		}
	}

	for offset := 0; offset < count; {
		n := min(blockSize, count-offset)
		out = encodeVertexBlock(out, data[offset*size:(offset+n)*size], n, size, &last, channels[:], version)
		offset += n
	}

	tailSize, tailMin := size, tailMinSizeV0
	if version != 0 {
		tailSize += size / 4
		tailMin = tailMinSizeV1
	}
	for i := tailSize; i < tailMin; i++ {
		out = append(out, 0)
	}
	out = append(out, first[:size]...)
	if version != 0 {
		out = append(out, channels[:size/4]...)
	}
	return out
}

func groupZero(b []byte) bool {
	for _, v := range b[:byteGroupSize] {
		if v != 0 {
			return false
		}
	}
	return true
}

// groupMeasure is the encoded size of a 16-byte group at bits bits per value, or math.MaxInt when bits is 0 and the group is not all zero.
func groupMeasure(b []byte, nbits int) int {
	switch nbits {
	case 0:
		if groupZero(b) {
			return 0
		}
		return math.MaxInt
	case 8:
		return byteGroupSize
	}
	sentinel := byte(1<<nbits - 1)
	rest := 0
	for _, v := range b[:byteGroupSize] {
		if v >= sentinel {
			rest++
		}
	}
	return byteGroupSize/8*nbits + rest
}

func encodeBytesGroup(out, b []byte, nbits int) []byte {
	switch nbits {
	case 0:
		return out
	case 8:
		return append(out, b[:byteGroupSize]...)
	}
	perByte := 8 / nbits
	sentinel := byte(1<<nbits - 1)
	for i := 0; i < byteGroupSize; i += perByte {
		var packed byte
		for k := 0; k < perByte; k++ {
			packed = packed<<nbits | min(b[i+k], sentinel)
		}
		// 1-bit groups store their values least significant bit first.
		if nbits == 1 {
			packed = bits.Reverse8(packed)
		}
		out = append(out, packed)
	}
	for _, v := range b[:byteGroupSize] {
		if v >= sentinel {
			out = append(out, v)
		}
	}
	return out
}

// encodeBytes encodes buffer, a whole number of 16-byte groups, picking for each group the cheapest entry of modeBits.
func encodeBytes(out, buffer []byte, modeBits []int) []byte {
	groups := len(buffer) / byteGroupSize
	header := len(out)
	out = append(out, make([]byte, (groups+3)/4)...)
	lastBits := -1
	for g := 0; g < groups; g++ {
		group := buffer[g*byteGroupSize:]
		best := 3
		bestSize := groupMeasure(group, modeBits[best])
		for k := 0; k < 3; k++ {
			size := groupMeasure(group, modeBits[k])
			// Favor consistent bit selection across groups, but never replace literals.
			if size < bestSize || (size == bestSize && modeBits[k] == lastBits && modeBits[best] != 8) {
				best, bestSize = k, size
			}
		}
		out[header+g/4] |= byte(best << (g % 4 * 2))
		out = encodeBytesGroup(out, group, modeBits[best])
		lastBits = modeBits[best]
	}
	return out
}

func zigzag8(v byte) byte           { return -(v >> 7) ^ (v << 1) }
func zigzag16(v uint16) uint16      { return -(v >> 15) ^ (v << 1) }
func rotl32(v uint32, r int) uint32 { return bits.RotateLeft32(v, r) }

// encodeDeltas writes the deltas of the 4 bytes at k of each of count elements, against last before the first, into buffer, one 256-byte row per byte.
func encodeDeltas(buffer *[blockMaxSize * 4]byte, data []byte, count, size int, last []byte, k, channel int) {
	prev := last[k : k+4]
	for i := 0; i < count; i++ {
		v := data[i*size+k : i*size+k+4]
		switch channel & 3 {
		case 0:
			for c := 0; c < 4; c++ {
				buffer[c*blockMaxSize+i] = zigzag8(v[c] - prev[c])
			}
		case 1:
			for c := 0; c < 4; c += 2 {
				d := zigzag16(uint16(v[c]) | uint16(v[c+1])<<8 - (uint16(prev[c]) | uint16(prev[c+1])<<8))
				buffer[c*blockMaxSize+i] = byte(d)
				buffer[(c+1)*blockMaxSize+i] = byte(d >> 8)
			}
		case 2:
			p := uint32(prev[0]) | uint32(prev[1])<<8 | uint32(prev[2])<<16 | uint32(prev[3])<<24
			x := uint32(v[0]) | uint32(v[1])<<8 | uint32(v[2])<<16 | uint32(v[3])<<24
			d := rotl32(x^p, channel>>4)
			for c := 0; c < 4; c++ {
				buffer[c*blockMaxSize+i] = byte(d >> (8 * c))
			}
		}
		prev = v
	}
}

// estimateChannel picks the delta channel of the 4 bytes at k by encoding every blockSkip-th block with each of the first maxChannel channels.
func estimateChannel(data []byte, count, size, k, blockSize, blockSkip, maxChannel int) int {
	var blocks [blockMaxSize * 4]byte
	var last [256]byte
	var sizes [3]int
	for i := 0; i < count; i += blockSize * blockSkip {
		n := min(blockSize, count-i)
		aligned := (n + byteGroupSize - 1) &^ (byteGroupSize - 1)
		from := 0
		if i > 0 {
			from = i - 1
		}
		copy(last[:size], data[from*size:(from+1)*size])
		// Groups past n are measured too, so they must hold zeros.
		for j := 0; j < 4; j++ {
			clear(blocks[j*blockMaxSize+n : j*blockMaxSize+aligned])
		}
		for channel := 0; channel < maxChannel; channel++ {
			encodeDeltas(&blocks, data[i*size:], n, size, last[:], k, channel)
			for j := 0; j < 4; j++ {
				block := blocks[j*blockMaxSize:]
				for g := 0; g < n; g += byteGroupSize {
					sizes[channel] += min(groupMeasure(block[g:], 1), groupMeasure(block[g:], 2), groupMeasure(block[g:], 4), groupMeasure(block[g:], 8))
				}
			}
		}
	}
	best := 0
	for channel := 1; channel < maxChannel; channel++ {
		if sizes[channel] < sizes[best] {
			best = channel
		}
	}
	return best
}

// estimateControl picks the version 1 control mode of one byte row: 2 for all zeros, 0 or 1 for the bit sets with 0 or 8 bits besides 1, 2 and 4, or 3 to store the bytes literally.
func estimateControl(buffer []byte, count, aligned int) int {
	zero := true
	for g := 0; g < aligned; g += byteGroupSize {
		if !groupZero(buffer[g:]) {
			zero = false
			break
		}
	}
	if zero {
		return 2
	}
	header := (aligned/byteGroupSize + 3) / 4
	est0, est1 := header, header
	for g := 0; g < aligned; g += byteGroupSize {
		group := buffer[g:]
		size124 := min(groupMeasure(group, 1), groupMeasure(group, 2), groupMeasure(group, 4))
		est0 += min(size124, groupMeasure(group, 0))
		est1 += min(size124, groupMeasure(group, 8))
	}
	if est0 < count || est1 < count {
		if est0 < est1 {
			return 0
		}
		return 1
	}
	return 3
}

func encodeVertexBlock(out, data []byte, count, size int, last *[256]byte, channels []byte, version int) []byte {
	var buffers [blockMaxSize * 4]byte
	aligned := (count + byteGroupSize - 1) &^ (byteGroupSize - 1)
	control := len(out)
	if version != 0 {
		out = append(out, make([]byte, size/4)...)
	}
	for k := 0; k < size; k++ {
		if k%4 == 0 {
			channel := 0
			if version != 0 {
				channel = int(channels[k/4])
			}
			encodeDeltas(&buffers, data, count, size, last[:], k, channel)
		}
		buffer := buffers[k%4*blockMaxSize : k%4*blockMaxSize+aligned]
		ctrl := 0
		if version != 0 {
			ctrl = estimateControl(buffer, count, aligned)
			out[control+k/4] |= byte(ctrl << (k % 4 * 2))
		}
		switch ctrl {
		case 3:
			out = append(out, buffer[:count]...)
		case 2:
		default:
			if version == 0 {
				out = encodeBytes(out, buffer, bitsV0[:])
			} else {
				out = encodeBytes(out, buffer, bitsV1[ctrl:ctrl+4])
			}
		}
	}
	copy(last[:size], data[(count-1)*size:count*size])
	return out
}
