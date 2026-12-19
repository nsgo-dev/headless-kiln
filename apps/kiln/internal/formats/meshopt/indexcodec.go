package meshopt

const (
	indexHeader    = 0xe0
	sequenceHeader = 0xd0
	// indexVersion is version 1 of the triangle and index sequence codecs, which both extensions read.
	indexVersion = 1
)

// codeAuxTable is meshoptimizer's static table of the most frequent pairs of vertex FIFO codes, trained on a mesh set; the last two entries are never used for encoding.
var codeAuxTable = [16]byte{0x00, 0x76, 0x87, 0x56, 0x67, 0x78, 0xa9, 0x86, 0x65, 0x89, 0x68, 0x98, 0x01, 0x69, 0, 0}

func appendVByte(out []byte, v uint32) []byte {
	for {
		b := byte(v & 127)
		if v > 127 {
			b |= 128
		}
		out = append(out, b)
		v >>= 7
		if v == 0 {
			return out
		}
	}
}

func appendIndexDelta(out []byte, index, last uint32) []byte {
	d := index - last
	return appendVByte(out, d<<1^uint32(int32(d)>>31))
}

// EncodeIndexBuffer encodes a triangle list with the triangle codec. The decoded list holds the same triangles in the same order, each possibly rotated with its winding kept. It panics when len(indices) is not a multiple of 3.
func EncodeIndexBuffer(indices []uint32) []byte {
	if len(indices)%3 != 0 {
		panic("meshopt: triangle list length is not a multiple of 3")
	}
	var edges [16][2]uint32
	var verts [16]uint32
	for i := range edges {
		edges[i] = [2]uint32{^uint32(0), ^uint32(0)}
		verts[i] = ^uint32(0)
	}
	edgeOff, vertOff := 0, 0
	pushEdge := func(a, b uint32) {
		edges[edgeOff] = [2]uint32{a, b}
		edgeOff = (edgeOff + 1) & 15
	}
	pushVert := func(v uint32) {
		verts[vertOff] = v
		vertOff = (vertOff + 1) & 15
	}
	findEdge := func(a, b, c uint32) int {
		for i := 0; i < 16; i++ {
			e := edges[(edgeOff-1-i)&15]
			switch e {
			case [2]uint32{a, b}:
				return i << 2
			case [2]uint32{b, c}:
				return i<<2 | 1
			case [2]uint32{c, a}:
				return i<<2 | 2
			}
		}
		return -1
	}
	findVert := func(v uint32) int {
		for i := 0; i < 16; i++ {
			if verts[(vertOff-1-i)&15] == v {
				return i
			}
		}
		return -1
	}

	tris := len(indices) / 3
	data := make([]byte, 1+tris, 1+tris+tris+16)
	data[0] = indexHeader | indexVersion
	var next, last uint32
	const fecmax = 13 // version 1
	rotations := [5]int{0, 1, 2, 0, 1}

	for t := 0; t < tris; t++ {
		tri := indices[3*t : 3*t+3]
		if fer := findEdge(tri[0], tri[1], tri[2]); fer >= 0 && fer>>2 < 15 {
			// The edge match rotates the triangle so that a and b are the edge found.
			order := rotations[fer&3:]
			a, b, c := tri[order[0]], tri[order[1]], tri[order[2]]
			fe := fer >> 2
			fc := findVert(c)
			fec := 15
			switch {
			case fc >= 1 && fc < fecmax:
				fec = fc
			case c == next:
				fec = 0
				next++
			}
			if fec == 15 {
				// last-1 and last+1 cover strip-like sequences.
				if c+1 == last {
					fec, last = 13, c
				}
				if c == last+1 {
					fec, last = 14, c
				}
			}
			data[1+t] = byte(fe<<4 | fec)
			if fec == 15 {
				data = appendIndexDelta(data, c, last)
				last = c
			}
			if fec == 0 || fec >= fecmax {
				pushVert(c)
			}
			pushEdge(c, b)
			pushEdge(a, c)
			continue
		}

		rotation := 0
		if tri[1] == next {
			rotation = 1
		} else if tri[2] == next {
			rotation = 2
		}
		order := rotations[rotation:]
		a, b, c := tri[order[0]], tri[order[1]], tri[order[2]]
		reset := false
		if a == 0 && b == 1 && c == 2 && next > 0 {
			reset = true
			next = 0
			// A reset forgets the FIFO so that later triangles cannot refer to vertices from before it.
			for i := range verts {
				verts[i] = ^uint32(0)
			}
		}
		fb, fc := findVert(b), findVert(c)
		fea := 15
		if a == next {
			fea = 0
			next++
		}
		feb := 15
		switch {
		case fb >= 0 && fb < 14:
			feb = fb + 1
		case b == next:
			feb = 0
			next++
		}
		fec := 15
		switch {
		case fc >= 0 && fc < 14:
			fec = fc + 1
		case c == next:
			fec = 0
			next++
		}
		aux := byte(feb<<4 | fec)
		auxIndex := -1
		for i, v := range codeAuxTable {
			if v == aux {
				auxIndex = i
				break
			}
		}
		if fea == 0 && auxIndex >= 0 && auxIndex < 14 && !reset {
			data[1+t] = byte(15<<4 | auxIndex)
		} else {
			data[1+t] = byte(15<<4 | 14 | fea)
			data = append(data, aux)
		}
		if fea == 15 {
			data = appendIndexDelta(data, a, last)
			last = a
		}
		if feb == 15 {
			data = appendIndexDelta(data, b, last)
			last = b
		}
		if fec == 15 {
			data = appendIndexDelta(data, c, last)
			last = c
		}
		if fea == 0 || fea == 15 {
			pushVert(a)
		}
		if feb == 0 || feb == 15 {
			pushVert(b)
		}
		if fec == 0 || fec == 15 {
			pushVert(c)
		}
		pushEdge(b, a)
		pushEdge(c, b)
		pushEdge(a, c)
	}
	// The table ends the stream: the decoder reads it for the table codes and as padding.
	return append(data, codeAuxTable[:]...)
}

// EncodeIndexSequence encodes any index list, such as lines, points or strips, with the index sequence codec, which keeps it exactly.
func EncodeIndexSequence(indices []uint32) []byte {
	out := make([]byte, 1, 1+len(indices)+4)
	out[0] = sequenceHeader | indexVersion
	var last [2]uint32
	current := 0
	for _, index := range indices {
		// Switch baselines when the delta grows too large to fit one byte with its sign and baseline bits.
		cd := int32(index - last[current])
		if cd < 0 {
			cd = -cd
		}
		if cd >= 30 {
			current ^= 1
		}
		d := index - last[current]
		v := d<<1 ^ uint32(int32(d)>>31)
		out = appendVByte(out, v<<1|uint32(current))
		last[current] = index
	}
	return append(out, 0, 0, 0, 0)
}
