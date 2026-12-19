package sceneboids

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// The MagicaVoxel .vox reader follows the format's public description in the ephtracy/voxel-model repository: MagicaVoxel-file-format-vox.txt (RIFF-style chunks, MAIN, PACK, SIZE, XYZI, RGBA and the default palette) and MagicaVoxel-file-format-vox-extension.txt (the nTRN, nGRP and nSHP scene graph, the packed ROTATION byte, MATL and LAYR). Where those texts are silent (a model's pivot at floor(size/2), _ior stored as the index minus 1, MATL ids naming palette indices), it reads files as opengametools' ogt_vox.h does.

// voxMaxAxis and voxMaxCells bound a model's grid, which is allocated densely: MagicaVoxel itself writes at most 256 voxels along an axis.
const (
	voxMaxAxis  = 2048
	voxMaxCells = 1 << 26
)

// voxFile is a decoded .vox file.
type voxFile struct {
	version int
	models  []voxModel
	// palette holds the sRGB colour of each palette index; index 0 is empty space.
	palette        [256][4]uint8
	defaultPalette bool
	// matl holds the MATL properties of each palette index that has a MATL chunk.
	matl   [256]map[string]string
	nodes  map[int32]*voxNode
	layers map[int32]map[string]string
}

// voxModel is one SIZE and XYZI pair: its size and its voxels' palette indices, x fastest, then y, then z.
type voxModel struct {
	size   [3]int
	cells  []uint8
	voxels int
}

func (m *voxModel) At(x, y, z int) uint8 {
	if x < 0 || y < 0 || z < 0 || x >= m.size[0] || y >= m.size[1] || z >= m.size[2] {
		return 0
	}
	return m.cells[(z*m.size[1]+y)*m.size[0]+x]
}

type voxNodeKind uint8

const (
	voxTransform voxNodeKind = iota + 1
	voxGroup
	voxShape
)

// voxNode is one nTRN, nGRP or nSHP chunk.
type voxNode struct {
	kind  voxNodeKind
	id    int32
	attrs map[string]string
	// child is a transform's child node and layer its layer; frames are its frame attributes.
	child  int32
	layer  int32
	frames []map[string]string
	// children are a group's child nodes.
	children []int32
	// models are a shape's model ids, with their attributes.
	models     []int32
	modelAttrs []map[string]string
}

// voxReader reads little-endian values off a chunk's content, failing once past its end.
type voxReader struct {
	b   []byte
	err error
}

func (r *voxReader) fail(what string) {
	if r.err == nil {
		r.err = fmt.Errorf("scene: .vox %s runs past the end of its chunk", what)
	}
}

func (r *voxReader) int32(what string) int32 {
	if r.err != nil {
		return 0
	}
	if len(r.b) < 4 {
		r.fail(what)
		return 0
	}
	v := int32(binary.LittleEndian.Uint32(r.b))
	r.b = r.b[4:]
	return v
}

func (r *voxReader) count(what string, each int) int {
	n := r.int32(what)
	if r.err != nil {
		return 0
	}
	if n < 0 || int64(n)*int64(each) > int64(len(r.b)) {
		r.err = fmt.Errorf("scene: .vox %s count %d does not fit its chunk", what, n)
		return 0
	}
	return int(n)
}

func (r *voxReader) string(what string) string {
	n := r.count(what, 1)
	if r.err != nil {
		return ""
	}
	s := string(r.b[:n])
	r.b = r.b[n:]
	return s
}

func (r *voxReader) dict(what string) map[string]string {
	n := r.count(what, 8)
	if r.err != nil {
		return nil
	}
	d := make(map[string]string, n)
	for range n {
		k := r.string(what + " key")
		v := r.string(what + " value")
		if r.err != nil {
			return nil
		}
		d[k] = v
	}
	return d
}

// decodeVox parses a .vox file. Chunks it does not use (rOBJ, rCAM, NOTE, IMAP, the deprecated MATT and any newer ones) are skipped.
func decodeVox(data []byte) (*voxFile, error) {
	if len(data) < 8 || string(data[:4]) != "VOX " {
		return nil, errors.New("scene: not a MagicaVoxel .vox file (no 'VOX ' header)")
	}
	f := &voxFile{version: int(binary.LittleEndian.Uint32(data[4:8])), nodes: map[int32]*voxNode{}, layers: map[int32]map[string]string{}}
	id, _, children, _, err := voxChunk(data[8:])
	if err != nil {
		return nil, err
	}
	if id != "MAIN" {
		return nil, fmt.Errorf("scene: .vox file starts with chunk %q, not MAIN", id)
	}
	var size *[3]int
	havePalette := false
	for len(children) > 0 {
		id, content, _, next, err := voxChunk(children)
		if err != nil {
			return nil, err
		}
		children = next
		r := &voxReader{b: content}
		switch id {
		case "SIZE":
			s := [3]int{int(r.int32("SIZE")), int(r.int32("SIZE")), int(r.int32("SIZE"))}
			if r.err != nil {
				return nil, r.err
			}
			for _, v := range s {
				if v < 1 || v > voxMaxAxis {
					return nil, fmt.Errorf("scene: .vox model %d size %v is outside 1 to %d", len(f.models), s, voxMaxAxis)
				}
			}
			if s[0]*s[1]*s[2] > voxMaxCells {
				return nil, fmt.Errorf("scene: .vox model %d size %v holds more than %d cells", len(f.models), s, voxMaxCells)
			}
			size = &s
		case "XYZI":
			if size == nil {
				return nil, fmt.Errorf("scene: .vox XYZI chunk of model %d has no SIZE before it", len(f.models))
			}
			m := voxModel{size: *size, cells: make([]uint8, size[0]*size[1]*size[2])}
			size = nil
			n := r.count("XYZI voxel", 4)
			if r.err != nil {
				return nil, r.err
			}
			for i := range n {
				v := r.b[i*4 : i*4+4]
				x, y, z, c := int(v[0]), int(v[1]), int(v[2]), v[3]
				if x >= m.size[0] || y >= m.size[1] || z >= m.size[2] {
					return nil, fmt.Errorf("scene: .vox model %d voxel (%d, %d, %d) is outside its size %v", len(f.models), x, y, z, m.size)
				}
				if c == 0 {
					continue
				}
				cell := &m.cells[(z*m.size[1]+y)*m.size[0]+x]
				if *cell == 0 {
					m.voxels++
				}
				*cell = c
			}
			f.models = append(f.models, m)
		case "RGBA":
			if len(content) < 4*256 {
				return nil, fmt.Errorf("scene: .vox RGBA chunk holds %d bytes, not 1024", len(content))
			}
			// Colour i of the chunk is palette index i+1; the last colour has no index.
			for i := range 255 {
				copy(f.palette[i+1][:], content[i*4:i*4+4])
			}
			havePalette = true
		case "MATL":
			mid := r.int32("MATL")
			d := r.dict("MATL")
			if r.err != nil {
				return nil, r.err
			}
			// As ogt_vox reads it, material 256 is palette index 0, which draws nothing.
			f.matl[mid&0xff] = d
		case "LAYR":
			lid := r.int32("LAYR")
			d := r.dict("LAYR")
			if r.err != nil {
				return nil, r.err
			}
			f.layers[lid] = d
		case "nTRN", "nGRP", "nSHP":
			n, err := decodeVoxNode(id, r)
			if err != nil {
				return nil, err
			}
			if _, dup := f.nodes[n.id]; dup {
				return nil, fmt.Errorf("scene: .vox scene node id %d is used twice", n.id)
			}
			f.nodes[n.id] = n
		}
	}
	if size != nil {
		return nil, fmt.Errorf("scene: .vox SIZE chunk of model %d has no XYZI after it", len(f.models))
	}
	if len(f.models) == 0 {
		return nil, errors.New("scene: the .vox file holds no model")
	}
	if !havePalette {
		f.defaultPalette = true
		for i, c := range voxDefaultPalette {
			// The documented values are little-endian RGBA words: red in the low byte.
			f.palette[i] = [4]uint8{uint8(c), uint8(c >> 8), uint8(c >> 16), uint8(c >> 24)}
		}
	}
	return f, nil
}

// voxChunk splits the chunk at the start of b into its id, content and children, and returns what follows it.
func voxChunk(b []byte) (id string, content, children, rest []byte, err error) {
	if len(b) < 12 {
		return "", nil, nil, nil, fmt.Errorf("scene: .vox chunk header needs 12 bytes, %d remain", len(b))
	}
	id = string(b[:4])
	n := uint64(binary.LittleEndian.Uint32(b[4:8]))
	m := uint64(binary.LittleEndian.Uint32(b[8:12]))
	b = b[12:]
	if n+m > uint64(len(b)) {
		return "", nil, nil, nil, fmt.Errorf("scene: .vox chunk %q declares %d content and %d children bytes, %d remain", id, n, m, len(b))
	}
	return id, b[:n], b[n : n+m], b[n+m:], nil
}

func decodeVoxNode(id string, r *voxReader) (*voxNode, error) {
	n := &voxNode{id: r.int32(id)}
	n.attrs = r.dict(id + " attributes")
	switch id {
	case "nTRN":
		n.kind = voxTransform
		n.child = r.int32(id)
		r.int32(id) // reserved, -1
		n.layer = r.int32(id)
		frames := r.count(id+" frame", 4)
		for range frames {
			n.frames = append(n.frames, r.dict(id+" frame"))
		}
		if r.err == nil && frames == 0 {
			return nil, fmt.Errorf("scene: .vox nTRN node %d has no frame", n.id)
		}
	case "nGRP":
		n.kind = voxGroup
		c := r.count(id+" child", 4)
		for range c {
			n.children = append(n.children, r.int32(id))
		}
	case "nSHP":
		n.kind = voxShape
		c := r.count(id+" model", 8)
		for range c {
			n.models = append(n.models, r.int32(id))
			n.modelAttrs = append(n.modelAttrs, r.dict(id+" model attributes"))
		}
		if r.err == nil && c == 0 {
			return nil, fmt.Errorf("scene: .vox nSHP node %d has no model", n.id)
		}
	}
	if r.err != nil {
		return nil, r.err
	}
	return n, nil
}

// voxRotation decodes the packed ROTATION byte of a transform frame's _r into its row-major matrix: bits 0-1 and 2-3 index the non-zero column of the first and second rows, the third row takes the remaining column, and bits 4, 5 and 6 negate the rows.
func VoxRotation(r uint8) ([3][3]int, error) {
	c0, c1 := int(r&3), int(r>>2&3)
	if c0 > 2 || c1 > 2 || c0 == c1 {
		return [3][3]int{}, fmt.Errorf("scene: .vox rotation %d names columns %d and %d, not two distinct columns of 0 to 2", r, c0, c1)
	}
	var m [3][3]int
	for row, col := range [3]int{c0, c1, 3 - c0 - c1} {
		m[row][col] = 1
		if r>>(4+row)&1 != 0 {
			m[row][col] = -1
		}
	}
	return m, nil
}

// voxFrame reads a transform frame's rotation and translation.
func voxFrame(attrs map[string]string) ([3][3]int, [3]int, error) {
	rot := [3][3]int{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	var t [3]int
	if s, ok := attrs["_r"]; ok {
		v, err := strconv.ParseUint(strings.TrimSpace(s), 10, 8)
		if err != nil {
			return rot, t, fmt.Errorf("scene: .vox rotation %q is not a byte", s)
		}
		if rot, err = VoxRotation(uint8(v)); err != nil {
			return rot, t, err
		}
	}
	if s, ok := attrs["_t"]; ok {
		fs := strings.Fields(s)
		if len(fs) != 3 {
			return rot, t, fmt.Errorf("scene: .vox translation %q is not three integers", s)
		}
		for i, f := range fs {
			v, err := strconv.ParseInt(f, 10, 32)
			if err != nil {
				return rot, t, fmt.Errorf("scene: .vox translation %q is not three integers", s)
			}
			t[i] = int(v)
		}
	}
	return rot, t, nil
}

// voxDefaultPalette is the palette of a file without an RGBA chunk, as MagicaVoxel-file-format-vox.txt lists it, indexed by palette index.
var voxDefaultPalette = [256]uint32{
	0x00000000, 0xffffffff, 0xffccffff, 0xff99ffff, 0xff66ffff, 0xff33ffff, 0xff00ffff, 0xffffccff, 0xffccccff, 0xff99ccff, 0xff66ccff, 0xff33ccff, 0xff00ccff, 0xffff99ff, 0xffcc99ff, 0xff9999ff,
	0xff6699ff, 0xff3399ff, 0xff0099ff, 0xffff66ff, 0xffcc66ff, 0xff9966ff, 0xff6666ff, 0xff3366ff, 0xff0066ff, 0xffff33ff, 0xffcc33ff, 0xff9933ff, 0xff6633ff, 0xff3333ff, 0xff0033ff, 0xffff00ff,
	0xffcc00ff, 0xff9900ff, 0xff6600ff, 0xff3300ff, 0xff0000ff, 0xffffffcc, 0xffccffcc, 0xff99ffcc, 0xff66ffcc, 0xff33ffcc, 0xff00ffcc, 0xffffcccc, 0xffcccccc, 0xff99cccc, 0xff66cccc, 0xff33cccc,
	0xff00cccc, 0xffff99cc, 0xffcc99cc, 0xff9999cc, 0xff6699cc, 0xff3399cc, 0xff0099cc, 0xffff66cc, 0xffcc66cc, 0xff9966cc, 0xff6666cc, 0xff3366cc, 0xff0066cc, 0xffff33cc, 0xffcc33cc, 0xff9933cc,
	0xff6633cc, 0xff3333cc, 0xff0033cc, 0xffff00cc, 0xffcc00cc, 0xff9900cc, 0xff6600cc, 0xff3300cc, 0xff0000cc, 0xffffff99, 0xffccff99, 0xff99ff99, 0xff66ff99, 0xff33ff99, 0xff00ff99, 0xffffcc99,
	0xffcccc99, 0xff99cc99, 0xff66cc99, 0xff33cc99, 0xff00cc99, 0xffff9999, 0xffcc9999, 0xff999999, 0xff669999, 0xff339999, 0xff009999, 0xffff6699, 0xffcc6699, 0xff996699, 0xff666699, 0xff336699,
	0xff006699, 0xffff3399, 0xffcc3399, 0xff993399, 0xff663399, 0xff333399, 0xff003399, 0xffff0099, 0xffcc0099, 0xff990099, 0xff660099, 0xff330099, 0xff000099, 0xffffff66, 0xffccff66, 0xff99ff66,
	0xff66ff66, 0xff33ff66, 0xff00ff66, 0xffffcc66, 0xffcccc66, 0xff99cc66, 0xff66cc66, 0xff33cc66, 0xff00cc66, 0xffff9966, 0xffcc9966, 0xff999966, 0xff669966, 0xff339966, 0xff009966, 0xffff6666,
	0xffcc6666, 0xff996666, 0xff666666, 0xff336666, 0xff006666, 0xffff3366, 0xffcc3366, 0xff993366, 0xff663366, 0xff333366, 0xff003366, 0xffff0066, 0xffcc0066, 0xff990066, 0xff660066, 0xff330066,
	0xff000066, 0xffffff33, 0xffccff33, 0xff99ff33, 0xff66ff33, 0xff33ff33, 0xff00ff33, 0xffffcc33, 0xffcccc33, 0xff99cc33, 0xff66cc33, 0xff33cc33, 0xff00cc33, 0xffff9933, 0xffcc9933, 0xff999933,
	0xff669933, 0xff339933, 0xff009933, 0xffff6633, 0xffcc6633, 0xff996633, 0xff666633, 0xff336633, 0xff006633, 0xffff3333, 0xffcc3333, 0xff993333, 0xff663333, 0xff333333, 0xff003333, 0xffff0033,
	0xffcc0033, 0xff990033, 0xff660033, 0xff330033, 0xff000033, 0xffffff00, 0xffccff00, 0xff99ff00, 0xff66ff00, 0xff33ff00, 0xff00ff00, 0xffffcc00, 0xffcccc00, 0xff99cc00, 0xff66cc00, 0xff33cc00,
	0xff00cc00, 0xffff9900, 0xffcc9900, 0xff999900, 0xff669900, 0xff339900, 0xff009900, 0xffff6600, 0xffcc6600, 0xff996600, 0xff666600, 0xff336600, 0xff006600, 0xffff3300, 0xffcc3300, 0xff993300,
	0xff663300, 0xff333300, 0xff003300, 0xffff0000, 0xffcc0000, 0xff990000, 0xff660000, 0xff330000, 0xff0000ee, 0xff0000dd, 0xff0000bb, 0xff0000aa, 0xff000088, 0xff000077, 0xff000055, 0xff000044,
	0xff000022, 0xff000011, 0xff00ee00, 0xff00dd00, 0xff00bb00, 0xff00aa00, 0xff008800, 0xff007700, 0xff005500, 0xff004400, 0xff002200, 0xff001100, 0xffee0000, 0xffdd0000, 0xffbb0000, 0xffaa0000,
	0xff880000, 0xff770000, 0xff550000, 0xff440000, 0xff220000, 0xff110000, 0xffeeeeee, 0xffdddddd, 0xffbbbbbb, 0xffaaaaaa, 0xff888888, 0xff777777, 0xff555555, 0xff444444, 0xff222222, 0xff111111,
}
