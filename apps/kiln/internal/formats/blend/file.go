// Package blend reads Blender .blend files without Blender: the file's blocks as written, typed by the SDNA catalogue the file carries, so struct layouts come from the file rather than from one Blender version (Parse, Value), and on top of that the scene's objects, meshes, materials, armatures and shape keys (Read). It reads the legacy 12-byte header with 4- or 8-byte pointers in either byte order and the large header Blender 5.0 and later write, and gzip- and zstd-compressed files; zstd goes through the decoder debug/elf carries for compressed sections, as the standard library has no public one. Besides the standard library it imports only polymesh, for its matrix type, blendcurve, which meshes curve and surface objects, and blendtext, which lays out text objects' glyphs for blendcurve, with Go Regular standing in for Blender's built-in font.
//
// What the reader does not convert it reports as a Warning instead of dropping it silently, and three tables are where a follow-up extends it, each with its one fallback for an unknown entry:
//   - objectReaders reads an object's data by object type (mesh, armature, empty, curve and surface, which blendcurve turns into meshes, text, which blendtext lays out for blendcurve, metaball, which blendmeta polygonizes once every object is placed, and Grease Pencil, read as its layers, keys and strokes); another type is reported and imported as an empty node.
//   - surfaceShaders reads a material from the shader linked to its output (Principled BSDF), and inputSources follows a node linked into a shader input (image texture, colour attribute, normal map, separate colour); another shader leaves the material at its viewport colour, and another input node leaves the input at its own value, both reported.
//   - Modifiers evaluates a modifier by kind (mirror, array, weld, edge split, displace), each written from Blender's manual and matched to the meshes Blender evaluates, not from its source, and returning an error for a setting it does not cover; the importer runs them in stack order and reports a modifier without an entry, or whose evaluator errs, and goes on without it; the subpackage blendmod's Modifiers add the deform modifiers (simple deform, cast, smooth, hook, lattice, warp) the same way.
//
// CornerNormals shades each corner as Blender does, sharp edges and faces, auto smooth and custom normals included; it was written from Blender's manual and observed behaviour, not from its source.
package blend

import (
	"bytes"
	"compress/gzip"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strconv"
)

// File is a parsed .blend file: its header, every block in file order and the SDNA catalogue that types them.
type File struct {
	// Version is the Blender version that wrote the file, such as 293 for 2.93 or 502 for 5.2.
	Version int
	// FormatVersion is the file format version of a large header (1 for Blender 5.0's), 0 for the legacy header.
	FormatVersion int
	// PointerSize is 4 or 8; Order the byte order of every number in the file.
	PointerSize int
	Order       binary.ByteOrder
	// Compression is "", "gzip" or "zstd": how the file on disk was compressed.
	Compression string
	Blocks      []*Block
	SDNA        *SDNA
	// ids maps the old pointer of every ID block (and other block not owned by an ID, such as GLOB) to it; data maps each ID block's own data blocks by old pointer, since Blender 5 reuses old pointers across IDs.
	ids  map[uint64]*Block
	data map[*Block]map[uint64]*Block
	all  map[uint64]*Block
	// linked finds the block a linked ID's placeholder stands for in the library it is linked from, nil for none; Resolve and ResolveID follow it. base is the directory, as a path Options.Open takes, that the file's // paths are relative to: "" for the file read, that of a library file for one.
	linked func(placeholder *Block) *Block
	base   string
}

// placeholderCode is the code of the block that stands in a file for an ID linked from a library: an ID struct with the ID's name and library.
const placeholderCode = "ID\x00\x00"

// Block is one file block: its four-character code, the address it had in memory when written (the old pointer other blocks name it by), the SDNA struct its data holds Count of, and the data itself.
type Block struct {
	Code   string
	OldPtr uint64
	// SDNAIndex indexes File.SDNA.Structs.
	SDNAIndex int
	Count     int
	Data      []byte
	// Owner is the ID block this data block belongs to: the last ID block before it; nil for an ID block and for blocks before the first ID.
	Owner *Block
	// file is the file the block was read from, which views it and resolves its pointers.
	file *File
}

// IsID reports whether the block holds an ID: a two-letter code such as OB or ME, padded with zeros.
func (b *Block) IsID() bool {
	return len(b.Code) == 4 && b.Code[2] == 0 && b.Code[3] == 0 && b.Code[0] != 0
}

// ErrNotBlend is returned for data that is not a .blend file.
var ErrNotBlend = errors.New("blend: not a Blender .blend file")

// Parse parses the bytes of a .blend file, decompressing a gzip or zstd one first.
func Parse(data []byte) (*File, error) {
	f := &File{}
	switch {
	case len(data) >= 2 && data[0] == 0x1f && data[1] == 0x8b:
		zr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("blend: gzip: %w", err)
		}
		if data, err = inflate(zr, len(data)); err != nil {
			return nil, fmt.Errorf("blend: gzip: %w", err)
		}
		f.Compression = "gzip"
	case len(data) >= 4 && binary.LittleEndian.Uint32(data) == zstdMagic:
		zr, err := zstdReader(data)
		if err == nil {
			data, err = inflate(zr, len(data))
		}
		if err != nil {
			return nil, fmt.Errorf("blend: zstd: %w", err)
		}
		f.Compression = "zstd"
	}
	if len(data) < 12 || string(data[:7]) != "BLENDER" {
		return nil, ErrNotBlend
	}
	off, large, err := f.header(data)
	if err != nil {
		return nil, err
	}
	var owner *Block
	for {
		b, n, length, err := f.bhead(data, off, large)
		if err != nil {
			return nil, err
		}
		off += n
		if b.Code == "ENDB" {
			f.Blocks = append(f.Blocks, b)
			break
		}
		if length > len(data)-off {
			return nil, fmt.Errorf("blend: block %q at %d runs past the end of the file", b.Code, off)
		}
		b.Data = data[off : off+length : off+length]
		off += length
		if b.IsID() {
			owner = b
		} else if b.Code == "DATA" {
			b.Owner = owner
		}
		f.Blocks = append(f.Blocks, b)
		if off >= len(data) {
			break
		}
	}
	for _, b := range f.Blocks {
		if b.Code == "DNA1" {
			if f.SDNA, err = parseSDNA(b.Data, f.Order, f.PointerSize); err != nil {
				return nil, err
			}
		}
	}
	if f.SDNA == nil {
		return nil, errors.New("blend: the file has no DNA1 block")
	}
	f.index()
	return f, nil
}

// header reads the file header: BLENDER, then the pointer size (_ for 4, - for 8), byte order (v little, V big) and a three-digit version; or, from Blender 5.0, BLENDER, a two-digit header size, -, a two-digit format version, v and a four-digit version.
func (f *File) header(data []byte) (int, bool, error) {
	if c := data[7]; c >= '0' && c <= '9' {
		size, err := strconv.Atoi(string(data[7:9]))
		if err != nil || size < 17 || len(data) < size || data[9] != '-' || data[12] != 'v' {
			return 0, false, fmt.Errorf("blend: unknown file header %q", data[:min(len(data), 17)])
		}
		fv, err1 := strconv.Atoi(string(data[10:12]))
		v, err2 := strconv.Atoi(string(data[13:17]))
		if err1 != nil || err2 != nil {
			return 0, false, fmt.Errorf("blend: unknown file header %q", data[:17])
		}
		if fv != 1 {
			return 0, false, fmt.Errorf("blend: file format version %d is newer than this reader knows (1)", fv)
		}
		f.FormatVersion, f.Version, f.PointerSize, f.Order = fv, v, 8, binary.LittleEndian
		return size, true, nil
	}
	switch data[7] {
	case '_':
		f.PointerSize = 4
	case '-':
		f.PointerSize = 8
	default:
		return 0, false, fmt.Errorf("blend: unknown pointer size %q in the header", data[7])
	}
	switch data[8] {
	case 'v':
		f.Order = binary.LittleEndian
	case 'V':
		f.Order = binary.BigEndian
	default:
		return 0, false, fmt.Errorf("blend: unknown byte order %q in the header", data[8])
	}
	v, err := strconv.Atoi(string(data[9:12]))
	if err != nil {
		return 0, false, fmt.Errorf("blend: unknown version %q in the header", data[9:12])
	}
	f.Version = v
	return 12, false, nil
}

// bhead reads the block header at off and returns the block without its data, the header's length and the data's. The legacy header is code, length, old pointer, SDNA index and count; the large one code, SDNA index, old pointer, then 64-bit length and count.
func (f *File) bhead(data []byte, off int, large bool) (*Block, int, int, error) {
	o := f.Order
	need := 16 + f.PointerSize
	if large {
		need = 32
	}
	if off+need > len(data) {
		return nil, 0, 0, fmt.Errorf("blend: the file ends inside a block header at %d (no ENDB block)", off)
	}
	b := &Block{Code: string(data[off : off+4]), file: f}
	var length, count int64
	if large {
		b.SDNAIndex = int(int32(o.Uint32(data[off+4:])))
		b.OldPtr = o.Uint64(data[off+8:])
		length, count = int64(o.Uint64(data[off+16:])), int64(o.Uint64(data[off+24:]))
	} else {
		length = int64(int32(o.Uint32(data[off+4:])))
		p := off + 8
		if f.PointerSize == 8 {
			b.OldPtr = o.Uint64(data[p:])
		} else {
			b.OldPtr = uint64(o.Uint32(data[p:]))
		}
		p += f.PointerSize
		b.SDNAIndex = int(int32(o.Uint32(data[p:])))
		count = int64(int32(o.Uint32(data[p+4:])))
	}
	if length < 0 || length > int64(len(data)) || count < 0 || count > int64(len(data))+1 {
		return nil, 0, 0, fmt.Errorf("blend: block %q at %d has a bad length %d or count %d", b.Code, off, length, count)
	}
	b.Count = int(count)
	return b, need, int(length), nil
}

func (f *File) index() {
	f.ids = map[uint64]*Block{}
	f.data = map[*Block]map[uint64]*Block{}
	f.all = map[uint64]*Block{}
	for _, b := range f.Blocks {
		if _, dup := f.all[b.OldPtr]; !dup {
			f.all[b.OldPtr] = b
		}
		if b.Owner != nil {
			m := f.data[b.Owner]
			if m == nil {
				m = map[uint64]*Block{}
				f.data[b.Owner] = m
			}
			if _, dup := m[b.OldPtr]; !dup {
				m[b.OldPtr] = b
			}
			continue
		}
		if b.Code != "DATA" && b.Code != "DNA1" && b.Code != "ENDB" {
			f.ids[b.OldPtr] = b
		}
	}
}

// Resolve returns the block an old pointer read from block from names: one of the data blocks of from's ID first, as Blender reads each ID's data on its own, then an ID or other top-level block, then any block; for the placeholder of an ID linked from a library, the block it stands for when the library is read (File.linked). It returns nil for a null or dangling pointer.
func (f *File) Resolve(from *Block, ptr uint64) *Block {
	if ptr == 0 {
		return nil
	}
	if g := f.of(from); g != f {
		return g.Resolve(from, ptr)
	}
	return f.follow(f.resolve(from, ptr))
}

func (f *File) resolve(from *Block, ptr uint64) *Block {
	if from != nil {
		owner := from
		if from.Owner != nil {
			owner = from.Owner
		}
		if b := f.data[owner][ptr]; b != nil {
			return b
		}
	}
	if b := f.ids[ptr]; b != nil {
		return b
	}
	return f.all[ptr]
}

// ResolveID returns the block a pointer to an ID names: an ID or other top-level block first, then any block.
func (f *File) ResolveID(ptr uint64) *Block {
	if ptr == 0 {
		return nil
	}
	if b := f.ids[ptr]; b != nil {
		return f.follow(b)
	}
	return f.all[ptr]
}

// follow returns the block a linked ID's placeholder b stands for when f.linked finds it, else b.
func (f *File) follow(b *Block) *Block {
	if b != nil && b.Code == placeholderCode && f.linked != nil {
		if lb := f.linked(b); lb != nil {
			return lb
		}
	}
	return b
}

// of returns the file block b was read from, f for none: a block linked from a library is viewed and resolved in its own file.
func (f *File) of(b *Block) *File {
	if b != nil && b.file != nil {
		return b.file
	}
	return f
}

// isID reports whether the SDNA type is an ID or a struct that starts with one.
func (f *File) isID(typ string) bool {
	if typ == "ID" {
		return true
	}
	st := f.SDNA.Lookup(typ)
	return st != nil && len(st.Fields) > 0 && st.Fields[0].Type == "ID"
}

// Struct returns the SDNA struct the block holds, nil for raw data.
func (f *File) Struct(b *Block) *Struct {
	if g := f.of(b); g != f {
		return g.Struct(b)
	}
	if b.SDNAIndex < 0 || b.SDNAIndex >= len(f.SDNA.Structs) {
		return nil
	}
	return f.SDNA.Structs[b.SDNAIndex]
}

// BlocksByCode returns the blocks with code, such as "OB\x00\x00", in file order.
func (f *File) BlocksByCode(code string) []*Block {
	var out []*Block
	for _, b := range f.Blocks {
		if b.Code == code {
			out = append(out, b)
		}
	}
	return out
}

// IDCode returns the four-byte block code of a two-letter ID code such as "OB".
func IDCode(two string) string { return two + "\x00\x00" }

// zstdMagic opens a Zstandard frame, which Blender 3.0 and later compress files with.
const zstdMagic = 0xFD2FB528

// A compressed .blend, or a simulation cache beside it, may decompress to inflateRatio times its size, or to inflateFloor bytes when that is more. Models and images compress to between a tenth and all of their size, so a real file comes nowhere near the ratio, where one made to fill the memory has a ratio of thousands.
const (
	inflateRatio = 200
	inflateFloor = 256 << 20
)

// inflate reads the bytes of a .blend that r decompresses from packed bytes, refusing data that does not start as a .blend does before it reads the rest, and more than a real file holds.
func inflate(r io.Reader, packed int) ([]byte, error) {
	head := make([]byte, 7)
	if n, err := io.ReadFull(r, head); err != nil && n == 0 && err != io.EOF {
		return nil, err
	}
	if string(head) != "BLENDER" {
		return nil, ErrNotBlend
	}
	return Inflate(io.MultiReader(bytes.NewReader(head), r), packed)
}

// Inflate reads what r decompresses from packed bytes, refusing more than a real file holds.
func Inflate(r io.Reader, packed int) ([]byte, error) {
	limit := max(inflateFloor, inflateRatio*packed)
	out, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(out) > limit {
		return nil, fmt.Errorf("its %d bytes decompress to more than %d, as those of no real file do", packed, limit)
	}
	return out, nil
}

// DecompressZstd decompresses the Zstandard frames of data, for the other files Blender compresses so, such as a simulation cache's; it reads no further than one byte past size, how many the caller expects.
func DecompressZstd(data []byte, size int) ([]byte, error) {
	r, err := zstdReader(data)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(r, int64(size)+1))
}

// zstdReader reads a Zstandard stream of one or more frames, skipping skippable frames such as the seek table Blender appends. The standard library's only Zstandard decoder is the one debug/elf uses for compressed ELF sections, so the stream is wrapped as the one compressed section of a minimal in-memory ELF file and read back through it; it holds every frame Blender writes (whose windows are at most a few megabytes), and needs no module beyond the standard library.
func zstdReader(data []byte) (io.Reader, error) {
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
	return ef.Sections[1].Open(), nil
}
