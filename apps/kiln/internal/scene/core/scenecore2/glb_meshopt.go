package scenecore2

import (
	"encoding/binary"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/meshopt"
)

// The two names of the meshopt buffer view compression extension: EXT_meshopt_compression, which most readers support, and its ratified successor KHR_meshopt_compression, which adds version 1 of the attribute codec and the COLOR filter.
const (
	ExtMeshoptEXT = "EXT_meshopt_compression"
	ExtMeshoptKHR = "KHR_meshopt_compression"
)

// MeshoptReport summarizes MeshoptCompressGLB. The counts are buffer views.
type MeshoptReport struct {
	Extension string `json:"extension"`
	// Attributes, Triangles and Indices count the views compressed in each mode.
	Attributes int `json:"attributes"`
	Triangles  int `json:"triangles"`
	Indices    int `json:"indices"`
	// Octahedral, Quaternion and Color count the views a lossy filter re-encoded: quantized normals and tangents, quantized rotation keys and, with KHR_meshopt_compression, quantized RGBA colours.
	Octahedral int `json:"octahedral,omitempty"`
	Quaternion int `json:"quaternion,omitempty"`
	Color      int `json:"color,omitempty"`
	// Stored counts the views left uncompressed: images, sparse data, 8-bit indices and data the codecs cannot shrink.
	Stored      int `json:"stored"`
	BytesBefore int `json:"bytesBefore"`
	BytesAfter  int `json:"bytesAfter"`
}

// moPlan is how one buffer view is compressed: its mode, element stride and filter.
type MoPlan struct {
	Mode, Filter string `json:"-" yaml:"-" xml:"-"`
	Stride       int
	// filterIn converts the view's data to the floats the filter encoder takes; bits is the filter's precision.
	FilterIn func(data []byte) []float32 `json:"-" yaml:"-" xml:"-"`
	Bits     int
}

// encode returns the compressed stream of data, the view's bytes, filtered first when the plan has a filter.
func (p MoPlan) Encode(data []byte, version int) []byte {
	switch p.Mode {
	case "TRIANGLES", "INDICES":
		idx := make([]uint32, len(data)/p.Stride)
		for i := range idx {
			if p.Stride == 2 {
				idx[i] = uint32(binary.LittleEndian.Uint16(data[2*i:]))
			} else {
				idx[i] = binary.LittleEndian.Uint32(data[4*i:])
			}
		}
		if p.Mode == "TRIANGLES" {
			return meshopt.EncodeIndexBuffer(idx)
		}
		return meshopt.EncodeIndexSequence(idx)
	}
	count := len(data) / p.Stride
	if p.Filter != "" {
		in := p.FilterIn(data)
		filtered := make([]byte, len(data))
		switch p.Filter {
		case "OCTAHEDRAL":
			meshopt.EncodeFilterOct(filtered, count, p.Stride, p.Bits, in)
		case "QUATERNION":
			meshopt.EncodeFilterQuat(filtered, count, p.Stride, p.Bits, in)
		case "COLOR":
			meshopt.EncodeFilterColor(filtered, count, p.Stride, p.Bits, in)
		}
		data = filtered
	}
	return meshopt.EncodeVertexBuffer(data, count, p.Stride, version)
}

// moSnorm reads 4 signed normalized components of each of count elements, bytes for stride 4 and 16-bit integers for stride 8, as floats; a padding fourth component reads as written.
func MoSnorm(data []byte, count, stride int) []float32 {
	out := make([]float32, 4*count)
	for i := range out {
		e := data[i/4*stride:]
		if stride == 4 {
			out[i] = float32(int8(e[i%4])) / 127
		} else {
			out[i] = float32(int16(binary.LittleEndian.Uint16(e[2*(i%4):]))) / 32767
		}
	}
	return out
}

// moUnorm reads 4 unsigned normalized components of each of count elements as floats.
func MoUnorm(data []byte, count, stride int) []float32 {
	out := make([]float32, 4*count)
	for i := range out {
		e := data[i/4*stride:]
		if stride == 4 {
			out[i] = float32(e[i%4]) / 255
		} else {
			out[i] = float32(binary.LittleEndian.Uint16(e[2*(i%4):])) / 65535
		}
	}
	return out
}
