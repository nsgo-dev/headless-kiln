package scenefbx

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"hash/adler32"
)

const (
	// fbxDeflateBlock is how many bytes compress/flate puts in one DEFLATE block at its fastest level, at most.
	fbxDeflateBlock = 65535
	// fbxDeflateJoint is how many bytes the stored block between two compressed ones holds: more than the 7 a reader may have in its bit buffer.
	fbxDeflateJoint = 16
)

// deflateFBX compresses raw as a zlib stream that strict readers open too. Blender 5.2's FBX importer is built on a ufbx from before 0.21, which refuses the whole file with "Bad DEFLATE data" over either of two things RFC 1951 allows and compress/flate writes.
//
//   - A dynamic block sends the lengths of its literal codes and of its distance codes as one run-length encoded list, in which a run may go on from the first into the second, while ufbx reads the two apart. Each block is therefore compressed on its own, so that it starts on a byte and its header can be read back, and one with such a run is stored uncompressed instead.
//   - The empty stored block a flush ends with, to come back to a byte, makes ufbx lose its place. It gets the first bytes of the next block to hold.
func deflateFBX(raw []byte) ([]byte, error) {
	var z bytes.Buffer
	z.Write([]byte{0x78, 0x01})
	zw, err := flate.NewWriter(&z, flate.BestSpeed)
	if err != nil {
		return nil, err
	}
	stored := func(b []byte) {
		le, n := binary.LittleEndian, uint16(len(b))
		z.Write(le.AppendUint16(le.AppendUint16(nil, n), ^n))
		z.Write(b)
	}
	for rest, first := raw, true; first || len(rest) > 0; first = false {
		n := min(len(rest), fbxDeflateBlock)
		if left := len(rest) - n; left > 0 && left < 2*fbxDeflateJoint {
			// Leave enough for the joint and a block after it.
			n -= 2 * fbxDeflateJoint
		}
		block := rest[:n]
		rest = rest[n:]
		start := z.Len()
		zw.Reset(&z)
		if _, err := zw.Write(block); err != nil {
			return nil, err
		}
		if len(rest) == 0 {
			err = zw.Close()
		} else {
			err = zw.Flush()
		}
		if err != nil {
			return nil, err
		}
		switch {
		case runCrossesCodes(z.Bytes()[start:]):
			z.Truncate(start)
			final := byte(0)
			if len(rest) == 0 {
				final = 1
			}
			z.WriteByte(final)
			stored(block)
		case len(rest) > 0:
			z.Truncate(z.Len() - 4) // the length 0 of the flush's stored block
			stored(rest[:fbxDeflateJoint])
			rest = rest[fbxDeflateJoint:]
		}
	}
	return binary.BigEndian.AppendUint32(z.Bytes(), adler32.Checksum(raw)), nil
}

// codeLengthOrder is the order in which a dynamic block sends the lengths of the codes for the code lengths (RFC 1951, 3.2.7).
var codeLengthOrder = [19]int{16, 17, 18, 0, 8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13, 2, 14, 1, 15}

// runCrossesCodes reports whether block, a DEFLATE block that starts on a byte, is dynamic and has a run of code lengths that starts among the literal codes and ends among the distance codes. A header that ends early counts as one.
func runCrossesCodes(block []byte) bool {
	at := 0
	bits := func(n int) int {
		v := 0
		for i := range n {
			if at>>3 < len(block) {
				v |= int(block[at>>3]>>(at&7)&1) << i
			}
			at++
		}
		return v
	}
	bits(1)
	if bits(2) != 2 {
		return false
	}
	literals := 257 + bits(5)
	bits(5)
	sent := 4 + bits(4)
	var lengths [19]int
	for _, s := range codeLengthOrder[:sent] {
		lengths[s] = bits(3)
	}
	// symbol reads a canonical Huffman code one bit at a time.
	symbol := func() int {
		code, first := 0, 0
		for n := 1; n <= 7; n++ {
			code, first = code<<1|bits(1), first<<1
			for s, l := range lengths {
				if l != n {
					continue
				}
				if code == first {
					return s
				}
				first++
			}
		}
		return -1
	}
	for i := 0; i < literals; {
		run := 1
		switch symbol() {
		case -1:
			return true
		case 16:
			run = 3 + bits(2)
		case 17:
			run = 3 + bits(3)
		case 18:
			run = 11 + bits(7)
		}
		if i += run; i > literals {
			return true
		}
	}
	return at > 8*len(block)
}
