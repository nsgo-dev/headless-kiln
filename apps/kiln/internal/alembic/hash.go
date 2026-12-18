package alembic

import (
	"encoding/binary"
	"math/bits"
)

// murmur3 is Alembic's MurmurHash3_x64_128 with seed 0 (lib/Alembic/Util/Murmur3.cpp) as a little-endian host runs it: the digest ArraySample::getKey (lib/Alembic/AbcCoreAbstract/ArraySample.cpp) stores in front of every sample.
func murmur3(data []byte) [2]uint64 {
	const c1, c2 = 0x87c37b91114253d5, 0x4cf5ad432745937f
	var h1, h2 uint64
	n := len(data) / 16
	for i := range n {
		k1 := binary.LittleEndian.Uint64(data[i*16:])
		k2 := binary.LittleEndian.Uint64(data[i*16+8:])
		k1 *= c1
		k1 = bits.RotateLeft64(k1, 31)
		k1 *= c2
		h1 ^= k1
		h1 = bits.RotateLeft64(h1, 27)
		h1 += h2
		h1 = h1*5 + 0x52dce729
		k2 *= c2
		k2 = bits.RotateLeft64(k2, 33)
		k2 *= c1
		h2 ^= k2
		h2 = bits.RotateLeft64(h2, 31)
		h2 += h1
		h2 = h2*5 + 0x38495ab5
	}
	tail := data[n*16:]
	var k1, k2 uint64
	for i := len(tail) - 1; i >= 8; i-- {
		k2 ^= uint64(tail[i]) << (8 * (i - 8))
	}
	if len(tail) > 8 {
		k2 *= c2
		k2 = bits.RotateLeft64(k2, 33)
		k2 *= c1
		h2 ^= k2
	}
	for i := min(len(tail), 8) - 1; i >= 0; i-- {
		k1 ^= uint64(tail[i]) << (8 * i)
	}
	if len(tail) > 0 {
		k1 *= c1
		k1 = bits.RotateLeft64(k1, 31)
		k1 *= c2
		h1 ^= k1
	}
	h1 ^= uint64(len(data))
	h2 ^= uint64(len(data))
	h1 += h2
	h2 += h1
	h1, h2 = fmix64(h1), fmix64(h2)
	h1 += h2
	h2 += h1
	return [2]uint64{h1, h2}
}

func fmix64(k uint64) uint64 {
	k ^= k >> 33
	k *= 0xff51afd7ed558ccd
	k ^= k >> 33
	k *= 0xc4ceb9fe1a85ec53
	k ^= k >> 33
	return k
}

// SpookyHash V2 as lib/Alembic/Util/SpookyV2.{h,cpp} implement it, which AbcCoreOgawa uses for the property and object hashes it stores beside each object's child headers. It is ported as written, including that Final pads the buffered block in place, which a later Update then sees (OwData::writeHeaders updates a hash after finalizing it).
const (
	spookyNumVars   = 12
	spookyBlockSize = spookyNumVars * 8
	spookyBufSize   = 2 * spookyBlockSize
	spookyConst     = 0xdeadbeefdeadbeef
)

type spooky struct {
	data      [spookyBufSize]byte
	state     [spookyNumVars]uint64
	length    int
	remainder int
}

func newSpooky() *spooky { return &spooky{} } // Init(0, 0)

func le64(b []byte, i int) uint64 { return binary.LittleEndian.Uint64(b[i*8:]) }

func spookyMix(b []byte, s *[spookyNumVars]uint64) {
	s0, s1, s2, s3, s4, s5, s6, s7, s8, s9, s10, s11 := s[0], s[1], s[2], s[3], s[4], s[5], s[6], s[7], s[8], s[9], s[10], s[11]
	r := bits.RotateLeft64
	s0 += le64(b, 0)
	s2 ^= s10
	s11 ^= s0
	s0 = r(s0, 11)
	s11 += s1
	s1 += le64(b, 1)
	s3 ^= s11
	s0 ^= s1
	s1 = r(s1, 32)
	s0 += s2
	s2 += le64(b, 2)
	s4 ^= s0
	s1 ^= s2
	s2 = r(s2, 43)
	s1 += s3
	s3 += le64(b, 3)
	s5 ^= s1
	s2 ^= s3
	s3 = r(s3, 31)
	s2 += s4
	s4 += le64(b, 4)
	s6 ^= s2
	s3 ^= s4
	s4 = r(s4, 17)
	s3 += s5
	s5 += le64(b, 5)
	s7 ^= s3
	s4 ^= s5
	s5 = r(s5, 28)
	s4 += s6
	s6 += le64(b, 6)
	s8 ^= s4
	s5 ^= s6
	s6 = r(s6, 39)
	s5 += s7
	s7 += le64(b, 7)
	s9 ^= s5
	s6 ^= s7
	s7 = r(s7, 57)
	s6 += s8
	s8 += le64(b, 8)
	s10 ^= s6
	s7 ^= s8
	s8 = r(s8, 55)
	s7 += s9
	s9 += le64(b, 9)
	s11 ^= s7
	s8 ^= s9
	s9 = r(s9, 54)
	s8 += s10
	s10 += le64(b, 10)
	s0 ^= s8
	s9 ^= s10
	s10 = r(s10, 22)
	s9 += s11
	s11 += le64(b, 11)
	s1 ^= s9
	s10 ^= s11
	s11 = r(s11, 46)
	s10 += s0
	*s = [spookyNumVars]uint64{s0, s1, s2, s3, s4, s5, s6, s7, s8, s9, s10, s11}
}

func spookyEndPartial(h *[spookyNumVars]uint64) {
	r := bits.RotateLeft64
	h[11] += h[1]
	h[2] ^= h[11]
	h[1] = r(h[1], 44)
	h[0] += h[2]
	h[3] ^= h[0]
	h[2] = r(h[2], 15)
	h[1] += h[3]
	h[4] ^= h[1]
	h[3] = r(h[3], 34)
	h[2] += h[4]
	h[5] ^= h[2]
	h[4] = r(h[4], 21)
	h[3] += h[5]
	h[6] ^= h[3]
	h[5] = r(h[5], 38)
	h[4] += h[6]
	h[7] ^= h[4]
	h[6] = r(h[6], 33)
	h[5] += h[7]
	h[8] ^= h[5]
	h[7] = r(h[7], 10)
	h[6] += h[8]
	h[9] ^= h[6]
	h[8] = r(h[8], 13)
	h[7] += h[9]
	h[10] ^= h[7]
	h[9] = r(h[9], 38)
	h[8] += h[10]
	h[11] ^= h[8]
	h[10] = r(h[10], 53)
	h[9] += h[11]
	h[0] ^= h[9]
	h[11] = r(h[11], 42)
	h[10] += h[0]
	h[1] ^= h[10]
	h[0] = r(h[0], 54)
}

func spookyEnd(b []byte, h *[spookyNumVars]uint64) {
	for i := range spookyNumVars {
		h[i] += le64(b, i)
	}
	spookyEndPartial(h)
	spookyEndPartial(h)
	spookyEndPartial(h)
}

func spookyShortMix(h0, h1, h2, h3 uint64) (uint64, uint64, uint64, uint64) {
	r := bits.RotateLeft64
	h2 = r(h2, 50)
	h2 += h3
	h0 ^= h2
	h3 = r(h3, 52)
	h3 += h0
	h1 ^= h3
	h0 = r(h0, 30)
	h0 += h1
	h2 ^= h0
	h1 = r(h1, 41)
	h1 += h2
	h3 ^= h1
	h2 = r(h2, 54)
	h2 += h3
	h0 ^= h2
	h3 = r(h3, 48)
	h3 += h0
	h1 ^= h3
	h0 = r(h0, 38)
	h0 += h1
	h2 ^= h0
	h1 = r(h1, 37)
	h1 += h2
	h3 ^= h1
	h2 = r(h2, 62)
	h2 += h3
	h0 ^= h2
	h3 = r(h3, 34)
	h3 += h0
	h1 ^= h3
	h0 = r(h0, 5)
	h0 += h1
	h2 ^= h0
	h1 = r(h1, 36)
	h1 += h2
	h3 ^= h1
	return h0, h1, h2, h3
}

// spookyShortEnd is SpookyHash::ShortEnd, which the property writers also call directly to fold each sample's digest into a running hash.
func spookyShortEnd(h0, h1, h2, h3 uint64) (uint64, uint64, uint64, uint64) {
	r := bits.RotateLeft64
	h3 ^= h2
	h2 = r(h2, 15)
	h3 += h2
	h0 ^= h3
	h3 = r(h3, 52)
	h0 += h3
	h1 ^= h0
	h0 = r(h0, 26)
	h1 += h0
	h2 ^= h1
	h1 = r(h1, 51)
	h2 += h1
	h3 ^= h2
	h2 = r(h2, 28)
	h3 += h2
	h0 ^= h3
	h3 = r(h3, 9)
	h0 += h3
	h1 ^= h0
	h0 = r(h0, 47)
	h1 += h0
	h2 ^= h1
	h1 = r(h1, 54)
	h2 += h1
	h3 ^= h2
	h2 = r(h2, 32)
	h3 += h2
	h0 ^= h3
	h3 = r(h3, 25)
	h0 += h3
	h1 ^= h0
	h0 = r(h0, 63)
	h1 += h0
	return h0, h1, h2, h3
}

func spookyShort(msg []byte, seed1, seed2 uint64) (uint64, uint64) {
	length := len(msg)
	remainder := length % 32
	a, b := seed1, seed2
	c, d := uint64(spookyConst), uint64(spookyConst)
	p := 0
	if length > 15 {
		for end := (length / 32) * 32; p < end; p += 32 {
			c += binary.LittleEndian.Uint64(msg[p:])
			d += binary.LittleEndian.Uint64(msg[p+8:])
			a, b, c, d = spookyShortMix(a, b, c, d)
			a += binary.LittleEndian.Uint64(msg[p+16:])
			b += binary.LittleEndian.Uint64(msg[p+24:])
		}
		if remainder >= 16 {
			c += binary.LittleEndian.Uint64(msg[p:])
			d += binary.LittleEndian.Uint64(msg[p+8:])
			a, b, c, d = spookyShortMix(a, b, c, d)
			p += 16
			remainder -= 16
		}
	}
	d += uint64(length) << 56
	t := msg[p:]
	switch {
	case remainder >= 12:
		for i := remainder - 1; i >= 12; i-- {
			d += uint64(t[i]) << (8 * (i - 8))
		}
		d += uint64(binary.LittleEndian.Uint32(t[8:]))
		c += binary.LittleEndian.Uint64(t)
	case remainder >= 8:
		for i := remainder - 1; i >= 8; i-- {
			d += uint64(t[i]) << (8 * (i - 8))
		}
		c += binary.LittleEndian.Uint64(t)
	case remainder >= 4:
		for i := remainder - 1; i >= 4; i-- {
			c += uint64(t[i]) << (8 * i)
		}
		c += uint64(binary.LittleEndian.Uint32(t))
	case remainder >= 1:
		for i := remainder - 1; i >= 0; i-- {
			c += uint64(t[i]) << (8 * i)
		}
	default:
		c += spookyConst
		d += spookyConst
	}
	a, b, _, _ = spookyShortEnd(a, b, c, d)
	return a, b
}

func (s *spooky) update(msg []byte) {
	length := len(msg)
	newLength := length + s.remainder
	if newLength < spookyBufSize {
		copy(s.data[s.remainder:], msg)
		s.length += length
		s.remainder = newLength
		return
	}
	var h [spookyNumVars]uint64
	if s.length < spookyBufSize {
		for i := 0; i < spookyNumVars; i += 3 {
			h[i], h[i+1], h[i+2] = s.state[0], s.state[1], spookyConst
		}
	} else {
		h = s.state
	}
	s.length += length
	if s.remainder != 0 {
		prefix := spookyBufSize - s.remainder
		copy(s.data[s.remainder:], msg[:prefix])
		spookyMix(s.data[:], &h)
		spookyMix(s.data[spookyBlockSize:], &h)
		msg = msg[prefix:]
	}
	blocks := len(msg) / spookyBlockSize
	for i := range blocks {
		spookyMix(msg[i*spookyBlockSize:], &h)
	}
	rest := msg[blocks*spookyBlockSize:]
	s.remainder = len(rest)
	copy(s.data[:], rest)
	s.state = h
}

func (s *spooky) final() (uint64, uint64) {
	if s.length < spookyBufSize {
		return spookyShort(s.data[:s.length], s.state[0], s.state[1])
	}
	h := s.state
	data := s.data[:]
	remainder := s.remainder
	if remainder >= spookyBlockSize {
		spookyMix(data, &h)
		data = data[spookyBlockSize:]
		remainder -= spookyBlockSize
	}
	clear(data[remainder:spookyBlockSize])
	data[spookyBlockSize-1] = byte(remainder)
	spookyEnd(data, &h)
	return h[0], h[1]
}

func (s *spooky) updateWords(w []uint64) {
	b := make([]byte, 8*len(w))
	for i, v := range w {
		binary.LittleEndian.PutUint64(b[8*i:], v)
	}
	s.update(b)
}
