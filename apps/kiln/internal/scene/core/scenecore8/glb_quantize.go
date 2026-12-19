package scenecore8

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
)

// QuantizeGLB stores the vertex attributes of glb as KHR_mesh_quantization integers, as gltfpack does and as Blender's exporter has no option for: positions as normalized int16 over each mesh's bounding cube, with the dequantizing offset and uniform scale folded into the transform of the nodes drawing the mesh, normals and tangents as normalized int8, and texture coordinates and colours as normalized uint16 (int16 for coordinates in [-1, 1]). Morph target deltas, which KHR_mesh_quantization allows only as normalized integers decoding to [-1, 1] with no scale, are stored as normalized int16 positions and int8 normals and tangents when every component fits that range. The old float data is dropped from the binary chunk.
//
// Positions stay float where a node transform cannot carry the dequantization: skinned meshes, whose node transform glTF ignores, meshes with morph targets, whose deltas would need the same scale, and meshes drawn by a node that has children, is animated, is a joint, or holds a camera or extension. Texture coordinates and morph target deltas outside [-1, 1] stay float too. Joints and weights are left as they are. When nothing is rewritten glb is returned unchanged; KHR_mesh_quantization is added to extensionsUsed and extensionsRequired only when a written type needs it.
func QuantizeGLB(glb []byte) ([]byte, scenecore2.QuantizeReport, error) {
	rep := scenecore2.QuantizeReport{BytesBefore: len(glb), BytesAfter: len(glb)}
	q, err := qzOpen(glb)
	if err != nil {
		return nil, rep, err
	}
	if q == nil {
		return glb, rep, nil
	}
	q.CollectUses()
	q.QuantizeAttributes(&rep)
	q.QuantizeMorphDeltas(&rep)
	q.QuantizePositions(&rep)
	if len(q.NewData) == 0 {
		return glb, rep, nil
	}
	if q.NeedExt {
		for _, key := range []string{"extensionsUsed", "extensionsRequired"} {
			list := scenecore4.QzStrings(q.Doc[key])
			if !slices.Contains(list, scenecore2.ExtMeshQuantization) {
				list = append(list, scenecore2.ExtMeshQuantization)
			}
			q.Doc[key] = list
		}
	}
	out, err := q.Pack()
	if err != nil {
		return nil, rep, err
	}
	rep.BytesAfter = len(out)
	return out, rep, nil
}

// qzOpen parses glb for quantizing, or returns a nil quantizer when the model has no binary data.
func qzOpen(glb []byte) (*scenecore7.Quantizer, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("quantize glb: not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("quantize glb: truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, errors.New("quantize glb: malformed BIN chunk")
		}
		bin = rest[8 : 8+bLen]
	}
	dec := json.NewDecoder(bytes.NewReader(glb[20 : 20+jLen]))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("quantize glb: %w", err)
	}
	for _, e := range scenecore4.QzStrings(doc["extensionsUsed"]) {
		if e == "KHR_draco_mesh_compression" || e == "EXT_meshopt_compression" || e == "KHR_meshopt_compression" {
			return nil, fmt.Errorf("quantize glb: the model already uses %s", e)
		}
	}
	buffers := scenecore4.QzObjects(doc["buffers"])
	if len(buffers) == 0 {
		return nil, nil
	}
	if len(buffers) != 1 || buffers[0]["uri"] != nil {
		return nil, errors.New("quantize glb: needs one buffer, the binary chunk")
	}
	return &scenecore7.Quantizer{
		Doc:       doc,
		Bin:       bin,
		Buffer:    buffers[0],
		Nodes:     scenecore4.QzObjects(doc["nodes"]),
		Meshes:    scenecore4.QzObjects(doc["meshes"]),
		Accessors: scenecore4.QzObjects(doc["accessors"]),
		Views:     scenecore4.QzObjects(doc["bufferViews"]),
		NewData:   map[int][]byte{},
	}, nil
}
