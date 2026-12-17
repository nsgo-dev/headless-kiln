package scene

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"slices"
)

// RescaleRigOptions configures RescaleRig.
type RescaleRigOptions struct {
	// Scale is the uniform factor applied to every length in the file, such as 0.01 for a centimetre rig exported as metres.
	Scale float64
}

// RescaleRigReport summarizes RescaleRig.
type RescaleRigReport struct {
	Scale               float64  `json:"scale"`
	Nodes               int      `json:"nodes"`
	PositionAccessors   int      `json:"positionAccessors"`
	MorphTargets        int      `json:"morphTargets"`
	Skins               int      `json:"skins"`
	TranslationChannels int      `json:"translationChannels"`
	Cameras             int      `json:"cameras,omitempty"`
	Lights              int      `json:"lights,omitempty"`
	UnscaledExtensions  []string `json:"unscaledExtensions,omitempty"`
}

// rescaleLengthExtensions are extensions known to store lengths RescaleRig leaves alone, reported so the caller can fix them.
var rescaleLengthExtensions = []string{"KHR_physics_rigid_bodies", "KHR_implicit_shapes", "VRMC_springBone", "KHR_materials_volume", "VRMC_vrm"}

// RescaleRig scales a model uniformly with its armature and clips, the way Blender's Apply Scale on an armature keeps a rig playing: node translations, mesh and morph target positions, inverse bind matrix translations, translation clip keys and camera and light distances are multiplied by Scale, so every node's world matrix becomes S*W*S^-1 and every skinned or rigid vertex lands at exactly Scale times where it was, at rest and at every clip time.
func RescaleRig(glb []byte, opts RescaleRigOptions) ([]byte, RescaleRigReport, error) {
	s := opts.Scale
	rep := RescaleRigReport{Scale: s}
	if math.IsNaN(s) || math.IsInf(s, 0) || s <= 0 {
		return nil, rep, fmt.Errorf("pose rescale: -scale must be a finite number > 0, got %g", s)
	}
	ed, err := newGLBEditor(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("pose rescale: %w", err)
	}

	// Collect each accessor once with the role that says which of its components are lengths.
	const (
		roleVec  = "vec"
		roleIBM  = "ibm"
		roleNone = ""
	)
	roles := make([]string, len(ed.accessors))
	positions := map[int]bool{}
	claim := func(acc int, role string) error {
		if acc < 0 || acc >= len(roles) {
			return fmt.Errorf("accessor %d out of range", acc)
		}
		if roles[acc] != roleNone && roles[acc] != role {
			return fmt.Errorf("accessor %d is used both as %s and %s data", acc, roles[acc], role)
		}
		roles[acc] = role
		return nil
	}
	for mi, m := range ed.meshes {
		var mesh struct {
			Primitives []struct {
				Attributes map[string]int   `json:"attributes"`
				Targets    []map[string]int `json:"targets"`
			} `json:"primitives"`
		}
		if err := remarshal(m, &mesh); err != nil {
			return nil, rep, fmt.Errorf("pose rescale: mesh %d: %w", mi, err)
		}
		for _, p := range mesh.Primitives {
			if acc, ok := p.Attributes["POSITION"]; ok {
				if err := claim(acc, roleVec); err != nil {
					return nil, rep, fmt.Errorf("pose rescale: mesh %d: %w", mi, err)
				}
				positions[acc] = true
			}
			for _, t := range p.Targets {
				if acc, ok := t["POSITION"]; ok {
					if err := claim(acc, roleVec); err != nil {
						return nil, rep, fmt.Errorf("pose rescale: mesh %d morph target: %w", mi, err)
					}
					rep.MorphTargets++
				}
			}
		}
	}
	for si, sk := range ed.skins {
		raw, ok := sk["inverseBindMatrices"]
		if !ok {
			continue
		}
		var acc int
		if err := json.Unmarshal(raw, &acc); err != nil {
			return nil, rep, fmt.Errorf("pose rescale: skin %d: %w", si, err)
		}
		if err := claim(acc, roleIBM); err != nil {
			return nil, rep, fmt.Errorf("pose rescale: skin %d: %w", si, err)
		}
		rep.Skins++
	}
	for ai, a := range ed.animations {
		var an struct {
			Channels []struct {
				Sampler int `json:"sampler"`
				Target  struct {
					Path string `json:"path"`
				} `json:"target"`
			} `json:"channels"`
			Samplers []struct {
				Output int `json:"output"`
			} `json:"samplers"`
		}
		if err := remarshal(a, &an); err != nil {
			return nil, rep, fmt.Errorf("pose rescale: animation %d: %w", ai, err)
		}
		for _, ch := range an.Channels {
			if ch.Target.Path != "translation" {
				continue
			}
			if ch.Sampler < 0 || ch.Sampler >= len(an.Samplers) {
				return nil, rep, fmt.Errorf("pose rescale: animation %d: sampler %d out of range", ai, ch.Sampler)
			}
			if err := claim(an.Samplers[ch.Sampler].Output, roleVec); err != nil {
				return nil, rep, fmt.Errorf("pose rescale: animation %d: %w", ai, err)
			}
			rep.TranslationChannels++
		}
	}

	rep.PositionAccessors = len(positions)
	written := map[int]bool{}
	for acc, role := range roles {
		if role == roleNone {
			continue
		}
		comps := []int{0, 1, 2}
		if role == roleIBM {
			comps = []int{12, 13, 14}
		}
		if err := ed.scaleFloatAccessor(acc, s, comps, written); err != nil {
			return nil, rep, fmt.Errorf("pose rescale: %w", err)
		}
	}

	for i, n := range ed.nodes {
		if raw, ok := n["matrix"]; ok {
			var m [16]float64
			if err := json.Unmarshal(raw, &m); err != nil {
				return nil, rep, fmt.Errorf("pose rescale: node %d matrix: %w", i, err)
			}
			m[12], m[13], m[14] = m[12]*s, m[13]*s, m[14]*s
			n["matrix"], _ = json.Marshal(m)
			rep.Nodes++
			continue
		}
		if raw, ok := n["translation"]; ok {
			var t [3]float64
			if err := json.Unmarshal(raw, &t); err != nil {
				return nil, rep, fmt.Errorf("pose rescale: node %d translation: %w", i, err)
			}
			n["translation"], _ = json.Marshal([3]float64{t[0] * s, t[1] * s, t[2] * s})
			rep.Nodes++
		}
	}

	if raw, ok := ed.rawDoc["cameras"]; ok {
		var cams []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &cams); err != nil {
			return nil, rep, fmt.Errorf("pose rescale: cameras: %w", err)
		}
		for ci, c := range cams {
			for kind, keys := range map[string][]string{"perspective": {"znear", "zfar"}, "orthographic": {"znear", "zfar", "xmag", "ymag"}} {
				braw, ok := c[kind]
				if !ok {
					continue
				}
				var body map[string]json.RawMessage
				if err := json.Unmarshal(braw, &body); err != nil {
					return nil, rep, fmt.Errorf("pose rescale: camera %d: %w", ci, err)
				}
				for _, key := range keys {
					if err := scaleJSONNumber(body, key, s); err != nil {
						return nil, rep, fmt.Errorf("pose rescale: camera %d %s: %w", ci, key, err)
					}
				}
				c[kind], _ = json.Marshal(body)
			}
		}
		rep.Cameras = len(cams)
		ed.rawDoc["cameras"], _ = json.Marshal(cams)
	}

	if raw, ok := ed.rawDoc["extensions"]; ok {
		var exts map[string]json.RawMessage
		if err := json.Unmarshal(raw, &exts); err != nil {
			return nil, rep, fmt.Errorf("pose rescale: extensions: %w", err)
		}
		if lraw, ok := exts["KHR_lights_punctual"]; ok {
			var lp map[string]json.RawMessage
			if err := json.Unmarshal(lraw, &lp); err != nil {
				return nil, rep, fmt.Errorf("pose rescale: KHR_lights_punctual: %w", err)
			}
			var lights []map[string]json.RawMessage
			if err := json.Unmarshal(lp["lights"], &lights); err == nil {
				for li, l := range lights {
					if err := scaleJSONNumber(l, "range", s); err != nil {
						return nil, rep, fmt.Errorf("pose rescale: light %d range: %w", li, err)
					}
				}
				rep.Lights = len(lights)
				lp["lights"], _ = json.Marshal(lights)
				exts["KHR_lights_punctual"], _ = json.Marshal(lp)
				ed.rawDoc["extensions"], _ = json.Marshal(exts)
			}
		}
	}
	if raw, ok := ed.rawDoc["extensionsUsed"]; ok {
		var used []string
		if err := json.Unmarshal(raw, &used); err == nil {
			for _, u := range used {
				if slices.Contains(rescaleLengthExtensions, u) {
					rep.UnscaledExtensions = append(rep.UnscaledExtensions, u)
				}
			}
		}
	}

	out, err := ed.pack()
	if err != nil {
		return nil, rep, fmt.Errorf("pose rescale: %w", err)
	}
	return out, rep, nil
}

// scaleFloatAccessor multiplies components comps of every element of float accessor acc, and of its sparse values, by s in place, and rescales its min and max. written guards against two accessors aliasing the same bytes.
func (e *glbEditor) scaleFloatAccessor(acc int, s float64, comps []int, written map[int]bool) error {
	var a struct {
		BufferView    *int             `json:"bufferView"`
		ByteOffset    int              `json:"byteOffset"`
		ComponentType int              `json:"componentType"`
		Count         int              `json:"count"`
		Type          string           `json:"type"`
		Sparse        *json.RawMessage `json:"sparse"`
	}
	if err := remarshal(e.accessors[acc], &a); err != nil {
		return fmt.Errorf("accessor %d: %w", acc, err)
	}
	if a.ComponentType != 5126 {
		return fmt.Errorf("accessor %d has component type %d; only float accessors can be rescaled (dequantize the file first)", acc, a.ComponentType)
	}
	width := map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4, "MAT4": 16}[a.Type]
	if width == 0 || slices.Max(comps) >= width {
		return fmt.Errorf("accessor %d has unexpected type %s", acc, a.Type)
	}
	scaleRun := func(bvIdx, byteOffset, count int) error {
		if bvIdx < 0 || bvIdx >= len(e.bufferViews) {
			return fmt.Errorf("accessor %d bufferView %d out of range", acc, bvIdx)
		}
		var bv struct {
			Buffer     int `json:"buffer"`
			ByteOffset int `json:"byteOffset"`
			ByteLength int `json:"byteLength"`
			ByteStride int `json:"byteStride"`
		}
		if err := remarshal(e.bufferViews[bvIdx], &bv); err != nil {
			return err
		}
		if bv.Buffer != 0 {
			return fmt.Errorf("accessor %d lives in external buffer %d", acc, bv.Buffer)
		}
		stride := bv.ByteStride
		if stride == 0 {
			stride = 4 * width
		}
		base := bv.ByteOffset + byteOffset
		if count > 0 && base+(count-1)*stride+4*width > len(e.bin) {
			return fmt.Errorf("accessor %d overruns the BIN chunk", acc)
		}
		for i := range count {
			for _, c := range comps {
				off := base + i*stride + 4*c
				if written[off] {
					return fmt.Errorf("accessor %d shares bytes with another rescaled accessor", acc)
				}
				written[off] = true
				v := math.Float32frombits(binary.LittleEndian.Uint32(e.bin[off:]))
				binary.LittleEndian.PutUint32(e.bin[off:], math.Float32bits(float32(float64(v)*s)))
			}
		}
		return nil
	}
	if a.BufferView != nil {
		if err := scaleRun(*a.BufferView, a.ByteOffset, a.Count); err != nil {
			return err
		}
	}
	if a.Sparse != nil {
		var sp struct {
			Count  int `json:"count"`
			Values struct {
				BufferView int `json:"bufferView"`
				ByteOffset int `json:"byteOffset"`
			} `json:"values"`
		}
		if err := json.Unmarshal(*a.Sparse, &sp); err != nil {
			return fmt.Errorf("accessor %d sparse: %w", acc, err)
		}
		if err := scaleRun(sp.Values.BufferView, sp.Values.ByteOffset, sp.Count); err != nil {
			return err
		}
	}
	for _, key := range []string{"min", "max"} {
		raw, ok := e.accessors[acc][key]
		if !ok {
			continue
		}
		var vals []float64
		if err := json.Unmarshal(raw, &vals); err != nil {
			return fmt.Errorf("accessor %d %s: %w", acc, key, err)
		}
		for _, c := range comps {
			if c < len(vals) {
				vals[c] = float64(float32(vals[c] * s))
			}
		}
		e.accessors[acc][key], _ = json.Marshal(vals)
	}
	return nil
}

// scaleJSONNumber multiplies obj[key] by s when it is present.
func scaleJSONNumber(obj map[string]json.RawMessage, key string, s float64) error {
	raw, ok := obj[key]
	if !ok {
		return nil
	}
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil {
		return err
	}
	obj[key], _ = json.Marshal(v * s)
	return nil
}

// remarshal decodes a raw JSON object map into dst.
func remarshal(src map[string]json.RawMessage, dst any) error {
	b, err := json.Marshal(src)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, dst); err != nil {
		return err
	}
	return nil
}
