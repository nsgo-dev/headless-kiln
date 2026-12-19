package authorbuild

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func buildTestVariantGLB(t *testing.T) []byte {
	t.Helper()
	out, rep, err := SwapGLBMaterialVariants(buildTestMatSwapGLB(t), nil, []MatSwapVariant{
		{Name: "rusty", Options: MatSwapOptions{Slot: "iron", Color: "#8a3b12", HasRoughness: true, Roughness: 0.95}},
		{Name: "gilded", Options: MatSwapOptions{Preset: MatSwapPresetGold}},
	})
	if err != nil {
		t.Fatalf("SwapGLBMaterialVariants: %v", err)
	}
	if len(rep.Variants) != 2 || rep.Variants[0].Primitives != 1 || rep.Variants[1].Primitives != 2 {
		t.Fatalf("variant report = %+v", rep.Variants)
	}
	return out
}

func TestSwapGLBMaterialVariantsStructure(t *testing.T) {
	in := buildTestMatSwapGLB(t)
	out := buildTestVariantGLB(t)

	c, err := mswapUnpackGLB(out)
	if err != nil {
		t.Fatal(err)
	}
	roots, err := mvarRootVariants(c.doc)
	if err != nil {
		t.Fatal(err)
	}
	if got := mvarVariantNames(roots); !slices.Equal(got, []string{"rusty", "gilded"}) {
		t.Fatalf("variants = %v", got)
	}
	var used []string
	if err := json.Unmarshal(c.doc["extensionsUsed"], &used); err != nil || !slices.Contains(used, ExtMaterialsVariants) {
		t.Fatalf("extensionsUsed = %v (%v)", used, err)
	}
	mats, err := mswapParseMaterials(c.doc)
	if err != nil {
		t.Fatal(err)
	}
	// Base materials, then rusty's copy of iron, then gilded's copies of both.
	var names []string
	for i, m := range mats {
		names = append(names, mswapMaterialName(m, i))
	}
	if want := []string{"wood", "iron", "iron_rusty", "wood_gilded", "iron_gilded"}; !slices.Equal(names, want) {
		t.Fatalf("materials = %v, want %v", names, want)
	}
	// The base materials and geometry are untouched.
	ic, err := mswapUnpackGLB(in)
	if err != nil {
		t.Fatal(err)
	}
	inMats, _ := mswapParseMaterials(ic.doc)
	for i := range inMats {
		a, _ := json.Marshal(inMats[i])
		b, _ := json.Marshal(mats[i])
		if !bytes.Equal(a, b) {
			t.Errorf("base material %d changed:\n%s\n%s", i, a, b)
		}
	}
	if !bytes.Equal(ic.extraChunks[0].Data, c.extraChunks[0].Data) {
		t.Error("BIN chunk changed")
	}
	if !bytes.Equal(ic.doc["accessors"], c.doc["accessors"]) {
		t.Error("accessors changed")
	}

	meshes, err := mvarMeshes(c.doc)
	if err != nil {
		t.Fatal(err)
	}
	prims := 0
	for _, m := range meshes {
		for _, prim := range m.prims {
			prims++
			base, ok := mvarPrimMaterial(prim)
			if !ok {
				t.Fatal("primitive without material")
			}
			maps, err := mvarPrimMappings(prim)
			if err != nil {
				t.Fatal(err)
			}
			want := 1
			if names[base] == "iron" {
				want = 2
			}
			if len(maps) != want {
				t.Errorf("%s primitive has %d mappings, want %d", names[base], len(maps), want)
			}
			for _, mp := range maps {
				if mp.Material < len(inMats) || mp.Material >= len(mats) {
					t.Errorf("mapping material %d out of the variant range", mp.Material)
				}
				for _, v := range mp.Variants {
					if v < 0 || v >= len(roots) {
						t.Errorf("mapping variant %d out of range", v)
					}
				}
			}
		}
	}
	if prims != 2 {
		t.Fatalf("primitives = %d", prims)
	}

	// NSGo Game's loader sees the variants and the materials they switch to.
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Variants) != 2 || doc.Variants[0].Name != "rusty" || doc.Variants[1].Name != "gilded" {
		t.Fatalf("loader variants = %+v", doc.Variants)
	}
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			base := doc.Materials[p.Material].Name
			for _, v := range []string{"rusty", "gilded"} {
				got := doc.Materials[doc.MaterialForVariant(p, v)].Name
				want := base + "_" + v
				if v == "rusty" && base == "wood" {
					want = "wood"
				}
				if got != want {
					t.Errorf("%s under %s draws %s, want %s", base, v, got, want)
				}
			}
		}
	}
}

func TestSwapGLBMaterialVariantsDeterministic(t *testing.T) {
	a := buildTestVariantGLB(t)
	b := buildTestVariantGLB(t)
	if !bytes.Equal(a, b) {
		t.Fatal("two runs wrote different bytes")
	}
}

func TestSwapGLBMaterialVariantsKeepsExisting(t *testing.T) {
	first := buildTestVariantGLB(t)
	out, rep, err := SwapGLBMaterialVariants(first, nil, []MatSwapVariant{{Name: "frozen", Options: MatSwapOptions{Slot: "wood", Preset: MatSwapPresetFrozen}}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Variants[0].Index != 2 {
		t.Fatalf("new variant index = %d, want 2", rep.Variants[0].Index)
	}
	vs, err := ListGLBVariants(out)
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 3 || vs[0].Name != "rusty" || vs[2].Name != "frozen" {
		t.Fatalf("variants = %+v", vs)
	}
	if !slices.Equal(vs[0].Materials, []string{"iron_rusty"}) || vs[1].Primitives != 2 || !slices.Equal(vs[2].Materials, []string{"wood_frozen"}) {
		t.Fatalf("variants = %+v", vs)
	}
	if _, _, err := SwapGLBMaterialVariants(first, nil, []MatSwapVariant{{Name: "rusty", Options: MatSwapOptions{Color: "#000000"}}}); err == nil {
		t.Fatal("a variant name the input has was accepted")
	}
	if _, _, err := SwapGLBMaterialVariants(first, nil, []MatSwapVariant{{Name: "a", Options: MatSwapOptions{Color: "#000000"}}, {Name: "a", Options: MatSwapOptions{Color: "#ffffff"}}}); err == nil {
		t.Fatal("a repeated variant name was accepted")
	}
	if _, _, err := SwapGLBMaterialVariants(first, nil, []MatSwapVariant{{Name: "a"}}); err == nil {
		t.Fatal("a variant without overrides was accepted")
	}
}

func TestSwapGLBMaterialVariantsBase(t *testing.T) {
	base := MatSwapOptions{Slot: "wood", Color: "#ffffff"}
	out, rep, err := SwapGLBMaterialVariants(buildTestMatSwapGLB(t), &base, []MatSwapVariant{{Name: "dark", Options: MatSwapOptions{Slot: "wood", Tint: "#404040"}}})
	if err != nil {
		t.Fatal(err)
	}
	if rep.MaterialsModified != 1 || rep.Slots[0].After.BaseColorHex != "#ffffff" {
		t.Fatalf("base report = %+v", rep)
	}
	// The variant copies the base material as changed, so its tint darkens white.
	if got := rep.Variants[0].Slots[0].After.BaseColorHex; got != "#404040" {
		t.Fatalf("variant colour = %s, want #404040", got)
	}
	if _, err := gltf.Load(out, nil); err != nil {
		t.Fatal(err)
	}
}

func TestSelectGLBVariant(t *testing.T) {
	in := buildTestVariantGLB(t)
	sel, err := SelectGLBVariant(in, "rusty")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(sel, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			got = append(got, doc.Materials[p.Material].Name)
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"iron_rusty", "wood"}) {
		t.Fatalf("primitives draw %v", got)
	}
	_, err = SelectGLBVariant(in, "nope")
	var ve *VariantError
	if !errors.As(err, &ve) || !slices.Equal(ve.Available, []string{"rusty", "gilded"}) {
		t.Fatalf("unknown variant error = %v", err)
	}
	if _, err := SelectGLBVariant(buildTestMatSwapGLB(t), "rusty"); !errors.As(err, &ve) || len(ve.Available) != 0 {
		t.Fatalf("model without variants error = %v", err)
	}
}

func TestCaptureGLBVariantsRejectsInconsistent(t *testing.T) {
	in := buildTestVariantGLB(t)
	c, err := mswapUnpackGLB(in)
	if err != nil {
		t.Fatal(err)
	}
	meshes, _ := mvarMeshes(c.doc)
	// Point the wood primitive at iron, so iron is switched by rusty on one primitive and not on the other.
	for _, m := range meshes {
		for _, prim := range m.prims {
			if b, _ := mvarPrimMaterial(prim); b == 0 {
				prim["material"] = json.RawMessage("1")
			}
		}
	}
	if err := mvarStoreMeshes(c.doc, meshes); err != nil {
		t.Fatal(err)
	}
	bad, err := mswapPackGLB(c)
	if err != nil {
		t.Fatal(err)
	}
	carry, warns, err := CaptureGLBVariants(bad)
	if err != nil {
		t.Fatal(err)
	}
	if len(warns) == 0 || carry.table[0] != nil {
		t.Fatalf("inconsistent variant kept: warns %v", warns)
	}
}

// setBaseColorTexture points every material of glb at texture index, or at none when index is negative, as a re-export with its own texture table would.
func setBaseColorTexture(t *testing.T, glb []byte, index int) []byte {
	t.Helper()
	c, err := mswapUnpackGLB(glb)
	if err != nil {
		t.Fatal(err)
	}
	mats, _ := mswapParseMaterials(c.doc)
	for i := range mats {
		pbr := mswapReadPBR(mats[i])
		if index < 0 {
			delete(pbr, "baseColorTexture")
		} else {
			pbr["baseColorTexture"] = json.RawMessage(`{"index":` + strconv.Itoa(index) + `,"texCoord":0}`)
		}
		mats[i]["pbrMetallicRoughness"], _ = json.Marshal(pbr)
	}
	c.doc["materials"], _ = json.Marshal(mats)
	out, err := mswapPackGLB(c)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestGLBVariantCarryRemapsTextures(t *testing.T) {
	textured := injectBaseColorTexture(t, buildTestMatSwapGLB(t))
	in, _, err := SwapGLBMaterialVariants(textured, nil, []MatSwapVariant{{Name: "dark", Options: MatSwapOptions{Slot: "iron", Tint: "#404040"}}})
	if err != nil {
		t.Fatal(err)
	}
	carry, warns, err := CaptureGLBVariants(in)
	if err != nil || len(warns) != 0 {
		t.Fatalf("capture: %v %v", warns, err)
	}

	out, warns, err := carry.Apply(setBaseColorTexture(t, textured, 3))
	if err != nil || len(warns) != 0 {
		t.Fatalf("apply: %v %v", warns, err)
	}
	c, _ := mswapUnpackGLB(out)
	mats, _ := mswapParseMaterials(c.doc)
	if len(mats) != 3 || mswapMaterialName(mats[2], 2) != "iron_dark" {
		t.Fatalf("materials = %d", len(mats))
	}
	var pbr struct {
		BaseColorTexture struct{ Index int } `json:"baseColorTexture"`
	}
	if err := json.Unmarshal(mats[2]["pbrMetallicRoughness"], &pbr); err != nil || pbr.BaseColorTexture.Index != 3 {
		t.Fatalf("variant texture = %d (%v), want 3", pbr.BaseColorTexture.Index, err)
	}
	vs, _ := ListGLBVariants(out)
	if len(vs) != 1 || vs[0].Primitives != 1 {
		t.Fatalf("variants = %+v", vs)
	}

	// A re-export that wrote no texture for the base material cannot point the variant's at one.
	out, warns, err = carry.Apply(setBaseColorTexture(t, textured, -1))
	if err != nil || len(warns) != 1 {
		t.Fatalf("apply without textures: %v %v", warns, err)
	}
	if vs, _ := ListGLBVariants(out); len(vs) != 1 || vs[0].Primitives != 0 {
		t.Fatalf("variants = %+v", vs)
	}
}
