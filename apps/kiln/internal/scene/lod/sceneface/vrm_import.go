package sceneface

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/gltfvalidate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// vrm0Presets maps the blend shape presets of VRM 0.x to the preset expressions of VRM 1.0.
var vrm0Presets = map[string]string{
	"neutral": "neutral", "a": "aa", "i": "ih", "u": "ou", "e": "ee", "o": "oh",
	"blink": "blink", "blink_l": "blinkLeft", "blink_r": "blinkRight",
	"joy": "happy", "angry": "angry", "sorrow": "sad", "fun": "relaxed", "surprised": "surprised",
	"lookup": "lookUp", "lookdown": "lookDown", "lookleft": "lookLeft", "lookright": "lookRight",
}

// vrm0Bones maps the human bones VRM 1.0 renamed: VRM 0.x's thumb starts at its proximal joint, VRM 1.0's at its metacarpal.
var vrm0Bones = map[string]string{
	"leftThumbProximal": "leftThumbMetacarpal", "leftThumbIntermediate": "leftThumbProximal",
	"rightThumbProximal": "rightThumbMetacarpal", "rightThumbIntermediate": "rightThumbProximal",
}

// vrmExpressionSettings are the settings of a VRM 1.0 expression other than its binds, which an import keeps.
var vrmExpressionSettings = []string{"isBinary", "overrideBlink", "overrideLookAt", "overrideMouth"}

// The spring settings UniVRM gives a VRM 0.x bone group that leaves one out.
const (
	vrm0Stiffness = 1.0
	vrm0Drag      = 0.4
	vrm0HitRadius = 0.02
)

// vrmGLB is a binary glTF being rewritten in place: its JSON document, the lists ImportVRM edits as generic objects, and its BIN chunk.
type vrmGLB struct {
	doc       map[string]json.RawMessage
	bin       []byte
	nodes     []map[string]any
	meshes    []map[string]any
	accessors []map[string]any
	views     []map[string]any
	buffers   []map[string]any
	skins     []map[string]any
	anims     []map[string]any
	// grown holds the morph target counts, before and after, of each mesh bakeExpressions added targets to.
	grown map[int][2]int
}

// vrmExpression is one expression read from a VRM: its morph target binds and the settings it keeps.
type vrmExpression struct {
	name     string
	preset   bool
	binds    []vrmBind
	settings map[string]any
}

// vrmBind is one morph target an expression sets: target of mesh, at weight from 0 to 1.
type vrmBind struct {
	mesh, target int
	weight       float64
}

// ImportVRM turns a VRM 0.x or 1.0 avatar, a binary glTF, into the .glb kiln works on and kiln vrm writes back as a VRM 1.0. The nodes of the humanoid bones take the role names kiln rig gives a humanoid's joints (Hips, LeftUpperArm), so kiln's humanoid tools and kiln vrm find them, and each expression is baked into a morph target named for it on every mesh it moves (a VRM 0.x preset under its VRM 1.0 name), as kiln mesh -add-shapes vrm names them. A VRM 0.x avatar, which faces -Z, is turned to face +Z, and its secondaryAnimation springs and sphere colliders become a VRMC_springBone setup, each bone group's root and the joints below it a chain per branch; a VRM 1.0 avatar keeps its VRMC_springBone as it is. The output's VRMC_vrm carries the humanoid, the expressions bound to their baked targets with their binary and override settings, and the meta, a VRM 0.x one migrated to VRM 1.0's licence terms. What a morph target cannot hold, such as an expression's material colour binds, is left out and reported, as are the meta, first-person and look-at settings, which kiln vrm writes anew rather than reading back.
func ImportVRM(data []byte) ([]byte, scenelod.VRMImportReport, error) {
	rep := scenelod.VRMImportReport{Bones: map[string]string{}, Expressions: []string{}}
	fail := func(err error) ([]byte, scenelod.VRMImportReport, error) {
		return nil, rep, fmt.Errorf("vrm import: %w", err)
	}
	g, err := readVRMGLB(data)
	if err != nil {
		return fail(err)
	}
	exts := map[string]json.RawMessage{}
	if raw, ok := g.doc["extensions"]; ok {
		if err := json.Unmarshal(raw, &exts); err != nil {
			return fail(fmt.Errorf("extensions: %w", err))
		}
	}
	if exts["VRMC_vrm"] == nil && exts["VRM"] == nil {
		return fail(errors.New("the file has neither the VRMC_vrm extension of a VRM 1.0 avatar nor the VRM extension of a VRM 0.x one"))
	}
	if exts["VRMC_vrm"] == nil {
		if err := g.refuseCompressed(); err != nil {
			return fail(err)
		}
	}
	gd, err := modelfile.Load(data, nil)
	if err != nil {
		return fail(err)
	}
	if len(gd.Meshes) != len(g.meshes) {
		return fail(fmt.Errorf("the loader read %d meshes of the file's %d", len(gd.Meshes), len(g.meshes)))
	}
	var (
		vrm, v0 map[string]any
		human   map[string]int
		exprs   []vrmExpression
	)
	if raw := exts["VRMC_vrm"]; raw != nil {
		rep.Version = "1.0"
		if err := json.Unmarshal(raw, &vrm); err != nil || vrm == nil {
			return fail(fmt.Errorf("VRMC_vrm must be an object: %v", err))
		}
		if human, err = g.vrm1Humanoid(vrm); err != nil {
			return fail(err)
		}
		if exprs, err = g.vrm1Expressions(vrm, &rep); err != nil {
			return fail(err)
		}
		if exts["VRM"] != nil {
			rep.Dropped = append(rep.Dropped, scenelod.VRMDropped{Kind: "VRM", Target: "VRM", Detail: "the file also has a VRM 0.x extension; its VRMC_vrm is read and the VRM 0.x one left out"})
		}
		for _, k := range []string{"firstPerson", "lookAt"} {
			if len(jsonObject(vrm[k])) > 0 {
				rep.Dropped = append(rep.Dropped, scenelod.VRMDropped{Kind: k, Target: "VRMC_vrm", Detail: fmt.Sprintf("the %s settings stay in the .glb, but kiln vrm writes its own", k)})
			}
		}
	} else {
		rep.Version = "0.x"
		if err := json.Unmarshal(exts["VRM"], &v0); err != nil || v0 == nil {
			return fail(fmt.Errorf("VRM must be an object: %v", err))
		}
		if len(g.anims) > 0 {
			// VRM 0.x defines no animations; turning them is left to a tool that knows what they drive.
			return fail(errors.New("a VRM 0.x file with animations is not supported; remove them or convert the avatar to VRM 1.0 first"))
		}
		if human, err = g.vrm0Humanoid(v0); err != nil {
			return fail(err)
		}
		if exprs, err = g.vrm0Expressions(v0, &rep); err != nil {
			return fail(err)
		}
		if mp := jsonList(v0["materialProperties"]); len(mp) > 0 {
			rep.Dropped = append(rep.Dropped, scenelod.VRMDropped{Kind: "materialProperties", Target: "VRM", Detail: fmt.Sprintf("the %d VRM 0.x MToon material settings are left out; the materials keep their glTF colours and textures, and kiln vrm writes MToon anew", len(mp))})
		}
		if fp := jsonObject(v0["firstPerson"]); len(fp) > 0 {
			rep.Dropped = append(rep.Dropped, scenelod.VRMDropped{Kind: "firstPerson", Target: "VRM", Detail: "the VRM 0.x first-person mesh annotations and look-at settings are left out; kiln vrm writes its own"})
		}
		vrm = map[string]any{"specVersion": "1.0", "meta": migrateVRM0Meta(jsonObject(v0["meta"]))}
	}
	if meta := jsonObject(vrm["meta"]); len(meta) > 0 {
		target, by := "VRMC_vrm", ""
		if v0 != nil {
			target = "VRM"
		}
		if authors := metaAuthors(meta); len(authors) > 0 {
			by = ", by " + strings.Join(authors, ", ") + ","
		}
		rep.Dropped = append(rep.Dropped, scenelod.VRMDropped{Kind: "meta", Target: target, Detail: "the avatar's meta" + by + " stays in the .glb, but kiln vrm writes the meta its flags give; pass the original name, authors and licence terms with -name, -author, -avatar-permission, -commercial, -redistribute, -modification and -other-license"})
	}
	written, err := g.bakeExpressions(gd, exprs, &rep)
	if err != nil {
		return fail(err)
	}
	if err := g.widenWeights(gd); err != nil {
		return fail(err)
	}
	humanBones := g.nameHumanBones(human, &rep)
	vrm["humanoid"] = map[string]any{"humanBones": humanBones}
	if len(written) > 0 {
		vrm["expressions"] = written
	} else {
		delete(vrm, "expressions")
	}
	if v0 != nil {
		sb, err := g.vrm0Springs(v0)
		if err != nil {
			return fail(err)
		}
		if sb != nil {
			raw, err := json.Marshal(sb)
			if err != nil {
				return fail(err)
			}
			exts[gltf.ExtVRMCSpringBone] = raw
		}
		// The baked targets are turned with the rest, so they are baked first.
		if err := g.turn(); err != nil {
			return fail(err)
		}
		rep.Turned = true
	}
	raw, err := json.Marshal(vrm)
	if err != nil {
		return fail(err)
	}
	exts["VRMC_vrm"] = raw
	// pack drops VRM from extensionsUsed, so the VRM 0.x object goes too, whichever version was read.
	delete(exts, "VRM")
	out, err := g.pack(exts)
	if err != nil {
		return fail(err)
	}
	if err := checkVRMOutput(data, out, &rep); err != nil {
		return fail(err)
	}
	// The output is what NSGo Game loads, springs and all, or the import fails here rather than in a later command.
	od, err := modelfile.Load(out, nil)
	if err != nil {
		return fail(fmt.Errorf("the converted file does not load: %w", err))
	}
	sb, err := od.SpringBone()
	if err != nil {
		return fail(fmt.Errorf("the converted springs do not load: %w", err))
	}
	if sb != nil {
		rep.Springs, rep.Colliders = len(sb.Springs), len(sb.Colliders)
	}
	return out, rep, nil
}

// readVRMGLB splits a binary glTF into the lists ImportVRM edits.
func readVRMGLB(data []byte) (*vrmGLB, error) {
	doc, bin, err := scenelod.GlbParts(data)
	if err != nil {
		return nil, err
	}
	g := &vrmGLB{doc: doc, bin: slices.Clone(bin)}
	for key, dst := range map[string]*[]map[string]any{
		"nodes": &g.nodes, "meshes": &g.meshes, "accessors": &g.accessors, "bufferViews": &g.views,
		"buffers": &g.buffers, "skins": &g.skins, "animations": &g.anims,
	} {
		if raw, ok := doc[key]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				return nil, fmt.Errorf("%s: %w", key, err)
			}
			// A null entry decodes to a nil map, which the edits below would write into.
			if i := slices.IndexFunc(*dst, func(m map[string]any) bool { return m == nil }); i >= 0 {
				return nil, fmt.Errorf("%s[%d] is not an object", key, i)
			}
		}
	}
	if len(g.buffers) > 0 {
		if _, external := g.buffers[0]["uri"]; external {
			return nil, errors.New("buffer 0 is an external file; a VRM keeps its data in the binary chunk")
		}
	}
	return g, nil
}

// pack writes the edited lists, the extensions exts and the grown BIN chunk back into a binary glTF.
func (g *vrmGLB) pack(exts map[string]json.RawMessage) ([]byte, error) {
	if len(g.buffers) == 0 {
		g.buffers = []map[string]any{{}}
	}
	g.buffers[0]["byteLength"] = len(g.bin)
	for key, v := range map[string][]map[string]any{
		"nodes": g.nodes, "meshes": g.meshes, "accessors": g.accessors, "bufferViews": g.views,
		"buffers": g.buffers, "skins": g.skins, "animations": g.anims,
	} {
		if len(v) == 0 {
			continue
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		g.doc[key] = raw
	}
	var used []string
	if raw, ok := g.doc["extensionsUsed"]; ok {
		if err := json.Unmarshal(raw, &used); err != nil {
			return nil, fmt.Errorf("extensionsUsed: %w", err)
		}
	}
	used = slices.DeleteFunc(used, func(s string) bool { return s == "VRM" })
	for _, name := range []string{"VRMC_vrm", gltf.ExtVRMCSpringBone} {
		if exts[name] != nil && !slices.Contains(used, name) {
			used = append(used, name)
		}
	}
	var err error
	if g.doc["extensionsUsed"], err = json.Marshal(used); err != nil {
		return nil, err
	}
	if g.doc["extensions"], err = json.Marshal(exts); err != nil {
		return nil, err
	}
	jb, err := json.Marshal(g.doc)
	if err != nil {
		return nil, err
	}
	return scenecore1.PackGLB(jb, g.bin), nil
}

// vrm1Humanoid reads VRMC_vrm's humanoid: the node of each human bone.
func (g *vrmGLB) vrm1Humanoid(vrm map[string]any) (map[string]int, error) {
	human := map[string]int{}
	for role, v := range jsonObject(jsonObject(vrm["humanoid"])["humanBones"]) {
		ni, ok := jsonInt(jsonObject(v)["node"])
		if !ok {
			return nil, fmt.Errorf("human bone %q has no node", role)
		}
		human[role] = ni
	}
	return human, g.checkHumanoid(human)
}

// vrm0Humanoid reads a VRM 0.x humanoid under VRM 1.0's bone names.
func (g *vrmGLB) vrm0Humanoid(v0 map[string]any) (map[string]int, error) {
	human := map[string]int{}
	for _, v := range jsonList(jsonObject(v0["humanoid"])["humanBones"]) {
		hb := jsonObject(v)
		role, _ := hb["bone"].(string)
		ni, ok := jsonInt(hb["node"])
		if role == "" || !ok {
			continue
		}
		if r, renamed := vrm0Bones[role]; renamed {
			role = r
		}
		human[role] = ni
	}
	return human, g.checkHumanoid(human)
}

func (g *vrmGLB) checkHumanoid(human map[string]int) error {
	if len(human) == 0 {
		return errors.New("the humanoid names no bones")
	}
	for role, ni := range human {
		if ni < 0 || ni >= len(g.nodes) {
			return fmt.Errorf("human bone %q is on node %d, out of the file's %d", role, ni, len(g.nodes))
		}
	}
	return nil
}

// nameHumanBones gives each human bone's node the bone's role name, renaming another node already named so, and returns VRMC_vrm's humanBones for them.
func (g *vrmGLB) nameHumanBones(human map[string]int, rep *scenelod.VRMImportReport) map[string]any {
	out := map[string]any{}
	named := map[int]bool{}
	for _, role := range scenelod.VRMHumanBones {
		ni, ok := human[role]
		if !ok || named[ni] {
			continue
		}
		named[ni] = true
		out[role] = map[string]any{"node": ni}
		old, _ := g.nodes[ni]["name"].(string)
		rep.Bones[role] = old
		want := upperFirst(role)
		if old == want {
			continue
		}
		for i, n := range g.nodes {
			if i != ni && n["name"] == want {
				n["name"] = g.uniqueNodeName(want)
			}
		}
		g.nodes[ni]["name"] = want
	}
	return out
}

// uniqueNodeName is base with the first .001, .002 ... suffix no node has.
func (g *vrmGLB) uniqueNodeName(base string) string {
	names := make([]string, 0, len(g.nodes))
	for _, n := range g.nodes {
		s, _ := n["name"].(string)
		names = append(names, s)
	}
	return uniqueName(names, base)
}

func uniqueName(taken []string, base string) string {
	for i := 1; ; i++ {
		s := fmt.Sprintf("%s.%03d", base, i)
		if !slices.Contains(taken, s) {
			return s
		}
	}
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// vrm1Expressions reads VRMC_vrm's preset expressions, in VRM 1.0's order, then its custom ones by name.
func (g *vrmGLB) vrm1Expressions(vrm map[string]any, rep *scenelod.VRMImportReport) ([]vrmExpression, error) {
	ex := jsonObject(vrm["expressions"])
	preset, custom := jsonObject(ex["preset"]), jsonObject(ex["custom"])
	var out []vrmExpression
	read := func(name string, v any, isPreset bool) error {
		e := jsonObject(v)
		x := vrmExpression{name: name, preset: isPreset, settings: map[string]any{}}
		for _, k := range vrmExpressionSettings {
			if s, ok := e[k]; ok {
				x.settings[k] = s
			}
		}
		for i, b := range jsonList(e["morphTargetBinds"]) {
			bm := jsonObject(b)
			ni, ok := jsonInt(bm["node"])
			if !ok || ni < 0 || ni >= len(g.nodes) {
				return fmt.Errorf("expression %q bind %d names no node of the file", name, i)
			}
			mi, ok := jsonInt(g.nodes[ni]["mesh"])
			if !ok {
				return fmt.Errorf("expression %q bind %d is on node %d, which has no mesh", name, i, ni)
			}
			ti, ok := jsonInt(bm["index"])
			if !ok {
				return fmt.Errorf("expression %q bind %d has no index", name, i)
			}
			x.binds = append(x.binds, vrmBind{mesh: mi, target: ti, weight: jsonNumber(bm["weight"], 0)})
		}
		if len(jsonList(e["materialColorBinds"]))+len(jsonList(e["textureTransformBinds"])) > 0 {
			rep.Dropped = append(rep.Dropped, scenelod.VRMDropped{Kind: "materialBinds", Target: name, Detail: "the expression's material colour and texture transform binds are left out; a morph target holds only its shape"})
		}
		out = append(out, x)
		return nil
	}
	for _, name := range scenelod.VRMPresetExpressions {
		if v, ok := preset[name]; ok {
			if err := read(name, v, true); err != nil {
				return nil, err
			}
		}
	}
	for _, name := range sortedKeys(preset) {
		if !slices.Contains(scenelod.VRMPresetExpressions, name) {
			rep.Dropped = append(rep.Dropped, scenelod.VRMDropped{Kind: "expression", Target: name, Detail: "not one of VRM 1.0's preset expressions"})
		}
	}
	for _, name := range sortedKeys(custom) {
		if slices.Contains(scenelod.VRMPresetExpressions, name) || name == "" {
			rep.Dropped = append(rep.Dropped, scenelod.VRMDropped{Kind: "expression", Target: name, Detail: "a custom expression may not take a preset's name"})
			continue
		}
		if err := read(name, custom[name], false); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// vrm0Expressions reads a VRM 0.x blendShapeMaster: each group under its VRM 1.0 preset name, or its own name when it has no preset, presets first in VRM 1.0's order and the rest by name. Weights go from VRM 0.x's 0 to 100 to VRM 1.0's 0 to 1.
func (g *vrmGLB) vrm0Expressions(v0 map[string]any, rep *scenelod.VRMImportReport) ([]vrmExpression, error) {
	byName := map[string]vrmExpression{}
	for gi, v := range jsonList(jsonObject(v0["blendShapeMaster"])["blendShapeGroups"]) {
		grp := jsonObject(v)
		own, _ := grp["name"].(string)
		preset, _ := grp["presetName"].(string)
		name, isPreset := vrm0Presets[strings.ToLower(preset)]
		if !isPreset {
			name = own
			isPreset = slices.Contains(scenelod.VRMPresetExpressions, name)
		}
		if name == "" {
			rep.Dropped = append(rep.Dropped, scenelod.VRMDropped{Kind: "expression", Target: fmt.Sprintf("blendShapeGroups[%d]", gi), Detail: "the group has neither a preset nor a name"})
			continue
		}
		if _, dup := byName[name]; dup {
			rep.Dropped = append(rep.Dropped, scenelod.VRMDropped{Kind: "expression", Target: name, Detail: fmt.Sprintf("blend shape group %q is a second %s; the first is kept", own, name)})
			continue
		}
		x := vrmExpression{name: name, preset: isPreset, settings: map[string]any{}}
		if b, ok := grp["isBinary"].(bool); ok {
			x.settings["isBinary"] = b
		}
		for i, b := range jsonList(grp["binds"]) {
			bm := jsonObject(b)
			mi, ok := jsonInt(bm["mesh"])
			ti, ok2 := jsonInt(bm["index"])
			if !ok || !ok2 || mi < 0 || mi >= len(g.meshes) {
				return nil, fmt.Errorf("blend shape group %q bind %d names no mesh and target of the file", own, i)
			}
			x.binds = append(x.binds, vrmBind{mesh: mi, target: ti, weight: jsonNumber(bm["weight"], 0) / 100})
		}
		if len(jsonList(grp["materialValues"])) > 0 {
			rep.Dropped = append(rep.Dropped, scenelod.VRMDropped{Kind: "materialBinds", Target: name, Detail: "the expression's material values are left out; a morph target holds only its shape"})
		}
		byName[name] = x
	}
	var out []vrmExpression
	for _, name := range scenelod.VRMPresetExpressions {
		if x, ok := byName[name]; ok {
			out = append(out, x)
		}
	}
	for _, name := range sortedKeys(byName) {
		if !byName[name].preset {
			out = append(out, byName[name])
		}
	}
	return out, nil
}

// bakeExpressions gives each expression a morph target named for it on every mesh it binds and returns VRMC_vrm's expressions bound to those targets at weight 1. A single full-weight bind of a target already named for the expression is kept as it is; any other target of that name is renamed out of the way.
func (g *vrmGLB) bakeExpressions(gd *gltf.Document, exprs []vrmExpression, rep *scenelod.VRMImportReport) (map[string]any, error) {
	names := map[int][]string{}
	preset, custom := map[string]any{}, map[string]any{}
	for _, e := range exprs {
		byMesh := map[int][]vrmBind{}
		for _, b := range e.binds {
			if b.weight != 0 {
				byMesh[b.mesh] = append(byMesh[b.mesh], b)
			}
		}
		meshes := sortedKeys(byMesh)
		var binds []any
		for _, m := range meshes {
			if _, ok := names[m]; !ok {
				names[m] = gd.Meshes[m].MorphTargetNames()
			}
			ti, err := g.expressionTarget(gd, m, e.name, byMesh[m], names)
			if err != nil {
				return nil, err
			}
			for ni, n := range g.nodes {
				if mi, ok := jsonInt(n["mesh"]); ok && mi == m {
					binds = append(binds, map[string]any{"node": ni, "index": ti, "weight": 1})
				}
			}
		}
		if len(meshes) == 0 {
			rep.Dropped = append(rep.Dropped, scenelod.VRMDropped{Kind: "expression", Target: e.name, Detail: "the expression sets no morph target"})
			continue
		}
		ex := map[string]any{"morphTargetBinds": binds}
		for k, v := range e.settings {
			ex[k] = v
		}
		if e.preset {
			preset[e.name] = ex
		} else {
			custom[e.name] = ex
		}
		rep.Expressions = append(rep.Expressions, e.name)
	}
	g.grown = map[int][2]int{}
	for m, ns := range names {
		if was := len(gd.Meshes[m].MorphTargetNames()); len(ns) > was {
			g.grown[m] = [2]int{was, len(ns)}
		}
		extras := jsonObject(g.meshes[m]["extras"])
		if extras == nil {
			extras = map[string]any{}
		}
		extras["targetNames"] = ns
		g.meshes[m]["extras"] = extras
	}
	out := map[string]any{}
	if len(preset) > 0 {
		out["preset"] = preset
	}
	if len(custom) > 0 {
		out["custom"] = custom
	}
	return out, nil
}

// expressionTarget returns the index of mesh m's morph target for the expression name made of binds, baking a new one as their weighted sum unless one bind already is it.
func (g *vrmGLB) expressionTarget(gd *gltf.Document, m int, name string, binds []vrmBind, names map[int][]string) (int, error) {
	mesh := gd.Meshes[m]
	n := len(names[m])
	for _, b := range binds {
		if b.target < 0 || b.target >= n {
			return 0, fmt.Errorf("expression %q binds morph target %d of mesh %d, which has %d", name, b.target, m, n)
		}
	}
	if len(binds) == 1 && binds[0].weight == 1 && names[m][binds[0].target] == name {
		return binds[0].target, nil
	}
	for i, s := range names[m] {
		if s == name {
			names[m][i] = uniqueName(names[m], name)
		}
	}
	raw := jsonList(g.meshes[m]["primitives"])
	if len(raw) != len(mesh.Primitives) {
		return 0, fmt.Errorf("mesh %d has %d primitives, of which the loader read %d", m, len(raw), len(mesh.Primitives))
	}
	for pi, prim := range mesh.Primitives {
		vs := len(prim.Positions)
		pos := make([]float32, 3*vs)
		var nrm, tan []float32
		if len(prim.Normals) > 0 {
			nrm = make([]float32, 3*vs)
		}
		if len(prim.Tangents) > 0 {
			tan = make([]float32, 3*vs)
		}
		hasN, hasT := false, false
		for _, b := range binds {
			if b.target >= len(prim.Targets) {
				return 0, fmt.Errorf("mesh %d primitive %d has %d morph targets, fewer than the mesh's %d", m, pi, len(prim.Targets), n)
			}
			t, w := prim.Targets[b.target], float32(b.weight)
			addScaled(pos, t.Positions, w)
			if nrm != nil && len(t.Normals) > 0 {
				addScaled(nrm, t.Normals, w)
				hasN = true
			}
			if tan != nil && len(t.Tangents) > 0 {
				addScaled(tan, t.Tangents, w)
				hasT = true
			}
		}
		target := map[string]any{"POSITION": g.addFloats(pos, "VEC3", true)}
		if hasN {
			target["NORMAL"] = g.addFloats(nrm, "VEC3", false)
		}
		if hasT {
			target["TANGENT"] = g.addFloats(tan, "VEC3", false)
		}
		rp := jsonObject(raw[pi])
		rp["targets"] = append(jsonList(rp["targets"]), target)
		if extras := jsonObject(rp["extras"]); extras != nil {
			if tn := jsonList(extras["targetNames"]); len(tn) == n {
				extras["targetNames"] = append(tn, name)
			}
		}
	}
	if w := jsonList(g.meshes[m]["weights"]); len(w) == n {
		g.meshes[m]["weights"] = append(w, 0)
	}
	names[m] = append(names[m], name)
	return n, nil
}

// widenWeights gives what sets the morph weights of a mesh bakeExpressions added targets to a value for each new target, 0: the weights of its nodes, and the output of every animation sampler that drives them, whose keys hold one value per target, or three such runs for a cubic spline. A widened output is a new accessor, and a sampler other channels use too is copied, since either may drive a mesh that did not grow.
func (g *vrmGLB) widenWeights(gd *gltf.Document) error {
	nodeMesh := func(ni int) int {
		if ni >= 0 && ni < len(g.nodes) {
			if m, ok := jsonInt(g.nodes[ni]["mesh"]); ok {
				return m
			}
		}
		return -1
	}
	for ni, n := range g.nodes {
		size, ok := g.grown[nodeMesh(ni)]
		if w := jsonList(n["weights"]); ok && len(w) == size[0] {
			for len(w) < size[1] {
				w = append(w, 0)
			}
			n["weights"] = w
		}
	}
	for ai, a := range g.anims {
		channels, samplers := jsonList(a["channels"]), jsonList(a["samplers"])
		uses := map[int]int{}
		for _, c := range channels {
			if si, ok := jsonInt(jsonObject(c)["sampler"]); ok {
				uses[si]++
			}
		}
		type widened struct {
			sampler int
			size    [2]int
		}
		done := map[widened]int{}
		for ci, c := range channels {
			ch := jsonObject(c)
			m := -1
			switch target := jsonObject(ch["target"]); target["path"] {
			case "weights":
				if ni, ok := jsonInt(target["node"]); ok {
					m = nodeMesh(ni)
				}
			case "pointer":
				ptr, _ := jsonObject(jsonObject(target["extensions"])["KHR_animation_pointer"])["pointer"].(string)
				if of, ok := strings.CutSuffix(ptr, "/weights"); ok {
					if s, ok := strings.CutPrefix(of, "/nodes/"); ok {
						if ni, err := strconv.Atoi(s); err == nil {
							m = nodeMesh(ni)
						}
					} else if s, ok := strings.CutPrefix(of, "/meshes/"); ok {
						if mi, err := strconv.Atoi(s); err == nil {
							m = mi
						}
					}
				}
			}
			size, ok := g.grown[m]
			if !ok {
				continue
			}
			was, is := size[0], size[1]
			si, ok := jsonInt(ch["sampler"])
			if !ok || si < 0 || si >= len(samplers) {
				return fmt.Errorf("animation %d channel %d names no sampler", ai, ci)
			}
			key := widened{si, size}
			ti, ok := done[key]
			if !ok {
				sampler := maps.Clone(jsonObject(samplers[si]))
				oi, ok := jsonInt(sampler["output"])
				if !ok {
					return fmt.Errorf("animation %d sampler %d has no output", ai, si)
				}
				vals, err := gd.ReadScalar(oi)
				if err != nil {
					return fmt.Errorf("animation %d sampler %d: %w", ai, si, err)
				}
				if len(vals)%was != 0 {
					return fmt.Errorf("animation %d sampler %d has %d weights, not a multiple of its mesh's %d morph targets", ai, si, len(vals), was)
				}
				wide := make([]float32, 0, len(vals)/was*is)
				for run := range slices.Chunk(vals, was) {
					wide = append(append(wide, run...), make([]float32, is-was)...)
				}
				sampler["output"] = g.addFloats(wide, "SCALAR", false)
				if ti = si; uses[si] > 1 {
					ti = len(samplers)
					samplers = append(samplers, sampler)
				} else {
					samplers[si] = sampler
				}
				done[key] = ti
			}
			ch["sampler"] = ti
		}
		if len(done) > 0 {
			a["samplers"] = samplers
		}
	}
	return nil
}

// vrmReadableErrors are the glTF validator's errors for data that is not what the specification asks but that every loader reads, such as a normal that is not quite a unit vector or a PNG declared a JPEG.
var vrmReadableErrors = []string{
	"ACCESSOR_ANIMATION_SAMPLER_OUTPUT_NON_NORMALIZED_QUATERNION", "ACCESSOR_ELEMENT_OUT_OF_MAX_BOUND", "ACCESSOR_ELEMENT_OUT_OF_MIN_BOUND", "ACCESSOR_INVALID_SIGN", "ACCESSOR_JOINTS_INDEX_DUPLICATE",
	"ACCESSOR_MAX_MISMATCH", "ACCESSOR_MIN_MISMATCH", "ACCESSOR_VECTOR3_NON_UNIT", "ACCESSOR_WEIGHTS_NON_NORMALIZED", "BUFFER_VIEW_TARGET_OVERRIDE", "IMAGE_MIME_TYPE_INVALID", "IMAGE_NON_ENABLED_MIME_TYPE",
	"MESH_PRIMITIVE_NO_TANGENT_SPACE", "MESH_PRIMITIVE_TOO_FEW_TEXCOORDS", "NODE_SKIN_NO_SCENE", "ROTATION_NON_UNIT", "UNDECLARED_EXTENSION",
}

// vrmReadable reports whether loaders read past the error m: one of vrmReadableErrors, an empty list other than a primitive's attributes, or a material factor out of range, as an emission above 1. Avatars in use have such errors, so an import passes them on, reported, where any other refuses the file.
func vrmReadable(m gltfvalidate.Message) bool {
	switch m.Code {
	case "EMPTY_ENTITY":
		return !strings.HasSuffix(m.Pointer, "/attributes")
	case "VALUE_NOT_IN_RANGE":
		return strings.HasPrefix(m.Pointer, "/materials/")
	}
	return slices.Contains(vrmReadableErrors, m.Code)
}

// checkVRMOutput validates the glTF out written from the VRM in and returns its first error, or the first one in itself has, which names a place in the user's own file. The errors loaders read past are reported in rep instead when in has them too.
func checkVRMOutput(in, out []byte, rep *scenelod.VRMImportReport) error {
	errorsOf := func(data []byte) []gltfvalidate.Message {
		return slices.DeleteFunc(gltfvalidate.Validate(data, "", gltfvalidate.Options{GLB: true}).Issues.Messages, func(m gltfvalidate.Message) bool { return m.Severity != gltfvalidate.SeverityError })
	}
	bad := errorsOf(out)
	if len(bad) == 0 {
		return nil
	}
	describe := func(m gltfvalidate.Message) string { return fmt.Sprintf("%s: %s (%s)", m.Pointer, m.Message, m.Code) }
	source := map[string]int{}
	for _, m := range errorsOf(in) {
		if !vrmReadable(m) {
			return fmt.Errorf("the file is not valid glTF: %s", describe(m))
		}
		source[m.Code]++
	}
	for _, m := range bad {
		if source[m.Code] == 0 || !vrmReadable(m) {
			return fmt.Errorf("the converted file is not valid glTF: %s", describe(m))
		}
	}
	reported := map[string]bool{}
	for _, m := range bad {
		if !reported[m.Code] {
			reported[m.Code] = true
			rep.Dropped = append(rep.Dropped, scenelod.VRMDropped{Kind: "glTF error", Target: m.Pointer, Detail: fmt.Sprintf("the file breaks the glTF specification in %d place(s) like this one, and the .glb keeps them as they are: %s (%s)", source[m.Code], m.Message, m.Code)})
		}
	}
	return nil
}

// addScaled adds w times each delta of src to dst, three floats a vertex.
func addScaled(dst []float32, src []math3d.Vec3, w float32) {
	for i, v := range src {
		if 3*i+2 >= len(dst) {
			break
		}
		dst[3*i] += w * v.X
		dst[3*i+1] += w * v.Y
		dst[3*i+2] += w * v.Z
	}
}

// addFloats appends vals, a float accessor of type typ, to the BIN chunk in a buffer view of its own and returns the accessor's index; minMax gives it the bounds glTF requires of a POSITION.
func (g *vrmGLB) addFloats(vals []float32, typ string, minMax bool) int {
	comps := map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4, "MAT4": 16}[typ]
	for len(g.bin)%4 != 0 {
		g.bin = append(g.bin, 0)
	}
	off := len(g.bin)
	for _, v := range vals {
		g.bin = binary.LittleEndian.AppendUint32(g.bin, math.Float32bits(v))
	}
	g.views = append(g.views, map[string]any{"buffer": 0, "byteOffset": off, "byteLength": 4 * len(vals)})
	acc := map[string]any{"bufferView": len(g.views) - 1, "componentType": 5126, "count": len(vals) / comps, "type": typ}
	if minMax && len(vals) >= comps {
		lo, hi := make([]float64, comps), make([]float64, comps)
		for c := range comps {
			lo[c], hi[c] = math.Inf(1), math.Inf(-1)
		}
		for i, v := range vals {
			c := i % comps
			lo[c], hi[c] = math.Min(lo[c], float64(v)), math.Max(hi[c], float64(v))
		}
		acc["min"], acc["max"] = lo, hi
	}
	g.accessors = append(g.accessors, acc)
	return len(g.accessors) - 1
}

// vrm0Springs turns a VRM 0.x secondaryAnimation into a VRMC_springBone setup, or returns nil when it has none. Each collider group's spheres become colliders of a group named for its node, and each bone group's root bones a spring per branch below them, the first child continuing a chain and any other starting one; a joint is in one spring only. VRM 0.x writes offsets and gravity in Unity's axes, which the turn to +Z brings to glTF's by negating X.
func (g *vrmGLB) vrm0Springs(v0 map[string]any) (map[string]any, error) {
	sa := jsonObject(v0["secondaryAnimation"])
	if sa == nil {
		return nil, nil
	}
	unity := func(v any) []float64 {
		o := jsonObject(v)
		return []float64{0 - jsonNumber(o["x"], 0), jsonNumber(o["y"], 0), jsonNumber(o["z"], 0)}
	}
	colliders, groups := []any{}, []any{}
	groupIndex := map[int]int{}
	for gi, v := range jsonList(sa["colliderGroups"]) {
		cg := jsonObject(v)
		ni, ok := jsonInt(cg["node"])
		if !ok || ni < 0 || ni >= len(g.nodes) {
			return nil, fmt.Errorf("secondaryAnimation collider group %d names no node of the file", gi)
		}
		var idx []any
		for _, c := range jsonList(cg["colliders"]) {
			cm := jsonObject(c)
			colliders = append(colliders, map[string]any{"node": ni, "shape": map[string]any{"sphere": map[string]any{"offset": unity(cm["offset"]), "radius": math.Max(0, jsonNumber(cm["radius"], 0))}}})
			idx = append(idx, len(colliders)-1)
		}
		if len(idx) == 0 {
			continue
		}
		groupIndex[gi] = len(groups)
		name, _ := g.nodes[ni]["name"].(string)
		groups = append(groups, map[string]any{"name": name, "colliders": idx})
	}
	used := map[int]bool{}
	springs := []any{}
	for bi, v := range jsonList(sa["boneGroups"]) {
		bg := jsonObject(v)
		gravity := []float64{0, -1, 0}
		if gd := jsonObject(bg["gravityDir"]); gd != nil {
			gravity = unity(gd)
		}
		joint := map[string]any{
			"hitRadius":    math.Max(0, jsonNumber(bg["hitRadius"], vrm0HitRadius)),
			"stiffness":    math.Max(0, jsonNumber(bg["stiffiness"], vrm0Stiffness)),
			"gravityPower": math.Max(0, jsonNumber(bg["gravityPower"], 0)),
			"gravityDir":   gravity,
			"dragForce":    min(1, math.Max(0, jsonNumber(bg["dragForce"], vrm0Drag))),
		}
		var cgs []any
		for _, c := range jsonList(bg["colliderGroups"]) {
			if ci, ok := jsonInt(c); ok {
				if gi, ok := groupIndex[ci]; ok && !slices.Contains(cgs, any(gi)) {
					cgs = append(cgs, gi)
				}
			}
		}
		center := -1
		if c, ok := jsonInt(bg["center"]); ok && c >= 0 && c < len(g.nodes) {
			center = c
		}
		comment, _ := bg["comment"].(string)
		for _, r := range jsonList(bg["bones"]) {
			root, ok := jsonInt(r)
			if !ok || root < 0 || root >= len(g.nodes) {
				return nil, fmt.Errorf("secondaryAnimation bone group %d names no node of the file", bi)
			}
			for _, chain := range g.springChains(root, used) {
				var joints []any
				for _, ni := range chain {
					j := map[string]any{"node": ni}
					for k, v := range joint {
						j[k] = v
					}
					joints = append(joints, j)
				}
				sp := map[string]any{"name": comment, "joints": joints}
				if len(cgs) > 0 {
					sp["colliderGroups"] = cgs
				}
				if center >= 0 {
					sp["center"] = center
				}
				springs = append(springs, sp)
			}
		}
	}
	if len(springs) == 0 && len(colliders) == 0 {
		return nil, nil
	}
	sb := map[string]any{"specVersion": gltf.VRMCSpringBoneSpecVersion, "springs": springs}
	if len(colliders) > 0 {
		sb["colliders"], sb["colliderGroups"] = colliders, groups
	}
	return sb, nil
}

// springChains splits the joints from root down into chains, root first: the first child not yet used continues a chain and each other child starts one, so a joint is in one chain only.
func (g *vrmGLB) springChains(root int, used map[int]bool) [][]int {
	var out [][]int
	var walk func(start int)
	walk = func(start int) {
		var chain, side []int
		for n := start; n >= 0 && !used[n]; {
			used[n] = true
			chain = append(chain, n)
			next := -1
			for _, c := range jsonList(g.nodes[n]["children"]) {
				ci, ok := jsonInt(c)
				if !ok || ci < 0 || ci >= len(g.nodes) || used[ci] {
					continue
				}
				if next < 0 {
					next = ci
				} else {
					side = append(side, ci)
				}
			}
			n = next
		}
		if len(chain) > 0 {
			out = append(out, chain)
		}
		for _, s := range side {
			walk(s)
		}
	}
	walk(root)
	return out
}

// turnSigns are the signs a turn half way round Y gives X, Y, Z and W.
var turnSigns = [4]float64{-1, 1, -1, 1}

// turn turns the whole avatar half way round Y, from VRM 0.x's -Z facing to VRM 1.0's +Z: every node's transform, every vertex position, normal and tangent with their morph targets, every inverse bind matrix. Each node's frame turns with it, so skinning and offsets in a node's frame still hold.
func (g *vrmGLB) turn() error {
	for _, n := range g.nodes {
		if t := jsonFloats(n["translation"]); len(t) == 3 {
			n["translation"] = []float64{0 - t[0], t[1], 0 - t[2]}
		}
		if r := jsonFloats(n["rotation"]); len(r) == 4 {
			n["rotation"] = []float64{0 - r[0], r[1], 0 - r[2], r[3]}
		}
		if m := jsonFloats(n["matrix"]); len(m) == 16 {
			for c := range 4 {
				for r := range 4 {
					m[c*4+r] *= turnSigns[r] * turnSigns[c]
					if m[c*4+r] == 0 {
						m[c*4+r] = 0
					}
				}
			}
			n["matrix"] = m
		}
	}
	t := turner{g: g, done: map[int]bool{}, flipped: map[[2]int]bool{}}
	for mi, m := range g.meshes {
		for pi, p := range jsonList(m["primitives"]) {
			sets := []map[string]any{jsonObject(jsonObject(p)["attributes"])}
			for _, tg := range jsonList(jsonObject(p)["targets"]) {
				sets = append(sets, jsonObject(tg))
			}
			for _, set := range sets {
				for _, attr := range []string{"POSITION", "NORMAL", "TANGENT"} {
					if ai, ok := jsonInt(set[attr]); ok {
						if err := t.accessor(ai, false); err != nil {
							return fmt.Errorf("mesh %d primitive %d %s: %w", mi, pi, attr, err)
						}
					}
				}
			}
		}
	}
	for si, s := range g.skins {
		if ai, ok := jsonInt(s["inverseBindMatrices"]); ok {
			if err := t.accessor(ai, true); err != nil {
				return fmt.Errorf("skin %d inverse bind matrices: %w", si, err)
			}
		}
	}
	return nil
}

// refuseCompressed refuses a VRM 0.x file whose geometry is compressed, Draco primitives or meshopt buffer views: turn negates vertex data in place in the BIN chunk, and in such a file those bytes are not the vertices, so the skeleton would turn and the meshes would not.
func (g *vrmGLB) refuseCompressed() error {
	for mi, m := range g.meshes {
		for pi, p := range jsonList(m["primitives"]) {
			if _, ok := jsonObject(jsonObject(p)["extensions"])["KHR_draco_mesh_compression"]; ok {
				return fmt.Errorf("mesh %d primitive %d is compressed with KHR_draco_mesh_compression, which a VRM 0.x avatar cannot be turned to face +Z with; decompress the file first", mi, pi)
			}
		}
	}
	for vi, v := range g.views {
		ext := jsonObject(v["extensions"])
		for _, k := range []string{"EXT_meshopt_compression", "KHR_meshopt_compression"} {
			if _, ok := ext[k]; ok {
				return fmt.Errorf("buffer view %d is compressed with %s, which a VRM 0.x avatar cannot be turned to face +Z with; decompress the file first", vi, k)
			}
		}
	}
	return nil
}

// turner negates the X and Z of accessors in the BIN chunk in place, each accessor and each run of bytes once.
type turner struct {
	g       *vrmGLB
	done    map[int]bool
	flipped map[[2]int]bool
}

// accessor turns accessor ai: a VEC3 or VEC4 has its X and Z negated, a MAT4 is conjugated by the turn.
func (t turner) accessor(ai int, matrix bool) error {
	if t.done[ai] {
		return nil
	}
	t.done[ai] = true
	if ai < 0 || ai >= len(t.g.accessors) {
		return fmt.Errorf("accessor %d is out of the file's %d", ai, len(t.g.accessors))
	}
	a := t.g.accessors[ai]
	typ, _ := a["type"].(string)
	ct, _ := jsonInt(a["componentType"])
	count, _ := jsonInt(a["count"])
	var comps []int
	elems := 0
	switch {
	case matrix && typ == "MAT4":
		elems = 16
		for c := range 4 {
			for r := range 4 {
				if turnSigns[r]*turnSigns[c] < 0 {
					comps = append(comps, c*4+r)
				}
			}
		}
	case !matrix && (typ == "VEC3" || typ == "VEC4"):
		elems = 3
		if typ == "VEC4" {
			elems = 4
		}
		comps = []int{0, 2}
	default:
		return fmt.Errorf("accessor %d is %s, not what it holds", ai, typ)
	}
	size := map[int]int{5120: 1, 5122: 2, 5126: 4}[ct]
	if size == 0 {
		return fmt.Errorf("accessor %d has unsigned or unknown components (%d), which cannot be negated", ai, ct)
	}
	if bv, ok := jsonInt(a["bufferView"]); ok {
		off, _ := jsonInt(a["byteOffset"])
		if err := t.view(bv, off, count, elems*size, size, ct, comps, false); err != nil {
			return fmt.Errorf("accessor %d: %w", ai, err)
		}
	}
	if sp := jsonObject(a["sparse"]); sp != nil {
		vals := jsonObject(sp["values"])
		bv, ok := jsonInt(vals["bufferView"])
		n, _ := jsonInt(sp["count"])
		if !ok {
			return fmt.Errorf("accessor %d's sparse values name no buffer view", ai)
		}
		off, _ := jsonInt(vals["byteOffset"])
		if err := t.view(bv, off, n, elems*size, size, ct, comps, true); err != nil {
			return fmt.Errorf("accessor %d sparse values: %w", ai, err)
		}
	}
	if matrix {
		delete(a, "min")
		delete(a, "max")
	} else if lo, hi := jsonFloats(a["min"]), jsonFloats(a["max"]); len(lo) >= 3 && len(hi) >= 3 {
		for _, c := range comps {
			lo[c], hi[c] = 0-hi[c], 0-lo[c]
		}
		a["min"], a["max"] = lo, hi
	}
	return nil
}

// view negates components comps of count elements of elem bytes from off into buffer view bv; packed ignores the view's stride, as sparse values are packed.
func (t turner) view(bv, off, count, elem, size, ct int, comps []int, packed bool) error {
	if bv < 0 || bv >= len(t.g.views) {
		return fmt.Errorf("buffer view %d is out of the file's %d", bv, len(t.g.views))
	}
	key := [2]int{bv, off}
	if t.flipped[key] {
		return nil
	}
	t.flipped[key] = true
	v := t.g.views[bv]
	if b, _ := jsonInt(v["buffer"]); b != 0 {
		return fmt.Errorf("buffer view %d is in external buffer %d", bv, b)
	}
	start, _ := jsonInt(v["byteOffset"])
	length, _ := jsonInt(v["byteLength"])
	stride, _ := jsonInt(v["byteStride"])
	if packed || stride == 0 {
		stride = elem
	}
	if count > 0 && (off+(count-1)*stride+elem > length || start+length > len(t.g.bin)) {
		return fmt.Errorf("buffer view %d is shorter than its %d elements", bv, count)
	}
	for i := range count {
		e := start + off + i*stride
		for _, c := range comps {
			negate(t.g.bin[e+c*size:], ct)
		}
	}
	return nil
}

// negate negates the component of type ct at the start of b, a signed normalized integer clamped to its range.
func negate(b []byte, ct int) {
	switch ct {
	case 5126:
		if u := binary.LittleEndian.Uint32(b); u&0x7fffffff != 0 {
			binary.LittleEndian.PutUint32(b, u^0x80000000)
		}
	case 5122:
		v := -int32(int16(binary.LittleEndian.Uint16(b)))
		binary.LittleEndian.PutUint16(b, uint16(int16(min(v, math.MaxInt16))))
	case 5120:
		v := -int16(int8(b[0]))
		b[0] = byte(int8(min(v, math.MaxInt8)))
	}
}

// migrateVRM0Meta writes a VRM 0.x meta in VRM 1.0's terms, reading each licence the narrowest way VRM 1.0 can say it.
func migrateVRM0Meta(m map[string]any) map[string]any {
	str := func(k string) string { s, _ := m[k].(string); return strings.TrimSpace(s) }
	out := map[string]any{
		"name":                           str("title"),
		"authors":                        []string{},
		"licenseUrl":                     "https://vrm.dev/licenses/1.0/",
		"avatarPermission":               "onlyAuthor",
		"allowExcessivelyViolentUsage":   str("violentUssageName") == "Allow",
		"allowExcessivelySexualUsage":    str("sexualUssageName") == "Allow",
		"commercialUsage":                "personalNonProfit",
		"allowPoliticalOrReligiousUsage": false,
		"allowAntisocialOrHateUsage":     false,
		"creditNotation":                 "required",
		"allowRedistribution":            false,
		"modification":                   "prohibited",
	}
	if a := str("author"); a != "" {
		out["authors"] = []string{a}
	}
	switch str("allowedUserName") {
	case "ExplicitlyLicensedPerson":
		out["avatarPermission"] = "onlySeparatelyLicensedPerson"
	case "Everyone":
		out["avatarPermission"] = "everyone"
	}
	if str("commercialUssageName") == "Allow" {
		out["commercialUsage"] = "personalProfit"
	}
	lic := str("licenseName")
	switch lic {
	case "CC0", "CC_BY", "CC_BY_SA", "CC_BY_NC", "CC_BY_NC_SA":
		out["allowRedistribution"], out["modification"] = true, "allowModificationRedistribution"
	case "CC_BY_ND", "CC_BY_NC_ND":
		out["allowRedistribution"] = true
	}
	if strings.Contains(lic, "_NC") {
		out["commercialUsage"] = "personalNonProfit"
	}
	if lic == "CC0" {
		out["creditNotation"] = "unnecessary"
	}
	for k, v := range map[string]string{"version": str("version"), "contactInformation": str("contactInformation"), "otherLicenseUrl": str("otherLicenseUrl")} {
		if v != "" {
			out[k] = v
		}
	}
	if out["otherLicenseUrl"] == nil && str("otherPermissionUrl") != "" {
		out["otherLicenseUrl"] = str("otherPermissionUrl")
	}
	if r := str("reference"); r != "" {
		out["references"] = []string{r}
	}
	return out
}

func jsonObject(v any) map[string]any { m, _ := v.(map[string]any); return m }

// metaAuthors reads the authors of a VRM 1.0 meta, decoded generically or migrated from VRM 0.x.
func metaAuthors(meta map[string]any) []string {
	switch a := meta["authors"].(type) {
	case []string:
		return a
	case []any:
		var out []string
		for _, v := range a {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

func jsonList(v any) []any { l, _ := v.([]any); return l }

// jsonInt reads a whole number from JSON decoded generically, or set as an int since.
func jsonInt(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		if n != math.Trunc(n) || math.Abs(n) > 1<<53 {
			return 0, false
		}
		return int(n), true
	case int:
		return n, true
	}
	return 0, false
}

func jsonNumber(v any, def float64) float64 {
	switch n := v.(type) {
	case float64:
		if !math.IsNaN(n) && !math.IsInf(n, 0) {
			return n
		}
	case int:
		return float64(n)
	}
	return def
}

// jsonFloats reads an array of numbers, or nil when v is not one.
func jsonFloats(v any) []float64 {
	switch l := v.(type) {
	case []float64:
		return l
	case []any:
		out := make([]float64, len(l))
		for i, x := range l {
			f, ok := x.(float64)
			if !ok {
				return nil
			}
			out[i] = f
		}
		return out
	}
	return nil
}

func sortedKeys[K int | string, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	return keys
}
