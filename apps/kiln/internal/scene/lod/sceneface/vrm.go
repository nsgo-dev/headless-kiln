package sceneface

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// EncodeVRM writes b, a humanoid kiln rig rigged and standing along +Y facing +Z, as a VRM 1.0 binary glTF: VRMC_vrm with o.Meta, the humanoid bones its skin's joints are named for and the preset expressions its morph targets drive, with the settings and custom expressions of the VRMC_vrm in o.Source when it has one, VRMC_springBone from o.Source, and VRMC_materials_mtoon on every material, from its toon shading when it has some and o.Look otherwise.
func EncodeVRM(b *scenemodel.Built, o scenelod.VRMOptions) ([]byte, scenelod.VRMReport, error) {
	rep := scenelod.VRMReport{Bones: map[string]string{}, Expressions: map[string][]string{}}
	sk := scenelod.HumanoidSkin(b)
	if sk == nil {
		return nil, rep, errors.New("vrm: the model has no humanoid skin; rig it with kiln rig")
	}
	if len(o.Meta.Authors) == 0 || strings.TrimSpace(o.Meta.Name) == "" {
		return nil, rep, errors.New("vrm: the meta needs a name and at least one author")
	}
	// Materials by the name the exporter gives them, to read their toon shading back.
	toon := map[string]scenemodel.Material{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			if p.Material.Name != "" {
				toon[p.Material.Name] = p.Material
			}
		}
	}
	glb, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		return nil, rep, err
	}
	doc, bin, err := scenelod.GlbParts(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("vrm: %w", err)
	}
	nodes, err := scenelod.GlbNodeNames(doc)
	if err != nil {
		return nil, rep, fmt.Errorf("vrm: %w", err)
	}

	// Humanoid.
	human := map[string]any{}
	for _, j := range sk.Joints {
		if j == nil {
			continue
		}
		name := scenelod.LowerFirst(j.Name)
		if !slices.Contains(scenelod.VRMHumanBones, name) {
			continue
		}
		if _, dup := human[name]; dup {
			continue
		}
		ni, ok := nodes[j.Name]
		if !ok {
			return nil, rep, fmt.Errorf("vrm: joint %q is not a node of the file", j.Name)
		}
		human[name] = map[string]any{"node": ni}
		rep.Bones[name] = j.Name
	}
	var missing []string
	for _, r := range scenelod.VrmRequiredBones {
		if _, ok := human[r]; !ok {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		return nil, rep, fmt.Errorf("vrm: the skin has no joint for the required bones %s", strings.Join(missing, ", "))
	}

	// Expressions from the morph targets of each mesh node.
	var gmeshes []struct {
		Extras struct {
			TargetNames []string `json:"targetNames"`
		} `json:"extras"`
	}
	if raw, ok := doc["meshes"]; ok {
		if err := json.Unmarshal(raw, &gmeshes); err != nil {
			return nil, rep, fmt.Errorf("vrm: meshes: %w", err)
		}
	}
	var gnodes []struct {
		Mesh *int `json:"mesh"`
	}
	if err := json.Unmarshal(doc["nodes"], &gnodes); err != nil {
		return nil, rep, fmt.Errorf("vrm: nodes: %w", err)
	}
	type bind struct {
		node, index int
		w           float64
	}
	targets := map[string][]bind{}
	var meshNodes []int
	for ni, n := range gnodes {
		if n.Mesh == nil || *n.Mesh < 0 || *n.Mesh >= len(gmeshes) {
			continue
		}
		meshNodes = append(meshNodes, ni)
		for ti, name := range gmeshes[*n.Mesh].Extras.TargetNames {
			targets[name] = append(targets[name], bind{ni, ti, 1})
		}
	}
	preset := map[string]any{}
	for _, e := range scenelod.VRMPresetExpressions {
		var binds []bind
		var used []string
		if bs, ok := targets[e]; ok {
			binds, used = bs, []string{e}
		} else {
			for _, fb := range scenelod.VrmFallbacks[e] {
				for _, bd := range targets[fb.Shape] {
					bd.w = fb.W
					binds = append(binds, bd)
				}
				if len(targets[fb.Shape]) > 0 {
					used = append(used, fb.Shape)
				}
			}
		}
		if len(binds) == 0 {
			if e != "neutral" {
				rep.Missing = append(rep.Missing, e)
			}
			continue
		}
		var mb []any
		for _, bd := range binds {
			mb = append(mb, map[string]any{"node": bd.node, "index": bd.index, "weight": bd.w})
		}
		ex := map[string]any{"morphTargetBinds": mb, "isBinary": false}
		switch e {
		case "happy", "angry", "sad", "relaxed", "surprised":
			// An emotion sets the eyes itself; a blink on top would fight it.
			ex["overrideBlink"] = "block"
		}
		preset[e] = ex
		rep.Expressions[e] = used
	}
	// An avatar kiln import read from a VRM keeps its expressions' settings and its custom expressions, each bound to the morph target of its name.
	settings, customNames := sourceExpressions(o.Source)
	for name, ex := range preset {
		maps.Copy(ex.(map[string]any), settings[name])
	}
	custom := map[string]any{}
	for _, name := range customNames {
		if slices.Contains(scenelod.VRMPresetExpressions, name) || len(targets[name]) == 0 {
			continue
		}
		var mb []any
		for _, bd := range targets[name] {
			mb = append(mb, map[string]any{"node": bd.node, "index": bd.index, "weight": 1})
		}
		ex := map[string]any{"morphTargetBinds": mb, "isBinary": false}
		maps.Copy(ex, settings[name])
		custom[name] = ex
		rep.Expressions[name] = []string{name}
	}

	vrm := map[string]any{
		"specVersion": "1.0",
		"meta":        scenelod.VrmMetaJSON(o.Meta),
		"humanoid":    map[string]any{"humanBones": human},
	}
	if len(preset)+len(custom) > 0 {
		exprs := map[string]any{}
		if len(preset) > 0 {
			exprs["preset"] = preset
		}
		if len(custom) > 0 {
			exprs["custom"] = custom
		}
		vrm["expressions"] = exprs
	}
	if len(meshNodes) > 0 {
		var ann []any
		for _, ni := range meshNodes {
			ann = append(ann, map[string]any{"node": ni, "type": "auto"})
		}
		vrm["firstPerson"] = map[string]any{"meshAnnotations": ann}
	}
	if la := scenemesh.VrmLookAt(b, sk, preset); la != nil {
		vrm["lookAt"] = la
	}
	if err := scenelod.InternalSetGLBExtension(doc, "VRMC_vrm", vrm); err != nil {
		return nil, rep, fmt.Errorf("vrm: %w", err)
	}
	if rep.Materials, err = addMToon(doc, toon, o.Look); err != nil {
		return nil, rep, err
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, rep, err
	}
	out := scenecore1.PackGLB(jb, bin)
	if o.Source != nil {
		var carried bool
		if out, carried, err = scenelod.CarryGLBSpringBones(o.Source, out); err != nil {
			return nil, rep, fmt.Errorf("vrm: %w", err)
		}
		if carried {
			rep.Springs, rep.Colliders = scenelod.SpringCounts(out)
		}
	}
	return out, rep, nil
}

// sourceExpressions reads the expressions of the VRMC_vrm extension of the binary glTF src, as kiln import writes it from a VRM: the settings other than binds of each expression by name (isBinary and the overrides, with the VRM 1.0 defaults for those it leaves out), and the names of the custom ones in order. A src without one has neither.
func sourceExpressions(src []byte) (map[string]map[string]any, []string) {
	doc, _, err := scenelod.GlbParts(src)
	if err != nil {
		return nil, nil
	}
	var exts struct {
		VRM struct {
			Expressions struct {
				Preset map[string]map[string]any `json:"preset"`
				Custom map[string]map[string]any `json:"custom"`
			} `json:"expressions"`
		} `json:"VRMC_vrm"`
	}
	if json.Unmarshal(doc["extensions"], &exts) != nil {
		return nil, nil
	}
	settings := map[string]map[string]any{}
	var custom []string
	for _, group := range []map[string]map[string]any{exts.VRM.Expressions.Preset, exts.VRM.Expressions.Custom} {
		for name, ex := range group {
			// A setting the source leaves out takes the VRM 1.0 default, so it replaces kiln's own default rather than leaving it in place.
			s := map[string]any{"isBinary": false, "overrideBlink": "none", "overrideLookAt": "none", "overrideMouth": "none"}
			for _, k := range vrmExpressionSettings {
				if v, ok := ex[k]; ok {
					s[k] = v
				}
			}
			settings[name] = s
		}
	}
	for name := range exts.VRM.Expressions.Custom {
		custom = append(custom, name)
	}
	slices.Sort(custom)
	return settings, custom
}

// addMToon gives every material of doc a VRMC_materials_mtoon extension: from the toon shading of the scene material of the same name when it has some, else from look; the face decals' material gets no outline. It returns how many materials it wrote.
func addMToon(doc map[string]json.RawMessage, scene map[string]scenemodel.Material, look scenelod.MToonLook) (int, error) {
	var mats []map[string]json.RawMessage
	if raw, ok := doc["materials"]; ok {
		if err := json.Unmarshal(raw, &mats); err != nil {
			return 0, fmt.Errorf("vrm: materials: %w", err)
		}
	}
	for i, m := range mats {
		var name string
		_ = json.Unmarshal(m["name"], &name)
		var pbr struct {
			BaseColorTexture json.RawMessage `json:"baseColorTexture"`
		}
		_ = json.Unmarshal(m["pbrMetallicRoughness"], &pbr)
		l := look
		width, mode := l.Outline, "worldCoordinates"
		toony := l.ShadingToony
		rimMix := 1.0
		if sm, ok := scene[name]; ok {
			if sm.Shading == scenemodel.MaterialToon {
				bands := sm.Toon.Bands
				if bands < render3d.MinToonBands || bands > render3d.MaxToonBands {
					bands = render3d.DefaultToonBands
				}
				// Two bands are a hard cel edge; more soften it.
				toony = math.Max(0.5, 1-0.1*float64(bands-2))
				l.Rim = [3]float64{float64(sm.Toon.Rim), float64(sm.Toon.Rim), float64(sm.Toon.Rim)}
			}
			if sm.HasOutline() {
				l.OutlineColor = [3]float64{scenecore1.InternalLinearToSRGB(float64(sm.OutlineColor.X)), scenecore1.InternalLinearToSRGB(float64(sm.OutlineColor.Y)), scenecore1.InternalLinearToSRGB(float64(sm.OutlineColor.Z))}
				width = float64(sm.OutlineWidth)
				if sm.OutlineScreen {
					// MToon's screen width is a share of the screen's height; NSGo Game's is pixels, taken at 1080.
					mode, width = "screenCoordinates", float64(sm.OutlineWidth)/1080
				}
			}
		}
		if isCodeFaceMaterial(name) {
			// The lids and the mouth lie on the face; an outline would ring them on it.
			mode, width = "none", 0
		}
		if width <= 0 {
			mode = "none"
		}
		mt := map[string]any{
			"specVersion":                     "1.0",
			"transparentWithZWrite":           false,
			"renderQueueOffsetNumber":         0,
			"shadeColorFactor":                scenelod.Srgb3ToLinear(l.Shade),
			"shadingShiftFactor":              l.ShadingShift,
			"shadingToonyFactor":              scenelod.R6s(toony),
			"giEqualizationFactor":            0.9,
			"matcapFactor":                    []float64{0, 0, 0},
			"parametricRimColorFactor":        scenelod.Srgb3ToLinear(l.Rim),
			"parametricRimFresnelPowerFactor": 5.0,
			"parametricRimLiftFactor":         0.0,
			"rimLightingMixFactor":            rimMix,
			"outlineWidthMode":                mode,
			"outlineWidthFactor":              scenelod.R6s(width),
			"outlineColorFactor":              scenelod.Srgb3ToLinear(l.OutlineColor),
			"outlineLightingMixFactor":        1.0,
		}
		if len(pbr.BaseColorTexture) > 0 {
			mt["shadeMultiplyTexture"] = pbr.BaseColorTexture
		}
		exts := map[string]json.RawMessage{}
		if raw, ok := m["extensions"]; ok {
			if err := json.Unmarshal(raw, &exts); err != nil {
				return 0, fmt.Errorf("vrm: material %d extensions: %w", i, err)
			}
		}
		raw, _ := json.Marshal(mt)
		exts["VRMC_materials_mtoon"] = raw
		m["extensions"], _ = json.Marshal(exts)
		mats[i] = m
	}
	if len(mats) > 0 {
		if err := scenelod.UseGLBExtension(doc, "VRMC_materials_mtoon"); err != nil {
			return 0, err
		}
		raw, err := json.Marshal(mats)
		if err != nil {
			return 0, err
		}
		doc["materials"] = raw
	}
	return len(mats), nil
}
