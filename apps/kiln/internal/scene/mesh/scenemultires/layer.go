package scenemultires

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
)

// FileFormat names a multires layer file in its format key, and FileVersion is the layer file version this package writes and reads.
const (
	FileFormat  = "kiln-multires"
	FileVersion = 1
)

// FileFrame names the frame every displacement is stored in: each welded vertex's unit normal, its tangent along the first edge leaving it in triangle order, made orthogonal to the normal, and their cross product, so a layer follows the cage when it is posed or edited without changing its topology.
const FileFrame = "edge-tangent"

// Layer is a multiresolution displacement layer over a subdivision cage: for every level, the offset of each welded vertex of that level from the Loop subdivision of the level below, in the vertex's frame. Level 0 is the cage itself.
type Layer struct {
	// Levels is the number of subdivision levels the layer holds.
	Levels int
	// Parts are the cage's visible parts, in the order cage parts are visited.
	Parts []PartLayer
}

// PartLayer is the displacement of one cage part.
type PartLayer struct {
	// Object is the scene object that drew the part when the layer was captured, and Part its index among the drawable's parts; they name the part in messages.
	Object string
	Part   int
	// Vertices, Triangles and Topology identify the cage part the layer was captured over; Topology is a hash of its vertex count and triangle indices, so a layer applies to a posed or edited cage of the same topology and to no other.
	Vertices  int
	Triangles int
	Topology  string
	// Displacements holds, for level l+1, three values per welded vertex of that level: the offset along its tangent, bitangent and normal, in the part's own space.
	Displacements [][]float32
}

type layerFile struct {
	Format  string     `json:"format"`
	Version int        `json:"version"`
	Frame   string     `json:"frame"`
	Levels  int        `json:"levels"`
	Parts   []partFile `json:"parts"`
}

type partFile struct {
	Object    string      `json:"object"`
	Part      int         `json:"part"`
	Vertices  int         `json:"vertices"`
	Triangles int         `json:"triangles"`
	Topology  string      `json:"topology"`
	Levels    []levelFile `json:"levels"`
}

type levelFile struct {
	Vertices int `json:"vertices"`
	// Displacement is the level's float32 values, little-endian, in base64.
	Displacement string `json:"displacement"`
}

// Encode writes l to w as an indented JSON layer file whose displacements are base64 little-endian float32 values, so the bytes depend only on l.
func Encode(w io.Writer, l *Layer) error {
	if l == nil {
		return errors.New("multires: nil layer")
	}
	f := layerFile{Format: FileFormat, Version: FileVersion, Frame: FileFrame, Levels: l.Levels, Parts: make([]partFile, len(l.Parts))}
	for i, p := range l.Parts {
		if len(p.Displacements) != l.Levels {
			return fmt.Errorf("multires: part %d holds %d levels, want %d", i, len(p.Displacements), l.Levels)
		}
		pf := partFile{Object: p.Object, Part: p.Part, Vertices: p.Vertices, Triangles: p.Triangles, Topology: p.Topology, Levels: make([]levelFile, l.Levels)}
		for lv, d := range p.Displacements {
			if len(d)%3 != 0 {
				return fmt.Errorf("multires: part %d level %d holds %d values, not a whole number of vectors", i, lv+1, len(d))
			}
			buf := make([]byte, 4*len(d))
			for k, v := range d {
				binary.LittleEndian.PutUint32(buf[4*k:], math.Float32bits(v))
			}
			pf.Levels[lv] = levelFile{Vertices: len(d) / 3, Displacement: base64.StdEncoding.EncodeToString(buf)}
		}
		f.Parts[i] = pf
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = w.Write(data)
	return err
}

// Decode reads a layer file Encode wrote, refusing unknown keys, another format or version, and displacements that are not finite or do not match their vertex counts.
func Decode(r io.Reader) (*Layer, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var f layerFile
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("multires: layer file: %w", err)
	}
	if f.Format != FileFormat {
		return nil, fmt.Errorf("multires: layer file format %q, want %q", f.Format, FileFormat)
	}
	if f.Version != FileVersion {
		return nil, fmt.Errorf("multires: layer file version %d, want %d", f.Version, FileVersion)
	}
	if f.Frame != FileFrame {
		return nil, fmt.Errorf("multires: layer file frame %q, want %q", f.Frame, FileFrame)
	}
	if f.Levels < 1 || f.Levels > MaxLevels {
		return nil, fmt.Errorf("multires: layer file holds %d levels, want 1 to %d", f.Levels, MaxLevels)
	}
	if len(f.Parts) == 0 {
		return nil, errors.New("multires: layer file holds no parts")
	}
	l := &Layer{Levels: f.Levels, Parts: make([]PartLayer, len(f.Parts))}
	for i, pf := range f.Parts {
		if len(pf.Levels) != f.Levels {
			return nil, fmt.Errorf("multires: layer file part %d holds %d levels, want %d", i, len(pf.Levels), f.Levels)
		}
		p := PartLayer{Object: pf.Object, Part: pf.Part, Vertices: pf.Vertices, Triangles: pf.Triangles, Topology: pf.Topology, Displacements: make([][]float32, f.Levels)}
		for lv, lf := range pf.Levels {
			buf, err := base64.StdEncoding.DecodeString(lf.Displacement)
			if err != nil {
				return nil, fmt.Errorf("multires: layer file part %d level %d: %w", i, lv+1, err)
			}
			if lf.Vertices < 0 || len(buf)%12 != 0 || len(buf)/12 != lf.Vertices {
				return nil, fmt.Errorf("multires: layer file part %d level %d holds %d bytes for %d vertices", i, lv+1, len(buf), lf.Vertices)
			}
			d := make([]float32, 3*lf.Vertices)
			for k := range d {
				v := math.Float32frombits(binary.LittleEndian.Uint32(buf[4*k:]))
				if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
					return nil, fmt.Errorf("multires: layer file part %d level %d holds a value that is not finite", i, lv+1)
				}
				d[k] = v
			}
			p.Displacements[lv] = d
		}
		l.Parts[i] = p
	}
	return l, nil
}
