// Package linkbuild is kiln link's build: it makes a link file's .glb from its source and overrides, and records in it the stamp that says when it is out of date. Every link is rebuilt from its source, so a change to the source reaches all of them while each keeps its overrides.
package linkbuild

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/assetlink"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
)

// Schema names what Apply makes of a source and its overrides; it changes whenever Apply's output for the same inputs changes, so every link rebuilds once.
const Schema = "kiln-link-v1"

// StampKey is the key of the output's asset.extras that holds its Stamp.
const StampKey = "kilnLink"

// Stamp is what a built link records about the inputs it was built from: the output is up to date while they are unchanged.
type Stamp struct {
	Schema string `json:"schema"`
	// Link is File.OverridesHash of the link file.
	Link string `json:"link"`
	// Source is the SHA-256 of the source file's bytes.
	Source string `json:"source"`
}

// NewStamp returns the stamp of f built from source, the source file's bytes.
func NewStamp(f *assetlink.File, source []byte) Stamp {
	sum := sha256.Sum256(source)
	return Stamp{Schema: Schema, Link: f.OverridesHash(), Source: hex.EncodeToString(sum[:])}
}

// Why a link is rebuilt.
const (
	ReasonForced        = "forced"
	ReasonOutputMissing = "output-missing"
	ReasonUnstamped     = "output-unstamped"
	ReasonKilnChanged   = "kiln-changed"
	ReasonLinkChanged   = "link-changed"
	ReasonSourceChanged = "source-changed"
)

// Outdated returns why out, the file a link wrote before or nil when there is none, must be rebuilt to match want, or "" when it is up to date.
func Outdated(out []byte, want Stamp) string {
	if out == nil {
		return ReasonOutputMissing
	}
	have, ok := ReadStamp(out)
	switch {
	case !ok:
		return ReasonUnstamped
	case have.Schema != want.Schema:
		return ReasonKilnChanged
	case have.Link != want.Link:
		return ReasonLinkChanged
	case have.Source != want.Source:
		return ReasonSourceChanged
	}
	return ""
}

// ReadStamp returns the stamp glb, a binary glTF, carries, and whether it carries one.
func ReadStamp(glb []byte) (Stamp, bool) {
	js, _, err := mediatexpack.SplitGLB("", glb)
	if err != nil {
		return Stamp{}, false
	}
	var doc struct {
		Asset struct {
			Extras map[string]json.RawMessage `json:"extras"`
		} `json:"asset"`
	}
	if json.Unmarshal(js, &doc) != nil {
		return Stamp{}, false
	}
	raw, ok := doc.Asset.Extras[StampKey]
	if !ok {
		return Stamp{}, false
	}
	var s Stamp
	if json.Unmarshal(raw, &s) != nil || s.Schema == "" {
		return Stamp{}, false
	}
	return s, true
}

// OverrideError is an override the source cannot take, such as a variant, material slot or morph target it does not have.
type OverrideError struct {
	// Field is the link file's key that holds the override, as a loaderr path.
	Field   string
	Message string
	Fix     string
}

func (e *OverrideError) Error() string { return e.Message }

// Applied says what Apply changed.
type Applied struct {
	Variant string `json:"variant,omitempty"`
	// Materials are the material slots an override changed, in slot order.
	Materials []string `json:"materials,omitempty"`
	// Morphs are the morph targets given weights, by name, with how many meshes have each.
	Morphs []MorphUse `json:"morphs,omitempty"`
	// Transformed is whether a transform node now holds the scenes' root nodes.
	Transformed bool `json:"transformed,omitempty"`
}

// MorphUse is one morph target a link weights.
type MorphUse struct {
	Name   string  `json:"name"`
	Weight float64 `json:"weight"`
	Meshes int     `json:"meshes"`
}

// Apply builds the link f from source, a binary glTF: it selects the variant, applies the material overrides in order, sets the morph weights and wraps the scenes' roots in the transform, then records stamp in asset.extras. name names the transform node. The same source, overrides, name and stamp give the same bytes. An override the source cannot take is an *OverrideError.
func Apply(source []byte, f *assetlink.File, name string, stamp Stamp) ([]byte, Applied, error) {
	var ap Applied
	if len(source) < 4 || binary.LittleEndian.Uint32(source) != 0x46546C67 {
		return nil, ap, errors.New("the source is not a binary glTF (.glb) file")
	}
	data := source
	if f.Variant != "" {
		out, err := authorbuild.SelectGLBVariant(data, f.Variant)
		var ve *authorbuild.VariantError
		if errors.As(err, &ve) {
			fix := "name one of the source's variants"
			if len(ve.Available) == 0 {
				fix = "remove variant, or add variants to the source with kiln matswap -variant"
			}
			return nil, ap, &OverrideError{Field: "variant", Message: ve.Error(), Fix: fix}
		}
		if err != nil {
			return nil, ap, err
		}
		data, ap.Variant = out, f.Variant
	}
	changed := map[int]string{}
	for i, m := range f.Materials {
		out, rep, err := authorbuild.SwapGLBMaterials(data, matSwapOptions(m))
		if err != nil {
			if !selectsNothing(err) {
				return nil, ap, &OverrideError{Field: loaderr.Join("materials", i), Message: fmt.Sprintf("material override %d: %v", i, err), Fix: assetlink.FixDoc}
			}
			fix := "remove the override; the source has no materials"
			if list, lerr := authorbuild.ListGLBMaterials(data); lerr == nil && len(list.Slots) > 0 {
				names := make([]string, len(list.Slots))
				for j, s := range list.Slots {
					names[j] = s.Name
				}
				fix = "pick among the source's slots: " + strings.Join(names, ", ")
			}
			return nil, ap, &OverrideError{Field: loaderr.Join("materials", i, "slot"), Message: fmt.Sprintf("material override %d: %v", i, err), Fix: fix}
		}
		for _, s := range rep.Slots {
			if s.Modified {
				changed[s.Index] = s.Name
			}
		}
		data = out
	}
	for _, i := range slices.Sorted(maps.Keys(changed)) {
		ap.Materials = append(ap.Materials, changed[i])
	}

	js, bin, err := mediatexpack.SplitGLB("", data)
	if err != nil {
		return nil, ap, err
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(js, &doc); err != nil {
		return nil, ap, fmt.Errorf("decode glTF JSON: %w", err)
	}
	if err := checkEmbedded(doc); err != nil {
		return nil, ap, err
	}
	if len(f.Morphs) > 0 {
		if ap.Morphs, err = setMorphs(data, doc, f.Morphs); err != nil {
			return nil, ap, err
		}
	}
	if t := f.Transform; t != nil && !identity(t) {
		if err := wrapRoots(doc, name, t); err != nil {
			return nil, ap, err
		}
		ap.Transformed = true
	}
	if err := setStamp(doc, stamp); err != nil {
		return nil, ap, err
	}
	out, err := json.Marshal(doc)
	if err != nil {
		return nil, ap, fmt.Errorf("encode glTF JSON: %w", err)
	}
	return scenecore1.PackGLB(out, bin), ap, nil
}

// selectsNothing reports whether err is kiln matswap's error for a slot selector that picks no slot.
func selectsNothing(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "no material slot matched") || strings.Contains(msg, "out of range") || strings.Contains(msg, "no materials to match")
}

// checkEmbedded refuses a source that keeps buffers or images in other files, since their relative paths would not hold beside the output.
func checkEmbedded(doc map[string]json.RawMessage) error {
	for _, key := range []string{"buffers", "images"} {
		var items []struct {
			URI string `json:"uri"`
		}
		if raw, ok := doc[key]; ok {
			if err := json.Unmarshal(raw, &items); err != nil {
				return fmt.Errorf("decode glTF %s: %w", key, err)
			}
		}
		for _, it := range items {
			if it.URI != "" && !strings.HasPrefix(it.URI, "data:") {
				return fmt.Errorf("the source keeps %s outside the .glb, which the output could not find; embed its buffers and images in the .glb", it.URI)
			}
		}
	}
	return nil
}

// identity reports whether t leaves the model where it is.
func identity(t *assetlink.Transform) bool {
	return t.Pos == [3]float64{} && t.Rot == [3]float64{} && (t.Scale == nil || *t.Scale == [3]float64{1, 1, 1})
}

// setMorphs sets the default weight of each named morph target on every mesh of doc, the JSON of glb, that has one, and on the nodes drawing such a mesh that set weights of their own, which glTF puts before the mesh's.
func setMorphs(glb []byte, doc map[string]json.RawMessage, weights map[string]float64) ([]MorphUse, error) {
	parsed, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, fmt.Errorf("read the source's morph targets: %w", err)
	}
	var meshes []map[string]json.RawMessage
	if err := unmarshalKey(doc, "meshes", &meshes); err != nil {
		return nil, err
	}
	var nodes []map[string]json.RawMessage
	if err := unmarshalKey(doc, "nodes", &nodes); err != nil {
		return nil, err
	}
	if len(meshes) != len(parsed.Meshes) {
		return nil, fmt.Errorf("the source has %d meshes, but %d were read", len(meshes), len(parsed.Meshes))
	}
	names := slices.Sorted(maps.Keys(weights))
	uses := make([]MorphUse, len(names))
	var available []string
	for mi, pm := range parsed.Meshes {
		targets := pm.MorphTargetNames()
		var set map[int]float64
		for ti, tn := range targets {
			if tn != "" && !slices.Contains(available, tn) {
				available = append(available, tn)
			}
			if w, ok := weights[tn]; ok && tn != "" {
				if set == nil {
					set = map[int]float64{}
				}
				set[ti] = w
				uses[slices.Index(names, tn)].Meshes++
			}
		}
		if set == nil {
			continue
		}
		if err := setWeights(meshes[mi], len(targets), set); err != nil {
			return nil, fmt.Errorf("mesh %d: %w", mi, err)
		}
		for ni, n := range nodes {
			var m *int
			if raw, ok := n["mesh"]; ok && json.Unmarshal(raw, &m) == nil && m != nil && *m == mi {
				if _, own := n["weights"]; own {
					if err := setWeights(nodes[ni], len(targets), set); err != nil {
						return nil, fmt.Errorf("node %d: %w", ni, err)
					}
				}
			}
		}
	}
	for i, n := range names {
		uses[i].Name, uses[i].Weight = n, weights[n]
		if uses[i].Meshes == 0 {
			slices.Sort(available)
			fix := "remove morphs; the source has no named morph targets"
			if len(available) > 0 {
				fix = "name one of the source's morph targets: " + strings.Join(available, ", ")
			}
			return nil, &OverrideError{Field: loaderr.Join("morphs", n), Message: fmt.Sprintf("no mesh of the source has a morph target named %q", n), Fix: fix}
		}
	}
	if err := marshalKey(doc, "meshes", meshes); err != nil {
		return nil, err
	}
	if len(nodes) > 0 {
		if err := marshalKey(doc, "nodes", nodes); err != nil {
			return nil, err
		}
	}
	return uses, nil
}

// setWeights sets obj's weights, n of them, to set at the indices it names, keeping the others (0 where it had none).
func setWeights(obj map[string]json.RawMessage, n int, set map[int]float64) error {
	w := make([]float64, n)
	if raw, ok := obj["weights"]; ok {
		var old []float64
		if err := json.Unmarshal(raw, &old); err != nil {
			return fmt.Errorf("decode weights: %w", err)
		}
		copy(w, old)
	}
	for i, v := range set {
		w[i] = v
	}
	raw, err := json.Marshal(w)
	if err != nil {
		return err
	}
	obj["weights"] = raw
	return nil
}

// wrapRoots adds a node named name with t's transform to doc and makes it the only root of every scene, holding the scene's former roots.
func wrapRoots(doc map[string]json.RawMessage, name string, t *assetlink.Transform) error {
	var nodes []json.RawMessage
	if err := unmarshalKey(doc, "nodes", &nodes); err != nil {
		return err
	}
	var scenes []map[string]json.RawMessage
	if err := unmarshalKey(doc, "scenes", &scenes); err != nil {
		return err
	}
	if len(scenes) == 0 {
		return errors.New("the source has no scene to place")
	}
	owner := map[int]int{}
	for si, s := range scenes {
		var roots []int
		if raw, ok := s["nodes"]; ok {
			if err := json.Unmarshal(raw, &roots); err != nil {
				return fmt.Errorf("decode scene %d nodes: %w", si, err)
			}
		}
		for _, r := range roots {
			if prev, ok := owner[r]; ok {
				return fmt.Errorf("node %d is a root of scenes %d and %d, which one transform node cannot hold", r, prev, si)
			}
			owner[r] = si
		}
		q := math3d.QuatFromEuler(float32(t.Rot[0]), float32(t.Rot[1]), float32(t.Rot[2]))
		node := map[string]any{"name": name, "children": roots}
		if t.Pos != [3]float64{} {
			node["translation"] = t.Pos
		}
		if t.Rot != [3]float64{} {
			node["rotation"] = [4]float32{q.X, q.Y, q.Z, q.W}
		}
		if t.Scale != nil && *t.Scale != [3]float64{1, 1, 1} {
			node["scale"] = *t.Scale
		}
		if len(roots) == 0 {
			delete(node, "children")
		}
		raw, err := json.Marshal(node)
		if err != nil {
			return err
		}
		nodes = append(nodes, raw)
		idx, err := json.Marshal([]int{len(nodes) - 1})
		if err != nil {
			return err
		}
		s["nodes"] = idx
	}
	if err := marshalKey(doc, "nodes", nodes); err != nil {
		return err
	}
	return marshalKey(doc, "scenes", scenes)
}

// setStamp records s in doc's asset.extras, keeping any other extras.
func setStamp(doc map[string]json.RawMessage, s Stamp) error {
	var asset map[string]json.RawMessage
	if err := unmarshalKey(doc, "asset", &asset); err != nil {
		return err
	}
	if asset == nil {
		return errors.New("the source has no glTF asset object")
	}
	extras := map[string]json.RawMessage{}
	if raw, ok := asset["extras"]; ok && !bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		if err := json.Unmarshal(raw, &extras); err != nil {
			return fmt.Errorf("the source's asset.extras is not an object, so the link cannot record its stamp there: %w", err)
		}
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	extras[StampKey] = raw
	if asset["extras"], err = json.Marshal(extras); err != nil {
		return err
	}
	return marshalKey(doc, "asset", asset)
}

func unmarshalKey(doc map[string]json.RawMessage, key string, v any) error {
	raw, ok := doc[key]
	if !ok {
		return nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("decode glTF %s: %w", key, err)
	}
	return nil
}

func marshalKey(doc map[string]json.RawMessage, key string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode glTF %s: %w", key, err)
	}
	doc[key] = raw
	return nil
}

// matSwapOptions returns m as kiln matswap's options.
func matSwapOptions(m assetlink.Material) authorbuild.MatSwapOptions {
	o := authorbuild.MatSwapOptions{
		Slot:          m.Slot,
		Preset:        authorbuild.MatSwapPreset(m.Preset),
		Color:         m.Color,
		Tint:          m.Tint,
		Emissive:      m.Emissive,
		AlphaMode:     m.AlphaMode,
		StripTextures: m.StripTextures,
	}
	if m.Alpha != nil {
		o.Alpha, o.HasAlpha = *m.Alpha, true
	}
	if m.Metallic != nil {
		o.Metallic, o.HasMetallic = *m.Metallic, true
	}
	if m.Roughness != nil {
		o.Roughness, o.HasRoughness = *m.Roughness, true
	}
	if m.EmissiveStrength != nil {
		o.EmissiveStrength, o.HasEmissiveStrength = *m.EmissiveStrength, true
	}
	if m.DoubleSided != nil {
		o.DoubleSided, o.HasDoubleSided = *m.DoubleSided, true
	}
	return o
}
