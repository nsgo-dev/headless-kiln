package gltfvalidate

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"sort"
	"strings"
	"testing"
)

// codeCase is a fixture that breaks the base asset in one way: the report must hold code, and nothing but code and the codes in also, which the same break cannot help triggering.
type codeCase struct {
	code  string
	also  []string
	build func(t *testing.T) []byte
	opts  Options
}

// mutate builds a case from the base asset changed by fn, serialized as a GLB.
func mutate(fn func(f *fixture)) func(t *testing.T) []byte {
	return func(t *testing.T) []byte {
		f := base()
		fn(f)
		return f.glb(t)
	}
}

// mutateGLTF is mutate serialized as a .gltf with a data URI buffer; fn may replace buffers[0] after it is set.
func mutateGLTF(fn func(f *fixture)) func(t *testing.T) []byte {
	return func(t *testing.T) []byte {
		f := base()
		f.gltf(t)
		fn(f)
		return f.json(t)
	}
}

func raw(b func() []byte) func(t *testing.T) []byte {
	return func(*testing.T) []byte { return b() }
}

func setF32(f *fixture, view, index int, v float32) {
	off := f.at("bufferViews", view)["byteOffset"].(int) + 4*index
	copy(f.bin[off:], f32s(v))
}

func orphanAccessor(f *fixture, data []byte, extra M) {
	v := f.view(data, 0, 0)
	a := M{"bufferView": v, "componentType": ctFloat, "type": "SCALAR", "count": 1}
	for k, x := range extra {
		a[k] = x
	}
	f.push("accessors", a)
}

var unused = []string{"UNUSED_OBJECT"}

func codeCases() []codeCase {
	return []codeCase{
		{code: "IO_ERROR", build: mutateGLTF(func(f *fixture) { f.at("buffers", 0)["uri"] = "missing.bin" }), opts: Options{ReadURI: func(string) ([]byte, error) { return nil, errors.New("no such file") }}},
		{code: "ARRAY_LENGTH_NOT_IN_LIST", build: mutate(func(f *fixture) { f.at("nodes", 0)["translation"] = A{1, 2} })},
		{code: "ARRAY_TYPE_MISMATCH", build: mutate(func(f *fixture) { f.at("nodes", 0)["translation"] = A{1, "a", 3} })},
		{code: "DUPLICATE_ELEMENTS", build: mutate(func(f *fixture) { f.at("scenes", 0)["nodes"] = A{0, 0} })},
		{code: "EMPTY_ENTITY", build: mutate(func(f *fixture) { f.doc["cameras"] = A{} })},
		{code: "INVALID_INDEX", build: mutate(func(f *fixture) { f.at("nodes", 0)["camera"] = 1.5 })},
		{code: "INVALID_JSON", build: raw(func() []byte { return assembleGLB(glbChunk{chunkJSON, []byte(`{"a"    `)}) })},
		{code: "INVALID_URI", build: mutateGLTF(func(f *fixture) { f.at("buffers", 0)["uri"] = "data:application/octet-stream;base64,@@@@" })},
		{code: "ONE_OF_MISMATCH", build: mutate(func(f *fixture) {
			f.at("nodes", 0)["camera"] = 0
			f.doc["cameras"] = A{M{"type": "perspective", "perspective": M{"yfov": 1, "znear": 0.1}, "orthographic": M{"xmag": 1, "ymag": 1, "zfar": 10, "znear": 0}}}
		})},
		{code: "PATTERN_MISMATCH", build: mutate(func(f *fixture) { f.doc["asset"] = M{"version": "2"} })},
		{code: "TYPE_MISMATCH", build: mutate(func(f *fixture) { f.at("nodes", 0)["name"] = 5 })},
		{code: "UNDEFINED_PROPERTY", build: mutate(func(f *fixture) { f.doc["asset"] = M{} })},
		{code: "UNEXPECTED_PROPERTY", build: mutate(func(f *fixture) { f.at("nodes", 0)["foo"] = 1 })},
		{code: "UNSATISFIED_DEPENDENCY", also: unused, build: mutate(func(f *fixture) { delete(f.doc, "scenes") })},
		{code: "VALUE_MULTIPLE_OF", build: mutate(func(f *fixture) { f.at("bufferViews", 0)["byteStride"] = 6 })},
		{code: "VALUE_NOT_IN_LIST", build: mutate(func(f *fixture) { f.prim()["mode"] = 7 })},
		{code: "VALUE_NOT_IN_RANGE", build: mutate(func(f *fixture) { f.at("nodes", 0)["rotation"] = A{0, 0, 0, 2} })},

		{code: "ACCESSOR_MATRIX_ALIGNMENT", also: unused, build: mutate(func(f *fixture) {
			orphanAccessor(f, make([]byte, 12), M{"byteOffset": 2, "componentType": ctUnsignedByte, "type": "MAT2"})
		})},
		{code: "ACCESSOR_NORMALIZED_INVALID", also: unused, build: mutate(func(f *fixture) { orphanAccessor(f, make([]byte, 4), M{"normalized": true}) })},
		{code: "ACCESSOR_OFFSET_ALIGNMENT", also: unused, build: mutate(func(f *fixture) { orphanAccessor(f, make([]byte, 8), M{"byteOffset": 2}) })},
		{code: "ACCESSOR_SPARSE_COUNT_OUT_OF_RANGE", build: mutate(func(f *fixture) {
			f.at("accessors", 0)["sparse"] = M{"count": 4, "indices": M{"bufferView": 1, "componentType": ctUnsignedShort}, "values": M{"bufferView": 0}}
		})},
		{code: "ANIMATION_CHANNEL_TARGET_NODE_SKIN", build: mutate(func(f *fixture) { animated(skinned(f), 0, 1) })},
		{code: "ASSET_MIN_VERSION_GREATER_THAN_VERSION", build: mutate(func(f *fixture) { f.doc["asset"] = M{"version": "2.0", "minVersion": "2.1"} })},
		{code: "BUFFER_DATA_URI_MIME_TYPE_INVALID", build: mutateGLTF(func(f *fixture) {
			b := f.at("buffers", 0)
			b["uri"] = strings.Replace(b["uri"].(string), "application/octet-stream", "text/plain", 1)
		})},
		{code: "BUFFER_VIEW_INVALID_BYTE_STRIDE", also: unused, build: mutate(func(f *fixture) { f.view(make([]byte, 8), targetElementArrayBuffer, 4) })},
		{code: "BUFFER_VIEW_TOO_BIG_BYTE_STRIDE", also: unused, build: mutate(func(f *fixture) { f.view(make([]byte, 4), 0, 8) })},
		{code: "CAMERA_XMAG_YMAG_NEGATIVE", build: mutate(func(f *fixture) {
			f.at("nodes", 0)["camera"] = 0
			f.doc["cameras"] = A{M{"type": "orthographic", "orthographic": M{"xmag": -1, "ymag": 1, "zfar": 10, "znear": 0}}}
		})},
		{code: "CAMERA_XMAG_YMAG_ZERO", build: mutate(func(f *fixture) {
			f.at("nodes", 0)["camera"] = 0
			f.doc["cameras"] = A{M{"type": "orthographic", "orthographic": M{"xmag": 0, "ymag": 1, "zfar": 10, "znear": 0}}}
		})},
		{code: "CAMERA_YFOV_GEQUAL_PI", build: mutate(func(f *fixture) {
			f.at("nodes", 0)["camera"] = 0
			f.doc["cameras"] = A{M{"type": "perspective", "perspective": M{"yfov": 4, "znear": 0.1}}}
		})},
		{code: "CAMERA_ZFAR_LEQUAL_ZNEAR", build: mutate(func(f *fixture) {
			f.at("nodes", 0)["camera"] = 0
			f.doc["cameras"] = A{M{"type": "perspective", "perspective": M{"yfov": 1, "znear": 1, "zfar": 0.5}}}
		})},
		{code: "EXTRA_PROPERTY", build: mutate(func(f *fixture) {
			f.use("KHR_lights_punctual")
			f.doc["extensions"] = M{"KHR_lights_punctual": M{"lights": A{M{"type": "directional", "range": 5}}}}
			f.at("nodes", 0)["extensions"] = M{"KHR_lights_punctual": M{"light": 0}}
		})},
		{code: "INVALID_EXTENSION_NAME_FORMAT", also: []string{"UNSUPPORTED_EXTENSION"}, build: mutate(func(f *fixture) {
			f.use("bad")
			f.at("nodes", 0)["extensions"] = M{"bad": M{}}
		})},
		{code: "KHR_ANIMATION_POINTER_ANIMATION_CHANNEL_TARGET_NODE", also: []string{"INCOMPLETE_EXTENSION_SUPPORT"}, build: mutate(func(f *fixture) {
			animated(f, 0, 1)
			f.use("KHR_animation_pointer")
			f.at("animations", 0)["channels"] = A{M{"sampler": 0, "target": M{"node": 0, "path": "pointer", "extensions": M{"KHR_animation_pointer": M{"pointer": "/nodes/0/translation"}}}}}
		})},
		{code: "KHR_ANIMATION_POINTER_ANIMATION_CHANNEL_TARGET_PATH", also: []string{"INCOMPLETE_EXTENSION_SUPPORT"}, build: mutate(func(f *fixture) {
			animated(f, 0, 1)
			f.use("KHR_animation_pointer")
			f.at("animations", 0)["channels"] = A{M{"sampler": 0, "target": M{"path": "translation", "extensions": M{"KHR_animation_pointer": M{"pointer": "/nodes/0/translation"}}}}}
		})},
		{code: "KHR_LIGHTS_PUNCTUAL_LIGHT_SPOT_ANGLES", build: mutate(func(f *fixture) {
			f.use("KHR_lights_punctual")
			f.doc["extensions"] = M{"KHR_lights_punctual": M{"lights": A{M{"type": "spot", "spot": M{"innerConeAngle": 0.5, "outerConeAngle": 0.4}}}}}
			f.at("nodes", 0)["extensions"] = M{"KHR_lights_punctual": M{"light": 0}}
		})},
		{code: "KHR_MATERIALS_ANISOTROPY_ANISOTROPY_TEXTURE_TEXCOORD", build: mutate(func(f *fixture) {
			textured(f, pngBytes(2, 2))
			f.attrs()["NORMAL"] = 0
			f.attrs()["TANGENT"] = f.accessor(f.view(f32s(0, 1, 0, 1, 1, 0, 0, 1, 1, 0, 0, 1), targetArrayBuffer, 0), ctFloat, "VEC4", 3, nil)
			f.use("KHR_materials_anisotropy")
			m := f.at("materials", 0)
			m["normalTexture"] = M{"index": 0}
			m["extensions"] = M{"KHR_materials_anisotropy": M{"anisotropyTexture": M{"index": 0, "texCoord": 1}}}
		})},
		{code: "KHR_MATERIALS_CLEARCOAT_CLEARCOAT_NORMAL_TEXTURE_TEXCOORD", build: mutate(func(f *fixture) {
			textured(f, pngBytes(2, 2))
			f.use("KHR_materials_clearcoat")
			m := f.at("materials", 0)
			m["normalTexture"] = M{"index": 0}
			m["extensions"] = M{"KHR_materials_clearcoat": M{"clearcoatNormalTexture": M{"index": 0, "texCoord": 1}}}
		})},
		{code: "KHR_MATERIALS_EMISSIVE_STRENGTH_ZERO_FACTOR", build: mutate(func(f *fixture) {
			f.use("KHR_materials_emissive_strength")
			withMaterial(f, M{"extensions": M{"KHR_materials_emissive_strength": M{"emissiveStrength": 2}}})
		})},
		{code: "KHR_MATERIALS_VOLUME_DOUBLE_SIDED", build: mutate(func(f *fixture) {
			f.use("KHR_materials_volume", "KHR_materials_transmission")
			withMaterial(f, M{"doubleSided": true, "extensions": M{"KHR_materials_volume": M{"thicknessFactor": 1}, "KHR_materials_transmission": M{"transmissionFactor": 1}}})
		})},
		{code: "KHR_MATERIALS_VOLUME_NO_TRANSMISSION", build: mutate(func(f *fixture) {
			f.use("KHR_materials_volume")
			withMaterial(f, M{"extensions": M{"KHR_materials_volume": M{"thicknessFactor": 1}}})
		})},
		{code: "MATERIAL_ALPHA_CUTOFF_INVALID_MODE", build: mutate(func(f *fixture) { withMaterial(f, M{"alphaCutoff": 0.5}) })},
		{code: "MESH_INVALID_WEIGHTS_COUNT", build: mutate(func(f *fixture) { f.at("meshes", 0)["weights"] = A{1} })},
		{code: "MESH_PRIMITIVES_UNEQUAL_TARGETS_COUNT", build: mutate(func(f *fixture) {
			p := f.prim()
			p["targets"] = A{M{"POSITION": 0}}
			m := f.at("meshes", 0)
			m["primitives"] = A{p, M{"attributes": M{"POSITION": 0}, "indices": 1, "targets": A{M{"POSITION": 0}, M{"POSITION": 0}}}}
		})},
		{code: "MESH_PRIMITIVE_INDEXED_SEMANTIC_CONTINUITY", build: mutate(func(f *fixture) {
			f.attrs()["TEXCOORD_1"] = f.accessor(f.view(f32s(0, 0, 1, 0, 0, 1), targetArrayBuffer, 0), ctFloat, "VEC2", 3, nil)
		})},
		{code: "MESH_PRIMITIVE_INVALID_ATTRIBUTE", build: mutate(func(f *fixture) { f.attrs()["TEXCOORD_01"] = 0 })},
		{code: "MESH_PRIMITIVE_JOINTS_WEIGHTS_MISMATCH", build: mutate(func(f *fixture) {
			skinned(f)
			f.attrs()["JOINTS_1"] = f.attrs()["JOINTS_0"]
		})},
		{code: "MESH_PRIMITIVE_NO_POSITION", build: mutate(func(f *fixture) { f.prim()["attributes"] = M{"_FOO": 0} })},
		{code: "MESH_PRIMITIVE_TANGENT_WITHOUT_NORMAL", also: []string{"UNUSED_MESH_TANGENT"}, build: mutate(func(f *fixture) {
			f.attrs()["TANGENT"] = f.accessor(f.view(f32s(0, 1, 0, 1, 1, 0, 0, 1, 1, 0, 0, 1), targetArrayBuffer, 0), ctFloat, "VEC4", 3, nil)
		})},
		{code: "MULTIPLE_EXTENSIONS", build: mutate(func(f *fixture) {
			f.use("KHR_materials_unlit", "KHR_materials_ior")
			withMaterial(f, M{"extensions": M{"KHR_materials_unlit": M{}, "KHR_materials_ior": M{"ior": 1.5}}})
		})},
		{code: "NODE_EMPTY", build: mutate(func(f *fixture) {
			f.at("nodes", 0)["children"] = A{1}
			f.push("nodes", M{"name": "socket"})
		})},
		{code: "NODE_MATRIX_DEFAULT", build: mutate(func(f *fixture) {
			f.at("nodes", 0)["matrix"] = A{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
		})},
		{code: "NODE_MATRIX_NON_TRS", build: mutate(func(f *fixture) {
			f.at("nodes", 0)["matrix"] = A{1, 0, 0, 0, 1, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
		})},
		{code: "NODE_MATRIX_TRS", build: mutate(func(f *fixture) {
			n := f.at("nodes", 0)
			n["matrix"] = A{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 2, 0, 0, 1}
			n["translation"] = A{1, 0, 0}
		})},
		{code: "NODE_SKINNED_MESH_LOCAL_TRANSFORMS", build: mutate(func(f *fixture) {
			skinned(f)
			f.at("nodes", 0)["translation"] = A{1, 0, 0}
		})},
		{code: "NODE_SKINNED_MESH_NON_ROOT", build: mutate(func(f *fixture) {
			skinned(f)
			f.push("nodes", M{"children": A{0}})
			f.at("scenes", 0)["nodes"] = A{3, 1}
		})},
		{code: "NODE_SKINNED_MESH_PARENT_TRANSFORMS", build: mutate(func(f *fixture) {
			skinned(f)
			f.push("nodes", M{"children": A{0}, "scale": A{2, 2, 2}})
			f.at("scenes", 0)["nodes"] = A{3, 1}
		})},
		{code: "NODE_SKIN_NO_SCENE", build: mutate(func(f *fixture) {
			skinned(f)
			f.doc["scenes"] = A{M{"nodes": A{0}}, M{"nodes": A{1}}}
		})},
		{code: "NON_OBJECT_EXTRAS", build: mutate(func(f *fixture) { f.at("nodes", 0)["extras"] = 5 })},
		{code: "NON_RELATIVE_URI", build: mutateGLTF(func(f *fixture) { f.at("buffers", 0)["uri"] = "https://example.com/a.bin" })},
		{code: "NON_REQUIRED_EXTENSION", build: mutate(func(f *fixture) { f.use("KHR_mesh_quantization") })},
		{code: "ROTATION_NON_UNIT", build: mutate(func(f *fixture) { f.at("nodes", 0)["rotation"] = A{0, 0, 0, 0.5} })},
		{code: "SKIN_NO_COMMON_ROOT", build: mutate(func(f *fixture) {
			skinned(f)
			delete(f.at("nodes", 1), "children")
			f.at("nodes", 1)["translation"] = A{0, 0, 1}
			f.at("scenes", 0)["nodes"] = A{0, 1, 2}
		})},
		{code: "SKIN_SKELETON_INVALID", build: mutate(func(f *fixture) {
			skinned(f)
			f.at("skins", 0)["skeleton"] = 2
		})},
		{code: "UNKNOWN_ASSET_MAJOR_VERSION", build: mutate(func(f *fixture) { f.doc["asset"] = M{"version": "3.0"} })},
		{code: "UNKNOWN_ASSET_MINOR_VERSION", build: mutate(func(f *fixture) { f.doc["asset"] = M{"version": "2.1"} })},
		{code: "UNUSED_EXTENSION_REQUIRED", build: mutate(func(f *fixture) { f.doc["extensionsRequired"] = A{"KHR_materials_unlit"} })},

		{code: "ACCESSOR_SMALL_BYTESTRIDE", build: mutate(func(f *fixture) { f.at("bufferViews", 0)["byteStride"] = 8 })},
		{code: "ACCESSOR_TOO_LONG", build: mutate(func(f *fixture) { f.at("accessors", 0)["count"] = 4 })},
		{code: "ACCESSOR_TOTAL_OFFSET_ALIGNMENT", also: unused, build: mutate(func(f *fixture) {
			f.push("bufferViews", M{"buffer": 0, "byteOffset": 2, "byteLength": 4})
			f.push("accessors", M{"bufferView": 2, "componentType": ctFloat, "type": "SCALAR", "count": 1})
		})},
		{code: "ACCESSOR_USAGE_OVERRIDE", also: []string{"BUFFER_VIEW_TARGET_OVERRIDE", "MESH_PRIMITIVE_ACCESSOR_UNALIGNED"}, build: mutate(func(f *fixture) { f.attrs()["_INDEX"] = 1 })},
		{code: "ANIMATION_CHANNEL_TARGET_NODE_MATRIX", build: mutate(func(f *fixture) {
			animated(f, 0, 1)
			f.at("nodes", 0)["matrix"] = A{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 2, 0, 0, 1}
		})},
		{code: "ANIMATION_CHANNEL_TARGET_NODE_WEIGHTS_NO_MORPHS", build: mutate(func(f *fixture) {
			animated(f, 0, 1)
			f.at("animations", 0)["channels"].(A)[0].(M)["target"].(M)["path"] = "weights"
		})},
		{code: "ANIMATION_DUPLICATE_TARGETS", build: mutate(func(f *fixture) {
			animated(f, 0, 1)
			ch := f.at("animations", 0)["channels"].(A)
			f.at("animations", 0)["channels"] = append(ch, ch[0])
		})},
		{code: "ANIMATION_SAMPLER_ACCESSOR_WITH_BYTESTRIDE", build: mutate(func(f *fixture) {
			animated(f, 0, 1)
			f.at("bufferViews", 3)["byteStride"] = 12
		})},
		{code: "ANIMATION_SAMPLER_INPUT_ACCESSOR_INVALID_FORMAT", build: mutate(func(f *fixture) {
			animated(f, 0, 1)
			in := f.at("accessors", 2)
			in["componentType"], in["max"] = ctUnsignedShort, A{0}
		})},
		{code: "ANIMATION_SAMPLER_INPUT_ACCESSOR_TOO_FEW_ELEMENTS", build: mutate(func(f *fixture) {
			animated(f, 0)
			f.at("accessors", 3)["count"] = 3
			f.at("animations", 0)["samplers"].(A)[0].(M)["interpolation"] = "CUBICSPLINE"
		})},
		{code: "ANIMATION_SAMPLER_INPUT_ACCESSOR_WITHOUT_BOUNDS", build: mutate(func(f *fixture) {
			animated(f, 0, 1)
			delete(f.at("accessors", 2), "min")
		})},
		{code: "ANIMATION_SAMPLER_OUTPUT_ACCESSOR_INVALID_COUNT", build: mutate(func(f *fixture) {
			animated(f, 0, 1)
			f.at("accessors", 3)["count"] = 3
		})},
		{code: "ANIMATION_SAMPLER_OUTPUT_ACCESSOR_INVALID_FORMAT", build: mutate(func(f *fixture) {
			animated(f, 0, 1)
			f.at("animations", 0)["channels"].(A)[0].(M)["target"].(M)["path"] = "rotation"
		})},
		{code: "BUFFER_MISSING_GLB_DATA", build: func(t *testing.T) []byte {
			f := base()
			f.doc["buffers"] = A{M{"byteLength": len(f.bin)}}
			return assembleGLB(glbChunk{chunkJSON, padJSON(f.json(t))})
		}},
		{code: "BUFFER_VIEW_TARGET_MISSING", build: mutate(func(f *fixture) { delete(f.at("bufferViews", 0), "target") })},
		{code: "BUFFER_VIEW_TARGET_OVERRIDE", build: mutate(func(f *fixture) { f.at("bufferViews", 0)["target"] = targetElementArrayBuffer })},
		{code: "BUFFER_VIEW_TOO_LONG", build: mutate(func(f *fixture) { f.at("bufferViews", 1)["byteLength"] = 100 })},
		{code: "IMAGE_BUFFER_VIEW_WITH_BYTESTRIDE", build: mutate(func(f *fixture) {
			textured(f, pngBytes(2, 2))
			f.at("bufferViews", 4)["byteStride"] = 4
		})},
		{code: "INCOMPLETE_EXTENSION_SUPPORT", build: mutate(func(f *fixture) { f.use("KHR_draco_mesh_compression") })},
		{code: "INVALID_IBM_ACCESSOR_COUNT", build: mutate(func(f *fixture) {
			skinned(f)
			f.at("accessors", 4)["count"] = 1
		})},
		{code: "KHR_MATERIALS_VARIANTS_NON_UNIQUE_VARIANT", build: mutate(func(f *fixture) {
			f.use("KHR_materials_variants")
			f.doc["materials"] = A{M{}}
			f.doc["extensions"] = M{"KHR_materials_variants": M{"variants": A{M{"name": "red"}}}}
			f.prim()["extensions"] = M{"KHR_materials_variants": M{"mappings": A{M{"variants": A{0}, "material": 0}, M{"variants": A{0}, "material": 0}}}}
		})},
		{code: "MESH_PRIMITIVE_ACCESSOR_UNALIGNED", build: mutate(func(f *fixture) {
			f.attrs()["TEXCOORD_0"] = f.accessor(f.view([]byte{0, 0, 255, 0, 0, 255}, targetArrayBuffer, 0), ctUnsignedByte, "VEC2", 3, M{"normalized": true})
		})},
		{code: "MESH_PRIMITIVE_ACCESSOR_WITHOUT_BYTESTRIDE", build: mutate(func(f *fixture) {
			f.attrs()["NORMAL"] = f.accessor(0, ctFloat, "VEC3", 3, nil)
		})},
		{code: "MESH_PRIMITIVE_ATTRIBUTES_ACCESSOR_INVALID_FORMAT", build: mutate(func(f *fixture) {
			f.attrs()["NORMAL"] = f.accessor(f.view(f32s(0, 0, 1, 0, 0, 1), targetArrayBuffer, 0), ctFloat, "VEC2", 3, nil)
		})},
		{code: "MESH_PRIMITIVE_ATTRIBUTES_ACCESSOR_UNSIGNED_INT", build: mutate(func(f *fixture) {
			f.attrs()["TEXCOORD_0"] = f.accessor(f.view(make([]byte, 24), targetArrayBuffer, 0), ctUnsignedInt, "VEC2", 3, nil)
		})},
		{code: "MESH_PRIMITIVE_GENERATED_TANGENT_SPACE", build: mutate(func(f *fixture) {
			textured(f, pngBytes(2, 2))
			f.use("KHR_materials_anisotropy")
			m := f.at("materials", 0)
			m["normalTexture"] = M{"index": 0}
			m["extensions"] = M{"KHR_materials_anisotropy": M{"anisotropyStrength": 0.5}}
		})},
		{code: "MESH_PRIMITIVE_INCOMPATIBLE_MODE", build: mutate(func(f *fixture) { f.prim()["mode"] = 1 })},
		{code: "MESH_PRIMITIVE_INDICES_ACCESSOR_INVALID_FORMAT", build: mutate(func(f *fixture) { f.at("accessors", 1)["componentType"] = ctShort })},
		{code: "MESH_PRIMITIVE_INDICES_ACCESSOR_WITH_BYTESTRIDE", also: []string{"BUFFER_VIEW_TARGET_MISSING"}, build: mutate(func(f *fixture) {
			f.prim()["indices"] = f.accessor(f.view(u16s(0, 0, 1, 0, 2, 0), 0, 4), ctUnsignedShort, "SCALAR", 3, nil)
			f.push("meshes", M{"primitives": A{M{"attributes": M{"POSITION": 0}, "indices": 1}}})
			f.push("nodes", M{"mesh": 1})
			f.at("scenes", 0)["nodes"] = A{0, 1}
		})},
		{code: "MESH_PRIMITIVE_MORPH_TARGET_INVALID_ATTRIBUTE_COUNT", build: mutate(func(f *fixture) {
			t := f.accessor(0, ctFloat, "VEC3", 2, M{"min": A{0, 0, 0}, "max": A{1, 1, 0}})
			f.prim()["targets"] = A{M{"POSITION": t}}
			f.at("bufferViews", 0)["byteStride"] = 12
		})},
		{code: "MESH_PRIMITIVE_MORPH_TARGET_NO_BASE_ACCESSOR", build: mutate(func(f *fixture) { f.prim()["targets"] = A{M{"NORMAL": 0}} })},
		{code: "MESH_PRIMITIVE_NO_TANGENT_SPACE", build: mutate(func(f *fixture) {
			f.use("KHR_materials_anisotropy")
			withMaterial(f, M{"extensions": M{"KHR_materials_anisotropy": M{"anisotropyStrength": 0.5}}})
		})},
		{code: "MESH_PRIMITIVE_POSITION_ACCESSOR_WITHOUT_BOUNDS", build: mutate(func(f *fixture) { delete(f.at("accessors", 0), "min") })},
		{code: "MESH_PRIMITIVE_TOO_FEW_TEXCOORDS", build: mutate(func(f *fixture) {
			textured(f, pngBytes(2, 2))
			f.at("materials", 0)["pbrMetallicRoughness"].(M)["baseColorTexture"].(M)["texCoord"] = 2
		})},
		{code: "MESH_PRIMITIVE_UNEQUAL_ACCESSOR_COUNT", build: mutate(func(f *fixture) { f.attrs()["NORMAL"] = f.vec3(1, 0, 0, 0, 1, 0, 0, 0, 1, 1, 0, 0) })},
		{code: "NODE_LOOP", build: mutate(func(f *fixture) {
			f.at("nodes", 0)["children"] = A{1}
			f.push("nodes", M{"children": A{0}})
		})},
		{code: "NODE_PARENT_OVERRIDE", build: mutate(func(f *fixture) {
			f.push("nodes", M{"children": A{0}})
			f.push("nodes", M{"children": A{0}})
			f.at("scenes", 0)["nodes"] = A{1, 2}
		})},
		{code: "NODE_SKINNED_MESH_WITHOUT_SKIN", also: unused, build: mutate(func(f *fixture) {
			skinned(f)
			delete(f.at("nodes", 0), "skin")
		})},
		{code: "NODE_SKIN_WITH_NON_SKINNED_MESH", also: unused, build: mutate(func(f *fixture) {
			skinned(f)
			delete(f.attrs(), "JOINTS_0")
			delete(f.attrs(), "WEIGHTS_0")
		})},
		{code: "NODE_WEIGHTS_INVALID", build: mutate(func(f *fixture) {
			f.prim()["targets"] = A{M{"POSITION": 0}}
			f.at("nodes", 0)["weights"] = A{1, 2}
		})},
		{code: "SCENE_NON_ROOT_NODE", build: mutate(func(f *fixture) {
			f.at("nodes", 0)["children"] = A{1}
			f.push("nodes", M{"mesh": 0})
			f.at("scenes", 0)["nodes"] = A{0, 1}
		})},
		{code: "SKIN_IBM_ACCESSOR_WITH_BYTESTRIDE", build: mutate(func(f *fixture) {
			skinned(f)
			f.at("bufferViews", 4)["byteStride"] = 64
		})},
		{code: "SKIN_IBM_INVALID_FORMAT", build: mutate(func(f *fixture) {
			skinned(f)
			f.at("accessors", 4)["type"] = "MAT3"
		})},
		{code: "TEXTURE_INVALID_IMAGE_MIME_TYPE", also: []string{"INCOMPLETE_EXTENSION_SUPPORT"}, build: mutate(func(f *fixture) {
			ktx := append(append([]byte(nil), ktx2Signature...), make([]byte, 16)...)
			binary.LittleEndian.PutUint32(ktx[20:], 2)
			binary.LittleEndian.PutUint32(ktx[24:], 2)
			textured(f, ktx)
			f.use("KHR_texture_basisu")
			f.at("images", 0)["mimeType"] = "image/ktx2"
		})},
		{code: "UNDECLARED_EXTENSION", build: mutate(func(f *fixture) {
			withMaterial(f, M{"extensions": M{"KHR_materials_unlit": M{}}})
		})},
		{code: "UNEXPECTED_EXTENSION_OBJECT", build: mutate(func(f *fixture) {
			f.use("KHR_materials_unlit")
			f.at("nodes", 0)["extensions"] = M{"KHR_materials_unlit": M{}}
		})},
		{code: "UNRESOLVED_REFERENCE", build: mutate(func(f *fixture) { f.at("nodes", 0)["camera"] = 5 })},
		{code: "UNSUPPORTED_EXTENSION", build: mutate(func(f *fixture) { f.use("EXT_foo") })},
		{code: "UNUSED_MESH_TANGENT", build: mutate(func(f *fixture) {
			f.attrs()["NORMAL"] = f.vec3(1, 0, 0, 0, 1, 0, 0, 0, 1)
			f.attrs()["TANGENT"] = f.accessor(f.view(f32s(0, 1, 0, 1, 1, 0, 0, 1, 1, 0, 0, 1), targetArrayBuffer, 0), ctFloat, "VEC4", 3, nil)
		})},
		{code: "UNUSED_MESH_WEIGHTS", build: mutate(func(f *fixture) {
			f.prim()["targets"] = A{M{"POSITION": 0}}
			f.at("meshes", 0)["weights"] = A{0.5}
			f.at("nodes", 0)["weights"] = A{1}
		})},
		{code: "UNUSED_OBJECT", build: mutate(func(f *fixture) { f.doc["materials"] = A{M{}} })},

		{code: "ACCESSOR_ANIMATION_INPUT_NEGATIVE", build: mutate(func(f *fixture) { animated(f, -1, 1) })},
		{code: "ACCESSOR_ANIMATION_INPUT_NON_INCREASING", build: mutate(func(f *fixture) { animated(f, 1, 1) })},
		{code: "ACCESSOR_ANIMATION_SAMPLER_OUTPUT_NON_NORMALIZED_QUATERNION", also: unused, build: mutate(func(f *fixture) {
			animated(f, 0, 1)
			f.at("animations", 0)["samplers"].(A)[0].(M)["output"] = f.accessor(f.view(f32s(0, 0, 0, 1, 0, 0, 0, 2), 0, 0), ctFloat, "VEC4", 2, nil)
			f.at("animations", 0)["channels"].(A)[0].(M)["target"].(M)["path"] = "rotation"
		})},
		{code: "ACCESSOR_ELEMENT_OUT_OF_MAX_BOUND", build: mutate(func(f *fixture) { f.at("accessors", 0)["max"] = A{0.5, 1, 1} })},
		{code: "ACCESSOR_ELEMENT_OUT_OF_MIN_BOUND", build: mutate(func(f *fixture) { f.at("accessors", 0)["min"] = A{0.5, 0, 0} })},
		{code: "ACCESSOR_INDEX_OOB", build: mutate(func(f *fixture) { copy(f.bin[36:], u16s(0, 1, 3)) })},
		{code: "ACCESSOR_INDEX_PRIMITIVE_RESTART", build: mutate(func(f *fixture) { copy(f.bin[36:], u16s(0, 1, 65535)) })},
		{code: "ACCESSOR_INDEX_TRIANGLE_DEGENERATE", build: mutate(func(f *fixture) { copy(f.bin[36:], u16s(0, 1, 1)) })},
		{code: "ACCESSOR_INVALID_FLOAT", build: mutate(func(f *fixture) {
			setF32(f, 0, 0, float32(math.NaN()))
			f.at("accessors", 0)["max"] = A{0, 1, 1}
		})},
		{code: "ACCESSOR_INVALID_IBM", build: mutate(func(f *fixture) {
			skinned(f)
			setF32(f, 4, 3, 1)
		})},
		{code: "ACCESSOR_INVALID_SIGN", build: mutate(func(f *fixture) {
			textured(f, pngBytes(2, 2))
			f.at("materials", 0)["normalTexture"] = M{"index": 0}
			f.attrs()["NORMAL"] = f.vec3(1, 0, 0, 0, 1, 0, 0, 0, 1)
			f.attrs()["TANGENT"] = f.accessor(f.view(f32s(0, 1, 0, 0.5, 1, 0, 0, 1, 1, 0, 0, 1), targetArrayBuffer, 0), ctFloat, "VEC4", 3, nil)
		})},
		{code: "ACCESSOR_JOINTS_INDEX_DUPLICATE", build: mutate(func(f *fixture) {
			skinned(f)
			setF32(f, 3, 0, 0.5)
			setF32(f, 3, 1, 0.5)
		})},
		{code: "ACCESSOR_JOINTS_INDEX_OOB", build: mutate(func(f *fixture) {
			skinned(f)
			off := f.at("bufferViews", 2)["byteOffset"].(int)
			f.bin[off] = 5
		})},
		{code: "ACCESSOR_JOINTS_USED_ZERO_WEIGHT", build: mutate(func(f *fixture) {
			skinned(f)
			off := f.at("bufferViews", 2)["byteOffset"].(int)
			f.bin[off+1] = 1
		})},
		{code: "ACCESSOR_MAX_MISMATCH", build: mutate(func(f *fixture) { f.at("accessors", 0)["max"] = A{2, 1, 1} })},
		{code: "ACCESSOR_MIN_MISMATCH", build: mutate(func(f *fixture) { f.at("accessors", 0)["min"] = A{-1, 0, 0} })},
		{code: "ACCESSOR_NON_CLAMPED", build: mutate(func(f *fixture) { f.attrs()["COLOR_0"] = f.vec3(1.5, 0, 0, 0, 1, 0, 0, 0, 1) })},
		{code: "ACCESSOR_SPARSE_INDEX_OOB", build: mutate(func(f *fixture) {
			iv := f.view(u16s(5, 0), 0, 0)
			vv := f.view(f32s(1, 0, 0), 0, 0)
			f.at("accessors", 0)["sparse"] = M{"count": 1, "indices": M{"bufferView": iv, "componentType": ctUnsignedShort}, "values": M{"bufferView": vv}}
		})},
		{code: "ACCESSOR_SPARSE_INDICES_NON_INCREASING", build: mutate(func(f *fixture) {
			iv := f.view(u16s(1, 0), 0, 0)
			vv := f.view(f32s(0, 1, 0, 1, 0, 0), 0, 0)
			f.at("accessors", 0)["sparse"] = M{"count": 2, "indices": M{"bufferView": iv, "componentType": ctUnsignedShort}, "values": M{"bufferView": vv}}
		})},
		{code: "ACCESSOR_VECTOR3_NON_UNIT", build: mutate(func(f *fixture) { f.attrs()["NORMAL"] = f.vec3(2, 0, 0, 0, 1, 0, 0, 0, 1) })},
		{code: "ACCESSOR_WEIGHTS_NEGATIVE", also: []string{"ACCESSOR_WEIGHTS_UNSORTED"}, build: mutate(func(f *fixture) {
			skinned(f)
			setF32(f, 3, 0, 1.5)
			setF32(f, 3, 1, -0.5)
			off := f.at("bufferViews", 2)["byteOffset"].(int)
			f.bin[off+1] = 1
		})},
		{code: "ACCESSOR_WEIGHTS_NON_NORMALIZED", build: mutate(func(f *fixture) {
			skinned(f)
			setF32(f, 3, 0, 0.5)
		})},
		{code: "ACCESSOR_WEIGHTS_UNSORTED", build: mutate(func(f *fixture) {
			skinned(f)
			setF32(f, 3, 0, 0.25)
			setF32(f, 3, 1, 0.75)
			off := f.at("bufferViews", 2)["byteOffset"].(int)
			f.bin[off+1] = 1
		})},
		{code: "BUFFER_BYTE_LENGTH_MISMATCH", build: mutate(func(f *fixture) { f.doc["buffers"] = A{M{"byteLength": len(f.bin) + 100}} })},
		{code: "BUFFER_GLB_CHUNK_TOO_BIG", build: func(t *testing.T) []byte {
			f := base()
			f.doc["buffers"] = A{M{"byteLength": len(f.bin)}}
			f.bin = append(f.bin, make([]byte, 10)...)
			return f.glb(t)
		}},
		{code: "DATA_URI_GLB", also: unused, build: mutate(func(f *fixture) {
			textured(f, pngBytes(2, 2))
			f.doc["images"] = A{M{"uri": "data:image/png;base64," + base64Std(pngBytes(2, 2))}}
		})},
		{code: "IMAGE_DATA_INVALID", build: mutate(func(f *fixture) {
			img := pngBytes(2, 2)
			img[len(img)-20] ^= 0xFF
			textured(f, img)
		})},
		{code: "IMAGE_MIME_TYPE_INVALID", build: mutate(func(f *fixture) {
			textured(f, pngBytes(2, 2))
			f.at("images", 0)["mimeType"] = "image/jpeg"
		})},
		{code: "IMAGE_NON_ENABLED_MIME_TYPE", also: unused, build: mutate(func(f *fixture) {
			webp := []byte("RIFF\x00\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x00\x00\x00\x00\x01\x00\x00\x01\x00\x00")
			f.push("images", M{"bufferView": f.view(webp, 0, 0), "mimeType": "image/webp"})
		})},
		{code: "IMAGE_NPOT_DIMENSIONS", build: mutate(func(f *fixture) { textured(f, pngBytes(3, 2)) })},
		{code: "IMAGE_UNEXPECTED_EOS", build: mutate(func(f *fixture) { textured(f, pngBytes(2, 2)[:20]) })},
		{code: "IMAGE_UNRECOGNIZED_FORMAT", build: mutate(func(f *fixture) { textured(f, []byte("hello, world")) })},
		{code: "URI_GLB", also: unused, build: mutate(func(f *fixture) {
			textured(f, pngBytes(2, 2))
			f.doc["images"] = A{M{"uri": "albedo.png"}}
		})},

		{code: "GLB_CHUNK_LENGTH_UNALIGNED", build: raw(func() []byte {
			return assembleGLB(glbChunk{chunkJSON, []byte(`{"asset":{"version":"2.0"}}`)})
		})},
		{code: "GLB_CHUNK_TOO_BIG", build: raw(func() []byte {
			b := assembleGLB(glbChunk{chunkJSON, assetOnly()}, glbChunk{chunkBIN, make([]byte, 8)})
			binary.LittleEndian.PutUint32(b[20+len(assetOnly()):], 16)
			return b
		})},
		{code: "GLB_DUPLICATE_CHUNK", build: raw(func() []byte {
			return assembleGLB(glbChunk{chunkJSON, assetOnly()}, glbChunk{chunkJSON, assetOnly()})
		})},
		{code: "GLB_EMPTY_BIN_CHUNK", build: raw(func() []byte { return assembleGLB(glbChunk{chunkJSON, assetOnly()}, glbChunk{chunkBIN, nil}) })},
		{code: "GLB_EMPTY_CHUNK", build: raw(func() []byte { return assembleGLB(glbChunk{chunkJSON, nil}) })},
		{code: "GLB_EXTRA_DATA", build: raw(func() []byte {
			return append(assembleGLB(glbChunk{chunkJSON, assetOnly()}), 0, 0, 0, 0)
		})},
		{code: "GLB_INVALID_MAGIC", opts: Options{GLB: true}, build: raw(func() []byte {
			b := assembleGLB(glbChunk{chunkJSON, assetOnly()})
			b[3] = 'X'
			return b
		})},
		{code: "GLB_INVALID_VERSION", build: raw(func() []byte {
			b := assembleGLB(glbChunk{chunkJSON, assetOnly()})
			b[4] = 1
			return b
		})},
		{code: "GLB_LENGTH_MISMATCH", build: raw(func() []byte {
			b := assembleGLB(glbChunk{chunkJSON, assetOnly()})
			binary.LittleEndian.PutUint32(b[8:], uint32(len(b)+4))
			return b
		})},
		{code: "GLB_LENGTH_TOO_SMALL", build: raw(func() []byte {
			b := assembleGLB(glbChunk{chunkJSON, assetOnly()})
			binary.LittleEndian.PutUint32(b[8:], 16)
			return b
		})},
		{code: "GLB_UNEXPECTED_BIN_CHUNK", also: []string{"GLB_UNKNOWN_CHUNK_TYPE"}, build: raw(func() []byte {
			return assembleGLB(glbChunk{chunkJSON, assetOnly()}, glbChunk{0x5759_5A58, make([]byte, 4)}, glbChunk{chunkBIN, make([]byte, 4)})
		})},
		{code: "GLB_UNEXPECTED_END_OF_CHUNK_DATA", also: []string{"GLB_LENGTH_MISMATCH"}, build: raw(func() []byte {
			b := assembleGLB(glbChunk{chunkJSON, assetOnly()}, glbChunk{chunkBIN, make([]byte, 8)})
			return b[:len(b)-4]
		})},
		{code: "GLB_UNEXPECTED_END_OF_CHUNK_HEADER", build: raw(func() []byte {
			b := append(assembleGLB(glbChunk{chunkJSON, assetOnly()}), 0, 0, 0, 0)
			binary.LittleEndian.PutUint32(b[8:], uint32(len(b)))
			return b
		})},
		{code: "GLB_UNEXPECTED_END_OF_HEADER", build: raw(func() []byte { return []byte("glTF\x02\x00\x00\x00") })},
		{code: "GLB_UNEXPECTED_FIRST_CHUNK", also: []string{"GLB_UNKNOWN_CHUNK_TYPE"}, build: raw(func() []byte {
			return assembleGLB(glbChunk{0x5759_5A58, make([]byte, 4)}, glbChunk{chunkJSON, assetOnly()})
		})},
		{code: "GLB_UNKNOWN_CHUNK_TYPE", build: raw(func() []byte {
			return assembleGLB(glbChunk{chunkJSON, assetOnly()}, glbChunk{0x5759_5A58, make([]byte, 4)})
		})},
	}
}

func distinctCodes(r Report) []string {
	var out []string
	for _, m := range r.Issues.Messages {
		if !slices.Contains(out, m.Code) {
			out = append(out, m.Code)
		}
	}
	sort.Strings(out)
	return out
}

// TestEachCode checks that the base asset is clean and that each case reports its code and nothing else it did not expect.
func TestEachCode(t *testing.T) {
	for _, form := range []struct {
		name  string
		build func(*fixture, testing.TB) []byte
	}{{"glb", (*fixture).glb}, {"gltf", (*fixture).gltf}} {
		if r := Validate(form.build(base(), t), "base", Options{}); len(r.Issues.Messages) != 0 {
			t.Fatalf("base %s is not clean: %+v", form.name, r.Issues.Messages)
		}
	}
	for _, helper := range []struct {
		name string
		fn   func(*fixture)
	}{
		{"skinned", func(f *fixture) { skinned(f) }},
		{"animated", func(f *fixture) { animated(f, 0, 1) }},
		{"textured", func(f *fixture) { textured(f, pngBytes(2, 2)) }},
	} {
		f := base()
		helper.fn(f)
		if r := Validate(f.glb(t), helper.name, Options{}); len(r.Issues.Messages) != 0 {
			t.Fatalf("%s base is not clean: %+v", helper.name, r.Issues.Messages)
		}
	}
	for _, tc := range codeCases() {
		t.Run(tc.code, func(t *testing.T) {
			r := Validate(tc.build(t), "case", tc.opts)
			if !r.Issues.HasCode(tc.code) {
				t.Fatalf("no %s; got %+v", tc.code, r.Issues.Messages)
			}
			for _, c := range distinctCodes(r) {
				if c != tc.code && !slices.Contains(tc.also, c) {
					t.Errorf("unexpected %s alongside %s: %+v", c, tc.code, r.Issues.Messages)
				}
			}
		})
	}
}

// TestEveryCodeHasACase keeps the case list complete: each code the validator can report has a fixture that triggers it.
func TestEveryCodeHasACase(t *testing.T) {
	covered := map[string]bool{}
	for _, tc := range codeCases() {
		if covered[tc.code] {
			t.Errorf("two cases for %s", tc.code)
		}
		covered[tc.code] = true
	}
	for _, c := range Codes() {
		if !covered[c] {
			t.Errorf("no case triggers %s", c)
		}
	}
}
