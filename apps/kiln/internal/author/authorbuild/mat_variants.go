package authorbuild

import (
	"cmp"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// ExtMaterialsVariants is the glTF extension that switches a primitive's material by named variant.
const ExtMaterialsVariants = "KHR_materials_variants"

// MaterialVariantInfo describes one KHR_materials_variants entry of a model.
type MaterialVariantInfo struct {
	Index int    `json:"index"`
	Name  string `json:"name"`
	// Primitives counts the primitives the variant gives a material of its own.
	Primitives int `json:"primitives"`
	// Materials names the materials it switches to, in the order the primitives first use them.
	Materials []string `json:"materials"`
}

// MatSwapVariant is one named variant for SwapGLBMaterialVariants: its overrides apply to copies of the slots its selector picks.
type MatSwapVariant struct {
	Name    string
	Options MatSwapOptions
}

// MatSwapVariantReport describes one variant SwapGLBMaterialVariants added.
type MatSwapVariantReport struct {
	Index      int                 `json:"index"`
	Name       string              `json:"name"`
	Primitives int                 `json:"primitives"`
	Slots      []MatSwapSlotReport `json:"slots"`
}

type mvarMapping struct {
	Material int   `json:"material"`
	Variants []int `json:"variants"`
}

type mvarMesh struct {
	raw   map[string]json.RawMessage
	prims []map[string]json.RawMessage
}

// mvarDecode reads a binary glTF, or a glTF JSON document, and reports which it was.
func mvarDecode(data []byte) (*mswapGLBContainer, bool, error) {
	if len(data) >= 4 && binary.LittleEndian.Uint32(data[0:4]) == mswapGLBMagic {
		c, err := mswapUnpackGLB(data)
		return c, true, err
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, false, fmt.Errorf("decode glTF JSON: %w", err)
	}
	return &mswapGLBContainer{doc: doc}, false, nil
}

func mvarEncode(c *mswapGLBContainer, glb bool) ([]byte, error) {
	if glb {
		return mswapPackGLB(c)
	}
	return json.Marshal(c.doc)
}

func mvarMeshes(doc map[string]json.RawMessage) ([]mvarMesh, error) {
	raw, ok := doc["meshes"]
	if !ok || len(raw) == 0 {
		return nil, nil
	}
	var meshes []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &meshes); err != nil {
		return nil, fmt.Errorf("parse meshes: %w", err)
	}
	out := make([]mvarMesh, len(meshes))
	for i, m := range meshes {
		if m == nil {
			m = map[string]json.RawMessage{}
		}
		out[i].raw = m
		if rp, ok := m["primitives"]; ok && len(rp) > 0 {
			if err := json.Unmarshal(rp, &out[i].prims); err != nil {
				return nil, fmt.Errorf("parse mesh %d primitives: %w", i, err)
			}
		}
		for j := range out[i].prims {
			if out[i].prims[j] == nil {
				out[i].prims[j] = map[string]json.RawMessage{}
			}
		}
	}
	return out, nil
}

func mvarStoreMeshes(doc map[string]json.RawMessage, meshes []mvarMesh) error {
	if len(meshes) == 0 {
		return nil
	}
	raws := make([]map[string]json.RawMessage, len(meshes))
	for i, m := range meshes {
		b, err := json.Marshal(m.prims)
		if err != nil {
			return err
		}
		m.raw["primitives"] = b
		raws[i] = m.raw
	}
	b, err := json.Marshal(raws)
	if err != nil {
		return err
	}
	doc["meshes"] = b
	return nil
}

func mvarPrimMaterial(prim map[string]json.RawMessage) (int, bool) {
	raw, ok := prim["material"]
	if !ok {
		return 0, false
	}
	var m int
	if err := json.Unmarshal(raw, &m); err != nil {
		return 0, false
	}
	return m, true
}

func mvarObject(raw json.RawMessage) map[string]json.RawMessage {
	obj := map[string]json.RawMessage{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &obj)
	}
	return obj
}

// mvarPrimMappingsRaw returns the primitive's KHR_materials_variants mappings as written.
func mvarPrimMappingsRaw(prim map[string]json.RawMessage) ([]json.RawMessage, error) {
	ext, ok := mvarObject(prim["extensions"])[ExtMaterialsVariants]
	if !ok {
		return nil, nil
	}
	var v struct {
		Mappings []json.RawMessage `json:"mappings"`
	}
	if err := json.Unmarshal(ext, &v); err != nil {
		return nil, fmt.Errorf("parse primitive %s: %w", ExtMaterialsVariants, err)
	}
	return v.Mappings, nil
}

func mvarPrimMappings(prim map[string]json.RawMessage) ([]mvarMapping, error) {
	raws, err := mvarPrimMappingsRaw(prim)
	if err != nil {
		return nil, err
	}
	out := make([]mvarMapping, len(raws))
	for i, r := range raws {
		if err := json.Unmarshal(r, &out[i]); err != nil {
			return nil, fmt.Errorf("parse primitive %s mapping %d: %w", ExtMaterialsVariants, i, err)
		}
	}
	return out, nil
}

// mvarAppendPrimMappings adds mappings after the primitive's own, keeping what is already written.
func mvarAppendPrimMappings(prim map[string]json.RawMessage, add []mvarMapping) error {
	if len(add) == 0 {
		return nil
	}
	raws, err := mvarPrimMappingsRaw(prim)
	if err != nil {
		return err
	}
	for _, m := range add {
		b, err := json.Marshal(m)
		if err != nil {
			return err
		}
		raws = append(raws, b)
	}
	exts := mvarObject(prim["extensions"])
	vobj := mvarObject(exts[ExtMaterialsVariants])
	b, err := json.Marshal(raws)
	if err != nil {
		return err
	}
	vobj["mappings"] = b
	if exts[ExtMaterialsVariants], err = json.Marshal(vobj); err != nil {
		return err
	}
	prim["extensions"], err = json.Marshal(exts)
	return err
}

// mvarRootVariants returns the document's variant entries as written.
func mvarRootVariants(doc map[string]json.RawMessage) ([]json.RawMessage, error) {
	ext, ok := mvarObject(doc["extensions"])[ExtMaterialsVariants]
	if !ok {
		return nil, nil
	}
	var v struct {
		Variants []json.RawMessage `json:"variants"`
	}
	if err := json.Unmarshal(ext, &v); err != nil {
		return nil, fmt.Errorf("parse %s: %w", ExtMaterialsVariants, err)
	}
	return v.Variants, nil
}

func mvarSetRootVariants(doc map[string]json.RawMessage, variants []json.RawMessage) error {
	exts := mvarObject(doc["extensions"])
	vobj := mvarObject(exts[ExtMaterialsVariants])
	b, err := json.Marshal(variants)
	if err != nil {
		return err
	}
	vobj["variants"] = b
	if exts[ExtMaterialsVariants], err = json.Marshal(vobj); err != nil {
		return err
	}
	if doc["extensions"], err = json.Marshal(exts); err != nil {
		return err
	}
	return mswapEnsureExtensionUsed(doc, ExtMaterialsVariants)
}

func mvarVariantName(raw json.RawMessage) string {
	var v struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(raw, &v)
	return v.Name
}

func mvarVariantNames(raws []json.RawMessage) []string {
	names := make([]string, len(raws))
	for i, r := range raws {
		names[i] = mvarVariantName(r)
	}
	return names
}

// ListGLBVariants lists the KHR_materials_variants entries of a binary glTF or glTF JSON document, in file order; nil when it has none.
func ListGLBVariants(data []byte) ([]MaterialVariantInfo, error) {
	c, _, err := mvarDecode(data)
	if err != nil {
		return nil, fmt.Errorf("variants: %w", err)
	}
	roots, err := mvarRootVariants(c.doc)
	if err != nil || len(roots) == 0 {
		return nil, err
	}
	mats, err := mswapParseMaterials(c.doc)
	if err != nil {
		return nil, err
	}
	meshes, err := mvarMeshes(c.doc)
	if err != nil {
		return nil, err
	}
	out := make([]MaterialVariantInfo, len(roots))
	for i, r := range roots {
		out[i] = MaterialVariantInfo{Index: i, Name: mvarVariantName(r), Materials: []string{}}
	}
	for _, m := range meshes {
		for _, prim := range m.prims {
			maps, err := mvarPrimMappings(prim)
			if err != nil {
				return nil, err
			}
			for _, mp := range maps {
				name := fmt.Sprintf("material_%d", mp.Material)
				if mp.Material >= 0 && mp.Material < len(mats) {
					name = mswapMaterialName(mats[mp.Material], mp.Material)
				}
				for _, v := range mp.Variants {
					if v < 0 || v >= len(out) {
						continue
					}
					out[v].Primitives++
					if !slices.Contains(out[v].Materials, name) {
						out[v].Materials = append(out[v].Materials, name)
					}
				}
			}
		}
	}
	return out, nil
}

// VariantError reports a variant name a model does not have.
type VariantError struct {
	Name      string
	Available []string
}

func (e *VariantError) Error() string {
	if len(e.Available) == 0 {
		return fmt.Sprintf("the model has no %s, so it has no variant %q", ExtMaterialsVariants, e.Name)
	}
	return fmt.Sprintf("the model has no variant %q; its variants: %s", e.Name, strings.Join(e.Available, ", "))
}

// SelectGLBVariant returns data, a binary glTF or glTF JSON document, with every primitive drawing the material the named variant maps it to, so a loader that ignores KHR_materials_variants shows the variant. Primitives the variant does not map keep their material. A name the model lacks is a *VariantError.
func SelectGLBVariant(data []byte, name string) ([]byte, error) {
	c, glb, err := mvarDecode(data)
	if err != nil {
		return nil, fmt.Errorf("variants: %w", err)
	}
	roots, err := mvarRootVariants(c.doc)
	if err != nil {
		return nil, err
	}
	names := mvarVariantNames(roots)
	idx := slices.Index(names, name)
	if idx < 0 {
		return nil, &VariantError{Name: name, Available: names}
	}
	meshes, err := mvarMeshes(c.doc)
	if err != nil {
		return nil, err
	}
	for _, m := range meshes {
		for _, prim := range m.prims {
			maps, err := mvarPrimMappings(prim)
			if err != nil {
				return nil, err
			}
			for _, mp := range maps {
				if slices.Contains(mp.Variants, idx) {
					prim["material"] = json.RawMessage(strconv.Itoa(mp.Material))
					break
				}
			}
		}
	}
	if err := mvarStoreMeshes(c.doc, meshes); err != nil {
		return nil, err
	}
	return mvarEncode(c, glb)
}

// SwapGLBMaterialVariants writes one GLB holding glbBytes' materials, with base applied to them when it is not nil, and each variant as KHR_materials_variants: copies of the slots its selector picks with its overrides applied, which every primitive drawing one of those slots switches to under the variant. Geometry, textures and variants the file already has are shared and kept.
func SwapGLBMaterialVariants(glbBytes []byte, base *MatSwapOptions, variants []MatSwapVariant) ([]byte, MatSwapReport, error) {
	if len(variants) == 0 {
		return nil, MatSwapReport{}, errors.New("matswap: no variants")
	}
	if base != nil {
		if err := mswapValidateOptions(base); err != nil {
			return nil, MatSwapReport{}, err
		}
	}
	seen := map[string]bool{}
	for i := range variants {
		v := &variants[i]
		v.Name = strings.TrimSpace(v.Name)
		if v.Name == "" {
			return nil, MatSwapReport{}, fmt.Errorf("matswap: variant %d has no name", i+1)
		}
		if seen[v.Name] {
			return nil, MatSwapReport{}, fmt.Errorf("matswap: variant %q is given twice", v.Name)
		}
		seen[v.Name] = true
		if err := mswapValidateOptions(&v.Options); err != nil {
			return nil, MatSwapReport{}, fmt.Errorf("matswap: variant %q: %s", v.Name, strings.TrimPrefix(err.Error(), "matswap: "))
		}
	}

	c, err := mswapUnpackGLB(glbBytes)
	if err != nil {
		return nil, MatSwapReport{}, fmt.Errorf("matswap: %w", err)
	}
	mats, err := mswapParseMaterials(c.doc)
	if err != nil {
		return nil, MatSwapReport{}, fmt.Errorf("matswap: %w", err)
	}
	roots, err := mvarRootVariants(c.doc)
	if err != nil {
		return nil, MatSwapReport{}, fmt.Errorf("matswap: %w", err)
	}
	for _, n := range mvarVariantNames(roots) {
		if seen[n] {
			return nil, MatSwapReport{}, fmt.Errorf("matswap: the input already has variant %q", n)
		}
	}
	meshes, err := mvarMeshes(c.doc)
	if err != nil {
		return nil, MatSwapReport{}, fmt.Errorf("matswap: %w", err)
	}

	var rep MatSwapReport
	usedEmissive := false
	if base != nil {
		var used bool
		if rep, used, err = mswapApply(mats, *base); err != nil {
			return nil, MatSwapReport{}, err
		}
		usedEmissive = used
		rep.Preset = string(base.Preset)
	} else {
		rep = MatSwapReport{MaterialsTotal: len(mats), Slots: make([]MatSwapSlotReport, 0, len(mats))}
		for i, mat := range mats {
			st := mswapReadMaterialState(mat)
			after := st
			rep.Slots = append(rep.Slots, MatSwapSlotReport{Index: i, Name: mswapMaterialName(mat, i), Before: st, After: &after})
		}
	}

	nBase := len(mats)
	baseNames := make([]string, nBase)
	taken := map[string]bool{}
	for i, mat := range mats {
		baseNames[i] = mswapMaterialName(mat, i)
		taken[baseNames[i]] = true
	}
	// copies[v][i] is the material variant v gives base slot i, or absent.
	copies := make([]map[int]int, len(variants))
	for vi, v := range variants {
		o := v.Options
		sel, err := mswapSelectSlots(baseNames, cmp.Or(strings.TrimSpace(o.Slot), "*"))
		if err != nil {
			return nil, MatSwapReport{}, fmt.Errorf("matswap: variant %q: %w", v.Name, err)
		}
		var clones []map[string]json.RawMessage
		var from []int
		for i := range nBase {
			if !sel[i] {
				continue
			}
			clone := make(map[string]json.RawMessage, len(mats[i])+1)
			for k, val := range mats[i] {
				clone[k] = val
			}
			name := uniqueName(baseNames[i]+"_"+v.Name, taken)
			taken[name] = true
			nb, err := json.Marshal(name)
			if err != nil {
				return nil, MatSwapReport{}, err
			}
			clone["name"] = nb
			clones = append(clones, clone)
			from = append(from, i)
		}
		o.Slot = "*"
		vrep, used, err := mswapApply(clones, o)
		if err != nil {
			return nil, MatSwapReport{}, fmt.Errorf("matswap: variant %q: %s", v.Name, strings.TrimPrefix(err.Error(), "matswap: "))
		}
		usedEmissive = usedEmissive || used
		copies[vi] = map[int]int{}
		for k := range vrep.Slots {
			idx := len(mats) + k
			vrep.Slots[k].Index = idx
			copies[vi][from[k]] = idx
		}
		mats = append(mats, clones...)
		rep.Variants = append(rep.Variants, MatSwapVariantReport{Index: len(roots) + vi, Name: v.Name, Slots: vrep.Slots})
	}

	for _, m := range meshes {
		for _, prim := range m.prims {
			bi, ok := mvarPrimMaterial(prim)
			if !ok || bi < 0 || bi >= nBase {
				continue
			}
			var add []mvarMapping
			for vi := range variants {
				if mi, ok := copies[vi][bi]; ok {
					add = append(add, mvarMapping{Material: mi, Variants: []int{len(roots) + vi}})
					rep.Variants[vi].Primitives++
				}
			}
			if err := mvarAppendPrimMappings(prim, add); err != nil {
				return nil, MatSwapReport{}, fmt.Errorf("matswap: %w", err)
			}
		}
	}
	if err := mvarStoreMeshes(c.doc, meshes); err != nil {
		return nil, MatSwapReport{}, fmt.Errorf("matswap: %w", err)
	}
	for _, v := range variants {
		b, err := json.Marshal(map[string]string{"name": v.Name})
		if err != nil {
			return nil, MatSwapReport{}, err
		}
		roots = append(roots, b)
	}
	if err := mvarSetRootVariants(c.doc, roots); err != nil {
		return nil, MatSwapReport{}, fmt.Errorf("matswap: %w", err)
	}
	rawMats, err := json.Marshal(mats)
	if err != nil {
		return nil, MatSwapReport{}, fmt.Errorf("matswap: marshal materials: %w", err)
	}
	c.doc["materials"] = rawMats
	if usedEmissive {
		if err := mswapEnsureExtensionUsed(c.doc, mswapExtEmissive); err != nil {
			return nil, MatSwapReport{}, fmt.Errorf("matswap: update extensionsUsed: %w", err)
		}
	}
	usesLibrary := base != nil && base.Library != nil
	for _, v := range variants {
		usesLibrary = usesLibrary || v.Options.Library != nil
	}
	if usesLibrary {
		if err := mswapListLibraryExtensions(c.doc, mats); err != nil {
			return nil, MatSwapReport{}, fmt.Errorf("matswap: update extensionsUsed: %w", err)
		}
	}
	out, err := mswapPackGLB(c)
	if err != nil {
		return nil, MatSwapReport{}, fmt.Errorf("matswap: %w", err)
	}
	return out, rep, nil
}

func uniqueName(name string, taken map[string]bool) string {
	if !taken[name] {
		return name
	}
	for i := 2; ; i++ {
		if n := fmt.Sprintf("%s.%03d", name, i-1); !taken[n] {
			return n
		}
	}
}

// GLBVariantCarry holds a model's KHR_materials_variants keyed by material name, so they can be written again into a GLB re-exported from it, whose material and texture tables are new. NSGo Game's exporter does not write variants (https://github.com/nsgo-dev/nsgo-game/issues/4077); once it does, this carry can go.
type GLBVariantCarry struct {
	variants []json.RawMessage
	// table[v] maps a base material's name to the input index of the material variant v switches it to; nil for a variant that cannot be carried.
	table   []map[string]int
	inMats  []map[string]json.RawMessage
	inNames []string
}

// CaptureGLBVariants reads the variants of data, a binary glTF or glTF JSON document, for GLBVariantCarry.Apply. It is nil when data has none. A variant that does not map each material to one material, whatever the primitive, cannot follow the materials into a re-export and is left out with a warning.
func CaptureGLBVariants(data []byte) (*GLBVariantCarry, []string, error) {
	c, _, err := mvarDecode(data)
	if err != nil {
		return nil, nil, fmt.Errorf("variants: %w", err)
	}
	roots, err := mvarRootVariants(c.doc)
	if err != nil || len(roots) == 0 {
		return nil, nil, err
	}
	mats, err := mswapParseMaterials(c.doc)
	if err != nil {
		return nil, nil, err
	}
	meshes, err := mvarMeshes(c.doc)
	if err != nil {
		return nil, nil, err
	}
	names := make([]string, len(mats))
	for i, m := range mats {
		names[i] = mswapMaterialName(m, i)
	}
	n := len(roots)
	byIdx := make([]map[int]int, n)
	unmapped := make([]map[int]bool, n)
	bad := make([]string, n)
	for v := range n {
		byIdx[v], unmapped[v] = map[int]int{}, map[int]bool{}
	}
	baseUse := map[string]map[int]bool{}
	for _, m := range meshes {
		for _, prim := range m.prims {
			maps, err := mvarPrimMappings(prim)
			if err != nil {
				return nil, nil, err
			}
			bi, ok := mvarPrimMaterial(prim)
			if !ok || bi < 0 || bi >= len(mats) {
				for _, mp := range maps {
					for _, v := range mp.Variants {
						if v >= 0 && v < n {
							bad[v] = "it maps a primitive without a material of its own"
						}
					}
				}
				continue
			}
			if baseUse[names[bi]] == nil {
				baseUse[names[bi]] = map[int]bool{}
			}
			baseUse[names[bi]][bi] = true
			mapped := make([]bool, n)
			for _, mp := range maps {
				for _, v := range mp.Variants {
					if v < 0 || v >= n || mp.Material < 0 || mp.Material >= len(mats) {
						continue
					}
					mapped[v] = true
					if prev, ok := byIdx[v][bi]; ok && prev != mp.Material {
						bad[v] = fmt.Sprintf("it switches material %q to different materials on different primitives", names[bi])
					}
					byIdx[v][bi] = mp.Material
				}
			}
			for v := range n {
				if !mapped[v] {
					unmapped[v][bi] = true
				}
			}
		}
	}
	carry := &GLBVariantCarry{variants: roots, table: make([]map[string]int, n), inMats: mats, inNames: names}
	var warns []string
	vnames := mvarVariantNames(roots)
	for v := range n {
		if bad[v] == "" {
			for bi := range byIdx[v] {
				if unmapped[v][bi] {
					bad[v] = fmt.Sprintf("it switches material %q on some primitives and not on others", names[bi])
				} else if len(baseUse[names[bi]]) > 1 {
					bad[v] = fmt.Sprintf("more than one material is named %q", names[bi])
				}
			}
		}
		if bad[v] != "" {
			warns = append(warns, fmt.Sprintf("variant %q is dropped: %s", vnames[v], bad[v]))
			continue
		}
		carry.table[v] = map[string]int{}
		for bi, mi := range byIdx[v] {
			carry.table[v][names[bi]] = mi
		}
	}
	return carry, warns, nil
}

// Apply writes the carried variants into glb, a binary glTF re-exported from the captured model: each variant material is added again, its textures pointed at the ones the re-export wrote for the base material it replaces, and every primitive drawing a base material by its captured name switches under the variant. Mappings whose base material or textures the re-export no longer has are left out with a warning.
func (c *GLBVariantCarry) Apply(glb []byte) ([]byte, []string, error) {
	if c == nil {
		return glb, nil, nil
	}
	out, err := mswapUnpackGLB(glb)
	if err != nil {
		return nil, nil, fmt.Errorf("variants: %w", err)
	}
	mats, err := mswapParseMaterials(out.doc)
	if err != nil {
		return nil, nil, err
	}
	meshes, err := mvarMeshes(out.doc)
	if err != nil {
		return nil, nil, err
	}
	outIdx := map[string]int{}
	for i, m := range mats {
		name := mswapMaterialName(m, i)
		if _, ok := outIdx[name]; !ok {
			outIdx[name] = i
		}
	}
	// Each texture the captured base materials use maps to the one the re-export wrote in the same slot of the same material.
	texMap := map[int]int{}
	for bi, name := range c.inNames {
		k, ok := outIdx[name]
		if !ok {
			continue
		}
		in, o := map[string]int{}, map[string]int{}
		mvarCollectTextures(c.inMats[bi], "", in)
		mvarCollectTextures(mats[k], "", o)
		for p, ti := range in {
			if to, ok := o[p]; ok {
				if _, dup := texMap[ti]; !dup {
					texMap[ti] = to
				}
			}
		}
	}
	vnames := mvarVariantNames(c.variants)
	var warns []string
	var kept []json.RawMessage
	added := map[int]int{}
	byOut := map[int][]mvarMapping{}
	var extsUsed []string
	for v, table := range c.table {
		if table == nil {
			continue
		}
		nv := len(kept)
		kept = append(kept, c.variants[v])
		baseNames := make([]string, 0, len(table))
		for name := range table {
			baseNames = append(baseNames, name)
		}
		sort.Strings(baseNames)
		for _, name := range baseNames {
			k, ok := outIdx[name]
			if !ok {
				warns = append(warns, fmt.Sprintf("variant %q no longer switches material %q, which the output merged away or dropped", vnames[v], name))
				continue
			}
			mi := table[name]
			ni, ok := added[mi]
			if !ok {
				mat, ok := mvarRemapTextures(c.inMats[mi], texMap)
				if !ok {
					warns = append(warns, fmt.Sprintf("variant %q no longer switches material %q: its material %q uses a texture the output does not have", vnames[v], name, c.inNames[mi]))
					continue
				}
				for ext := range mvarObject(mat["extensions"]) {
					if !slices.Contains(extsUsed, ext) {
						extsUsed = append(extsUsed, ext)
					}
				}
				ni = len(mats)
				mats = append(mats, mat)
				added[mi] = ni
			}
			byOut[k] = append(byOut[k], mvarMapping{Material: ni, Variants: []int{nv}})
		}
	}
	if len(kept) == 0 {
		return glb, warns, nil
	}
	for _, m := range meshes {
		for _, prim := range m.prims {
			k, ok := mvarPrimMaterial(prim)
			if !ok {
				continue
			}
			var grouped []mvarMapping
			for _, mp := range byOut[k] {
				if j := slices.IndexFunc(grouped, func(g mvarMapping) bool { return g.Material == mp.Material }); j >= 0 {
					grouped[j].Variants = append(grouped[j].Variants, mp.Variants...)
				} else {
					grouped = append(grouped, mvarMapping{Material: mp.Material, Variants: slices.Clone(mp.Variants)})
				}
			}
			if err := mvarAppendPrimMappings(prim, grouped); err != nil {
				return nil, nil, err
			}
		}
	}
	if err := mvarStoreMeshes(out.doc, meshes); err != nil {
		return nil, nil, err
	}
	rawMats, err := json.Marshal(mats)
	if err != nil {
		return nil, nil, err
	}
	out.doc["materials"] = rawMats
	if err := mvarSetRootVariants(out.doc, kept); err != nil {
		return nil, nil, err
	}
	sort.Strings(extsUsed)
	for _, ext := range extsUsed {
		if err := mswapEnsureExtensionUsed(out.doc, ext); err != nil {
			return nil, nil, err
		}
	}
	res, err := mswapPackGLB(out)
	return res, warns, err
}

// mvarCollectTextures records the texture index of every textureInfo in obj (keys ending in "Texture"), by its path.
func mvarCollectTextures(obj map[string]json.RawMessage, path string, out map[string]int) {
	for k, raw := range obj {
		p := path + "/" + k
		sub := map[string]json.RawMessage{}
		if json.Unmarshal(raw, &sub) != nil {
			continue
		}
		if strings.HasSuffix(k, "Texture") {
			var ti struct {
				Index *int `json:"index"`
			}
			if json.Unmarshal(raw, &ti) == nil && ti.Index != nil {
				out[p] = *ti.Index
				continue
			}
		}
		mvarCollectTextures(sub, p, out)
	}
}

// mvarRemapTextures returns a copy of obj with every textureInfo index mapped through texMap; false when one has no mapping.
func mvarRemapTextures(obj map[string]json.RawMessage, texMap map[int]int) (map[string]json.RawMessage, bool) {
	out := make(map[string]json.RawMessage, len(obj))
	for k, raw := range obj {
		out[k] = raw
		sub := map[string]json.RawMessage{}
		if json.Unmarshal(raw, &sub) != nil {
			continue
		}
		if strings.HasSuffix(k, "Texture") {
			var ti struct {
				Index *int `json:"index"`
			}
			if json.Unmarshal(raw, &ti) == nil && ti.Index != nil {
				to, ok := texMap[*ti.Index]
				if !ok {
					return nil, false
				}
				sub["index"] = json.RawMessage(strconv.Itoa(to))
				b, err := json.Marshal(sub)
				if err != nil {
					return nil, false
				}
				out[k] = b
				continue
			}
		}
		next, ok := mvarRemapTextures(sub, texMap)
		if !ok {
			return nil, false
		}
		b, err := json.Marshal(next)
		if err != nil {
			return nil, false
		}
		out[k] = b
	}
	return out, true
}
