package blend

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"io"
)

// zstdMagic opens a Zstandard frame, which Blender 3.0 and later compress files with.
const zstdMagic = 0xFD2FB528

// decompressZstd decompresses a Zstandard stream of one or more frames, skipping skippable frames such as the seek table Blender appends. The standard library's only Zstandard decoder is the one debug/elf uses for compressed ELF sections, so the stream is wrapped as the one compressed section of a minimal in-memory ELF file and read back through it; it holds every frame Blender writes (whose windows are at most a few megabytes), and needs no module beyond the standard library.
func decompressZstd(data []byte) ([]byte, error) {
	const (
		ehdrSize = 64
		shdrSize = 64
		chdrSize = 24
	)
	le := binary.LittleEndian
	secOff := ehdrSize
	secSize := chdrSize + len(data)
	shOff := secOff + secSize
	shOff = (shOff + 7) &^ 7
	buf := make([]byte, shOff+2*shdrSize)
	copy(buf, []byte{0x7f, 'E', 'L', 'F', byte(elf.ELFCLASS64), byte(elf.ELFDATA2LSB), byte(elf.EV_CURRENT)})
	le.PutUint16(buf[16:], uint16(elf.ET_REL))
	le.PutUint16(buf[18:], uint16(elf.EM_X86_64))
	le.PutUint32(buf[20:], uint32(elf.EV_CURRENT))
	le.PutUint64(buf[40:], uint64(shOff))
	le.PutUint16(buf[52:], ehdrSize)
	le.PutUint16(buf[58:], shdrSize)
	le.PutUint16(buf[60:], 2)
	// The compression header: type, reserved, uncompressed size (unknown; the reader stops at the stream's end) and alignment.
	le.PutUint32(buf[secOff:], uint32(elf.COMPRESS_ZSTD))
	le.PutUint64(buf[secOff+8:], uint64(1)<<62)
	le.PutUint64(buf[secOff+16:], 1)
	copy(buf[secOff+chdrSize:], data)
	sh := buf[shOff+shdrSize:]
	le.PutUint32(sh[4:], uint32(elf.SHT_PROGBITS))
	le.PutUint64(sh[8:], uint64(elf.SHF_COMPRESSED))
	le.PutUint64(sh[24:], uint64(secOff))
	le.PutUint64(sh[32:], uint64(secSize))
	le.PutUint64(sh[48:], 1)
	ef, err := elf.NewFile(bytes.NewReader(buf))
	if err != nil {
		return nil, err
	}
	if len(ef.Sections) != 2 {
		return nil, fmt.Errorf("the decoder found %d sections", len(ef.Sections))
	}
	out, err := io.ReadAll(ef.Sections[1].Open())
	if err != nil {
		return nil, err
	}
	return out, nil
}
