package autorig

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/gob"
	"encoding/hex"
	"fmt"
	"math"
)

// Store keeps what Fit found between runs. Load returns what Save kept under key, nil for nothing.
type Store interface {
	Load(key string) []byte
	Save(key string, data []byte)
}

// bound is a figure fitted and weighted, before its fingers and the pieces the caller binds: what Fit keeps in a Store.
type bound struct {
	Result Result
	// Pinned is the hand that holds each vertex, or -1; nil where they hold nothing.
	Pinned []int
	// Cuffs marks with a bit for each of wrists the vertices of what goes round it, nil for none.
	Cuffs []uint8
	// Solids says the result lists the mesh's pieces, Names and Bones what the fit wrote in each.
	Solids bool
	Names  []string
	Bones  [][]int
	// Carry says loose vertices follow the pieces they lie by once those are bound.
	Carry bool

	pm *pieceMesh
}

var wrists = [2]string{"LeftHand", "RightHand"}

// cuff notes which of the vertices a hand has any weight on round says lie round its wrist.
func (b *bound) cuff(round func(v, hand int) bool) {
	for hand, bn := range b.Result.Bones {
		for s, name := range wrists {
			if bn.Name != name {
				continue
			}
			for v, in := range b.Result.Influences {
				for k := range 4 {
					if int(in.Joints[k]) == hand && in.Weights[k] > 0 && round(v, hand) {
						if b.Cuffs == nil {
							b.Cuffs = make([]uint8, len(b.Result.Influences))
						}
						b.Cuffs[v] |= 1 << s
					}
				}
			}
		}
	}
}

// finish adds the fingers, if o asks for them, pins what the hands hold and binds the pieces o names.
func (b *bound) finish(m Mesh, o Options) (*Result, error) {
	out := &b.Result
	if o.Fingers {
		var ws []Warning
		bones := out.Bones
		out.Bones, ws = fitFingers(m, bones, b.Pinned, out.Influences, func(v, hand int) bool {
			bit := uint8(1)
			if bones[hand].Name == wrists[1] {
				bit = 2
			}
			return b.Cuffs != nil && b.Cuffs[v]&bit != 0
		})
		out.Warnings = append(out.Warnings, ws...)
	}
	out.Props = pin(m, b.Pinned, out.Influences)
	index := map[string]int{}
	for i, bn := range out.Bones {
		index[bn.Name] = i
	}
	if err := bindPieces(b.pm, o.Bind, index, out.Influences); err != nil {
		return nil, err
	}
	if b.Carry {
		b.pm.carryLoose(out.Influences)
	}
	if b.Solids || len(o.Bind) > 0 {
		out.Pieces = b.pm.pieces
	}
	return out, nil
}

// data encodes b for loadBound.
func (b *bound) data() []byte {
	b.Names, b.Bones = make([]string, len(b.pm.pieces)), make([][]int, len(b.pm.pieces))
	for i, p := range b.pm.pieces {
		b.Names[i], b.Bones[i] = p.Name, p.Bones
	}
	var out bytes.Buffer
	if gob.NewEncoder(&out).Encode(b) != nil {
		return nil
	}
	return out.Bytes()
}

// loadBound decodes what data made of m, nil for anything else.
func loadBound(data []byte, m Mesh) *bound {
	if len(data) == 0 {
		return nil
	}
	var b bound
	if gob.NewDecoder(bytes.NewReader(data)).Decode(&b) != nil || len(b.Result.Influences) != len(m.Positions) {
		return nil
	}
	b.pm = splitPieces(m)
	if len(b.pm.pieces) != len(b.Names) || len(b.Bones) != len(b.Names) {
		return nil
	}
	for i := range b.pm.pieces {
		b.pm.pieces[i].Name = b.Names[i]
		if len(b.Bones[i]) > 0 {
			b.pm.pieces[i].Bones = b.Bones[i]
		}
	}
	return &b
}

// fitKey names all that bindMesh reads: the mesh, the template and the options but for those finish follows.
func fitKey(template string, m Mesh, o Options) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s %q %d %d %d\n", template, o.Rigid, o.Resolution, o.Segments, len(o.Names))
	for _, n := range o.Names {
		fmt.Fprintf(h, "%q %d %d ", n.Name, n.From, n.To)
		if n.Box != nil {
			fmt.Fprint(h, *n.Box)
		}
	}
	fmt.Fprintln(h, o.Landmarks, o.Chains, o.AutoSkirt, o.CompactSkirt, o.CompactHair, o.Skin, len(m.Positions), len(m.Triangles))
	var b [24]byte
	for _, p := range m.Positions {
		for a := range 3 {
			binary.LittleEndian.PutUint64(b[8*a:], math.Float64bits(p[a]))
		}
		h.Write(b[:])
	}
	for _, t := range m.Triangles {
		for a := range 3 {
			binary.LittleEndian.PutUint32(b[4*a:], uint32(t[a]))
		}
		h.Write(b[:12])
	}
	return hex.EncodeToString(h.Sum(nil))
}
