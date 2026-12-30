package polymesh

import (
	"bytes"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/ply"
)

// Faces are the polygons of a model file before anything triangulates them: face f's corners stand at Positions[Corners[Offsets[f]:Offsets[f+1]]].
type Faces struct {
	Positions        [][3]float32
	Offsets, Corners []int32
}

// ReadFaces reads the polygons of an .obj or .ply file. ok is false for any other file and for one it cannot read, which the model's importer reports.
func ReadFaces(name string, data []byte) (f Faces, ok bool) {
	f.Offsets = []int32{0}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".ply":
		ok = f.readPLY(data)
	case ".obj":
		ok = f.readOBJ(data)
	}
	for _, v := range f.Corners {
		if v < 0 || int(v) >= len(f.Positions) {
			return Faces{}, false
		}
	}
	return f, ok && len(f.Offsets) > 1
}

func (f *Faces) readPLY(data []byte) bool {
	var at [3]int
	list := -1
	_, err := ply.Read(bytes.NewReader(data), func(e *ply.Element, i int, row *ply.Row) error {
		switch e.Name {
		case "vertex":
			if i == 0 {
				at = [3]int{e.Prop("x"), e.Prop("y"), e.Prop("z")}
			}
			var p [3]float32
			for k, j := range at {
				if j < 0 {
					return errNoFaces
				}
				p[k] = float32(row.Values[j])
			}
			f.Positions = append(f.Positions, p)
		case "face":
			if i == 0 {
				if list = e.Prop("vertex_indices"); list < 0 {
					list = e.Prop("vertex_index")
				}
			}
			if list < 0 || !e.Props[list].List() {
				return errNoFaces
			}
			for _, v := range row.Lists[list] {
				if v < 0 || v > math.MaxInt32 {
					return errNoFaces
				}
				f.Corners = append(f.Corners, int32(v))
			}
			f.Offsets = append(f.Offsets, int32(len(f.Corners)))
		}
		return nil
	})
	return err == nil
}

var errNoFaces = strconv.ErrSyntax

func (f *Faces) readOBJ(data []byte) bool {
	for len(data) > 0 {
		line, rest, _ := bytes.Cut(data, []byte("\n"))
		data = rest
		line = bytes.TrimSpace(line)
		if len(line) > 0 && line[len(line)-1] == '\\' {
			return false
		}
		switch {
		case bytes.HasPrefix(line, []byte("v ")) || bytes.HasPrefix(line, []byte("v\t")):
			w := bytes.Fields(line[1:])
			if len(w) < 3 {
				return false
			}
			var p [3]float32
			for k := range p {
				x, err := strconv.ParseFloat(string(w[k]), 64)
				if err != nil {
					return false
				}
				p[k] = float32(x)
			}
			f.Positions = append(f.Positions, p)
		case bytes.HasPrefix(line, []byte("f ")) || bytes.HasPrefix(line, []byte("f\t")):
			for _, w := range bytes.Fields(line[1:]) {
				w, _, _ = bytes.Cut(w, []byte("/"))
				v, err := strconv.Atoi(string(w))
				if err != nil || v == 0 || v < -len(f.Positions) {
					return false
				}
				if v < 0 {
					v += len(f.Positions) + 1
				}
				f.Corners = append(f.Corners, int32(v-1))
			}
			f.Offsets = append(f.Offsets, int32(len(f.Corners)))
		}
	}
	return true
}
